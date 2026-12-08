package app

import (
	"bytes"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// attempt is a token's agreement in flight — the card call that waits for
// the touch, which no PC/SC call cuts short (DESIGN.md §11 trap 23) — on
// its own goroutine, so that the ceremony waiting on it can end without
// it (APP.md §2.2, "The pending touch outlives its ceremony"). It owns
// what the call needs: the open card, the token inside its credential,
// the keystore handle when the ceremony opened one, and its purpose. Its
// owner is the ceremony waiting on it; disowned by a cancel, it is the
// core's pending touch until the card answers, adoptable by the next
// unlock of the same vault.
type attempt struct {
	c    *Core
	kind string // the ceremony kind it was started for, for the log
	// adoptable: the agreement is this vault's VMK through one of its
	// slots — an unlock's, or the unlock half of a slot change, export or
	// reveal — which the next such ceremony may take over; a proof's, an
	// import's and a verification's never are (APP.md §2.2).
	adoptable bool
	path      string // the vault file, for the adoption's match
	slot      keystore.SlotInfo
	// card is the attempt's from its start until it answers, whoever
	// opened it: given back early for a wrong entangled password's retry
	// (releaseCardForRetry, nil from then on), else handed to the owner
	// with the answer (await) or released by the attempt itself (discard).
	// A caller never closes the card it passed in: it closes only the card
	// the answer gives back, so that the card is released once (APP.md
	// §2.2, Wrong password; the 2026-11-06 page review's finding 1).
	card Card
	// serial is the card's serial number, read when the attempt began, so
	// that an act proved by it knows which YubiKey proved even when the
	// card was given back for a retry (ceremony.provedSerial).
	serial uint32
	ks     *keystore.Keystore
	// ownsKS: the ceremony opened the handle for this attempt (an unlock
	// from Locked, an import's or a verification's staged copy): released
	// with the attempt when nobody owns it. vaultHandle: the handle is
	// the vault's own (a slot change, a reveal), which every guard on
	// that handle treats as the ceremony still running.
	ownsKS      bool
	vaultHandle bool
	hc          keystore.HardwareCredential
	// cache is the token the keystore is actually given: the wrapper that
	// keeps the shared secret one touch produced, so that a wrong
	// entangled password costs neither a PIN nor a second touch (APP.md
	// §2.2). nil for an attempt with no token of its own.
	cache    *cachedToken
	prompter *ceremonyPrompter
	// op is one agreement: an unlock's keystore.Unlock, or a proof's ECDH
	// checked against the key's public point (nil Unlocked then). cleanup
	// runs after the release when nobody owned the attempt at its end.
	op      func() (*keystore.Unlocked, error)
	cleanup func()

	// Guarded by Core.mu.
	owner    *ceremony
	dropped  bool // a lock trigger, a slot change: never adoptable
	finished bool
	rounds   int          // touch rounds the key gave up on
	touch    TouchRequest // the last touch prompt, for an adopter's panel
	touched  bool

	// The answer, readable once done is closed.
	unl  *keystore.Unlocked
	err  error
	done chan struct{}
}

// maxTouchRounds is how many GENERAL AUTHENTICATEs the key may give up on
// before an owned attempt fails with token.touch: the first, and one
// continuation (APP.md §2.2 "Two rounds, then a failure").
const maxTouchRounds = 2

// errDisowned is what await answers a ceremony cancelled before the card
// did: the ceremony holds nothing of the attempt any more — not the card,
// not the handle — and must release nothing.
var errDisowned = fmt.Errorf("%w: the pending touch goes on", ErrTokenCancelled)

// errProof is the proof's own refusal: the agreement is not the key's.
var errProof = errors.New("the key's agreement does not match its public key")

// handoverHook, when set, runs at three moments of the handover between a
// ceremony and its attempt: "agree" on the ceremony's goroutine as agree
// begins, before it reads the attempt it waits on (a nil then); "await"
// on the same goroutine as await begins, before its select; "answered" on
// the attempt's goroutine once its agreement has ended, before run takes
// the lock (cer nil then). It is the tests' way to hold one side while a
// cancel lands on the other, as checkpointFlip is for an add, so that the
// orders a scheduler picks only now and then are each run on purpose.
// Nil outside the tests. It is read through handover, which loads it
// once: a test that fails takes its hook away while an attempt may still
// be running, and a plain variable would then be read as it is written,
// or found nil between the check and the call (the 2026-11-06 outside
// audit's third pass).
var handoverHook atomic.Pointer[func(at string, cer *ceremony, a *attempt)]

// handover runs the tests' hook at one of its three moments, when one is
// set. Never under Core.mu: a hook may wait.
func handover(at string, cer *ceremony, a *attempt) {
	if h := handoverHook.Load(); h != nil {
		(*h)(at, cer, a)
	}
}

// startAttempt begins the agreement on its own goroutine, owned by cer.
func (cer *ceremony) startAttempt(a *attempt) *attempt {
	a.c = cer.c
	a.kind = cer.kind
	a.done = make(chan struct{})
	cer.c.mu.Lock()
	a.owner = cer
	cer.att = a
	if a.prompter != nil {
		a.prompter.attach(cer, a)
	}
	// What the ceremony would clean up at its end — an import's staged
	// copy — is the attempt's to do instead when the attempt outlives
	// the ceremony, but only when the attempt holds the handle: the copy
	// is removed by whoever closes it, after the close, since Windows
	// refuses to delete a file still open. A proof's attempt holds only
	// the card, and the import closes and removes its copy itself (the
	// 2026-11-06 outside audit's second pass, U2). An attempt that ends
	// owned runs no cleanup, and the ceremony's own runs as before.
	if own, prev := cer.cleanup, a.cleanup; own != nil && a.ownsKS {
		a.cleanup = func() {
			if prev != nil {
				prev()
			}
			own()
		}
	}
	cer.c.mu.Unlock()
	go a.run()
	return a
}

// pendingOwns says whether the pending touch holds ks — an unlock's
// attempt owns the handle it was given; a proof's holds only the card —
// so that a ceremony ending disowned closes exactly what is still its own.
func (cer *ceremony) pendingOwns(ks *keystore.Keystore) bool {
	c := cer.c
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.pending != nil && c.pending.ownsKS && c.pending.ks == ks
}

// run is the attempt's goroutine: the agreement until it succeeds or
// fails for good, then the handover — to the owner, which takes the
// answer and what the attempt held, or, with no owner, to nobody: the
// answer is closed unused and everything released.
func (a *attempt) run() {
	unl, err := a.loop()
	handover("answered", nil, a)
	// The touch's shared secret never outlives the attempt: this is the
	// success, the cancel, the lock trigger and the ordinary end of
	// APP.md §2.2's list in one place (the deadline zeroes it itself).
	a.zeroCache()
	c := a.c
	c.mu.Lock()
	a.finished = true
	a.unl, a.err = unl, err
	// An attempt ended by its owner's own cancel — a prompt of the
	// attempt's (the vault's password asked alone, the token's PIN) that
	// the cancel closed — has not answered: it is disowned here, exactly as
	// await disowns it when it sees the cancel first. Otherwise which of
	// the two goroutines saw the cancel first would decide who releases
	// what the attempt holds, and the ceremony would at random take an
	// answer that is only its own cancel (the 2026-11-06 page review's
	// finding 1). A wrong entangled password refused after the cancel is
	// the cancel's too: with no live owner to ask the password again, loop
	// answers it as ErrTokenCancelled, so it is disowned here and the card
	// is released by the attempt (discard). An answer that landed with the
	// cancel and is not one — the touch, a key gone, the touch the key
	// gave up on, a blocked PIN, a refused proof — is still the owner's.
	var disowned *ceremony
	if o := a.owner; o != nil && o.ctx.Err() != nil && errors.Is(err, ErrTokenCancelled) {
		a.disownLocked(o)
		disowned = o
	}
	owned := a.owner != nil
	c.mu.Unlock()
	if disowned != nil {
		a.saidPending(disowned)
	}
	if owned {
		close(a.done)
		return
	}
	a.discard()
}

// loop retries the agreement the way §2.2 says: a refused PIN is noted
// for the next prompt; the key giving up on a touch starts one more round
// while the attempt has an owner, never a third; an entangled password
// refused is asked again on the owner's panel. Without an owner nothing
// is asked and nothing continued.
func (a *attempt) loop() (*keystore.Unlocked, error) {
	for {
		unl, err := a.op()
		if err == nil {
			return unl, nil
		}
		var pe *TokenPINError
		switch {
		case keyGone(err):
			// Pulled — during a prompt (the prober's finding rides under the
			// cancel the prompt ended with) or during the touch: the
			// owner's to wait for again; nobody's, when there is none.
			return nil, err
		case errors.As(err, &pe):
			if o := a.ownerNow(); o != nil {
				o.notePINWrong()
			}
			continue
		case errors.Is(err, ErrTokenTouch):
			if !a.anotherRound() {
				return nil, err
			}
			continue
		case errors.Is(err, ErrTokenPINRequired):
			continue
		case errors.Is(err, ErrTokenCancelled):
			// The prompter found no live owner. One may have adopted the
			// attempt since: then the prompt is asked of it.
			if a.ownerNow() != nil {
				continue
			}
			return nil, err
		case a.hc.Password != "" && errors.Is(err, keystore.ErrAuth):
			o := a.ownerNow()
			if o == nil {
				return nil, ErrTokenCancelled
			}
			// A wrong entangled password is knowable only after the touch
			// (APP.md §2.2): the wrapper kept the shared secret, so the
			// retry wants nothing more from the key — the card goes back
			// now rather than being held through the prompt.
			a.releaseCardForRetry()
			pw, aerr := o.askNote("password", StepPassword, PINStatus{}, CodeAuth)
			if aerr != nil {
				return nil, aerr
			}
			a.c.mu.Lock()
			a.hc.Password = pw
			a.c.mu.Unlock()
			o.set(func(s *CeremonyState) { s.Step = StepDeriving })
			continue
		}
		return nil, err
	}
}

// tokenCacheLife is how long the shared secret one touch produced may be
// used without the vault's password (APP.md §2.2, ruled 2026-09-08). It
// is not a defence against a read of memory — five minutes is a window
// nothing stops — it bounds how long a hardware-verified state stands
// while the password is not given.
const tokenCacheLife = 5 * time.Minute

// cachedToken is the token the keystore is given: the attempt's own
// memo of ECDH(epk) → H, one entry per epk. A wrong entangled password
// can be known only after the touch — K_P is under the VMK and a
// verifier for it is deliberately absent — so the retry re-derives from
// what the touch already produced, with no PIN and no touch, however
// many times the password is wrong. The whole cache dies five minutes
// after the touch that filled it, and at the attempt's end.
type cachedToken struct {
	a     *attempt
	inner keystore.Token

	mu     sync.Mutex
	byEPK  map[string][]byte
	timer  Timer
	zeroed bool
}

func (t *cachedToken) PublicKey() []byte { return t.inner.PublicKey() }

// ECDH answers from the memo when it can, and otherwise asks the key and
// keeps what it answers. What the caller gets is always a copy: the
// keystore zeroes its own, and the entry stays for the retry.
func (t *cachedToken) ECDH(epk []byte) ([]byte, error) {
	t.mu.Lock()
	if h, ok := t.byEPK[string(epk)]; ok {
		out := bytes.Clone(h)
		t.mu.Unlock()
		return out, nil
	}
	t.mu.Unlock()
	h, err := t.inner.ECDH(epk)
	if err != nil {
		return nil, err
	}
	// Read before the wrapper's own lock is taken: nothing here may hold
	// two locks at once, since the deadline takes them the other way.
	entangled := t.a.entangled()
	t.mu.Lock()
	if t.zeroed {
		// The cache died while the key was answering: nothing is kept, and
		// the secret is the caller's to use and zero.
		t.mu.Unlock()
		return h, nil
	}
	if t.byEPK == nil {
		t.byEPK = map[string][]byte{}
	}
	t.byEPK[string(epk)] = h
	if t.timer == nil && entangled {
		// The deadline is stamped by the touch that produced the first H
		// and never extended — not by an adoption, not by a second wrong
		// password. Only a vault whose password can be asked again has one.
		t.timer = t.a.c.deps.Clock.AfterFunc(tokenCacheLife, t.a.cacheDeadline)
	}
	out := bytes.Clone(h)
	t.mu.Unlock()
	return out, nil
}

// zero clears every kept secret's bytes, not merely the reference, and
// stops the deadline. Idempotent.
func (t *cachedToken) zero() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, h := range t.byEPK {
		kdf.Zero(h)
		delete(t.byEPK, k)
	}
	t.zeroed = true
	if t.timer != nil {
		t.timer.Stop()
		t.timer = nil
	}
}

// held reports whether the wrapper is keeping a secret — the guard the
// tests read, and what says whether a retry needs the key at all.
func (t *cachedToken) held() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.byEPK)
}

// wrapToken puts the wrapper between the keystore and the key, so that
// the touch is the attempt's to keep.
func (a *attempt) wrapToken() {
	if a.hc.Token == nil {
		return
	}
	a.cache = &cachedToken{a: a, inner: a.hc.Token}
	a.hc.Token = a.cache
}

// zeroCache ends the kept touch.
func (a *attempt) zeroCache() {
	if a.cache != nil {
		a.cache.zero()
	}
}

// entangled reports whether this attempt carries the vault's password,
// which is the only case in which the touch can be wanted a second time.
func (a *attempt) entangled() bool {
	c := a.c
	c.mu.Lock()
	defer c.mu.Unlock()
	return a.hc.Password != ""
}

// cacheDeadline is the five minutes running out with the password still
// not given (APP.md §2.2): the kept touch is zeroed, the ceremony ends
// where a cancel ends it — the lock screen's first step, the panel gone
// — and the lock screen's note says why, so the next unlock starts from
// the key.
//
// The act is ended in the hold that decides it (the outside audit's second
// pass, 2026-12-08): the decision and the cancel used to be two holds, and
// an act whose last password had just been taken could pass the GENERATE's
// commit point (generateIn) between them, so a key was made on a YubiKey
// after the deadline had chosen that act to end. Zeroing the kept touch,
// the log line and the event need no hold and stay outside it.
func (a *attempt) cacheDeadline() {
	c := a.c
	c.mu.Lock()
	o, done := a.owner, a.finished
	if o != nil && !done {
		c.vault.note = CodePasswordDeadline
		o.cancelWithLocked("password_deadline")
	}
	c.mu.Unlock()
	a.zeroCache()
	if o == nil || done {
		return
	}
	c.log("ceremony %s: the password was not given within %v: the kept touch is gone", o.kind, tokenCacheLife)
	c.emitState()
}

// releaseCardForRetry gives the key back before the password is asked
// again: the retry re-derives from the kept touch, so nothing more is
// wanted from the card, and a card kept open would hold its exclusive
// connection through a prompt for nothing (DESIGN.md §11 trap 25). The
// ceremony's own record of the held card goes with it, so no probe
// follows it. Nothing is released while the wrapper holds nothing: the
// retry would then still need the key.
func (a *attempt) releaseCardForRetry() {
	if a.cache == nil || a.cache.held() == 0 {
		return
	}
	c := a.c
	c.mu.Lock()
	card := a.card
	a.card = nil
	if o := a.owner; o != nil && o.held == card {
		o.held = nil
	}
	c.mu.Unlock()
	if card == nil {
		return
	}
	c.releaseCard(card, a.kind)
}

// heldCard is the card the attempt holds now: nil once it gave it back.
// Read under the lock, since the attempt's goroutine releases it.
func (a *attempt) heldCard() Card {
	a.c.mu.Lock()
	defer a.c.mu.Unlock()
	return a.card
}

// credential is the token's credential as it stands: the entangled
// password may have been asked again meanwhile.
func (a *attempt) credential() keystore.HardwareCredential {
	a.c.mu.Lock()
	defer a.c.mu.Unlock()
	return a.hc
}

// anotherRound records that the key gave up on a touch and says whether
// the agreement is asked for again: only with a live owner, and only once.
func (a *attempt) anotherRound() bool {
	c := a.c
	c.mu.Lock()
	defer c.mu.Unlock()
	a.rounds++
	o := a.owner
	if o == nil || o.ctx.Err() != nil {
		return false
	}
	if a.rounds >= maxTouchRounds {
		c.log("ceremony %s: the key gave up on the touch %d times: failing", o.kind, a.rounds)
		return false
	}
	c.log("ceremony %s: the key gave up on the touch; asking once more", o.kind)
	return true
}

// ownerNow is the ceremony that owns the attempt and is still running;
// nil for the pending touch.
func (a *attempt) ownerNow() *ceremony {
	c := a.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if a.owner == nil || a.owner.ctx.Err() != nil {
		return nil
	}
	return a.owner
}

// noteTouch keeps the touch prompt for an adopter's panel.
func (a *attempt) noteTouch(req TouchRequest) {
	c := a.c
	c.mu.Lock()
	a.touch, a.touched = req, true
	c.mu.Unlock()
}

// await waits for the answer or the ceremony's cancellation, whichever
// comes first. Answered, the owner takes the Unlocked (or the error) and
// the card the attempt still holds, as if it had made the call itself:
// nil when the attempt gave the card back for the password's retry, so
// that the caller closes only what is still held and shows no release
// step for a card already released. Cancelled first — or ended by the
// cancel, which run disowns the same way — the attempt is the core's
// pending touch, and errDisowned says the ceremony holds nothing of it:
// no card, no handle. Whichever way it returns, await is what clears the
// ceremony's reference to the attempt (cer.att): a disowning clears only
// the ownership, so that an adopter ended before it reached its wait
// still finds here the attempt it adopted, and is told it is the pending
// touch's, rather than finding none and beginning an agreement of its own
// on the same handle (the 2026-11-06 outside audit's second pass, U1).
func (a *attempt) await(cer *ceremony) (*keystore.Unlocked, Card, error) {
	c := a.c
	handover("await", cer, a)
	select {
	case <-a.done:
	case <-cer.ctx.Done():
		c.mu.Lock()
		if a.finished {
			// The answer landed with the cancel: it is the owner's, to
			// close as a cancelled ceremony closes everything — unless it
			// was the cancel itself, which run has disowned (below).
			c.mu.Unlock()
			<-a.done
			break
		}
		a.disownLocked(cer)
		cer.att = nil
		c.mu.Unlock()
		a.saidPending(cer)
		return nil, nil, errDisowned
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	cer.att = nil
	if a.owner != cer {
		return nil, nil, errDisowned
	}
	return a.unl, a.card, a.err
}

// disownLocked hands the attempt from its cancelled owner to the core as
// the pending touch: the owner keeps nothing of it — not the card it
// held, not the handle — and a lock trigger leaves it unadoptable. The
// owner's reference to it (cer.att) stays until its await consumes it:
// the reference says which attempt the ceremony waits on, the owner field
// whose it is, and an adopter that has not reached its wait yet must
// still find the attempt it adopted there (await). Caller holds the state
// mutex; saidPending follows once it is released.
func (a *attempt) disownLocked(cer *ceremony) {
	c := a.c
	a.owner = nil
	if cer.latch {
		a.dropped = true // a lock trigger: never adopted
	}
	if a.prompter != nil {
		a.prompter.attach(nil, a)
	}
	c.pending = a
	if a.card != nil && cer.held == a.card {
		cer.held = nil // the attempt's to release now, not the ceremony's
	}
}

// saidPending logs and publishes the disowning by cer. The key need not
// be answering any more — a wrong password's retry gave the card back
// before it asked, and a cancel there leaves no card call outstanding —
// so the line says what is left: the attempt, the pending touch, which
// releases what it still holds when it ends. The tests look for "the touch
// is pending", which stays.
func (a *attempt) saidPending(cer *ceremony) {
	a.c.log("ceremony %s: cancelled before its agreement answered: the touch is pending, and its attempt releases what it holds as it ends", cer.kind)
	a.c.emitState()
}

// discard ends a pending touch nobody adopted: the answer, if a touch
// came, is closed unused; the handle the ceremony opened and the card
// (with its reset) are released, in that order; the receipts a slot
// change's handle kept waiting are paid.
func (a *attempt) discard() {
	c := a.c
	if a.unl != nil {
		a.unl.Close()
		a.unl = nil
	}
	if a.err != nil && !errors.Is(a.err, ErrTokenTouch) && !errors.Is(a.err, ErrTokenCancelled) {
		c.log("pending touch (%s): ended with: %v", a.kind, a.err)
	} else {
		c.log("pending touch (%s): over", a.kind)
	}
	a.release()
	c.mu.Lock()
	if c.pending == a {
		c.pending = nil
	}
	if a.vaultHandle && c.vault.state == StateUnlocked {
		c.applyOwedLocked()
	}
	c.mu.Unlock()
	close(a.done)
	c.emitState()
}

// release closes what the attempt holds: the handle it opened, then the
// card. Called by the attempt only when nobody owns it; an owner closes
// them itself.
func (a *attempt) release() {
	if a.ownsKS && a.ks != nil {
		a.ks.Close()
	}
	if a.card != nil {
		a.c.releaseCard(a.card, a.kind)
	}
	if a.cleanup != nil {
		a.cleanup()
	}
}

// adoptPending takes over the pending touch when it is one this ceremony
// would have started itself: this vault's VMK through one of its slots —
// the same agreement, whichever kind was cancelled — not dropped by a
// trigger or a slot change (APP.md §2.2 "The same VMK adopts"). The panel
// opens at the Touch step. Nil when there is nothing to adopt; the caller
// then waits for whatever is pending (settlePending).
func (cer *ceremony) adoptPending(path string, slots []keystore.SlotInfo) *attempt {
	c := cer.c
	c.mu.Lock()
	p := c.pending
	if p == nil || !p.adoptable || !(cer.kind == "unlock" || cer.mutation) || p.dropped || p.finished || p.owner != nil || !samePath(p.path, path) {
		c.mu.Unlock()
		return nil
	}
	found := false
	for _, s := range slots {
		if s.RecipientID == p.slot.RecipientID && s.PublicKey != nil && string(s.PublicKey) == string(p.slot.PublicKey) {
			found = true
			break
		}
	}
	if !found {
		c.mu.Unlock()
		return nil
	}
	p.owner = cer
	if p.prompter != nil {
		p.prompter.attach(cer, p)
	}
	c.pending = nil
	cer.att = p
	cer.held = p.card
	cer.unlockPub, cer.unlockLabel = p.slot.PublicKey, p.slot.Label
	cer.state.Step, cer.state.ReaderCount, cer.state.SlotLabel, cer.state.Error, cer.state.PromptID = StepTouch, 1, p.slot.Label, "", ""
	cer.state.Method = string(MethodToken) // an adopted touch is a token flow, whatever the page asked for
	cer.state.N, cer.state.PINAsked = p.touch.N, p.touch.PINAsked
	cer.state.Seq = c.bump()
	st := cer.state
	c.mu.Unlock()
	c.log("ceremony %s: adopted the pending touch", cer.kind)
	c.emit(EventVaultCeremony, st)
	c.emitState()
	return p
}

// settlePending waits for the pending touch to end, with token.pending
// as the note on the step the ceremony waits in, so that a ceremony that
// cannot adopt it — or a typed credential that needs the file it holds —
// goes on as if it had never been there.
func (cer *ceremony) settlePending() error {
	c := cer.c
	noted := false
	for {
		c.mu.Lock()
		p := c.pending
		c.mu.Unlock()
		if p == nil {
			if noted {
				cer.note("")
			}
			return nil
		}
		if !noted {
			c.log("ceremony %s: waiting for the pending touch to end", cer.kind)
			cer.note(CodeTokenPending)
			noted = true
		}
		select {
		case <-p.done:
		case <-cer.ctx.Done():
			return ErrTokenCancelled
		}
	}
}

// pendingDone is the pending touch's end, for the lock and the exit to
// wait on; nil when none is pending.
func (c *Core) pendingDone() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.pending == nil {
		return nil
	}
	return c.pending.done
}

// awaitPending waits for the pending touch to end, at most d: the exit's
// wait (APP.md §5), so that the card is not left PIN-verified for the
// next program.
func (c *Core) awaitPending(d time.Duration) {
	done := c.pendingDone()
	if done == nil {
		return
	}
	select {
	case <-done:
	case <-time.After(d):
		c.log("shutdown: the pending touch did not end within %v", d)
	}
}

// dropPendingLocked leaves the pending touch unadoptable: after a lock
// trigger, after a slot change. Caller holds the state mutex.
func (c *Core) dropPendingLocked() {
	if c.pending != nil {
		c.pending.dropped = true
	}
}

// releaseCard closes a card the PIN may have been verified on and turns a
// failed reset into the warning the state carries (token.reset_failed): a
// warning, never a failure.
func (c *Core) releaseCard(card Card, kind string) {
	err := c.closeLogged(card, kind)
	if err != nil && errors.Is(err, ErrTokenResetFailed) {
		c.mu.Lock()
		c.vault.warnings[CodeTokenReset] = true
		c.mu.Unlock()
		c.emit(EventVaultWarning, Warning{Code: CodeTokenReset})
		// And the status: a lock screen already shown lists it from the
		// state, not from the toast (APP.md §2.2).
		c.emitState()
	}
}

// releaseUnverified closes a card nothing has asked for its PIN: a failed
// reset is logged and nothing more. The warning says the key may still be
// PIN-verified (APP.md §2.2), which a card closed before the PIN step
// cannot have been left by this process.
func (c *Core) releaseUnverified(card Card, kind string) {
	c.closeLogged(card, kind)
}

// closeLogged closes a card and says in the log what went wrong: every
// release but a pulled key's goes through it, so a failed reset or a
// degraded release is never dropped.
func (c *Core) closeLogged(card Card, kind string) error {
	err := card.Close()
	if err != nil {
		c.log("ceremony %s: releasing the key: %v", kind, err)
	}
	if f, ok := card.(interface{ Fallback() error }); ok {
		if why := f.Fallback(); why != nil {
			// A release through a second connection rather than on the
			// exclusive handle (DESIGN.md §11 trap 27): said in the log,
			// so a degraded release is seen, not inferred.
			c.log("ceremony %s: the key was released the long way: %v", kind, why)
		}
	}
	return err
}
