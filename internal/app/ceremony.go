package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// ceremony is one run of the token or secret flow of APP.md §2.2: a
// goroutine, a cancellation, a latch the lock trigger sets, and one prompt
// mailbox at a time. Its state field is what the panel renders.
type ceremony struct {
	kind   string
	ctx    context.Context
	cancel context.CancelFunc
	c      *Core

	// Guarded by Core.mu.
	state        CeremonyState
	prompt       *prompt
	latch        bool
	cancelReason string
	// mutation: a slot change that commits to the open handle from this
	// goroutine; registry writes wait while it runs.
	mutation bool
	pinWrong bool // the PIN just given was refused: the next prompt says so
	// commits: an import or a build that installs a file at the vault's
	// place; shutdown waits for it, so the install is never half done.
	commits bool
	// card is the token a mutation ceremony unlocked with, until released;
	// unlockPub and unlockLabel say which slot it was, for the swap that
	// follows an enrolment.
	card        Card
	unlockPub   []byte
	unlockLabel string
	// without is the YubiKey a re-keying removal takes away, which its proof
	// does not count as one to prove with (zero for every other act), and
	// recoveryProof the user's word that no YubiKey of the vault is at hand:
	// acquireUnlocked proves with a recovery key then (ruled 2026-10-27).
	// Both set at begin, before the goroutine starts, and never after.
	without       [16]byte
	recoveryProof bool
	// only, set at begin as without is: the one YubiKey that may prove the
	// act (a YubiKey renamed to its default: BeginRename), the proof's slot
	// set narrowed to it, so that its wait is for it and another YubiKey is
	// No match. provedSerial, guarded by Core.mu, is the serial of the card
	// whose agreement proved the act, recorded with the answer (agree),
	// while that card is still held; zero until a YubiKey has proved.
	only         [16]byte
	provedSerial uint32
	// keepProof: the act keeps the password its proof was typed with, the
	// switch to a YubiKey with the same words (ruled 2026-11-07); set at
	// begin, as without is. kept is that password once the standalone slot
	// opened with it — the words proved right, NFC-normalised later as every
	// password is (R4) — and nil otherwise. It is the ceremony goroutine's
	// alone, never logged, never in a state, and zeroed by the act on every
	// way out (keepProofFor); a proof by a recovery key keeps nothing.
	keepProof bool
	kept      []byte
	// protectorOnly, set at begin as without is: the act is proved by a
	// YubiKey or a standalone password and never by a recovery key, whatever
	// the slots are by the time it acquires (the reveal: DESIGN §5, the
	// owner's ruling of 2026-09-07; the rename audit of 2026-11-29, H1).
	protectorOnly bool
	// recovery is the one place a recovery key the user typed is parsed into
	// for this ceremony, made on first use (recoveryBuf): erased before every
	// ask, right after every keystore.Unlock it was handed to, and when the
	// ceremony's flow returns, so that no typed key outlives its use (SCOPE.md,
	// the rename audit of 2026-11-29, H3). The ceremony goroutine's alone.
	recovery *keystore.RecoveryCredential
	// scope is whose generated keys the act may reuse and record (made,
	// madeScope): the vault it writes and the epoch it began in, set at
	// creation from the vault kept here, and from the file itself by a
	// first way in (adoptBackup) and a creation. Guarded by Core.mu.
	scope madeScope
	// factoryKey: the key keyToEnroll last returned was made with the
	// factory management key, so the YubiKey this act enrols, if it ends
	// well, still has that key; finish then raises token.factory_management_key
	// (FORMAT Revision 3, the owner's ruling 5 a of 2026-12-07). Guarded by
	// Core.mu.
	factoryKey bool
	// nameAdmits, when set, is the vault's verdict on the YubiKey to enrol
	// under the name its serial gives it, asked by enrollOnce once the card
	// is read and before anything is asked of it: set by an act whose
	// preflight could not decide the default name's room without the
	// serial (tokenAdmitted). The ceremony goroutine's alone.
	nameAdmits func(label string) error
	// held is the card open right now, probed while a prompt stands.
	held Card
	// att is the agreement in flight the ceremony waits on (attempt.go),
	// from its start or its adoption until await consumes it, even when a
	// cancel has meanwhile made it the pending touch again; prompter the
	// piv-facing side of the token the ceremony opened,
	// which the attempt inherits; slot the vault slot that token is for;
	// cleanup runs when a disowned attempt ends (an import's staged copy).
	att      *attempt
	prompter *ceremonyPrompter
	slot     keystore.SlotInfo
	cleanup  func()
	// restore is the state the vault returns to when the ceremony ends
	// without publishing: Locked for an unlock, None for a create from
	// nothing.
	restore VaultState

	done chan struct{}
}

// parkAt is an error a flow returns to be parked by its caller after the
// caller has released what it holds (the keystore file, the card).
type parkAt struct {
	step CeremonyStep
	code Code
}

func (p *parkAt) Error() string { return "park: " + string(p.code) }

// prompt is a mailbox with an identity: answered once, by the id it was
// issued with, never by the next prompt's answer. Its kind is one of the
// four secrets, or kept or confirm, a replacement's two answers with no
// value (StepKeepKey, StepConfirm), or another, the switch to a YubiKey's
// Use another YubiKey (ruled 2026-11-07): they come through the same
// mailbox, so that none can answer a secret's prompt nor a secret theirs.
type prompt struct {
	id     string
	kind   string // pin | password | recovery | mgmtkey | kept | confirm | another
	choose bool   // a secret being chosen now: the minimum applies
	ch     chan string
	gone   chan error // the key held for this prompt went away
}

// keepAliveEvery is how often a held card is probed while a prompt stands:
// the host resets an exclusive connection that carries nothing for about
// five seconds (DESIGN.md §11 trap 25), and a probe every three keeps it
// — and tells within three seconds that the key was pulled.
var keepAliveEvery = 3 * time.Second

// keyGone reports the errors that mean the key is no longer there to talk
// to: the flow goes back to waiting for it.
func keyGone(err error) bool {
	return errors.Is(err, ErrTokenNoCard) || errors.Is(err, ErrTokenNoReader) || errors.Is(err, ErrTokenNoService) || errors.Is(err, ErrTokenReset)
}

// minPasswordLen is the least a chosen password may be: BitLocker's rule,
// checked here as the backstop and on the page as the guide. Neither an
// entropy estimate nor a strength meter is a substitute for it.
const minPasswordLen = 8

// UnlockMethod is which way in a ceremony takes.
type UnlockMethod string

const (
	MethodToken    UnlockMethod = "token"
	MethodPassword UnlockMethod = "password"
	MethodRecovery UnlockMethod = "recovery"
)

// promptWait is how long a prompt or the wait for a key may stand: the
// session's absolute default. The card call itself is never bounded.
const promptWait = defaultAbsolute

// readerPoll is how often the waiting state looks for a reader.
const readerPoll = 500 * time.Millisecond

// BeginUnlock starts a ceremony. One at a time; ceremony.in_progress or
// ceremony.releasing otherwise.
func (c *Core) BeginUnlock(method UnlockMethod) *Error {
	c.mu.Lock()
	v := &c.vault
	switch v.state {
	case StateLocked:
	case StateUnlocking:
		c.mu.Unlock()
		return coded(CodeCeremonyRunning)
	case StateReleasing:
		c.mu.Unlock()
		return coded(CodeReleasing)
	case StateBroken:
		c.mu.Unlock()
		return coded(CodeVaultBroken)
	case StateBusy:
		c.mu.Unlock()
		return coded(CodeVaultBusy)
	case StateUnlocked:
		c.mu.Unlock()
		return nil
	default:
		c.mu.Unlock()
		return coded(CodeNoVault)
	}
	if c.cer != nil {
		// A cancelled ceremony is still finishing with the handle.
		c.mu.Unlock()
		return coded(CodeCeremonyRunning)
	}
	switch method {
	case MethodToken, MethodPassword:
		if c.setupNeededLocked() {
			// A backup adopted but not set up has no such way in; the
			// recovery key still opens it, and FinishSetup is the action.
			c.mu.Unlock()
			return coded(CodeSetupNeeded)
		}
		if method == MethodToken && c.deps.Cards == nil {
			c.mu.Unlock()
			return coded(CodeTokenNoService)
		}
	case MethodRecovery:
	default:
		c.mu.Unlock()
		return coded(CodeParams)
	}
	cer := c.newCeremonyLocked("unlock")
	v.state = StateUnlocking
	c.bump()
	c.mu.Unlock()
	c.emitState()
	go cer.run(func(ctx context.Context) error { return cer.unlock(method) })
	return nil
}

// newCeremonyLocked installs a ceremony. Caller holds the state mutex.
func (c *Core) newCeremonyLocked(kind string) *ceremony {
	ctx, cancel := context.WithCancel(context.Background())
	// The lock screen's note belongs to the ceremony that ended: a new one
	// starting is what clears it (APP.md §2.2).
	c.vault.note = ""
	cer := &ceremony{kind: kind, ctx: ctx, cancel: cancel, c: c, done: make(chan struct{}), restore: c.vault.state}
	if cer.restore != StateNone {
		cer.restore = StateLocked
	}
	cer.state = CeremonyState{Kind: kind, Step: StepWaitingForKey, Seq: c.seq}
	cer.scope = madeScope{vault: c.vault.vaultID, epoch: c.vault.madeEpoch}
	c.cer = cer
	return cer
}

// CancelUnlock ends the ceremony from the user's side. Idempotent.
func (c *Core) CancelUnlock() *Error {
	c.mu.Lock()
	cer := c.cer
	if cer == nil {
		c.mu.Unlock()
		return coded(CodeNoCeremony)
	}
	cer.cancelReason = "user"
	cer.cancel()
	c.mu.Unlock()
	return nil
}

// SubmitSecret answers the outstanding prompt of the given kind and id.
// It never blocks; a wrong or stale id is ceremony.stale_prompt. The
// value goes into a one-slot mailbox the prompt owns.
func (c *Core) SubmitSecret(kind, promptID, value string) *Error {
	c.mu.Lock()
	cer := c.cer
	if cer == nil {
		c.mu.Unlock()
		return coded(CodeNoCeremony)
	}
	p := cer.prompt
	if p == nil || p.id != promptID || p.kind != kind {
		c.mu.Unlock()
		return coded(CodeStalePrompt)
	}
	if p.kind == "password" && p.choose && len([]rune(value)) < minPasswordLen {
		// The prompt stands; the page says why.
		c.mu.Unlock()
		return coded(CodePasswordShort)
	}
	cer.prompt = nil // consumed exactly once
	c.mu.Unlock()
	p.ch <- value // cap 1, and the slot was empty: never blocks
	return nil
}

// run executes fn with a top-level recover that routes to "lock and
// report", and always ends the ceremony.
func (cer *ceremony) run(fn func(ctx context.Context) error) {
	defer close(cer.done)
	defer func() {
		if r := recover(); r != nil {
			cer.dropRecovery()
			cer.c.log("ceremony panic: %v", r)
			cer.finish(coded(CodeInternal))
			cer.c.LockNow(ReasonPanic)
		}
	}()
	cer.set(func(*CeremonyState) {}) // the opening state, so the panel starts from an event
	err := fn(cer.ctx)
	// A typed recovery key is erased before the end is told: a cancel or a
	// lock that came between its parse and the unlock left it filled.
	cer.dropRecovery()
	var e *Error
	if err != nil {
		var pk *parkAt
		switch {
		case errors.As(err, &pk):
			// The flow asked to be parked after releasing what it held.
			cer.c.log("ceremony %s: parked at %s: %s", cer.kind, pk.step, pk.code)
			err = cer.park(pk.step, pk.code)
			e = coded(CodeCancelled)
		case errors.Is(err, context.Canceled), errors.Is(err, ErrTokenCancelled):
			e = coded(CodeCancelled)
			cer.c.mu.Lock()
			step, code, reason := cer.state.Step, cer.state.Error, cer.cancelReason
			cer.c.mu.Unlock()
			if code != "" && code != CodeCancelled {
				cer.c.log("ceremony %s: parked at %s: %s (left by %s)", cer.kind, step, code, mustString(reason, "user"))
			} else {
				cer.c.log("ceremony %s: cancelled (%s)", cer.kind, mustString(reason, "user"))
			}
		default:
			e = classify(err)
			cer.c.log("ceremony %s: failed: %s: %v", cer.kind, e.Code, err)
		}
		// A commit whose outcome is unknown, or one the file refused as
		// conflicting, leaves the handle broken: the state says so.
		if cer.mutation && unknownOutcome(err) {
			cer.c.mu.Lock()
			cer.c.brokenLocked(err)
			cer.c.mu.Unlock()
		}
	}
	cer.finish(e)
}

// check reports the cancellation, for a flow between two blocking steps.
func (cer *ceremony) check() error {
	if cer.ctx.Err() != nil {
		return ErrTokenCancelled
	}
	return nil
}

// releaseCard closes the card a mutation ceremony unlocked with, once.
func (cer *ceremony) releaseCard() {
	cer.c.mu.Lock()
	card := cer.card
	cer.card = nil
	cer.c.mu.Unlock()
	cer.closeCard(card)
}

// finish clears the ceremony and returns the vault to Locked unless the
// flow published Unlocked. After a slot change the receipts that waited
// for it are written.
func (cer *ceremony) finish(e *Error) {
	c := cer.c
	c.mu.Lock()
	if c.cer == cer {
		c.cer = nil
	}
	// A card still held here was left by a panic: every flow closes its
	// card before it returns, and a disowned attempt takes the card out
	// of held. It is released now rather than leaked with its exclusive
	// connection for the life of the process.
	held := cer.held
	cer.held = nil
	if held != nil {
		c.mu.Unlock()
		c.log("ceremony %s: the key was still held at the end: releasing it", cer.kind)
		c.releaseCard(held, cer.kind)
		c.mu.Lock()
	}
	if c.vault.state == StateUnlocking || c.vault.state == StateReleasing {
		c.vault.state = cer.restore
	}
	if cer.mutation && c.vault.state == StateUnlocked {
		c.applyOwedLocked()
	}
	// The factory-key notice (the owner's ruling 5 a; Q3 step 10): raised
	// when the act that enrolled such a YubiKey ends well and the vault is
	// open, the way releaseCard raises token.reset_failed, and dropped by
	// the next lock (lockLocked). An act cancelled or failed enrolled
	// nothing, and a lock that landed first already ended what the notice
	// would stand among, so neither raises it. Decided here, under the hold
	// that publishes the end.
	factory := e == nil && cer.factoryKey && c.vault.state == StateUnlocked
	if factory {
		c.vault.warnings[CodeTokenFactoryKey] = true
	}
	cer.cancel()
	if e != nil {
		cer.state.Step, cer.state.Error = StepFailed, e.Code
	} else if cer.state.Step != StepDone && cer.state.Step != StepRecovery && cer.state.Step != StepRecords {
		// StepRecovery and StepRecords stay: the final event is the handle
		// the panel reads after the flow has ended — the reveal's one-time
		// URL, or the merge's record list (APP.md §3 Keys, §13).
		cer.state.Step = StepDone
	}
	final := cer.state
	final.Seq = c.bump()
	c.mu.Unlock()
	c.emit(EventVaultCeremony, final)
	if factory {
		c.emit(EventVaultWarning, Warning{Code: CodeTokenFactoryKey})
	}
	c.emitState()
}

// set updates the visible state and emits it.
func (cer *ceremony) set(mut func(s *CeremonyState)) {
	c := cer.c
	c.mu.Lock()
	mut(&cer.state)
	cer.state.Seq = c.bump()
	st := cer.state
	c.mu.Unlock()
	c.emit(EventVaultCeremony, st)
}

// ask issues a prompt of kind, waits for its answer, the cancellation or
// the prompt deadline. status is what the panel shows.
func (cer *ceremony) ask(kind string, step CeremonyStep, status PINStatus) (string, error) {
	return cer.askWith(kind, step, status, false, "")
}

// askNote asks again after a wrong answer, with the reason on the state
// (Error) so that the page marks the field and says why, in place.
func (cer *ceremony) askNote(kind string, step CeremonyStep, status PINStatus, note Code) (string, error) {
	return cer.askWith(kind, step, status, false, note)
}

// askNew asks for a secret the user is choosing now — a new password, a
// new entangled password — rather than one they already hold; the state
// says so (Choose) so the page can label the field "choose".
func (cer *ceremony) askNew(kind string, step CeremonyStep) (string, error) {
	return cer.askWith(kind, step, PINStatus{}, true, "")
}

func (cer *ceremony) askWith(kind string, step CeremonyStep, status PINStatus, choose bool, note Code) (string, error) {
	c := cer.c
	p := &prompt{id: randomID(), kind: kind, choose: choose, ch: make(chan string, 1), gone: make(chan error, 1)}
	c.mu.Lock()
	cer.prompt = p
	held := cer.held
	cer.state.Step, cer.state.PromptID, cer.state.Choose = step, p.id, choose
	cer.state.Retries, cer.state.RetriesKnown, cer.state.Verified = status.Retries, status.RetriesKnown, status.Verified
	cer.state.Error = note
	cer.state.Seq = c.bump()
	st := cer.state
	c.mu.Unlock()
	c.emit(EventVaultCeremony, st)
	timer := c.deps.Clock.AfterFunc(promptWait, func() { cer.cancelWith("prompt_deadline") })
	defer timer.Stop()
	// The prober is joined before the prompt returns, so that no probe is
	// on the card when the operation resumes with the answer.
	stop, probed := make(chan struct{}), make(chan struct{})
	if held != nil {
		go func() {
			defer close(probed)
			cer.keepAlive(held, p, stop)
		}()
	} else {
		close(probed)
	}
	defer func() {
		close(stop)
		<-probed
	}()
	clear := func() {
		c.mu.Lock()
		if cer.prompt == p {
			cer.prompt = nil
		}
		// The note describes this prompt only: taken, gone or cancelled,
		// it does not ride into the next step.
		cer.state.PromptID, cer.state.Choose, cer.state.Error = "", false, ""
		c.mu.Unlock()
	}
	select {
	case v := <-p.ch:
		clear()
		return v, nil
	case err := <-p.gone:
		clear()
		// An answer that landed with the gone signal is used rather than
		// dropped, and the operation meets the absent key. (A submit that
		// took the prompt but has not yet sent is still lost — harmless:
		// the flow re-prompts with a fresh id, as it would have after the
		// operation failed.)
		select {
		case v := <-p.ch:
			return v, nil
		default:
		}
		return "", err
	case <-cer.ctx.Done():
		clear()
		return "", ErrTokenCancelled
	}
}

// keepAlive probes the held card while a prompt stands, so that the
// exclusive connection is never idle long enough for the host to reset it
// and so that a key pulled meanwhile is noticed: the prompt then ends with
// the key's error and the flow goes back to waiting for it. A probe that
// finds the card busy with its own operation, or closed, says nothing.
func (cer *ceremony) keepAlive(card Card, p *prompt, stop <-chan struct{}) {
	t := time.NewTicker(keepAliveEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		select {
		case <-stop:
			return // the answer came with the tick: no probe under the operation
		default:
		}
		_, err := card.PINState()
		switch {
		case err == nil, errors.Is(err, ErrTokenBusy), errors.Is(err, ErrTokenClosed):
			continue
		case keyGone(err):
			cer.c.log("ceremony %s: the key went away during the prompt: %v", cer.kind, err)
			select {
			case p.gone <- err:
			default:
			}
			return
		default:
			cer.c.log("ceremony %s: probe while prompting: %v", cer.kind, err)
		}
	}
}

// awayNote sets the waiting state's note to say the key went away, so
// the strip tells the user to insert it again; the note clears when a
// reader is seen.
func (cer *ceremony) awayNote(err error) {
	cer.c.log("ceremony %s: back to waiting for the key: %v", cer.kind, err)
	c := cer.c
	c.mu.Lock()
	cer.state.Step, cer.state.ReaderCount, cer.state.Error, cer.state.PromptID = StepWaitingForKey, 0, CodeTokenNoCard, ""
	cer.state.Seq = c.bump()
	st := cer.state
	c.mu.Unlock()
	c.emit(EventVaultCeremony, st)
}

// cancelWith ends the ceremony for reason (a deadline). The cancel is made
// under the state mutex, as CancelUnlock and a lock make theirs, so that it
// lands wholly before or wholly after the GENERATE's commit point
// (generateIn; the outside audit, 2026-12-07).
func (cer *ceremony) cancelWith(reason string) {
	cer.c.mu.Lock()
	cer.cancelWithLocked(reason)
	cer.c.mu.Unlock()
}

// cancelWithLocked is cancelWith for a caller that holds the state mutex
// and has decided, in that hold, that the ceremony ends (the kept touch's
// deadline, attempt.cacheDeadline): the decision and the cancel are then
// one hold, and nothing of the act can pass between them.
func (cer *ceremony) cancelWithLocked(reason string) {
	if cer.cancelReason == "" {
		cer.cancelReason = reason
	}
	cer.cancel()
}

// wait sleeps d or until cancelled.
func (cer *ceremony) wait(d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-cer.ctx.Done():
		return ErrTokenCancelled
	}
}

// park holds the ceremony in a terminal-until-cancelled step.
func (cer *ceremony) park(step CeremonyStep, code Code) error {
	cer.set(func(s *CeremonyState) { s.Step, s.Error = step, code })
	<-cer.ctx.Done()
	return ErrTokenCancelled
}

// ceremonyPrompter is the piv-facing side: PIN from the owner's mailbox,
// touch as an event on the owner's state. The owner is the ceremony the
// attempt belongs to now — the one that opened the token, or the one
// that adopted its pending touch — and with none there is no prompt: the
// answer is a cancel (APP.md §2.2).
type ceremonyPrompter struct {
	label string
	// pinAccepted: the ceremony verified the PIN at the card before this
	// token was made (APP.md §2.2), so the touch that follows is the one
	// DESIGN.md §10 wants announced as "PIN accepted", even though the
	// agreement itself asked for nothing.
	pinAccepted bool
	mu          sync.Mutex
	cer         *ceremony
	att         *attempt
}

// attach points the prompter at the attempt's owner (nil: nobody).
func (p *ceremonyPrompter) attach(cer *ceremony, att *attempt) {
	p.mu.Lock()
	p.cer, p.att = cer, att
	p.mu.Unlock()
}

// owner is the ceremony to prompt, while it is still running.
func (p *ceremonyPrompter) owner() *ceremony {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cer == nil || p.cer.ctx.Err() != nil {
		return nil
	}
	return p.cer
}

func (p *ceremonyPrompter) PIN(status PINStatus) (string, error) {
	if status.Blocked() {
		return "", ErrTokenPINBlocked
	}
	cer := p.owner()
	if cer == nil {
		return "", ErrTokenCancelled
	}
	cer.set(func(s *CeremonyState) { s.SlotLabel = p.label })
	return cer.askNote("pin", StepPIN, status, cer.takePINNote())
}

// notePINWrong records that the PIN just given was refused, so that the
// next PIN prompt says so beside its count (APP.md §2.2).
func (cer *ceremony) notePINWrong() {
	cer.c.mu.Lock()
	cer.pinWrong = true
	cer.c.mu.Unlock()
}

// takePINNote is the note the next PIN prompt carries: token.pin after a
// refused PIN, else nothing.
func (cer *ceremony) takePINNote() Code {
	cer.c.mu.Lock()
	defer cer.c.mu.Unlock()
	if cer.pinWrong {
		cer.pinWrong = false
		return CodeTokenPIN
	}
	return ""
}

func (p *ceremonyPrompter) Touch(req TouchRequest) {
	if p.pinAccepted {
		req.PINAsked = true
	}
	p.mu.Lock()
	att := p.att
	p.mu.Unlock()
	if att != nil {
		att.noteTouch(req) // for an adopter's panel
	}
	cer := p.owner()
	if cer == nil {
		return
	}
	cer.set(func(s *CeremonyState) {
		s.Step, s.N, s.PINAsked, s.PromptID = StepTouch, req.N, req.PINAsked, ""
	})
}

// noServiceNoteAfter is how many consecutive polls without the Smart Card
// service pass before the waiting state says so (10 s at readerPoll).
var noServiceNoteAfter = 20

// readerPoller lists the readers for a waiting loop, treating a stopped
// Smart Card service as no reader: Windows starts the service when a
// reader arrives and stops it when the last one leaves, so "no service"
// while waiting is the empty reader set, not a failure. It is logged once
// per wait, and after noServiceNoteAfter polls in a row the waiting state
// carries token.no_service as a note, so a service that stays down is
// not an hour of silence.
type readerPoller struct {
	cer    *ceremony
	logged bool
	run    int
}

func (p *readerPoller) names() ([]string, error) {
	names, err := p.cer.c.deps.Cards.Readers()
	if err != nil {
		if !errors.Is(err, ErrTokenNoService) {
			return nil, err
		}
		if !p.logged {
			p.cer.c.log("ceremony %s: no Smart Card service; treated as no reader", p.cer.kind)
			p.logged = true
		}
		p.run++
		if p.run == noServiceNoteAfter {
			p.cer.note(CodeTokenNoService)
		}
		return nil, nil
	}
	if p.run > 0 {
		p.run = 0
		p.cer.note("")
	}
	return names, nil
}

// note sets or clears the waiting state's note without changing the step.
func (cer *ceremony) note(code Code) {
	c := cer.c
	c.mu.Lock()
	if cer.state.Error == code {
		c.mu.Unlock()
		return
	}
	cer.state.Error = code
	cer.state.Seq = c.bump()
	st := cer.state
	c.mu.Unlock()
	c.emit(EventVaultCeremony, st)
}

// waitForOtherKey waits until the key that unlocked is out of the reader:
// no reader, or the one card present is another key. The swap may already
// have happened while a prompt stood, and a swap in the same port shows
// the same reader name throughout, so a present card is probed for the
// unlocking key (Keys: no PIN, no touch) once per poll instead of waiting
// for a reader set that may never look empty. Two readers are left to
// waitForOneReader's TwoKeys.
func (cer *ceremony) waitForOtherKey(unlockPub []byte) error {
	deadline := cer.c.deps.Clock.AfterFunc(promptWait, func() { cer.cancelWith("wait_deadline") })
	defer deadline.Stop()
	poll := &readerPoller{cer: cer}
	for {
		names, err := poll.names()
		if err != nil {
			return err
		}
		if len(names) != 1 {
			return nil
		}
		same, err := cer.holdsKey(names[0], unlockPub)
		switch {
		case err == nil && !same:
			return nil
		case err != nil && !keyGone(err):
			return err
		}
		// A key gone while its reader is still listed is the removal in
		// progress — what this wait is for: the next poll sees the reader
		// go, or the other key.
		if err := cer.wait(readerPoll); err != nil {
			return err
		}
	}
}

// holdsKey opens the reader long enough to see whether its card holds
// pub. Nothing is verified, so a failed reset is logged, never warned of.
func (cer *ceremony) holdsKey(reader string, pub []byte) (bool, error) {
	card, err := cer.openCard(reader)
	if err != nil {
		return false, err
	}
	keys, err := card.Keys()
	cer.closeUnverified(card)
	if err != nil {
		return false, err
	}
	for _, k := range keys {
		if k.PublicKey != nil && string(k.PublicKey) == string(pub) {
			return true, nil
		}
	}
	return false, nil
}

// waitOutEnrolled is the wait for a YubiKey that already unlocks the vault,
// inserted as the one to enrol, to leave (ruled 2026-11-06, APP.md §3
// Keys): the swap's step, RemoveLabel naming the unlock method it is and
// vault.duplicate_slot as the note, until no reader is listed, two are,
// or the one card present is none of the vault's as far as can be told.
// The card is probed as the first swap probes it (Keys: no PIN, no touch)
// and closed unverified each time. Another of the vault's YubiKeys swapped
// in, in the same port, is named in its turn rather than let through. At
// the end the label and the note clear, the step staying the swap's (the
// wait for the YubiKey to add), and the enrolment goes on by itself. It
// sets no deadline of its own: it runs under the second half's
// (enrollToken), which with Cancel and a lock is what ends it otherwise.
//
// The probe never parks, unlike the first swap's (holdsKey, through
// openCard): a card another program holds for a moment is a poll that
// told nothing, the label and the note standing, since a park here would
// turn a wait that ends by itself into a dead end only Cancel leaves, the
// proof to be made again (the outside audit of 2026-11-06, its finding 2).
func (cer *ceremony) waitOutEnrolled(slot keystore.SlotInfo, vault []keystore.SlotInfo) error {
	announce := func(s keystore.SlotInfo) {
		cer.set(func(st *CeremonyState) {
			st.Step, st.RemoveLabel, st.Error = StepSwapKey, mustString(s.Label, "YubiKey"), CodeDuplicateSlot
		})
	}
	announce(slot)
	shown := slot.RecipientID
	poll := &readerPoller{cer: cer}
	busy := false
	for left := false; !left; {
		names, err := poll.names()
		if err != nil {
			return err
		}
		if len(names) != 1 {
			break
		}
		s, ok, err := cer.enrolledIn(names[0], vault)
		switch {
		case err != nil:
			// Busy, or a key gone while its reader is still listed (the
			// removal in progress): the next poll sees the reader go, the
			// next key, or the same one free again. A busy spell is
			// logged once, not every poll.
			if errors.Is(err, ErrTokenBusy) && !busy {
				cer.c.log("ceremony %s: the reader is busy; still waiting for the YubiKey to leave", cer.kind)
			}
			busy = errors.Is(err, ErrTokenBusy)
		case !ok:
			left = true
			continue
		default:
			busy = false
			if s.RecipientID != shown {
				shown = s.RecipientID
				announce(s)
			}
		}
		if err := cer.wait(readerPoll); err != nil {
			return err
		}
	}
	cer.set(func(st *CeremonyState) { st.Step, st.RemoveLabel, st.Error = StepSwapKey, "", "" })
	return nil
}

// enrolledIn opens the reader long enough to see which of the vault's
// YubiKeys its card already is, if any, and never parks (waitOutEnrolled).
// An error is a poll that told nothing and is only ever ErrTokenBusy or a
// key gone (keyGone), from the open or from Keys. Any other failure, of
// the open (no PIV, unsupported, anything else) or of Keys, is logged and
// answered as none of the vault's (false, nil): the wait ends, and the
// enrolment's own path (enrollOnce) meets that device as it meets any
// device inserted, parking or failing as it does there. Every card opened
// is closed once, unverified, so a failed reset is logged, never warned
// of: nothing here sends a VERIFY.
func (cer *ceremony) enrolledIn(reader string, vault []keystore.SlotInfo) (keystore.SlotInfo, bool, error) {
	inconclusive := func(err error) bool { return errors.Is(err, ErrTokenBusy) || keyGone(err) }
	card, err := cer.probeCard(reader)
	if err != nil {
		if inconclusive(err) {
			return keystore.SlotInfo{}, false, err
		}
		cer.c.log("ceremony %s: open %q while waiting: %v; the enrolment meets it", cer.kind, reader, err)
		return keystore.SlotInfo{}, false, nil
	}
	slot, _, _, ok, err := cer.matchSlot(card, vault)
	cer.closeUnverified(card)
	switch {
	case err != nil && inconclusive(err):
		return keystore.SlotInfo{}, false, err
	case err != nil:
		cer.c.log("ceremony %s: reading the keys while waiting: %v; the enrolment meets it", cer.kind, err)
		return keystore.SlotInfo{}, false, nil
	case ok:
		return slot, true, nil
	}
	return keystore.SlotInfo{}, false, nil
}

// waitForOneReader is the WaitingForKey / TwoKeys loop.
func (cer *ceremony) waitForOneReader() (string, error) {
	deadline := cer.c.deps.Clock.AfterFunc(promptWait, func() { cer.cancelWith("wait_deadline") })
	defer deadline.Stop()
	poll := &readerPoller{cer: cer}
	for {
		names, err := poll.names()
		if err != nil {
			return "", err
		}
		switch len(names) {
		case 1:
			return names[0], nil
		case 0:
			cer.setIf(StepWaitingForKey, 0)
		default:
			cer.setIf(StepTwoKeys, len(names))
		}
		if err := cer.wait(readerPoll); err != nil {
			return "", err
		}
	}
}

// setIf updates the step only when it changes, so the poll does not flood;
// a note the poller set stands.
func (cer *ceremony) setIf(step CeremonyStep, readers int) {
	c := cer.c
	c.mu.Lock()
	if cer.state.Step == step && cer.state.ReaderCount == readers {
		c.mu.Unlock()
		return
	}
	cer.state.Step, cer.state.ReaderCount = step, readers
	if cer.state.Error != CodeTokenNoService && !(cer.state.Error == CodeTokenNoCard && readers == 0) {
		cer.state.Error = "" // a note stands while nothing is inserted
	}
	cer.state.Seq = c.bump()
	st := cer.state
	c.mu.Unlock()
	c.emit(EventVaultCeremony, st)
}

// openCard opens the one reader, parking on the errors the user must act
// on (DESIGN trap 24: never retry a reader in a loop).
// busyRetries is how long an open is retried when another program holds
// the card — a few seconds: Windows' own services take a card for a
// moment after it is inserted or reset — before the ceremony parks.
var busyRetries, busyRetryEvery = 8, 250 * time.Millisecond

func (cer *ceremony) openCard(reader string) (Card, error) {
	var card Card
	var err error
	for attempt := 0; ; attempt++ {
		card, err = cer.c.deps.Cards.Open(reader)
		if err == nil {
			break
		}
		if errors.Is(err, ErrTokenBusy) && attempt < busyRetries {
			if err := cer.wait(busyRetryEvery); err != nil {
				return nil, err
			}
			continue
		}
		cer.c.log("ceremony %s: open %q: %v", cer.kind, reader, err)
		switch {
		case errors.Is(err, ErrTokenBusy):
			return nil, cer.park(StepBusy, CodeTokenBusy)
		case errors.Is(err, ErrTokenNoPIV):
			return nil, cer.park(StepFailed, CodeTokenNoPIV)
		case errors.Is(err, ErrTokenUnsupported):
			return nil, cer.park(StepFailed, CodeTokenUnsupport)
		}
		return nil, err // a key gone is the caller's to wait for again
	}
	return cer.opened(card), nil
}

// probeCard is one open of the reader for a wait that polls it
// (waitOutEnrolled): no retry, since the next poll is the retry, and no
// park, since the error is the wait's to weigh. A card it opens is held
// as openCard's is, until the caller closes it.
func (cer *ceremony) probeCard(reader string) (Card, error) {
	card, err := cer.c.deps.Cards.Open(reader)
	if err != nil {
		return nil, err
	}
	return cer.opened(card), nil
}

// opened makes a card just opened the ceremony's held card.
func (cer *ceremony) opened(card Card) Card {
	c := cer.c
	c.mu.Lock()
	cer.held = card
	// The open resets the card (piv.Open's probe disconnects with a reset),
	// so a token.reset_failed an earlier release raised is false from here:
	// the warning is a moment, not a standing state (APP.md §2.2).
	_, stale := c.vault.warnings[CodeTokenReset]
	delete(c.vault.warnings, CodeTokenReset)
	c.mu.Unlock()
	if stale {
		c.emitState()
	}
	return card
}

// unhold forgets a card that is being closed by hand.
func (cer *ceremony) unhold(card Card) {
	cer.c.mu.Lock()
	if cer.held == card {
		cer.held = nil
	}
	cer.c.mu.Unlock()
}

// matchSlot finds the vault's hardware slot the card holds a key for.
func (cer *ceremony) matchSlot(card Card, slots []keystore.SlotInfo) (keystore.SlotInfo, KeyInfo, []KeyInfo, bool, error) {
	keys, err := card.Keys()
	if err != nil {
		return keystore.SlotInfo{}, KeyInfo{}, nil, false, err
	}
	for _, k := range keys {
		if k.PublicKey == nil {
			continue
		}
		for _, s := range slots {
			if s.PublicKey != nil && string(s.PublicKey) == string(k.PublicKey) {
				return s, k, keys, true, nil
			}
		}
	}
	return keystore.SlotInfo{}, KeyInfo{}, keys, false, nil
}

// tokenCredentialFor runs the token part of the flow and returns a
// credential the keystore can take, with the Card to close afterwards.
// The order is one on every vault (APP.md §2.2 Probing, DESIGN.md §10):
// the PIN first, shown with the retries and verified at the card before
// anything else moves, so that a wrong one is asked again in place with
// nothing else touched; then, on an entangled vault — the file's own
// switch, never a slot's (FORMAT.md §6, §18.1) — the vault's password;
// then the credential, whose ECDH finds the card verified and waits for
// the touch alone.
func (cer *ceremony) tokenCredentialFor(slots []keystore.SlotInfo, entangled bool) (keystore.HardwareCredential, Card, keystore.SlotInfo, error) {
	reader, err := cer.waitForOneReader()
	if err != nil {
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
	}
	cer.set(func(s *CeremonyState) {
		s.Step, s.ReaderCount = StepProbing, 1
		if s.Error == CodeTokenNoCard {
			s.Error = "" // the key is back
		}
	})
	card, err := cer.openCard(reader)
	if err != nil {
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
	}
	// The exits before the PIN step close a card nothing has asked for its
	// PIN: a failed reset there is logged, never warned of
	// (closeUnverified). From the PIN step on, the card may have been sent
	// a VERIFY or found verified already, so the exits go through
	// verifiedExit: the release step, or a plain close when the key went.
	slot, key, keys, ok, err := cer.matchSlot(card, slots)
	if err != nil {
		cer.c.log("ceremony %s: reading the keys: %v", cer.kind, err)
		cer.closeUnverified(card)
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
	}
	if !ok {
		cer.c.log("ceremony %s: no slot matches the keys on the token (%s)", cer.kind, describeKeys(keys))
		cer.closeUnverified(card)
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, cer.park(StepNoMatch, CodeTokenNoKey)
	}
	if !key.Usable {
		// What the key's policies allow is a probing fact — Keys costs no
		// PIN and no touch — so it is refused before anything is typed
		// (APP.md §2.2 Probing). Card.Token refuses it again below.
		cer.c.log("ceremony %s: the matched key is not usable: %s", cer.kind, key.WhyNot)
		cer.closeUnverified(card)
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, cer.park(StepFailed, CodeTokenNotUsable)
	}
	cer.set(func(s *CeremonyState) { s.SlotLabel = slot.Label })
	if err := cer.verifyPIN(card); err != nil {
		// Not verified by this ceremony, but not untouched either: a
		// VERIFY whose answer was lost, or a PIN state that found the card
		// verified, leaves a state a failed reset must warn of.
		cer.verifiedExit(card, err)
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
	}
	cred := keystore.HardwareCredential{}
	if entangled {
		pw, err := cer.ask("password", StepPassword, PINStatus{})
		if err != nil {
			cer.verifiedExit(card, err)
			return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
		}
		cred.Password = pw
	}
	p := &ceremonyPrompter{cer: cer, label: slot.Label, pinAccepted: true}
	tok, err := card.Token(key.PublicKey, p)
	if err != nil {
		cer.verifiedExit(card, err)
		if errors.Is(err, ErrTokenNotUsable) {
			return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, cer.park(StepFailed, CodeTokenNotUsable)
		}
		return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
	}
	cred.Token = tok
	cer.c.mu.Lock()
	cer.prompter, cer.slot = p, slot
	cer.c.mu.Unlock()
	return cred, card, slot, nil
}

// verifyPIN asks for the PIN and checks it at the card, before anything
// else moves (APP.md §2.2 Probing). The retries are read and shown first
// (DESIGN.md §10); a wrong PIN is said and asked again in place, with
// nothing else asked for and nothing else begun; a card with no retries
// left parks, after the caller has released it. The card is held
// throughout, so the prompt's keep-alive probe runs and trap 25 holds.
// On success the card is verified for the agreement that follows, which
// then sends no VERIFY of its own.
func (cer *ceremony) verifyPIN(card Card) error {
	var note Code
	for {
		st, err := card.PINState()
		if err != nil {
			cer.c.log("ceremony %s: PIN state: %v", cer.kind, err)
			return err
		}
		if st.Blocked() {
			return &parkAt{StepBlocked, CodeTokenPINBlocked}
		}
		pin, err := cer.askNote("pin", StepPIN, st, note)
		if err != nil {
			return err
		}
		_, err = card.VerifyPIN(pin)
		var pe *TokenPINError
		switch {
		case err == nil:
			return nil
		case errors.As(err, &pe):
			note = CodeTokenPIN
			continue
		case errors.Is(err, ErrTokenPINBlocked):
			return &parkAt{StepBlocked, CodeTokenPINBlocked}
		}
		cer.c.log("ceremony %s: verifying the PIN: %v", cer.kind, err)
		return err
	}
}

// describeKeys lists what a token holds, for the log: slots, usability,
// why not. Nothing secret.
func describeKeys(keys []KeyInfo) string {
	var parts []string
	for _, k := range keys {
		s := fmt.Sprintf("%02x %s pin=%s touch=%s usable=%v adoptable=%v", byte(k.Slot), k.Algorithm, k.PINPolicy, k.TouchPolicy, k.Usable, k.Adoptable)
		if !k.Usable {
			s += " (" + k.WhyNot + ")"
		}
		parts = append(parts, s)
	}
	if len(parts) == 0 {
		return "no keys"
	}
	return strings.Join(parts, "; ")
}

// closeUnverified closes by hand a card nothing has asked for its PIN:
// logged like any release, never warned of, and no release step — the
// flow parks, waits on or returns, with nothing verified to give back.
func (cer *ceremony) closeUnverified(card Card) {
	cer.unhold(card)
	cer.c.releaseUnverified(card, cer.kind)
}

// verifiedExit closes a card the PIN step has touched, on an exit before
// the credential is handed on: through the release step, so that a failed
// reset warns (APP.md §2.2) — unless the key went away, which took the
// verified state with it, so that a close has nothing to report and the
// flow goes back to waiting, where a Releasing state would be false.
func (cer *ceremony) verifiedExit(card Card, err error) {
	if keyGone(err) {
		cer.unhold(card)
		card.Close()
		return
	}
	cer.closeCard(card)
}

// closeGone closes, without the release step, a card whose key went
// away; nil when nothing is held any more (the attempt gave it back).
func (cer *ceremony) closeGone(card Card) {
	if card == nil {
		return
	}
	cer.unhold(card)
	card.Close()
}

// closeCard runs the release step; a failed reset is a warning. A nil
// card — none opened, or one the attempt already gave back — has no
// release and shows no step.
func (cer *ceremony) closeCard(card Card) {
	if card == nil {
		return
	}
	cer.unhold(card)
	cer.set(func(s *CeremonyState) { s.Step = StepReleasing })
	c := cer.c
	c.mu.Lock()
	if c.vault.state == StateUnlocking {
		c.vault.state = StateReleasing
	}
	c.mu.Unlock()
	c.releaseCard(card, cer.kind)
}

// unlockWith derives the session with a typed credential, asking again in
// place for a wrong one the way §2.2 says. A token's credential goes
// through agree instead.
func (cer *ceremony) unlockWith(ks *keystore.Keystore, cred keystore.Credential) (*keystore.Unlocked, error) {
	unl, _, err := cer.unlockWithCred(ks, cred)
	return unl, err
}

// unlockWithCred is unlockWith, answering as well the credential that
// opened: the last one typed, after however many were refused, which is the
// one a proof that keeps its password keeps (ceremony.kept).
func (cer *ceremony) unlockWithCred(ks *keystore.Keystore, cred keystore.Credential) (*keystore.Unlocked, keystore.Credential, error) {
	for {
		if err := cer.check(); err != nil {
			return nil, nil, err
		}
		unl, err := ks.Unlock(cred)
		// A recovery key is done with once the keystore has answered: opened,
		// it is not needed again; refused, the retry asks for it again into
		// the same buffer.
		eraseRecovery(cred)
		if err == nil {
			return unl, cred, nil
		}
		switch {
		case errors.Is(err, keystore.ErrVerifier), errors.Is(err, keystore.ErrAuth):
			// Wrong digits, or a wrong password: asked again in place, with
			// the reason, never a failure the user has to start over from.
			next, aerr := cer.credentialAgain(cred)
			if aerr != nil {
				return nil, nil, aerr
			}
			cred = next
			cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
			continue
		case errors.Is(err, keystore.ErrTampered):
			// No slot is behind any more (FORMAT.md §8): a generation the
			// superblock does not know means the region and the superblock
			// do not belong together, which is tampering and never an
			// invitation to unlock another way (§6.2).
			return nil, nil, &parkAt{StepFailed, CodeTamperedGeneration}
		case errors.Is(err, ErrTokenCancelled), errors.Is(err, context.Canceled):
			return nil, nil, err
		}
		return nil, nil, err
	}
}

// agree derives the VMK through a token: the agreement runs as an attempt
// the ceremony waits on (APP.md §2.2, "The pending touch outlives its
// ceremony"), on the handle given — the ceremony's own when own, else the
// vault's — with the card the ceremony holds and the slot it matched, so
// that a cancel ends the ceremony at once and the call goes on as the
// pending touch. An adopted attempt is waited on instead of started, and
// so is one that ended as the pending touch again between the adoption
// and this wait: await then answers errDisowned, and the caller leaves the
// handle and the card to it — an adoption never turns into an agreement
// of the ceremony's own (attempt.disownLocked). The card it answers is
// the one the caller now holds and must close: the held card handed to
// the attempt, or nil when the attempt gave it back for a wrong
// password's retry or went on as the pending touch.
func (cer *ceremony) agree(ks *keystore.Keystore, own bool, hc keystore.HardwareCredential) (*keystore.Unlocked, Card, error) {
	c := cer.c
	handover("agree", cer, nil)
	c.mu.Lock()
	a, p, slot, card := cer.att, cer.prompter, cer.slot, cer.held
	cer.prompter = nil
	c.mu.Unlock()
	if a == nil {
		// An unlock from Locked and the unlock half of a slot change,
		// export or reveal agree on the vault's own VMK: the next such
		// ceremony may take the agreement over. An import's or a
		// verification's is another file's (and the path is the vault's
		// only by coincidence of the copy), so it is never adoptable.
		a = &attempt{adoptable: cer.kind == "unlock" || cer.mutation, path: cer.vaultPath(), slot: slot, card: card, ks: ks, ownsKS: own, vaultHandle: !own, hc: hc, prompter: p}
		if card != nil {
			a.serial = card.Serial() // read now: the card may be given back before the answer
		}
		a.wrapToken() // the keystore gets the attempt's own token, which keeps the touch (APP.md §2.2)
		a.op = func() (*keystore.Unlocked, error) { return ks.Unlock(a.credential()) }
		cer.startAttempt(a)
	}
	unl, held, err := a.await(cer)
	if err == nil {
		c.mu.Lock()
		cer.provedSerial = a.serial
		c.mu.Unlock()
		return unl, held, nil
	}
	switch {
	case errors.Is(err, errDisowned):
		return nil, nil, err
	case errors.Is(err, ErrTokenPINBlocked):
		return nil, held, &parkAt{StepBlocked, CodeTokenPINBlocked}
	case errors.Is(err, ErrTokenTooMany):
		return nil, held, &parkAt{StepFailed, CodeTokenTooMany}
	case errors.Is(err, keystore.ErrTampered):
		return nil, held, &parkAt{StepFailed, CodeTamperedGeneration}
	}
	return nil, held, err
}

// adopted is the attempt the ceremony took over, before it waits on it.
func (cer *ceremony) adopted() *attempt {
	cer.c.mu.Lock()
	defer cer.c.mu.Unlock()
	return cer.att
}

// vaultPath is the vault file's path, the purpose an unlock's attempt
// carries for the adoption's match.
func (cer *ceremony) vaultPath() string {
	cer.c.mu.Lock()
	defer cer.c.mu.Unlock()
	return cer.c.vault.path
}

// openVault opens the vault file for an unlock, parking on what the user
// must act on.
func (cer *ceremony) openVault(path string) (*keystore.Keystore, error) {
	ks, err := keystore.Open(path)
	if err != nil {
		switch {
		case errors.Is(err, keystore.ErrBusy):
			return nil, &parkAt{StepFailed, CodeVaultBusy}
		case errors.Is(err, fs.ErrNotExist):
			return nil, &parkAt{StepFailed, CodeVaultNotFound}
		case errors.Is(err, format.ErrInvalid), errors.Is(err, format.ErrTruncated):
			return nil, &parkAt{StepFailed, CodeVaultInvalid}
		}
		return nil, err
	}
	return ks, nil
}

// unlock is the whole unlock flow.
func (cer *ceremony) unlock(method UnlockMethod) error {
	c := cer.c
	c.mu.Lock()
	path, slots, entangled := c.vault.path, c.vault.slots, c.vault.entangled
	c.mu.Unlock()

	var (
		cred keystore.Credential
		hc   *keystore.HardwareCredential
		card Card
		ks   *keystore.Keystore
		unl  *keystore.Unlocked
		err  error
	)
	for {
		cred, hc, card, err = cer.credential(method, slots, entangled)
		if err != nil {
			return err
		}
		if a := cer.adopted(); a != nil {
			ks = a.ks // the handle the pending touch holds open
		} else {
			if hc == nil {
				// A typed credential needs the file a pending touch may hold.
				cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
				if err := cer.settlePending(); err != nil {
					return err
				}
			}
			ks, err = cer.openVault(path)
			if err != nil {
				cer.closeCard(card)
				return err
			}
		}
		// From here the card is the agreement's answer, not the one
		// opened: nil once the attempt gave it back for a wrong password's
		// retry, so that nothing below closes it twice or shows a release
		// step for it (attempt.card).
		unl, card, err = cer.unlockFileHeld(ks, cred, hc)
		if err != nil {
			c.noteTampered(err)
			if errors.Is(err, errDisowned) {
				return err // the pending touch holds the file and the card now
			}
			ks.Close() // the file is held open only while Unlocked; a park is not that
			if hc != nil && keyGone(err) {
				// The key went during the PIN or the touch: back to waiting.
				// The plain close is deliberate: the pull took the verified
				// state with it, so there is no reset to report.
				cer.closeGone(card)
				if err := cer.away(err); err != nil {
					return err
				}
				continue
			}
			cer.closeCard(card)
			return err
		}
		break
	}
	if card != nil {
		defer cer.closeCard(card)
	}
	// Publish, unless a lock trigger latched the ceremony or the user
	// cancelled it while the keys were being derived.
	c.mu.Lock()
	if cer.latch || cer.ctx.Err() != nil {
		c.mu.Unlock()
		unl.Close()
		ks.Close()
		return ErrTokenCancelled
	}
	if err := c.publishUnlockedLocked(ks, unl); err != nil { // settles the owed receipts
		// The retirement the file owed could not be confirmed: the vault is
		// Broken, and the unlock ends Failed over it.
		c.mu.Unlock()
		return err
	}
	c.mu.Unlock()
	cer.set(func(s *CeremonyState) { s.Step = StepDone })
	if hc != nil {
		hc.Token = nil
	}
	return nil
}

// credential collects the way in for method against slots — the vault's,
// or an incoming file's: the token flow (the Card returned is the
// caller's to close), a password, or the recovery digits. entangled is the
// switch of the file being opened, never of the vault kept here, so
// importing an entangled vault asks for that file's password. A key that
// goes away while the token flow runs — pulled during the PIN, reset under
// a probe that could not heal it — is waited for again, not a failure.
func (cer *ceremony) credential(method UnlockMethod, slots []keystore.SlotInfo, entangled bool) (keystore.Credential, *keystore.HardwareCredential, Card, error) {
	cer.setMethod(method)
	switch method {
	case MethodToken:
		h, card, _, err := cer.tokenCredential(slots, entangled)
		if err != nil {
			return nil, nil, nil, err
		}
		return nil, &h, card, nil
	case MethodPassword:
		pw, err := cer.ask("password", StepPassword, PINStatus{})
		if err != nil {
			return nil, nil, nil, err
		}
		return keystore.PasswordCredential{Password: pw}, nil, nil, nil
	case MethodRecovery:
		rk, err := cer.askRecoveryKey("")
		if err != nil {
			return nil, nil, nil, err
		}
		return rk, nil, nil, nil
	}
	return nil, nil, nil, coded(CodeParams)
}

// askRecoveryKey asks for the recovery key until the digits parse; a
// mistyped group is asked about again in place (the page checks each
// group's checksum first, so this is the backstop). The key is parsed into
// the ceremony's own buffer (ceremony.recovery), erased before every ask,
// and the credential answered is that buffer: keystore.Unlock reads it in
// place, so that the erase after it erases the one copy.
func (cer *ceremony) askRecoveryKey(note Code) (*keystore.RecoveryCredential, error) {
	buf := cer.recoveryBuf()
	for {
		buf.Erase()
		digits, err := cer.askNote("recovery", StepRecovery, PINStatus{}, note)
		if err != nil {
			return nil, err
		}
		if kdf.ParseRecoveryDigitsInto(&buf.Key, digits) == nil {
			if h := recoverySeen.Load(); h != nil {
				(*h)(&buf.Key)
			}
			return buf, nil
		}
		note = CodeAuth
	}
}

// recoveryBuf is the ceremony's recovery-key buffer, made on first use.
func (cer *ceremony) recoveryBuf() *keystore.RecoveryCredential {
	if cer.recovery == nil {
		cer.recovery = new(keystore.RecoveryCredential)
	}
	return cer.recovery
}

// dropRecovery erases the ceremony's recovery-key buffer, if one was made.
func (cer *ceremony) dropRecovery() {
	if cer.recovery != nil {
		cer.recovery.Erase()
	}
}

// eraseRecovery erases cred when it is a recovery key held by pointer, the
// only form the core hands the keystore; any other credential is left alone.
func eraseRecovery(cred keystore.Credential) {
	if rc, ok := cred.(*keystore.RecoveryCredential); ok && rc != nil {
		rc.Erase()
	}
}

// recoverySeen, set by a test, is shown the buffer a typed recovery key was
// parsed into, each time it is filled, so that the test can see it zeroed
// after a retry, a success, a cancel and a lock (keptSeen's pattern). nil
// outside tests.
var recoverySeen atomic.Pointer[func(key *kdf.RecoveryKey)]

// credentialAgain asks for the typed credential that was refused, in
// place and with the reason.
func (cer *ceremony) credentialAgain(cred keystore.Credential) (keystore.Credential, error) {
	switch cred.(type) {
	case *keystore.RecoveryCredential:
		rk, err := cer.askRecoveryKey(CodeAuth) // erases the refused key before it asks
		if err != nil {
			return nil, err
		}
		return rk, nil
	case keystore.PasswordCredential:
		pw, err := cer.askNote("password", StepPassword, PINStatus{}, CodeAuth)
		if err != nil {
			return nil, err
		}
		return keystore.PasswordCredential{Password: pw}, nil
	}
	return nil, coded(CodeParams)
}

// awayRetryMax bounds the pause between attempts at a key that is gone
// while its reader is still listed — the moment of a removal, or a card
// that answers nothing: the pauses double from readerPoll up to this, so
// a reader that never answers is not opened in a spin.
const awayRetryMax = 2 * time.Second

// tokenCredential is tokenCredentialFor until it succeeds, or fails for a
// reason other than the key going away: a key pulled during the PIN, or
// reset under a probe that could not heal it, is waited for again (APP.md
// §2.2), after a pause.
func (cer *ceremony) tokenCredential(slots []keystore.SlotInfo, entangled bool) (keystore.HardwareCredential, Card, keystore.SlotInfo, error) {
	// One deadline for the whole wait: the per-call one inside
	// waitForOneReader would be re-armed by every attempt at a reader
	// whose card never answers.
	deadline := cer.c.deps.Clock.AfterFunc(promptWait, func() { cer.cancelWith("wait_deadline") })
	defer deadline.Stop()
	delay := readerPoll
	for {
		if a := cer.adoptPending(cer.vaultPath(), slots); a != nil {
			return a.credential(), a.heldCard(), a.slot, nil
		}
		if err := cer.settlePending(); err != nil {
			return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
		}
		h, card, slot, err := cer.tokenCredentialFor(slots, entangled)
		if err == nil || !keyGone(err) {
			return h, card, slot, err
		}
		if err := cer.awayAndWait(err, delay); err != nil {
			return keystore.HardwareCredential{}, nil, keystore.SlotInfo{}, err
		}
		delay = min(delay*2, awayRetryMax)
	}
}

// awayAndWait notes that the key went away and pauses before the next
// attempt; ErrTokenCancelled when the ceremony ended meanwhile.
func (cer *ceremony) awayAndWait(err error, delay time.Duration) error {
	if err := cer.away(err); err != nil {
		return err
	}
	return cer.wait(delay)
}

// away notes that the key went away — unless the ceremony was cancelled
// meanwhile, in which case the cancel wins: pulling the key is one way to
// end a touch wait that a cancel cannot cut short (DESIGN.md §11 trap
// 23), and the strip must not say "insert it again" then.
func (cer *ceremony) away(err error) error {
	if e := cer.check(); e != nil {
		return e
	}
	cer.awayNote(err)
	return nil
}

// unlockFile derives the VMK from an open file with a typed credential —
// a password, the recovery key — mapping a refusal to the park the user
// must act on. The caller closes ks on error. A token's way in goes
// through unlockFileHeld, whose answer says which card is still held; one
// passed here by mistake has its card released here rather than left to
// a caller that cannot see it.
func (cer *ceremony) unlockFile(ks *keystore.Keystore, cred keystore.Credential, hc *keystore.HardwareCredential) (*keystore.Unlocked, error) {
	unl, card, err := cer.unlockFileHeld(ks, cred, hc)
	cer.closeCard(card)
	return unl, err
}

// unlockFileHeld is unlockFile for every way in, and with a token it
// answers the card the caller holds after the agreement (agree): the one
// to close, or nil when the attempt already gave it back or holds it as
// the pending touch. The caller closes that card, never the one it
// passed in.
func (cer *ceremony) unlockFileHeld(ks *keystore.Keystore, cred keystore.Credential, hc *keystore.HardwareCredential) (*keystore.Unlocked, Card, error) {
	if cer.adopted() == nil {
		// An adopted attempt is at its touch already, and the panel says
		// so; the derivation is not begun until the card answers.
		cer.set(func(s *CeremonyState) { s.Step = StepDeriving })
	}
	var unl *keystore.Unlocked
	var card Card
	var err error
	if hc != nil {
		unl, card, err = cer.agree(ks, true, *hc)
	} else {
		unl, err = cer.unlockWith(ks, cred)
	}
	if err != nil {
		if errors.Is(err, keystore.ErrAuth) || errors.Is(err, keystore.ErrNoSlot) || errors.Is(err, keystore.ErrVerifier) {
			return nil, card, &parkAt{StepFailed, CodeAuth}
		}
		return nil, card, err
	}
	return unl, card, nil
}

// setMethod records which way in this ceremony took, so the lock screen's
// wording follows the way in chosen rather than whether a secret was asked
// (APP.md §2.2): with the vault's password on, a token unlock asks for one
// too, and a ceremony that adopted a pending touch was never given a method
// on the page at all.
func (cer *ceremony) setMethod(m UnlockMethod) {
	cer.set(func(s *CeremonyState) { s.Method = string(m) })
}

// noteTampered records a generation mismatch met while unlocking the vault
// kept here. FORMAT.md §6.2 makes it a statement about the file and not
// about the credential, so it outlives the ceremony: the lock screen says
// the vault has been tampered with, and R25's freeze applies from then
// (APP.md §2.2, §13).
func (c *Core) noteTampered(err error) {
	var pk *parkAt
	if !errors.As(err, &pk) || pk.code != CodeTamperedGeneration {
		return
	}
	c.mu.Lock()
	c.vault.tampered, c.vault.tamperedReason = keystore.ErrTampered, CodeTamperedGeneration
	c.vault.warnings[CodeVaultTampered] = true
	c.mu.Unlock()
}

// mint registers a secret for the page, under the ceremony's latch: a lock
// trigger latches every ceremony and then drops every held secret (APP.md
// §2.1), so a mint that checked the latch in the same breath can never
// land after the drop and outlive the lock.
func (cer *ceremony) mint(value, label, id string) (string, error) {
	c := cer.c
	c.mu.Lock()
	defer c.mu.Unlock()
	if cer.latch || cer.ctx.Err() != nil {
		return "", ErrTokenCancelled
	}
	return c.preview.mintSecret(value, label, id), nil
}
