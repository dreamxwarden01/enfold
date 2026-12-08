//go:build windows

package piv

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/x509"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	pivgo "github.com/go-piv/piv-go/v2/piv"

	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// Version is the token's firmware version.
type Version struct {
	Major, Minor, Patch int
}

func (v Version) String() string { return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch) }

func (v Version) atLeast(major, minor int) bool {
	return v.Major > major || (v.Major == major && v.Minor >= minor)
}

// DeletesKeys reports whether the firmware can delete one key from a PIV
// slot: 5.7 and later, by Yubico's PIV extensions page ("Only available in
// YubiKey 5.7"). Older firmware can only overwrite a key or reset the whole
// PIV application. This package never deletes or overwrites a key; the app
// reads this only to word the refusal for a YubiKey with no empty slot, so
// that it names Yubico Authenticator as the way to free one where that
// works (ruled 2026-12-07, Amendment A).
func (v Version) DeletesKeys() bool { return v.atLeast(5, 7) }

// PINStatus is the card's answer to an empty VERIFY, which consumes no
// retry and needs no touch.
type PINStatus struct {
	// Verified: the card is already PIN-verified. The retry count cannot be
	// read in this state (the card answers 9000, not a count); it is at the
	// configured maximum, because a correct PIN restores it. A prompt must
	// then say the count is unreadable, never "0".
	Verified bool
	// Retries left before the PIN blocks; meaningful only when RetriesKnown.
	Retries int
	// RetriesKnown is false exactly when Verified is true.
	RetriesKnown bool
}

// Blocked: no retries remain; a prompt cannot succeed.
func (s PINStatus) Blocked() bool { return s.RetriesKnown && s.Retries == 0 }

// Card is an exclusive connection to one token's PIV application. While
// open, no other program can use the card — that is what makes "hold the
// connection for the session" one of the two session mechanisms (the
// package documentation). Close releases it and, when anything was verified
// through it, resets the card so the PIN-verified state does not outlive
// the Card (DESIGN.md §11 trap 14).
//
// One operation at a time: a second concurrent operation is refused with
// ErrInUse rather than queued. A ceremony waiting on its prompter holds
// nothing, so that probes pass meanwhile (a second ceremony still does
// not); Close waits for an operation that holds the lock, and a Close
// during a prompt wins: the operation finds the Card closed when the
// prompt returns.
type Card struct {
	reader  string
	dev     device
	version Version
	serial  uint32

	op sync.Mutex // held for the duration of one operation

	st           sync.Mutex // guards the fields below
	closed       bool
	dirty        dirtyReason // what this Card left on the card, to reset on Close
	verifiedHere bool        // this Card sent the VERIFY that verified the card
	// freshVerify: a VERIFY sent by VerifyPIN that no operation has spent
	// yet. It is what lets the ceremony verify the PIN before the password
	// (APP.md §2.2) and the agreement that follows send none — even for a
	// key whose PIN policy is always, whose verified state one operation
	// spends.
	freshVerify bool
	resetFailed bool
	// fallback: Close could not reset the card on the exclusive handle
	// and took the long way (DESIGN.md §11 trap 27); the reason, for the
	// caller's log.
	fallback error
	// forceLongWay makes Close skip the handle reset: the experiment that
	// measures the long way (Interrupt, tools/pivtool hold -release twostep).
	forceLongWay bool
	prompting    bool // a Token is waiting on its prompter: no second ceremony meanwhile
	broken       bool // a reconnect after a reset failed: no connection, dev is nil
}

// beginPrompt marks a ceremony waiting on the user, so that another
// ceremony is refused (ErrInUse) while probes pass; it reports false when
// one is already waiting.
func (c *Card) beginPrompt() bool {
	c.st.Lock()
	defer c.st.Unlock()
	if c.prompting {
		return false
	}
	c.prompting = true
	return true
}

func (c *Card) endPrompt() {
	c.st.Lock()
	c.prompting = false
	c.st.Unlock()
}

// dirtyReason is what a Card may have left on the card that a Close must
// clear: a PIN verification, or the management-key authentication piv-go
// performs inside Generate. Both are card state that survives a plain
// disconnect; only the first can be asked about afterwards.
type dirtyReason uint8

const (
	dirtyPIN  dirtyReason = 1 << iota // a VERIFY was sent, or a verified state was used
	dirtyMgmt                         // the management key authenticated
)

// Readers lists the PC/SC readers whose name says YubiKey. Nothing attached
// is an empty list; ErrNoService when the Smart Card service is down.
func Readers() ([]string, error) {
	return listReaders()
}

// Open connects to the token in the reader. The reader is probed first over
// the package's own PC/SC connection — SELECT PIV, GET VERSION, then a
// disconnect that resets the card — so a missing PIV application, a busy
// card or an old firmware is reported (ErrNoPIVApplet, ErrBusy, ErrNoCard,
// ErrUnsupported) before piv-go connects, whose Open would leak an
// exclusive connection on those failures. The Card starts unverified.
func Open(reader string) (*Card, error) {
	v, err := preflight(reader)
	if err != nil {
		return nil, err
	}
	if !v.atLeast(5, 3) {
		return nil, fmt.Errorf("%w: firmware %s is older than 5.3", ErrUnsupported, v)
	}
	dev, err := openDevice(reader)
	if err != nil {
		return nil, mapErr(err)
	}
	ok := false
	defer func() {
		if !ok {
			dev.Close()
		}
	}()
	if pv := dev.Version(); (Version{pv.Major, pv.Minor, pv.Patch}) != v {
		return nil, fmt.Errorf("%w: the card changed while opening", ErrNoCard)
	}
	serial, err := dev.Serial()
	if err != nil {
		return nil, mapErr(err)
	}
	ok = true
	return &Card{reader: reader, dev: dev, version: v, serial: serial}, nil
}

// Reader is the PC/SC reader name the Card was opened on.
func (c *Card) Reader() string { return c.reader }

// Serial is the token's serial number.
func (c *Card) Serial() uint32 { return c.serial }

// Version is the token's firmware version.
func (c *Card) Version() Version { return c.version }

// ResetFailed reports whether Close could not reset a card it had verified,
// so that a deferred Close cannot lose the fact (ErrResetFailed).
func (c *Card) ResetFailed() bool {
	c.st.Lock()
	defer c.st.Unlock()
	return c.resetFailed
}

// Fallback is why Close released the card the long way — through a
// second connection rather than a reset on the exclusive handle — or nil
// when it did not (DESIGN.md §11 trap 27). A caller that logs it makes a
// degraded release visible rather than inferred.
func (c *Card) Fallback() error {
	c.st.Lock()
	defer c.st.Unlock()
	return c.fallback
}

// acquire takes the operation lock, refusing rather than waiting, and
// refuses a closed Card.
func (c *Card) acquire() (func(), error) {
	if !c.op.TryLock() {
		return nil, ErrInUse
	}
	return c.acquired()
}

// acquireWait takes the operation lock, waiting for whoever holds it. For
// the one place that may wait: an operation resuming after its prompt,
// whose only possible contender is the caller's keep-alive probe.
func (c *Card) acquireWait() (func(), error) {
	c.op.Lock()
	return c.acquired()
}

// acquired checks a Card whose operation lock was just taken: closed, or
// left without a connection by a reconnect that failed.
func (c *Card) acquired() (func(), error) {
	c.st.Lock()
	closed, broken := c.closed, c.broken
	c.st.Unlock()
	switch {
	case closed:
		c.op.Unlock()
		return nil, ErrClosed
	case broken:
		c.op.Unlock()
		return nil, fmt.Errorf("%w: the connection was lost after a reset", ErrNoCard)
	}
	return c.op.Unlock, nil
}

func (c *Card) markDirty(r dirtyReason) {
	c.st.Lock()
	c.dirty |= r
	c.st.Unlock()
}

// markVerifiedByUs records that this Card's own VERIFY succeeded, which is
// the only verified state a Token trusts.
func (c *Card) markVerifiedByUs() {
	c.st.Lock()
	c.verifiedHere = true
	c.st.Unlock()
}

func (c *Card) verifiedByUs() bool {
	c.st.Lock()
	defer c.st.Unlock()
	return c.verifiedHere
}

// markFreshVerify records the VERIFY VerifyPIN just sent: verified by us,
// and not yet spent by an operation.
func (c *Card) markFreshVerify() {
	c.st.Lock()
	c.verifiedHere, c.freshVerify = true, true
	c.st.Unlock()
}

// takeFreshVerify reports whether such a VERIFY still stands and spends
// it, so that the next agreement asks again.
func (c *Card) takeFreshVerify() bool {
	c.st.Lock()
	defer c.st.Unlock()
	fresh := c.freshVerify
	c.freshVerify = false
	return fresh
}

func (c *Card) isClosed() bool {
	c.st.Lock()
	defer c.st.Unlock()
	return c.closed
}

// reopenRetries is how often a reopen that finds the card busy is tried
// again, a moment apart: Windows' own services take a card for a moment
// after a reset, and the operation waiting to resume has a PIN in hand.
var reopenRetries, reopenRetryEvery = 4, 250 * time.Millisecond

// reconnectLocked replaces the device connection after the host reset the
// card under it (ErrCardReset): the same reader, the same card — the
// serial is checked — over a fresh exclusive connection. Whatever the card
// held of ours went with the reset, so the verified state this Card
// trusted is forgotten; the dirty marks stay, since a reset on Close is
// harmless. When the card cannot be reopened the connection is gone for
// good: every operation answers ErrNoCard from then on, and Close has
// nothing to disconnect or reset — the reset that cost the connection
// cleared the card. Caller holds the operation lock.
func (c *Card) reconnectLocked() error {
	c.dev.Close()
	c.dev = nil
	dev, err := c.reopen()
	if err != nil {
		c.st.Lock()
		c.broken = true
		c.st.Unlock()
		return fmt.Errorf("%w: reopening after a reset: %v", ErrNoCard, err)
	}
	c.dev = dev
	c.st.Lock()
	c.verifiedHere, c.freshVerify = false, false
	c.st.Unlock()
	return nil
}

// reopen is Open again on the same reader, a busy card retried briefly.
func (c *Card) reopen() (device, error) {
	for attempt := 0; ; attempt++ {
		dev, err := c.reopenOnce()
		if errors.Is(err, ErrBusy) && attempt < reopenRetries {
			time.Sleep(reopenRetryEvery)
			continue
		}
		return dev, err
	}
}

// reopenOnce probes the reader first, as Open does — piv-go's Open leaks an
// exclusive connection on the failures the probe catches (DESIGN.md §11
// trap 24) — and checks that the same card answers.
func (c *Card) reopenOnce() (device, error) {
	if _, err := preflight(c.reader); err != nil {
		return nil, err
	}
	dev, err := openDevice(c.reader)
	if err != nil {
		return nil, mapErr(err)
	}
	serial, err := dev.Serial()
	if err != nil {
		dev.Close()
		return nil, mapErr(err)
	}
	if serial != c.serial {
		dev.Close()
		return nil, fmt.Errorf("%w: another card answered (serial %d)", ErrNoCard, serial)
	}
	return dev, nil
}

// retryReset runs fn and, when the card was reset under the connection,
// reconnects and runs it once more. fn must be safe to repeat: an APDU
// the reset swallowed never reached the card, so nothing was spent.
// Caller holds the operation lock.
func (c *Card) retryReset(fn func() error) error {
	err := fn()
	if !errors.Is(err, ErrCardReset) {
		return err
	}
	if rerr := c.reconnectLocked(); rerr != nil {
		return rerr
	}
	return fn()
}

// Close releases the card. If a PIN was sent through this Card, a verified
// state was used, or the management key authenticated, the card is reset
// afterwards through the package's own connection; ErrResetFailed when it
// could not be and the card may still hold that state. Idempotent; a
// second call does nothing. Waits for an operation that holds the lock and
// decides on the reset only after it, so a PIN verified while Close was
// waiting is reset away too. A prompt holds nothing: a Close during one
// wins, the operation finds the Card closed when the prompt returns, and
// what it had not yet verified is not reset. A Card whose connection was
// lost after a reset has nothing to release.
func (c *Card) Close() error {
	c.st.Lock()
	if c.closed {
		c.st.Unlock()
		return nil
	}
	c.closed = true // from here acquire refuses new operations
	c.st.Unlock()
	c.op.Lock() // the operation in flight, if any
	defer c.op.Unlock()
	if c.dev == nil {
		return nil // lost after a reset: the reset cleared the card, and no handle is open
	}
	// Only now is dirty final: the operation that just finished may have
	// verified a PIN after Close was called.
	c.st.Lock()
	dirty := c.dirty
	c.st.Unlock()
	if dirty == 0 {
		return mapErr(c.dev.Close())
	}
	// The card is reset on the exclusive handle itself, so that no other
	// process can connect between the release and the reset: measured,
	// a process spinning on SCardConnect wins that gap and finds the
	// card PIN-verified (DESIGN.md §11 trap 27). piv-go's own close then
	// reports the handle gone and frees its context; nothing of ours is
	// left on the card.
	if c.forceLongWay {
		// The experiment measuring the long way (Interrupt).
	} else if err := resetHandle(c.dev); err == nil {
		c.dev.Close()
		return nil
	} else {
		c.st.Lock()
		c.fallback = err
		c.st.Unlock()
	}
	// The handle could not be reached or reset (the card gone, a piv-go
	// without the field): the two-step release, with the reset
	// connection prepared before piv-go lets go of the card, so that only
	// a connect and a disconnect sit in the gap.
	reset := prepareReset(c.reader)
	closeErr := c.dev.Close()
	done, verified, err := reset()
	switch {
	case done:
		return mapErr(closeErr)
	case verified:
		// Still PIN-verified, or unknown: the caller warns.
	case dirty&dirtyMgmt != 0:
		// No PIN is left, but whether the management key is still
		// authenticated cannot be asked; assume it is.
		err = fmt.Errorf("%w: the management key may still be authenticated", ErrResetFailed)
	default:
		return mapErr(closeErr) // nothing of ours is left behind
	}
	c.st.Lock()
	c.resetFailed = true
	c.st.Unlock()
	if err == nil {
		err = ErrResetFailed
	}
	return err
}

// PINState asks the card whether it is verified and how many retries are
// left. No retry is consumed and no touch is needed.
func (c *Card) PINState() (PINStatus, error) {
	release, err := c.acquire()
	if err != nil {
		return PINStatus{}, err
	}
	defer release()
	var st PINStatus
	err = c.retryReset(func() error {
		var e error
		st, e = c.pinState()
		return e
	})
	return st, err
}

func (c *Card) pinState() (PINStatus, error) {
	n, err := c.dev.Retries()
	if err == nil {
		return PINStatus{Retries: n, RetriesKnown: true}, nil
	}
	if strings.Contains(err.Error(), "expected error code from empty pin") {
		// The card answered 9000: verified. Whoever did that, the state is
		// now something Close must clear.
		c.markDirty(dirtyPIN)
		return PINStatus{Verified: true}, nil
	}
	return PINStatus{}, mapErr(err)
}

// VerifyPIN sends one real VERIFY, so that a wrong PIN is known before
// anything else moves: the ceremony asks the PIN first and verifies it at
// the card — no touch, since VERIFY is the PIN alone — and only then asks
// for the vault's password (APP.md §2.2 Probing). A right PIN marks the
// card verified by this Card, which is the only verified state a Token
// trusts, and stands for the agreement that follows, so ECDH sends no
// VERIFY of its own. A wrong PIN costs a retry and answers *PINError with
// the count the card reports; a card with none left answers ErrPINBlocked.
// There is no second attempt inside: the ceremony asks again.
//
// Errors: *PINError, ErrPINBlocked, ErrNoCard, ErrClosed, ErrInUse,
// ErrParams.
func (c *Card) VerifyPIN(pin string) (PINStatus, error) {
	if err := checkPIN(pin); err != nil {
		return PINStatus{}, err
	}
	release, err := c.acquire()
	if err != nil {
		return PINStatus{}, err
	}
	defer release()
	// Whatever the card answers, a VERIFY reached it: Close resets.
	c.markDirty(dirtyPIN)
	if err := c.retryReset(func() error { return mapErr(c.dev.VerifyPIN(pin)) }); err != nil {
		return PINStatus{}, err
	}
	c.markFreshVerify()
	// The card is verified now, so the retry count cannot be read back
	// (PINStatus): it is at the configured maximum, which a correct PIN
	// restored.
	return PINStatus{Verified: true}, nil
}

// Inspect describes what the slot holds. ErrEmpty when nothing does;
// ErrForbiddenSlot outside the allowlist.
func (c *Card) Inspect(slot Slot) (KeyInfo, error) {
	release, err := c.acquire()
	if err != nil {
		return KeyInfo{}, err
	}
	defer release()
	var info KeyInfo
	err = c.retryReset(func() error {
		var e error
		info, e = c.inspect(slot)
		return e
	})
	return info, err
}

func (c *Card) inspect(slot Slot) (KeyInfo, error) {
	ps, err := slot.pivSlot()
	if err != nil {
		return KeyInfo{}, err
	}
	info := KeyInfo{Slot: slot}
	ki, err := c.dev.KeyInfo(ps)
	hasKey := err == nil
	if err != nil && !errors.Is(err, pivgo.ErrNotFound) {
		return KeyInfo{}, mapErr(err)
	}
	if hasKey {
		info.Algorithm = algorithms[ki.Algorithm]
		info.PINPolicy = pinPolicies[ki.PINPolicy]
		info.TouchPolicy = touchPolicies[ki.TouchPolicy]
		info.Origin = origins[ki.Origin]
		// The display-only digest, for a key of any algorithm whose public
		// half the token reports (KeyInfo.PublicKeySHA256).
		if ki.PublicKey != nil {
			if der, err := x509.MarshalPKIXPublicKey(ki.PublicKey); err == nil {
				sum := sha256.Sum256(der)
				info.PublicKeySHA256, info.spki = sum[:], der
			}
		}
		// The public key itself for a P-384 key alone (FORMAT R42): pub.ECDH
		// checks the point on the curve, and the encoding is the 97 bytes a
		// slot record stores. Every other algorithm, P-256 included, exposes
		// none, so nothing of it reaches the keystore.
		if pub, ok := ki.PublicKey.(*ecdsa.PublicKey); ok && info.Algorithm == AlgorithmP384 && pub.Curve == elliptic.P384() {
			if ecdhPub, err := pub.ECDH(); err == nil && len(ecdhPub.Bytes()) == publicKeySize {
				info.PublicKey = ecdhPub.Bytes()
				info.ecdsaPub = pub
			}
		}
	}
	// A slot can hold a certificate object without a key (another program's
	// provisioning); it is occupied then. Only "not found" means absent —
	// a certificate piv-go cannot parse is still there.
	if _, cerr := c.dev.Certificate(ps); cerr == nil {
		info.Certificate = true
	} else if !errors.Is(cerr, pivgo.ErrNotFound) {
		if m := mapErr(cerr); isTransport(m) {
			return KeyInfo{}, m
		}
		info.Certificate = true
	}
	if !hasKey && !info.Certificate {
		return KeyInfo{}, ErrEmpty
	}
	return info, nil
}

// Keys lists every allowlisted slot that holds a key or a certificate.
// Metadata only: no PIN, no touch.
func (c *Card) Keys() ([]KeyInfo, error) {
	release, err := c.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	var out []KeyInfo
	err = c.retryReset(func() error {
		var e error
		out, e = c.keys()
		return e
	})
	return out, err
}

func (c *Card) keys() ([]KeyInfo, error) {
	var out []KeyInfo
	for _, s := range AllSlots() {
		info, err := c.inspect(s)
		if errors.Is(err, ErrEmpty) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

// Find is the slot holding this public key — the keystore's slot_pubkey.
// ErrNoKey when none does. Metadata only: no PIN, no touch.
func (c *Card) Find(pub []byte) (KeyInfo, error) {
	release, err := c.acquire()
	if err != nil {
		return KeyInfo{}, err
	}
	defer release()
	var info KeyInfo
	err = c.retryReset(func() error {
		var e error
		info, e = c.find(pub)
		return e
	})
	return info, err
}

func (c *Card) find(pub []byte) (KeyInfo, error) {
	if len(pub) != publicKeySize {
		return KeyInfo{}, fmt.Errorf("%w: public key of %d bytes", ErrParams, len(pub))
	}
	keys, err := c.keys()
	if err != nil {
		return KeyInfo{}, err
	}
	for _, k := range keys {
		if bytes.Equal(k.PublicKey, pub) {
			return k, nil
		}
	}
	return KeyInfo{}, ErrNoKey
}

// FirstEmptySlot is where Generate goes when the caller has no preference:
// 9d if empty, else the lowest empty retired slot. ErrFull when every slot
// is occupied. Metadata only.
func (c *Card) FirstEmptySlot() (Slot, error) {
	release, err := c.acquire()
	if err != nil {
		return 0, err
	}
	defer release()
	var found Slot
	err = c.retryReset(func() error {
		for _, s := range AllSlots() {
			_, err := c.inspect(s)
			if errors.Is(err, ErrEmpty) {
				found = s
				return nil
			}
			if err != nil {
				return err
			}
		}
		return ErrFull
	})
	return found, err
}

// DefaultManagementKey is the factory management key, a fresh copy each
// call so that the caller may zero it. Trying it is the caller's decision;
// if it works, the user must be warned that anyone holding it can rewrite
// the token's slots.
func DefaultManagementKey() []byte {
	return bytes.Clone(pivgo.DefaultManagementKey)
}

// checkPIN refuses what the card would refuse, before anything is sent: an
// empty PIN, or more than 8 bytes.
func checkPIN(pin string) error {
	if pin == "" {
		return fmt.Errorf("%w: empty PIN", ErrParams)
	}
	if len(pin) > 8 {
		return fmt.Errorf("%w: PIN longer than 8 bytes", ErrParams)
	}
	return nil
}

// ProtectedManagementKey reads the management key ykman stores PIN-protected
// on the token (the PRINTED object). One real VERIFY: a wrong PIN costs a
// retry (*PINError), so show PINState first. ErrNoProtectedKey when the
// token holds none. The returned slice is the caller's to zero; piv-go's
// own copy is zeroed here.
func (c *Card) ProtectedManagementKey(pin string) ([]byte, error) {
	if err := checkPIN(pin); err != nil {
		return nil, err
	}
	release, err := c.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	c.markDirty(dirtyPIN)
	var m *pivgo.Metadata
	err = c.retryReset(func() error {
		var e error
		m, e = c.dev.Metadata(pin)
		return mapErr(e)
	})
	if err != nil {
		return nil, err
	}
	c.markVerifiedByUs()
	if m == nil || m.ManagementKey == nil || len(*m.ManagementKey) == 0 {
		return nil, ErrNoProtectedKey
	}
	mk := bytes.Clone(*m.ManagementKey)
	kdf.Zero(*m.ManagementKey)
	return mk, nil
}

// GenerateOptions says where and how Generate makes a key.
type GenerateOptions struct {
	// Slot must be one the package may use (FirstEmptySlot picks one). No
	// default: the one call that can destroy a key names its target.
	Slot Slot
	// PINPolicy: once (the zero value) or always. Never and the fingerprint
	// policies are refused, as Usable would refuse the result.
	PINPolicy PINPolicy
	// Overwrite is required when Slot is occupied. The app never sets it:
	// Enfold never deletes or overwrites a key (Amendment A, ruled
	// 2026-12-07), and tools/pivtool refuses an occupied slot itself.
	Overwrite bool
}

// Generate makes a P-384 key with touch policy always (FORMAT Revision 3).
// Never overwrites without Overwrite (*OccupiedError says what is there),
// and the app never sets it. ErrManagementKey when the key is refused — the
// key's algorithm is read from the token (3DES 24 bytes, AES 16/24/32), and
// a wrong length is refused before any APDU; ErrNoCard or ErrBusy when the
// card goes away during the management-key handshake; ErrCannotGenerate
// when the card refuses the GENERATE itself with a status word that is not
// a security status. In each of those nothing was made. A transport error
// can also come from the GENERATE itself, after which a key may exist: a
// caller keeps what it knows of the slot and reads it again. The key it made
// must read back Adoptable: when it does not, Generate returns the key's
// KeyInfo WITH ErrGeneratedUnusable, since the key exists. A GENERATE is
// never sent over a key this call made, across a reset included. mgmtKey is
// the caller's to zero.
func (c *Card) Generate(mgmtKey []byte, o GenerateOptions) (KeyInfo, error) {
	ps, err := o.Slot.pivSlot()
	if err != nil {
		return KeyInfo{}, err
	}
	pp := o.PINPolicy
	if pp == PINPolicyUnknown {
		pp = PINPolicyOnce
	}
	pivPP, ok := pinPoliciesOut[pp]
	if !ok {
		return KeyInfo{}, fmt.Errorf("%w: PIN policy %s", ErrParams, pp)
	}
	switch len(mgmtKey) {
	case 16, 24, 32:
	default:
		return KeyInfo{}, fmt.Errorf("%w: management key of %d bytes", ErrParams, len(mgmtKey))
	}
	release, err := c.acquire()
	if err != nil {
		return KeyInfo{}, err
	}
	defer release()
	var existing KeyInfo
	err = c.retryReset(func() error {
		var e error
		existing, e = c.inspect(o.Slot)
		return e
	})
	switch {
	case err == nil && !o.Overwrite:
		return KeyInfo{}, &OccupiedError{Key: existing}
	case err != nil && !errors.Is(err, ErrEmpty):
		return KeyInfo{}, err
	}
	c.markDirty(dirtyMgmt)
	generate := func() error {
		_, err := c.dev.GenerateKey(mgmtKey, ps, pivgo.Key{Algorithm: pivgo.AlgorithmEC384, PINPolicy: pivPP, TouchPolicy: pivgo.TouchPolicyAlways})
		if err == nil {
			return nil
		}
		// piv-go wraps every failure of its management-key authentication —
		// the card going away included — under one prefix (v2.6.0
		// key.go:970 over piv.go:415/448/509), so the transport is
		// classified first, or a pulled token reads as a refused key. The
		// prefix test stays on the original text: mapErr's AuthErr arm
		// returns a *PINError that does not carry it.
		m := mapErr(err)
		if isTransport(m) {
			return m
		}
		if strings.Contains(err.Error(), "authenticating with management key") {
			return fmt.Errorf("%w: %v", ErrManagementKey, err)
		}
		// The management key was accepted and the card answered GENERATE
		// with a status word: one that is not about security is the card
		// refusing this key (FORMAT Revision 3, ruled 2026-12-07). A security
		// status, or an answer with no status word (a response piv-go could
		// not decode, after which a key may exist), stays as it is.
		if sw, ok := statusWord(err); ok && !securityStatus(sw) {
			return fmt.Errorf("%w: %v", ErrCannotGenerate, err)
		}
		return m
	}
	if err := generate(); err != nil {
		if !errors.Is(err, ErrCardReset) {
			return KeyInfo{}, err
		}
		// Reset under the generate: reconnect, and take the key if the
		// card did generate it before the reset, else generate again —
		// only into a slot that holds no key of this call's making.
		if rerr := c.reconnectLocked(); rerr != nil {
			return KeyInfo{}, rerr
		}
		info, ierr := c.inspect(o.Slot)
		switch {
		case ierr != nil && isTransport(ierr):
			return KeyInfo{}, ierr // the card went again: not a reason to generate twice
		case ierr == nil && madeHere(info, existing):
			// The card made the key before the reset. It is this call's,
			// adoptable or not, and a second GENERATE would replace a key
			// the card already made (ruled 2026-12-07).
			return readBack(info)
		case ierr != nil && !errors.Is(ierr, ErrEmpty):
			return KeyInfo{}, ierr // the slot cannot be read: no second GENERATE into it blind
		case ierr == nil && !o.Overwrite:
			// The slot was empty when this call checked it and now holds
			// what this call did not make (a certificate alone, stored by
			// another program while the connection was down): occupied, as
			// before any GENERATE. The refusal is decided again after the
			// reset (the token-app review of 2026-12-07, F2).
			return KeyInfo{}, &OccupiedError{Key: info}
		}
		// Empty, or, under Overwrite, still the key that was there: the
		// GENERATE the reset swallowed never ran.
		if err := generate(); err != nil {
			return KeyInfo{}, err
		}
	}
	info, err := c.inspect(o.Slot)
	if err != nil {
		return KeyInfo{}, err
	}
	return readBack(info)
}

// readBack is Generate's verdict on the key it made: the key's KeyInfo, with
// ErrGeneratedUnusable when the key is not one the package may adopt.
func readBack(info KeyInfo) (KeyInfo, error) {
	if !info.Adoptable() {
		why := info.WhyNotUsable()
		if why == "" {
			why = "the token reports the key as " + info.Origin.String() + ", not generated"
		}
		return info, fmt.Errorf("%w: %s", ErrGeneratedUnusable, why)
	}
	return info, nil
}

// madeHere reports whether the slot, read after a reset under GENERATE,
// holds a key that was not there before the call: any key when the slot was
// empty, and under Overwrite a key whose SubjectPublicKeyInfo differs from
// the one that was there. A key whose public half cannot be compared counts
// as made, so that doubt never leads to a second GENERATE over it.
func madeHere(info, before KeyInfo) bool {
	if info.Algorithm == AlgorithmUnknown {
		return false // no key: a certificate alone, as before
	}
	if before.Algorithm == AlgorithmUnknown {
		return true
	}
	return info.spki == nil || before.spki == nil || !bytes.Equal(info.spki, before.spki)
}

// securityStatus reports whether a status word is the card's word for an
// unsatisfied condition of security — 6982 security status not satisfied,
// 6983 authentication method blocked, 63xx a verification failed — rather
// than for the command itself.
func securityStatus(sw uint16) bool {
	return sw == 0x6982 || sw == 0x6983 || sw&0xff00 == 0x6300
}

// Attestation is a verified statement, signed through Yubico's roots, that
// a key was generated on this token with these policies.
type Attestation struct {
	Slot        Slot
	Version     Version
	Serial      uint32
	PINPolicy   PINPolicy
	TouchPolicy TouchPolicy
	FormFactor  string
}

// Attest asks the token for the slot's attestation and verifies it against
// the token's attestation certificate and the roots piv-go embeds. Reads
// the F9 attestation certificate object; no PIN, no touch, no retry. The
// result can be checked against Inspect and Serial — a card whose metadata
// lies would show here. ErrAttestation when the chain does not verify;
// ErrEmpty when the slot has no key.
func (c *Card) Attest(slot Slot) (*Attestation, error) {
	ps, err := slot.pivSlot()
	if err != nil {
		return nil, err
	}
	release, err := c.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	var slotCert, attCert *x509.Certificate
	err = c.retryReset(func() error {
		var e error
		if slotCert, e = c.dev.Attest(ps); e != nil {
			if errors.Is(e, pivgo.ErrNotFound) {
				return ErrEmpty
			}
			return mapErr(e)
		}
		attCert, e = c.dev.AttestationCertificate()
		return mapErr(e)
	})
	if err != nil {
		return nil, err
	}
	a, err := pivgo.Verify(attCert, slotCert)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrAttestation, err)
	}
	out := &Attestation{
		Slot:        slot,
		Version:     Version{a.Version.Major, a.Version.Minor, a.Version.Patch},
		Serial:      a.Serial,
		PINPolicy:   pinPolicies[a.PINPolicy],
		TouchPolicy: touchPolicies[a.TouchPolicy],
		FormFactor:  a.Formfactor.String(),
	}
	// The attested slot comes from the certificate's common name; piv-go
	// leaves it empty when it cannot tell.
	if a.Slot.Key != 0 && a.Slot.Key != ps.Key {
		return nil, fmt.Errorf("%w: attests slot %x, asked for %s", ErrAttestation, a.Slot.Key, slot)
	}
	return out, nil
}

// Token binds this Card, the slot holding pub, and the prompter that runs
// the ceremony. It implements keystore.Token and does not outlive the
// Card. ErrNoKey when no slot holds pub; ErrNotUsable when the key's
// policies are not the ones the keystore may rely on.
func (c *Card) Token(pub []byte, p Prompter) (*Token, error) {
	if p == nil {
		return nil, fmt.Errorf("%w: nil prompter", ErrParams)
	}
	release, err := c.acquire()
	if err != nil {
		return nil, err
	}
	defer release()
	var info KeyInfo
	err = c.retryReset(func() error {
		var e error
		info, e = c.find(pub)
		return e
	})
	if err != nil {
		return nil, err
	}
	if !info.Usable() {
		return nil, fmt.Errorf("%w: %s", ErrNotUsable, info.WhyNotUsable())
	}
	return &Token{c: c, info: info, p: p}, nil
}

// Error mapping. piv-go's PC/SC and APDU error types are unexported, so
// what reaches this package is their text; the texts are pinned with the
// library version in go.mod and checked against the real card by the
// hardware tests.

var statusRe = regexp.MustCompile(`smart card error ([0-9a-f]{4})`)

// statusWord extracts the card's status word from a piv-go error.
func statusWord(err error) (uint16, bool) {
	if err == nil {
		return 0, false
	}
	m := statusRe.FindStringSubmatch(err.Error())
	if m == nil {
		return 0, false
	}
	var sw uint16
	fmt.Sscanf(m[1], "%04x", &sw)
	return sw, true
}

var sentinels = []error{
	ErrNoService, ErrNoReader, ErrNoCard, ErrCardReset, ErrBusy, ErrInUse, ErrNoPIVApplet, ErrUnsupported, ErrClosed,
	ErrForbiddenSlot, ErrEmpty, ErrOccupied, ErrFull, ErrNoKey, ErrNotUsable, ErrNoProtectedKey,
	ErrManagementKey, ErrPINBlocked, ErrPINRequired, ErrTouch, ErrCancelled, ErrTooManyOperations,
	ErrAttestation, ErrResetFailed, ErrParams, ErrCannotGenerate, ErrGeneratedUnusable, ErrBadAnswer,
}

// pcscTexts are piv-go's messages for the return codes that matter
// (pcsc_errors.go in v2.6.0).
var pcscTexts = []struct {
	text string
	err  error
}{
	{"other connections outstanding", ErrBusy},
	{"no Smart Card is currently in the device", ErrNoCard},
	{"the smart card has been removed", ErrNoCard},
	{"power has been removed from the smart card", ErrNoCard},
	{"the smart card has been reset", ErrCardReset},
	{"not responding to a reset", ErrNoCard},
	{"resource manager is not running", ErrNoService},
	{"resource manager has shut down", ErrNoService},
	{"cannot find a smart card reader", ErrNoReader},
	{"reader is not currently available", ErrNoReader},
	// The facility's "not talking" codes (DESIGN.md §11 trap 26), by the
	// text piv-go prints for them.
	{"not ready to accept commands", ErrNoCard},
	{"an internal communications error has been detected", ErrNoCard},
	{"an unexpected card error has occurred", ErrNoCard},
	{"a communications error with the smart card has been detected", ErrNoCard},
	{"cancelled by the system, presumably to log off or shut down", ErrNoService},
	{"aborted to allow the server application to exit", ErrNoService},
}

// unknownRC is how piv-go prints a return code it has no text for: a
// Win32 code, when the device stopped answering under a request.
var unknownRC = regexp.MustCompile(`unknown pcsc return code 0x([0-9a-fA-F]+)`)

// mapErr turns a piv-go error into one of the package's, keeping the
// original text.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	for _, s := range sentinels {
		if errors.Is(err, s) {
			return err
		}
	}
	var pe *PINError
	if errors.As(err, &pe) {
		return err
	}
	var ae pivgo.AuthErr
	if errors.As(err, &ae) {
		if ae.Retries == 0 {
			return fmt.Errorf("%w: %v", ErrPINBlocked, err)
		}
		return &PINError{Retries: ae.Retries}
	}
	msg := err.Error()
	for _, t := range pcscTexts {
		if strings.Contains(msg, t.text) {
			return fmt.Errorf("%w: %v", t.err, err)
		}
	}
	if m := unknownRC.FindStringSubmatch(msg); m != nil {
		// A code outside the SCARD_ facility is a Win32 system error from
		// the driver: the key pulled with the request on the wire
		// (DESIGN.md §11 trap 26). piv-go prints an int64; the low 32
		// bits are the code. A facility code piv-go has no text for
		// stays as it is: it names this program's mistake, not a removal.
		if rc, perr := strconv.ParseUint(m[1], 16, 64); perr == nil && uint32(rc)>>16 != 0x8010 {
			return fmt.Errorf("%w: %v", ErrNoCard, err)
		}
	}
	return fmt.Errorf("piv: %w", err)
}

// gone: the card, the reader or the service is not there — as opposed to
// a card that is there and answering something (a reset, a sharing
// violation).
func gone(err error) bool {
	return errors.Is(err, ErrNoCard) || errors.Is(err, ErrNoReader) || errors.Is(err, ErrNoService)
}

// isTransport: the card or the reader went away, rather than the card
// answering something.
func isTransport(err error) bool {
	return errors.Is(err, ErrNoCard) || errors.Is(err, ErrCardReset) || errors.Is(err, ErrBusy) || errors.Is(err, ErrNoService) || errors.Is(err, ErrNoReader)
}
