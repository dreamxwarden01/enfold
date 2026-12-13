package app

import (
	"crypto/ecdh"
	"crypto/rand"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// fast keeps the password slots cheap; the product's parameters are not
// what these tests are about.
var fast = kdf.Argon2Params{MemKiB: 64, Time: 1, Threads: 1}

func init() { defaultArgon2 = fast }

// fakeClock is a manual clock: AfterFunc timers fire from Advance, in
// order, outside the clock's lock.
type fakeClock struct {
	mu     sync.Mutex
	now    time.Time
	timers []*fakeTimer
}

type fakeTimer struct {
	c       *fakeClock
	at      time.Time
	f       func()
	stopped bool
	fired   bool
}

func newFakeClock() *fakeClock {
	return &fakeClock{now: time.Date(2026, 9, 6, 12, 0, 0, 0, time.UTC)}
}

func (c *fakeClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *fakeClock) AfterFunc(d time.Duration, f func()) Timer {
	c.mu.Lock()
	defer c.mu.Unlock()
	t := &fakeTimer{c: c, at: c.now.Add(d), f: f}
	c.timers = append(c.timers, t)
	return t
}

func (t *fakeTimer) Stop() bool {
	t.c.mu.Lock()
	defer t.c.mu.Unlock()
	was := !t.stopped && !t.fired
	t.stopped = true
	return was
}

// Advance moves the clock and fires what came due, earliest first.
func (c *fakeClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	var due []*fakeTimer
	var keep []*fakeTimer
	for _, t := range c.timers {
		switch {
		case t.stopped || t.fired:
		case !t.at.After(c.now):
			t.fired = true
			due = append(due, t)
		default:
			keep = append(keep, t)
		}
	}
	c.timers = keep
	c.mu.Unlock()
	sort.SliceStable(due, func(i, j int) bool { return due[i].at.Before(due[j].at) })
	for _, t := range due {
		t.f()
	}
}

// recorder keeps every event. Waits are sequential: each one scans from
// where the previous match ended, so a test's expectations read in the
// order the core emits.
type recorder struct {
	mu     sync.Mutex
	events []event
	cursor int
	// hook lets a test act inside an event, on the goroutine that emitted
	// it: the only way to reach a running operation at a known point —
	// cancelling one mid-add, for instance — without racing it.
	hook func(name string, payload any)
	// core is the core this recorder hears, set by the harnesses once the
	// core is built: what lets a wait for a ceremony's last step also wait
	// for the ceremony to end (waitCeremony). A bare recorder has none.
	core *Core
}

type event struct {
	name    string
	payload any
}

func (r *recorder) Emit(name string, payload any) {
	r.mu.Lock()
	r.events = append(r.events, event{name, payload})
	hook := r.hook
	r.mu.Unlock()
	if hook != nil {
		hook(name, payload)
	}
}

// onEvent installs the hook; nil clears it.
func (r *recorder) onEvent(f func(name string, payload any)) {
	r.mu.Lock()
	r.hook = f
	r.mu.Unlock()
}

// waitFor polls for an event matching pred, from the start; it fails the
// test after the timeout.
func (r *recorder) waitFor(t *testing.T, name string, pred func(any) bool) any {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r.mu.Lock()
		for i := r.cursor; i < len(r.events); i++ {
			e := r.events[i]
			if e.name == name && pred(e.payload) {
				r.cursor = i + 1
				r.mu.Unlock()
				return e.payload
			}
		}
		r.mu.Unlock()
		time.Sleep(5 * time.Millisecond)
	}
	r.mu.Lock()
	var names []string
	for i, e := range r.events {
		mark := ""
		if i == r.cursor {
			mark = ">> "
		}
		names = append(names, fmt.Sprintf("%s%s:%v", mark, e.name, brief(e.payload)))
	}
	r.mu.Unlock()
	t.Fatalf("no %s event matched after the cursor; saw:\n%v", name, names)
	return nil
}

func brief(p any) string {
	switch v := p.(type) {
	case VaultStatus:
		return string(v.State)
	case CeremonyState:
		return fmt.Sprintf("%s/%s/%s", v.Kind, v.Step, v.Error)
	case OpView:
		return fmt.Sprintf("%s/%s/%v/%s", v.Kind, v.Phase, v.Finished, v.Error)
	}
	return ""
}

// waitCeremony waits for a ceremony event at step with, when nonempty, a
// prompt id.
func (r *recorder) waitCeremony(t *testing.T, step CeremonyStep, needPrompt bool) CeremonyState {
	t.Helper()
	p := r.waitFor(t, EventVaultCeremony, func(p any) bool {
		s, ok := p.(CeremonyState)
		return ok && s.Step == step && (!needPrompt || s.PromptID != "")
	})
	st := p.(CeremonyState)
	r.waitCeremonyEnded(t, st)
	return st
}

// waitCeremonyEnded waits, after the event st, for the ceremony that sent it
// to have ended, when st is a step a ceremony ends at: StepDone, StepRecords,
// or StepRecovery with no prompt (the reveal's one-time URL). A flow sets its
// last step itself (an unlock's StepDone, the records ceremony's StepRecords
// with the handle, the reveal's URL; APP.md §2.2, §3 Keys, §13) and only then
// returns to run, whose deferred closes and finish clear c.cer; the event
// reaches the test first. A test that went on at once found the ceremony
// still installed and its next gated call (InspectRecords, InspectFile,
// MergeRecords, BeginUnlock) refused with ceremony.in_progress (APP.md
// §2.1). It waits on the ceremony's own done channel, closed after finish,
// and only for the ceremony that is still at the very event the test saw
// (same kind, same Seq): one that has moved on, or a later one, is not the
// one that event came from. StepFailed is left alone, since a parked
// ceremony stays installed at it until it is cancelled. A recorder with no
// core waits for nothing.
func (r *recorder) waitCeremonyEnded(t *testing.T, st CeremonyState) {
	t.Helper()
	switch {
	case st.Step == StepDone, st.Step == StepRecords:
	case st.Step == StepRecovery && st.PromptID == "":
	default:
		return
	}
	r.mu.Lock()
	c := r.core
	r.mu.Unlock()
	if c == nil {
		return
	}
	c.mu.Lock()
	cer := c.cer
	if cer != nil && (cer.kind != st.Kind || cer.state.Seq != st.Seq) {
		cer = nil
	}
	c.mu.Unlock()
	if cer == nil {
		return
	}
	select {
	case <-cer.done:
	case <-time.After(5 * time.Second):
		t.Fatalf("the %s ceremony did not end after its %s event", st.Kind, st.Step)
	}
}

// hear tells the recorder which core it hears (waitCeremonyEnded).
func (r *recorder) hear(c *Core) {
	r.mu.Lock()
	r.core = c
	r.mu.Unlock()
}

// waitState waits for the vault to reach state.
func (r *recorder) waitState(t *testing.T, state VaultState) {
	t.Helper()
	r.waitFor(t, EventVaultState, func(p any) bool {
		s, ok := p.(VaultStatus)
		return ok && s.State == state
	})
}

// waitOp waits for the operation to finish and returns its view.
func (r *recorder) waitOp(t *testing.T, id string) OpView {
	t.Helper()
	p := r.waitFor(t, EventOpDone, func(p any) bool {
		o, ok := p.(OpView)
		return ok && o.ID == id
	})
	return p.(OpView)
}

// snapshot is every event recorded so far.
func (r *recorder) snapshot() []event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]event(nil), r.events...)
}

// reset moves the cursor past everything recorded so far.
func (r *recorder) reset() {
	r.mu.Lock()
	r.cursor = len(r.events)
	r.mu.Unlock()
}

// fakeCards is a controllable reader set and one card.
type fakeCards struct {
	mu         sync.Mutex
	readers    []string
	readersErr error // Readers fails with this while set
	openErr    error
	busyOpens  int // the next this many opens answer ErrTokenBusy
	card       *fakeCard
	opens      int // opens that succeeded
	attempts   int // every open
}

// setOpenErr makes every open fail with err (nil: succeed again).
func (f *fakeCards) setOpenErr(err error) {
	f.mu.Lock()
	f.openErr = err
	f.mu.Unlock()
}

func (f *fakeCards) openAttempts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.attempts
}

func (f *fakeCards) setReaders(names ...string) {
	f.mu.Lock()
	f.readers = names
	f.mu.Unlock()
}

// openCount is how many times a card has been opened so far.
func (f *fakeCards) openCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opens
}

// setCard swaps the card behind the reader: the key the user inserts next.
func (f *fakeCards) setCard(c *fakeCard) {
	f.mu.Lock()
	f.card = c
	f.mu.Unlock()
}

func (f *fakeCards) setReadersErr(err error) {
	f.mu.Lock()
	f.readersErr = err
	f.mu.Unlock()
}

func (f *fakeCards) Readers() ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readersErr != nil {
		return nil, f.readersErr
	}
	return append([]string(nil), f.readers...), nil
}

func (f *fakeCards) Open(reader string) (Card, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.busyOpens > 0 {
		f.busyOpens--
		return nil, ErrTokenBusy
	}
	if f.openErr != nil {
		return nil, f.openErr
	}
	f.opens++
	f.card.mu.Lock()
	f.card.closed = false
	if f.card.opened > f.card.closes {
		f.card.reopened++ // opened again while an open of it stood
	}
	f.card.opened++
	f.card.mu.Unlock()
	return f.card, nil
}

// fakeCard holds software keys and enforces PIN and touch the way the
// token does: every operation asks for the PIN, then a touch. Its keys are
// P-384, the hardware slot's one curve (FORMAT R42), in 9d and 82 to 95,
// the slots Enfold uses; a key of another algorithm (foreign) exposes no
// public key, as the adapter exposes none.
type fakeCard struct {
	mu     sync.Mutex
	keys   map[Slot]*ecdh.PrivateKey
	usable map[Slot]bool
	// imported: the card reports the key as imported, not generated on it:
	// usable when its policies are, never adoptable (FORMAT Revision 3).
	imported map[Slot]bool
	// foreign: a key Enfold does not read — a P-256 or an RSA key — by its
	// algorithm's name; certOnly: a certificate without a key. Both occupy
	// their slot and expose no public key.
	foreign  map[Slot]string
	certOnly map[Slot]bool
	// fixedFirmware: firmware before 5.7, which cannot delete one key from
	// a slot (DeletesKeys false; Amendment A of FORMAT Revision 3).
	fixedFirmware bool
	// generates counts the GENERATE commands that reached the card,
	// overwrites the Generate calls that asked for Overwrite (never, from
	// the app), generatedIn the slots GENERATE reached, in order.
	generates   int
	overwrites  int
	generatedIn []Slot
	// refuseGenerate: the card refuses GENERATE itself, after the
	// management key (ErrTokenCannotMake): nothing is made. madeUnusable:
	// the key made reads back as one Enfold may not use; Generate answers
	// its info with ErrTokenGeneratedUnusable, the key left in its slot.
	refuseGenerate bool
	madeUnusable   bool
	// pullInGenerate: the next Generate finds the card pulled — after the
	// key is made (pullAfterMade) or before the command reached it
	// (pullBeforeMade) — and answers ErrTokenNoCard; once, and the card
	// stays removed until the test puts it back.
	pullInGenerate pullMode
	// badAnswer: the agreement answers ErrTokenBadAnswer, as the adapter
	// does for a card answer that is not 48 bytes.
	badAnswer bool
	pin       string
	retries   int
	closed    bool
	closes    int
	opened    int // opens of this card that succeeded, against closes
	reopened  int // opens while an earlier open of it was not yet closed
	overClose int // closes beyond its opens: a card closed twice
	closeErr  error
	mgmt      []byte // the PIN-protected management key; nil when none
	// cardMgmt is the card's management key when it is not the one stored
	// behind the PIN (a stored copy gone stale) or none is stored: what
	// Generate then requires. Nil: the stored one, or any key when none.
	cardMgmt []byte
	// factoryKey: the card still has its factory management key, so the
	// try with it (GenerateWithFactoryKey) is accepted; otherwise the card
	// refuses it, as a card whose key was changed does, and writes nothing.
	// factoryTries counts the tries.
	factoryKey   bool
	factoryTries int
	touches      []TouchRequest
	ops          int
	removed      bool // pulled: every operation answers ErrTokenNoCard
	// keysErr: Keys answers this while set; onKeys runs after every Keys
	// that answered, outside the card's lock, so that a test can act at
	// the exact moment between a read of the keys and what follows it.
	keysErr error
	onKeys  func()
	// onClose runs after every Close, outside the card's lock.
	onClose func()
	// onGenerate runs after Generate has put its key on the card and before
	// it returns, outside the card's lock: a test holds the generation open
	// there, the key made, and locks the vault meanwhile (the switch audit
	// of 2026-11-07, finding 2).
	onGenerate func()
	// onManagementKey runs after ProtectedManagementKey has answered, outside
	// the card's lock: a test acts in the moment between the management key
	// and the GENERATE it is for.
	onManagementKey func()

	verified  bool // PIN-once: a VERIFY stands for this handle, as on the card
	proofLies bool // the agreement the token computes is not its key's: the proof must refuse it
	// verifies counts the VERIFYs the card was sent — the ceremony's own
	// (VerifyPIN) and the token's — and ecdhs every agreement asked for, so
	// that a test can prove the agreement sends no VERIFY after the
	// ceremony's, and a retry from the cached H reaches no card at all.
	verifies int
	ecdhs    int
	// touchFails: this many ECDH calls answer "not touched in time" first,
	// as a key nobody touches does when its wait runs out; -1 for ever.
	touchFails int
	// holdTouch: the ECDH blocks at the touch until the test answers —
	// press (the agreement), giveUp (the key's own timeout: ErrTokenTouch)
	// or pull (the key removed: ErrTokenNoCard) — as the real card call
	// blocks and cannot be interrupted (DESIGN.md §11 trap 23).
	holdTouch bool
	touchCh   chan touchAnswer
	// serial is the card's serial number, 1234567 when zero: the fakes share
	// one unless a test tells two cards apart by it, as the switch to a
	// YubiKey's wait for a refused YubiKey to leave does. Set before use.
	serial uint32
}

// pullMode is when a Generate finds the card pulled.
type pullMode int

const (
	pullNever pullMode = iota
	pullAfterMade
	pullBeforeMade
)

// touchAnswer is how a held touch ends.
type touchAnswer int

const (
	touchPressed touchAnswer = iota
	touchGaveUp
	touchPulled
)

// press answers the held touch with the touch.
func (f *fakeCard) press() { f.touchCh <- touchPressed }

// giveUp ends the held touch the way the key does on its own.
func (f *fakeCard) giveUp() { f.touchCh <- touchGaveUp }

// pull removes the key during the held touch.
func (f *fakeCard) pull() {
	f.setRemoved(true)
	f.touchCh <- touchPulled
}

// heldTouches is how many ECDH calls have reached the touch and are (or
// were) held there.
func (f *fakeCard) touchCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.touches)
}

// closeCount is how many times the card was closed.
func (f *fakeCard) closeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.closes
}

// openedCount is how many times this card was opened.
func (f *fakeCard) openedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.opened
}

// setKeysErr makes Keys fail with err (nil: answer again).
func (f *fakeCard) setKeysErr(err error) {
	f.mu.Lock()
	f.keysErr = err
	f.mu.Unlock()
}

// setRemoved pulls the key, or puts it back.
func (f *fakeCard) setRemoved(gone bool) {
	f.mu.Lock()
	f.removed = gone
	f.mu.Unlock()
}

func newFakeCard(pin string) *fakeCard {
	return &fakeCard{keys: map[Slot]*ecdh.PrivateKey{}, usable: map[Slot]bool{}, imported: map[Slot]bool{}, foreign: map[Slot]string{}, certOnly: map[Slot]bool{}, pin: pin, retries: 3, touchCh: make(chan touchAnswer, 1)}
}

// fakeSlots are the slots the fake card has, the ones Enfold uses: 9d,
// then 82 to 95, in the order the real card lists them.
func fakeSlots() []Slot {
	out := []Slot{0x9d}
	for s := Slot(0x82); s <= 0x95; s++ {
		out = append(out, s)
	}
	return out
}

// addKey puts a fresh P-384 key generated on the card in slot and returns
// its public point; usable false gives it a policy Enfold refuses (no
// touch), so it is neither usable nor adoptable.
func (f *fakeCard) addKey(slot Slot, usable bool) []byte {
	priv, err := ecdh.P384().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	f.mu.Lock()
	f.keys[slot] = priv
	f.usable[slot] = usable
	f.mu.Unlock()
	return priv.PublicKey().Bytes()
}

// addImported puts a usable P-384 key in slot that the card reports as
// imported: usable, never adoptable.
func (f *fakeCard) addImported(slot Slot) []byte {
	pub := f.addKey(slot, true)
	f.mu.Lock()
	f.imported[slot] = true
	f.mu.Unlock()
	return pub
}

// addForeign puts a key of another algorithm in slot ("P-256", "RSA2048"):
// it occupies the slot and exposes no public key.
func (f *fakeCard) addForeign(slot Slot, algorithm string) {
	f.mu.Lock()
	f.foreign[slot] = algorithm
	f.mu.Unlock()
}

// addCertOnly puts a certificate without a key in slot.
func (f *fakeCard) addCertOnly(slot Slot) {
	f.mu.Lock()
	f.certOnly[slot] = true
	f.mu.Unlock()
}

// occupiedLocked: the slot holds a key or a certificate. Caller holds mu.
func (f *fakeCard) occupiedLocked(slot Slot) bool {
	_, k := f.keys[slot]
	_, o := f.foreign[slot]
	return k || o || f.certOnly[slot]
}

func (f *fakeCard) Serial() uint32 {
	if f.serial != 0 {
		return f.serial
	}
	return 1234567
}

func (f *fakeCard) PINState() (PINStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return PINStatus{}, ErrTokenClosed
	}
	if f.removed {
		return PINStatus{}, ErrTokenNoCard
	}
	return PINStatus{Retries: f.retries, RetriesKnown: true}, nil
}

// VerifyPIN is the card's own VERIFY: the PIN alone, no touch. A right
// one leaves the handle verified, as on the card, so the agreement that
// follows sends none.
func (f *fakeCard) VerifyPIN(pin string) (PINStatus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return PINStatus{}, ErrTokenClosed
	}
	if f.removed {
		return PINStatus{}, ErrTokenNoCard
	}
	f.verifies++
	if f.retries == 0 {
		return PINStatus{}, ErrTokenPINBlocked
	}
	if pin != f.pin {
		f.retries--
		if f.retries == 0 {
			return PINStatus{}, ErrTokenPINBlocked
		}
		return PINStatus{}, &TokenPINError{Retries: f.retries}
	}
	f.verified = true
	return PINStatus{Verified: true}, nil
}

// verifyCount is how many VERIFYs the card has been sent.
func (f *fakeCard) verifyCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.verifies
}

// ecdhCount is how many agreements the card has been asked for.
func (f *fakeCard) ecdhCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ecdhs
}

func (f *fakeCard) info(slot Slot) KeyInfo {
	if alg, ok := f.foreign[slot]; ok {
		return KeyInfo{Slot: slot, Algorithm: alg, TouchPolicy: "always", PINPolicy: "once", WhyNot: "the key is " + alg + ", not P-384"}
	}
	if _, ok := f.keys[slot]; !ok {
		return KeyInfo{Slot: slot, Certificate: true, Algorithm: "unknown", WhyNot: "the slot holds a certificate without a key"}
	}
	k := KeyInfo{Slot: slot, PublicKey: f.keys[slot].PublicKey().Bytes(), Usable: f.usable[slot], Algorithm: "P-384", TouchPolicy: "always", PINPolicy: "once"}
	k.Adoptable = k.Usable && !f.imported[slot]
	if !k.Usable {
		k.WhyNot, k.TouchPolicy = "the key can be used without a touch", "never"
	}
	return k
}

func (f *fakeCard) Keys() ([]KeyInfo, error) {
	out, err := f.keysLocked()
	f.mu.Lock()
	hook := f.onKeys
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	return out, err
}

func (f *fakeCard) keysLocked() ([]KeyInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, ErrTokenClosed
	}
	if f.removed {
		return nil, ErrTokenNoCard
	}
	if f.keysErr != nil {
		return nil, f.keysErr
	}
	var out []KeyInfo
	for _, s := range fakeSlots() {
		if f.occupiedLocked(s) {
			out = append(out, f.info(s))
		}
	}
	return out, nil
}

func (f *fakeCard) Inspect(slot Slot) (KeyInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.occupiedLocked(slot) {
		return KeyInfo{}, ErrTokenNoKey
	}
	return f.info(slot), nil
}

func (f *fakeCard) FirstEmptySlot() (Slot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.removed {
		return 0, ErrTokenNoCard
	}
	for _, s := range fakeSlots() {
		if !f.occupiedLocked(s) {
			return s, nil
		}
	}
	return 0, ErrTokenFull
}

// DeletesKeys is the firmware's answer: 5.7 or later unless fixedFirmware.
func (f *fakeCard) DeletesKeys() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return !f.fixedFirmware
}

// generateCount is how many GENERATE commands reached the card.
func (f *fakeCard) generateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.generates
}

func (f *fakeCard) ProtectedManagementKey(pin string) ([]byte, error) {
	key, err := f.protectedManagementKey(pin)
	f.mu.Lock()
	hook := f.onManagementKey
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	return key, err
}

func (f *fakeCard) protectedManagementKey(pin string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pin != f.pin {
		f.retries--
		if f.retries == 0 {
			return nil, ErrTokenPINBlocked
		}
		return nil, &TokenPINError{Retries: f.retries}
	}
	f.verified = true
	if f.mgmt == nil {
		return nil, ErrTokenNoProtectedKey
	}
	return append([]byte(nil), f.mgmt...), nil
}

func (f *fakeCard) Generate(mgmtKey []byte, o GenerateOptions) (KeyInfo, error) {
	f.mu.Lock()
	if o.Overwrite {
		f.overwrites++
	}
	if f.removed {
		f.mu.Unlock()
		return KeyInfo{}, ErrTokenNoCard
	}
	want := f.mgmt
	if f.cardMgmt != nil {
		want = f.cardMgmt
	}
	if want != nil && string(mgmtKey) != string(want) {
		f.mu.Unlock()
		return KeyInfo{}, ErrTokenManagementKey
	}
	if f.occupiedLocked(o.Slot) && !o.Overwrite {
		k := f.info(o.Slot)
		f.mu.Unlock()
		return KeyInfo{}, &TokenOccupiedError{Slot: o.Slot, Key: k}
	}
	pull := f.pullInGenerate
	f.pullInGenerate = pullNever
	if pull == pullBeforeMade {
		f.removed = true
		f.mu.Unlock()
		return KeyInfo{}, ErrTokenNoCard
	}
	f.generates++
	f.generatedIn = append(f.generatedIn, o.Slot)
	if f.refuseGenerate {
		f.mu.Unlock()
		return KeyInfo{}, fmt.Errorf("%w: status 6a80", ErrTokenCannotMake)
	}
	hook, unusable := f.onGenerate, f.madeUnusable
	f.mu.Unlock()
	f.addKey(o.Slot, !unusable)
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if pull == pullAfterMade {
		f.removed = true
		return KeyInfo{}, ErrTokenNoCard
	}
	if unusable {
		return f.info(o.Slot), fmt.Errorf("%w: %s", ErrTokenGeneratedUnusable, f.info(o.Slot).WhyNot)
	}
	return f.info(o.Slot), nil
}

// fakeFactoryKey stands for the factory management key in the fake: the
// adapter alone names the real one (piv.DefaultManagementKey), and a test
// looks for this value in the log and the events, where it must never be.
var fakeFactoryKey = mustHex(strings.Repeat("0102030405060708", 3))

// GenerateWithFactoryKey is the try with the factory management key: a
// card that still has it (factoryKey) is sent the GENERATE as Generate
// sends it; any other card refuses the key before anything is written.
func (f *fakeCard) GenerateWithFactoryKey(o GenerateOptions) (KeyInfo, error) {
	f.mu.Lock()
	f.factoryTries++
	refused := !f.factoryKey && !f.removed
	f.mu.Unlock()
	if refused {
		return KeyInfo{}, ErrTokenManagementKey
	}
	return f.Generate(fakeFactoryKey, o)
}

// factoryTryCount is how many times the factory management key was tried.
func (f *fakeCard) factoryTryCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.factoryTries
}

func (f *fakeCard) Token(pub []byte, p Prompter) (keystore.Token, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for s, k := range f.keys {
		if string(k.PublicKey().Bytes()) == string(pub) {
			if !f.usable[s] {
				return nil, ErrTokenNotUsable
			}
			return &fakeToken{card: f, slot: s, p: p}, nil
		}
	}
	return nil, ErrTokenNoKey
}

func (f *fakeCard) Close() error {
	err := f.closeLocked()
	f.mu.Lock()
	hook := f.onClose
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	return err
}

func (f *fakeCard) closeLocked() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closes >= f.opened {
		f.overClose++
	}
	f.closed = true
	f.verified = false // the close resets the card
	f.closes++
	if f.removed && f.closeErr == nil {
		// The real Close cannot reset a card that is gone — and reports
		// the card gone, not a failed reset: an unpowered card holds no
		// verified state (DESIGN.md §11 trap 26).
		return ErrTokenNoCard
	}
	return f.closeErr
}

type fakeToken struct {
	card *fakeCard
	slot Slot
	p    Prompter
	n    int
}

func (t *fakeToken) PublicKey() []byte {
	t.card.mu.Lock()
	defer t.card.mu.Unlock()
	return t.card.keys[t.slot].PublicKey().Bytes()
}

func (t *fakeToken) ECDH(epk []byte) ([]byte, error) {
	t.n++
	if t.n > 8 {
		return nil, ErrTokenTooMany
	}
	t.card.mu.Lock()
	t.card.ecdhs++
	closed, verified := t.card.closed, t.card.verified
	st := PINStatus{Retries: t.card.retries, RetriesKnown: true}
	t.card.mu.Unlock()
	if closed {
		return nil, ErrTokenClosed
	}
	if st.Blocked() {
		return nil, ErrTokenPINBlocked
	}
	// PIN once, as on the card: a VERIFY that stands is not asked again
	// on the same handle. asked is what the real Token reports in its
	// touch request: whether this agreement asked for the PIN itself.
	asked := !verified
	if !verified {
		pin, err := t.p.PIN(st)
		if err != nil {
			// As the real Token does: the prompter's error, under a cancel.
			return nil, fmt.Errorf("%w: %w", ErrTokenCancelled, err)
		}
		t.card.mu.Lock()
		t.card.verifies++
		if pin != t.card.pin {
			t.card.retries--
			left := t.card.retries
			t.card.mu.Unlock()
			if left == 0 {
				return nil, ErrTokenPINBlocked
			}
			return nil, &TokenPINError{Retries: left}
		}
		t.card.verified = true
		t.card.mu.Unlock()
	}
	t.card.mu.Lock()
	if t.card.touchFails != 0 {
		if t.card.touchFails > 0 {
			t.card.touchFails--
		}
		t.card.touches = append(t.card.touches, TouchRequest{N: t.n, PINAsked: asked})
		t.card.mu.Unlock()
		t.p.Touch(TouchRequest{N: t.n, PINAsked: asked})
		time.Sleep(300 * time.Millisecond) // the key's own wait, in miniature
		return nil, ErrTokenTouch
	}
	hold, bad := t.card.holdTouch, t.card.badAnswer
	t.card.ops++
	t.card.touches = append(t.card.touches, TouchRequest{N: t.n, PINAsked: asked})
	priv := t.card.keys[t.slot]
	t.card.mu.Unlock()
	t.p.Touch(TouchRequest{N: t.n, PINAsked: asked})
	if hold {
		// The key waits, and nothing but the touch, its own timeout or
		// its removal ends the call.
		switch <-t.card.touchCh {
		case touchGaveUp:
			return nil, ErrTokenTouch
		case touchPulled:
			return nil, ErrTokenNoCard
		}
	}
	if bad {
		// The card's answer was not 48 bytes: the adapter refuses it.
		return nil, fmt.Errorf("%w: 47 bytes", ErrTokenBadAnswer)
	}
	pub, err := ecdh.P384().NewPublicKey(epk)
	if err != nil {
		return nil, err
	}
	h, err := priv.ECDH(pub)
	if err != nil {
		return nil, err
	}
	t.card.mu.Lock()
	lies := t.card.proofLies
	t.card.mu.Unlock()
	if lies {
		h[0] ^= 1
	}
	return h, nil
}

// harness is one core with fakes over a fresh vault.
type harness struct {
	t        *testing.T
	dir      string
	vault    string
	recovery string // the recovery key's digits
	// entangled is the vault's password when its switch is on (FORMAT.md
	// §6), empty when it is off: what a token unlock is asked for first.
	entangled string
	c         *Core
	clk       *fakeClock
	rec       *recorder
	cards     *fakeCards
	// The core's own log, kept so that a test can look for a line the core
	// owes and nothing else says.
	logMu sync.Mutex
	logs  []string
	onLog func(string) // atLog
}

// log is the core's logger: recorded here and passed on to the test's output.
func (h *harness) log(format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	h.logMu.Lock()
	h.logs = append(h.logs, line)
	on := h.onLog
	h.logMu.Unlock()
	if on != nil {
		on(line) // on the core's goroutine, outside every lock of the harness
	}
	h.t.Log(line)
}

// atLog has f called with every line the core says from now on, on the
// goroutine that says it: a test reads there what stood at that line.
func (h *harness) atLog(f func(line string)) {
	h.logMu.Lock()
	h.onLog = f
	h.logMu.Unlock()
}

// logged reports whether the core has said something containing sub.
func (h *harness) logged(sub string) bool {
	h.logMu.Lock()
	defer h.logMu.Unlock()
	for _, l := range h.logs {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

const testPassword = "correct horse battery staple"

// newHarness makes a vault with a recovery slot and either a password slot
// or, when hwPub is given, a hardware slot (the keystore invariant keeps
// the two apart), and a core over it, locked. The vault's switch is off.
func newHarness(t *testing.T, cards *fakeCards, hwPub []byte) *harness {
	t.Helper()
	return newHarnessEntangled(t, cards, hwPub, "")
}

// newHarnessEntangled is newHarness with the vault's entangled password
// chosen: the switch lives in the slot region header and belongs to the
// vault, not to a slot (FORMAT.md §6, §18.1). An empty password leaves it
// off. A password vault cannot be entangled usefully — the standalone slot
// is never entangled — so it is the hardware harness this is for.
func newHarnessEntangled(t *testing.T, cards *fakeCards, hwPub []byte, password string) *harness {
	t.Helper()
	return newHarnessTuned(t, cards, hwPub, password, nil)
}

// newHarnessTuned is newHarnessEntangled with tune, when not nil, given the
// core's Deps before New: a test that needs what the application has and
// the harness names nothing for (a drag staging root outside the data
// folder, say) sets it there.
func newHarnessTuned(t *testing.T, cards *fakeCards, hwPub []byte, password string, tune func(*Deps)) *harness {
	t.Helper()
	dir := t.TempDir()
	// Before the core's Close is registered, so that it runs after it
	// (tempdir_test.go).
	removeTempDirs(t, dir)
	vault := filepath.Join(dir, "vault.eks")
	rk, err := kdf.NewRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	specs := []keystore.SlotSpec{keystore.RecoverySlot{Key: rk, Label: "Recovery key"}}
	if hwPub != nil {
		specs = append(specs, keystore.HardwareSlot{PublicKey: hwPub, Label: "Test key"})
	} else {
		specs = append(specs, keystore.PasswordSlot{Password: testPassword, Argon2: fast, Label: "Password"})
	}
	opts := keystore.CreateOptions{Slots: specs}
	if password != "" {
		opts.Entangle = &keystore.Entangle{Password: password, Argon2: fast}
	}
	unl, err := keystore.Create(vault, opts)
	if err != nil {
		t.Fatal(err)
	}
	ks := unl.Keystore()
	unl.Close()
	ks.Close()

	h := &harness{t: t, dir: dir, vault: vault, recovery: rk.Digits(), entangled: password, clk: newFakeClock(), rec: &recorder{}, cards: cards}
	var cs Cards
	if cards != nil {
		cs = cards
	}
	deps := Deps{Cards: cs, Events: h.rec, Clock: h.clk, DataDir: filepath.Join(dir, "data"), Log: h.log}
	if tune != nil {
		tune(&deps)
	}
	c, err := New(deps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Start(); err != nil {
		t.Fatal(err)
	}
	h.c = c
	h.rec.hear(c)
	t.Cleanup(c.Close)
	if e := c.OpenVaultFile(vault, "Test vault"); e != nil {
		t.Fatalf("open vault: %v", e)
	}
	return h
}

// unlockWithPassword runs the password ceremony to Unlocked.
func (h *harness) unlockWithPassword() {
	h.t.Helper()
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodPassword); e != nil {
		h.t.Fatalf("begin: %v", e)
	}
	st := h.rec.waitCeremony(h.t, StepPassword, true)
	if e := h.c.SubmitSecret("password", st.PromptID, testPassword); e != nil {
		h.t.Fatalf("submit: %v", e)
	}
	h.rec.waitCeremony(h.t, StepDone, false)
	h.rec.waitState(h.t, StateUnlocked)
}

// unlockWithToken unlocks through the fake card's PIN and touch, answering
// the vault's password after the PIN when its switch is on.
func (h *harness) unlockWithToken() {
	h.t.Helper()
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodToken); e != nil {
		h.t.Fatalf("begin: %v", e)
	}
	h.answerTokenUnlock("123456")
	h.rec.waitCeremony(h.t, StepDone, false)
	h.rec.waitState(h.t, StateUnlocked)
}

// answerTokenUnlock answers the unlock half of any ceremony that opens a
// hardware vault, in the one order of APP.md §2.2: the key's PIN first,
// verified at the card, then the vault's password when its switch is on
// (FORMAT.md §6).
func (h *harness) answerTokenUnlock(pin string) {
	h.t.Helper()
	p := h.rec.waitCeremony(h.t, StepPIN, true)
	if e := h.c.SubmitSecret("pin", p.PromptID, pin); e != nil {
		h.t.Fatalf("submit the PIN: %v", e)
	}
	if h.entangled != "" {
		pw := h.rec.waitCeremony(h.t, StepPassword, true)
		if pw.Choose {
			h.t.Fatalf("the vault's own password marked choose: %+v", pw)
		}
		if e := h.c.SubmitSecret("password", pw.PromptID, h.entangled); e != nil {
			h.t.Fatalf("submit the vault's password: %v", e)
		}
	}
}

func (h *harness) status() VaultStatus { return h.c.Status() }

// idleCallback is what the session's idle timer runs when it expires. A
// test holds one and calls it out of turn, the way a callback that has
// already fired runs late because it waited for the state mutex.
func (h *harness) idleCallback() func() {
	h.t.Helper()
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	t, ok := h.c.vault.idleTimer.(*fakeTimer)
	if !ok {
		h.t.Fatal("no idle timer is armed")
	}
	return t.f
}

// attempt is the agreement the running ceremony waits on, or the pending
// touch when none does: the handle a test reads the kept touch through.
func (h *harness) attempt() *attempt {
	h.c.mu.Lock()
	defer h.c.mu.Unlock()
	if h.c.cer != nil && h.c.cer.att != nil {
		return h.c.cer.att
	}
	return h.c.pending
}

func isCode(e *Error, c Code) bool { return e != nil && e.Code == c }

var _ = errors.Is
