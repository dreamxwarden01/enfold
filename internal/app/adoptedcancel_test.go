package app

import (
	"sync/atomic"
	"testing"
)

// The check between the key and its proof (ruled 2026-12-10): a key adopted, not made, and a cancel or
// a lock that lands while the act reads the card's keys: nothing is asked
// of the card after it, no agreement and no touch, and the card is closed
// once. First written by the review of that fix.
func TestACancelOrALockWhileAnAdoptedKeyIsReadAsksNoAgreement(t *testing.T) {
	for _, lock := range []bool{false, true} {
		name := "a cancel"
		if lock {
			name = "a lock"
		}
		t.Run(name, func(t *testing.T) {
			card := newFakeCard("123456")
			card.addKey(0x82, true)
			h, _, digits := addVault(t, card)
			var once atomic.Bool
			card.onKeys = func() {
				if !once.CompareAndSwap(false, true) {
					return
				}
				if lock {
					h.c.Lock()
				} else {
					h.c.CancelUnlock()
				}
			}
			h.beginAdd(digits)
			if lock {
				h.noCeremony()
				h.settleLock()
			} else if st := h.addEnd(); st.Step != StepFailed || st.Error != CodeCancelled {
				t.Fatalf("the end: %+v", st)
			}
			if n := card.ecdhCount(); n != 0 {
				t.Fatalf("%d agreements after the %s", n, name)
			}
			if card.touchCount() != 0 {
				t.Fatalf("a touch was asked after the %s", name)
			}
			if card.closeCount() != card.openedCount() {
				t.Fatalf("opened %d, closed %d", card.openedCount(), card.closeCount())
			}
		})
	}
}
