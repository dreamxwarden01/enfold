package app

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The GENERATE's commit point (FORMAT Revision 3; the outside audit,
// 2026-12-07), as the security review of its fix pinned it, beside the
// tests of p384token_test.go: the interval the audit
// named, after the commit point's hold is released and before the card is
// asked anything; the other things that end an act (the idle timer's lock, a
// deadline's cancel, Broken); the act begun again after a refusal at the commit
// point; and the two helpers of this pass, certificateAlone and
// decodeHexKey. The fake cards stand in for the YubiKeys; nothing here opens
// a real one. None runs in parallel.

// entryCards is the reader set with a hook at the entry of every GENERATE
// its card is sent: generateIn has released the state mutex by then, and
// the card has not yet been asked anything.
type entryCards struct {
	Cards
	at func()
}

func (e *entryCards) Open(reader string) (Card, error) {
	card, err := e.Cards.Open(reader)
	if err != nil {
		return nil, err
	}
	return &entryCard{Card: card, at: e.at}, nil
}

type entryCard struct {
	Card
	at func()
}

func (e *entryCard) Generate(mgmtKey []byte, o GenerateOptions) (KeyInfo, error) {
	e.at()
	return e.Card.Generate(mgmtKey, o)
}

func (e *entryCard) GenerateWithFactoryKey(o GenerateOptions) (KeyInfo, error) {
	e.at()
	return e.Card.GenerateWithFactoryKey(o)
}

// A cancel or a lock that lands after the commit point's hold was released
// and before the card was asked anything, the interval the outside audit
// named ("records generation intent and releases Core.mu; a lock then
// cancels the ceremony and clears its memory; enrollment resumes at gen()").
// No lock may be held across the card command, so this interval cannot be
// closed; the ruling is that the act had marked a GENERATE in flight under
// the mutex before it, and so the cancel or the lock came during the
// GENERATE: the mark stands in made when the hook runs, exactly one GENERATE
// reaches the card, a cancel keeps the memory and a lock forgets it, no
// agreement is asked of the card after it (ruled 2026-12-10), and the key
// is taken afterwards, never made twice.
func TestACancelOrALockBetweenTheCommitAndTheCardIsDuringTheGenerate(t *testing.T) {
	for _, r := range commitRoads() {
		for _, lock := range []bool{false, true} {
			name := r.name + ", a cancel"
			if lock {
				name = r.name + ", a lock"
			}
			t.Run(name, func(t *testing.T) {
				card := r.card()
				h, cards, digits := addVault(t, card)
				var entries, markedAt atomic.Int32
				markedAt.Store(-1)
				h.c.deps.Cards = &entryCards{Cards: cards, at: func() {
					if entries.Add(1) != r.at {
						return
					}
					n, _ := h.madeNow()
					markedAt.Store(int32(n))
					if lock {
						h.c.Lock()
					} else {
						h.c.CancelUnlock()
					}
				}}
				h.beginAdd(digits)
				r.drive(h)
				if lock {
					h.noCeremony()
					h.settleLock()
					if n, _ := h.madeNow(); n != 0 {
						t.Fatalf("the lock left made with %d serials", n)
					}
				} else {
					if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeCancelled || st.WillGenerate {
						t.Fatalf("the end: %+v", st)
					}
					if n, _ := h.madeNow(); n != 1 {
						t.Fatalf("the cancel left made with %d serials", n)
					}
				}
				if markedAt.Load() != 1 {
					t.Fatalf("made listed %d serials when the GENERATE was dispatched: the mark was not set at the commit point", markedAt.Load())
				}
				if in, over := card.generated(); !slices.Equal(in, []Slot{0x82}) || over != 0 || card.keyCount() != 1 {
					t.Fatalf("GENERATE reached %v, Overwrite %d, %d keys", in, over, card.keyCount())
				}
				if h.logged("came before the key was made: nothing is made") {
					t.Fatal("the commit point refused an act that had passed it")
				}
				// Nothing more is asked of the card after the GENERATE: no
				// agreement, so no touch is left pending (ruled 2026-12-10).
				if n := card.ecdhCount(); n != 0 {
					t.Fatalf("the act asked the card for %d agreements after the cancel or the lock", n)
				}
				if card.closeCount() != card.openedCount() {
					t.Fatalf("the card was opened %d times and closed %d", card.openedCount(), card.closeCount())
				}

				// The key is taken, not made again.
				if lock {
					h.unlockWithRecovery(digits)
				}
				card.mu.Lock()
				card.verified = false
				card.mu.Unlock()
				mark := h.beginAdd(digits)
				h.answerPIN("123456") // the proof's
				if st := h.addEnd(); st.Step != StepDone {
					t.Fatalf("the next act: %+v", st)
				}
				for _, s := range h.ceremoniesSince(mark) {
					if s.Step == StepManagementKey || s.WillGenerate {
						t.Fatalf("the next act asked for a key to be made: %+v", s)
					}
				}
				if card.generateCount() != 1 || string(h.slotKey("Desk YubiKey")) != string(card.pubIn(0x82)) {
					t.Fatalf("%d GENERATEs; the key enrolled is not 82's", card.generateCount())
				}
			})
		}
	}
}

// The other things that end an act, landing with the management key in
// hand and before the commit point: the idle timer's lock, which takes the
// same hold as the user's, and a deadline's cancel (cancelWith), which makes
// its cancel under the state mutex since this pass. Nothing reaches the
// card, nothing is remembered, and the act ends cancelled.
func TestTheIdleLockAndADeadlineBeforeTheCommitSendNothing(t *testing.T) {
	for _, r := range commitRoads() {
		for _, idle := range []bool{false, true} {
			name := r.name + ", a deadline"
			if idle {
				name = r.name + ", the idle timer"
			}
			t.Run(name, func(t *testing.T) {
				card := r.card()
				h, _, digits := addVault(t, card)
				var passes atomic.Int32
				h.c.seams.committing = func() {
					if passes.Add(1) != r.at {
						return
					}
					if idle {
						h.clk.Advance(defaultIdle + time.Second)
						return
					}
					h.c.mu.Lock()
					cer := h.c.cer
					h.c.mu.Unlock()
					cer.cancelWith("wait_deadline")
				}
				mark := h.beginAdd(digits)
				r.drive(h)
				if idle {
					h.noCeremony()
					h.settleLock()
				} else if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeCancelled || st.WillGenerate || st.Generated {
					t.Fatalf("the end: %+v", st)
				}
				all := h.ceremoniesSince(mark)
				if last := all[len(all)-1]; last.Step != StepFailed || last.Error != CodeCancelled || last.WillGenerate || last.Generated {
					t.Fatalf("the last state: %+v", last)
				}
				if passes.Load() != r.at {
					t.Fatalf("the commit point was reached %d times", passes.Load())
				}
				if in, over := card.generated(); len(in) != 0 || over != 0 || card.generateCount() != 0 || card.keyCount() != 0 {
					t.Fatalf("GENERATE reached %v, Overwrite %d, %d keys", in, over, card.keyCount())
				}
				if n, _ := h.madeNow(); n != 0 {
					t.Fatalf("made lists %d serials", n)
				}
				if !h.logged("came before the key was made: nothing is made") {
					t.Fatal("the refusal at the commit point is not in the log")
				}
				want := "wait_deadline"
				if idle {
					want = string(ReasonIdle)
				}
				if !h.logged("cancelled (" + want + ")") {
					t.Fatalf("the act did not end as one cancelled by %s", want)
				}
				// The card is closed once, by the act that held it.
				card.mu.Lock()
				opened, closes, over := card.opened, card.closes, card.overClose
				card.mu.Unlock()
				if opened == 0 || closes != opened || over != 0 {
					t.Fatalf("the card: %d opens, %d closes, %d closes too many", opened, closes, over)
				}
			})
		}
	}
}

// Broken that lands with the management key in hand and before the commit
// point. Broken ends the unlock as a lock does and cancels nothing, so the
// epoch is the one thing the commit point can refuse it by: nothing reaches
// the card, nothing is remembered, and the act ends as a cancelled act ends,
// over a vault that is Broken. (With the epoch taken out of the commit
// point's check every lock is still refused, by the cancel the lock makes
// in the same hold; this is the play that fails then.)
func TestBrokenBeforeTheCommitSendsNothing(t *testing.T) {
	for _, r := range commitRoads() {
		t.Run(r.name, func(t *testing.T) {
			card := r.card()
			h, _, digits := addVault(t, card)
			var passes atomic.Int32
			h.c.seams.committing = func() {
				if passes.Add(1) != r.at {
					return
				}
				h.c.mu.Lock()
				h.c.brokenLocked(errors.New("the review: Broken before the commit point"))
				h.c.mu.Unlock()
			}
			mark := h.beginAdd(digits)
			r.drive(h)
			if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeCancelled || st.WillGenerate || st.Generated {
				t.Fatalf("the end: %+v", st)
			}
			all := h.ceremoniesSince(mark)
			if last := all[len(all)-1]; last.Step != StepFailed || last.WillGenerate || last.Generated {
				t.Fatalf("the last state: %+v", last)
			}
			if passes.Load() != r.at {
				t.Fatalf("the commit point was reached %d times", passes.Load())
			}
			if in, over := card.generated(); len(in) != 0 || over != 0 || card.generateCount() != 0 || card.keyCount() != 0 {
				t.Fatalf("GENERATE reached %v, Overwrite %d, %d keys", in, over, card.keyCount())
			}
			if n, _ := h.madeNow(); n != 0 {
				t.Fatalf("made lists %d serials", n)
			}
			if !h.logged("came before the key was made: nothing is made") {
				t.Fatal("the refusal at the commit point is not in the log")
			}
			if s := h.status().State; s != StateBroken {
				t.Fatalf("state %s", s)
			}
			// Broken keeps the vault's handle for Reopen to close.
			if e := h.c.Reopen(); e != nil {
				t.Fatalf("reopen: %v", e)
			}
		})
	}
}

// An act refused at the commit point leaves no mark behind: begun again in
// the same unlock, it is asked the PIN with the made-key line, makes its one
// key in the slot the first act would have used, and enrols it. Nothing is
// refused, and nothing behaves as if a GENERATE were still in flight.
func TestAnActBegunAgainAfterARefusalAtTheCommitMakesItsKey(t *testing.T) {
	for _, r := range commitRoads() {
		t.Run(r.name, func(t *testing.T) {
			card := r.card()
			h, _, digits := addVault(t, card)
			var passes atomic.Int32
			h.c.seams.committing = func() {
				if passes.Add(1) == r.at {
					h.c.CancelUnlock()
				}
			}
			h.beginAdd(digits)
			r.drive(h)
			if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeCancelled {
				t.Fatalf("the first act: %+v", st)
			}
			if n, _ := h.madeNow(); n != 0 || card.generateCount() != 0 {
				t.Fatalf("after the refusal: made %d, %d GENERATEs", n, card.generateCount())
			}

			mark := h.beginAdd(digits)
			p := h.pinPrompt()
			if !p.WillGenerate {
				t.Fatalf("the PIN of the act begun again: %+v", p)
			}
			h.submit("pin", p, "123456")
			if r.typed {
				h.submit("mgmtkey", h.rec.waitCeremony(h.t, StepManagementKey, true), testHexKey)
			}
			st := h.addEnd()
			if st.Step != StepDone || !st.Generated || st.WillGenerate {
				t.Fatalf("the act begun again: %+v", st)
			}
			if in, over := card.generated(); !slices.Equal(in, []Slot{0x82}) || over != 0 || card.keyCount() != 1 {
				t.Fatalf("GENERATE reached %v, Overwrite %d, %d keys", in, over, card.keyCount())
			}
			if string(h.slotKey("Desk YubiKey")) != string(card.pubIn(0x82)) {
				t.Fatal("the key enrolled is not 82's")
			}
			if n, _ := h.madeNow(); n != 0 {
				t.Fatalf("made lists %d serials after the commit", n)
			}
			for _, s := range h.ceremoniesSince(mark) {
				if s.Step == StepFailed {
					t.Fatalf("the act begun again failed on the way: %+v", s)
				}
			}
			if h.logged(testHexKey) {
				t.Fatal("the log carries the typed management key")
			}
		})
	}
}

// certificateAlone is true of the one shape the piv layer gives a slot that
// holds a certificate and no key (no algorithm, the certificate flag, no
// public key), and of nothing that holds a key: a made key beside a
// certificate another program stored later, a key whose public half the
// card does not report, a key of another algorithm. So 3a forgets no slot
// that holds a key.
func TestCertificateAloneIsNeverAKey(t *testing.T) {
	pub := newFakeCard("123456").addKey(0x82, true)
	for _, c := range []struct {
		name string
		k    KeyInfo
		want bool
	}{
		{"a certificate and no key", KeyInfo{Slot: 0x82, Certificate: true, Algorithm: "unknown"}, true},
		{"a made key and a certificate stored later", KeyInfo{Slot: 0x82, Certificate: true, Algorithm: "P-384", PublicKey: pub, Usable: true, Adoptable: true}, false},
		{"a P-384 key that reports no public half, and a certificate", KeyInfo{Slot: 0x82, Certificate: true, Algorithm: "P-384"}, false},
		{"a P-256 key and a certificate", KeyInfo{Slot: 0x82, Certificate: true, Algorithm: "P-256"}, false},
		{"a made key, no certificate", KeyInfo{Slot: 0x82, Algorithm: "P-384", PublicKey: pub, Usable: true, Adoptable: true}, false},
		{"a key of no known algorithm, no certificate", KeyInfo{Slot: 0x82, Algorithm: "unknown"}, false},
	} {
		if got := certificateAlone(c.k); got != c.want {
			t.Errorf("%s: certificateAlone is %v", c.name, got)
		}
	}
}

// decodeHexKey against encoding/hex, over keys of the three lengths typed
// with blanks and in either case: the same bytes, in a buffer of
// maxManagementKey bytes of which nothing past the key was written, so that
// the caller's kdf.Zero of the result leaves the whole buffer zero. And on
// every refusal nothing is answered and the error is one of three fixed
// words.
func TestDecodeHexKeyAgainstEncodingHex(t *testing.T) {
	for _, n := range []int{16, 24, 32} {
		for i := 0; i < 50; i++ {
			key := make([]byte, n)
			if _, err := rand.Read(key); err != nil {
				t.Fatal(err)
			}
			text := hex.EncodeToString(key)
			if i%2 == 1 {
				text = strings.ToUpper(text)
			}
			var typed strings.Builder
			for j := 0; j < len(text); j++ {
				if j > 0 && (j+i)%7 == 0 {
					typed.WriteString([]string{" ", "\t", "\r\n", "  "}[(j+i)%4])
				}
				typed.WriteByte(text[j])
			}
			got, err := decodeHexKey(typed.String())
			if err != nil || !bytes.Equal(got, key) {
				t.Fatalf("%d bytes: decoded %x, %v", n, got, err)
			}
			if cap(got) != maxManagementKey {
				t.Fatalf("%d bytes: the result's buffer is %d bytes", n, cap(got))
			}
			whole := got[:cap(got)]
			if !bytes.Equal(whole[n:], make([]byte, maxManagementKey-n)) {
				t.Fatalf("%d bytes: the buffer holds something past the key: %x", n, whole[n:])
			}
			clear(got) // as kdf.Zero does in the caller's defer
			if !bytes.Equal(whole, make([]byte, maxManagementKey)) {
				t.Fatalf("%d bytes: zeroing the result leaves %x in its buffer", n, whole)
			}
		}
	}
	for _, text := range []string{
		"", " ", "0", "0g", "zz", strings.Repeat("ab", 15), strings.Repeat("ab", 17), strings.Repeat("ab", 23),
		strings.Repeat("ab", 25), strings.Repeat("ab", 31), strings.Repeat("ab", 32) + "a", strings.Repeat("ab", 33),
		strings.Repeat("ab", 24) + " ", "0x" + strings.Repeat("ab", 24), strings.Repeat("ab", 24) + "-",
	} {
		got, err := decodeHexKey(text)
		if err == nil || got != nil {
			t.Fatalf("%q: answered %x, %v", text, got, err)
		}
		if !slices.Contains([]string{"not hex", "odd length", "length"}, err.Error()) {
			t.Fatalf("%q: the error is %q", text, err)
		}
	}
}
