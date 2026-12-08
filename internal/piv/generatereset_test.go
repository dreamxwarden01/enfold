//go:build windows

package piv

import (
	"crypto"
	"errors"
	"testing"

	pivgo "github.com/go-piv/piv-go/v2/piv"
)

// FORMAT Revision 3 at the token (2026-12-07), as the token-app review
// first wrote it: Generate across a reset.
// The fake device stands in for the YubiKey; nothing here opens a real one.

// hookedDevice is the fake with a hook on GENERATE, so that a test can
// change the card at the moment a reset swallows the command: what happens
// in the window the reset opens.
type hookedDevice struct {
	*fakeDevice
	onGenerate func(slot pivgo.Slot)
}

func (d *hookedDevice) GenerateKey(key []byte, slot pivgo.Slot, opts pivgo.Key) (crypto.PublicKey, error) {
	if d.onGenerate != nil {
		d.onGenerate(slot)
	}
	return d.fakeDevice.GenerateKey(key, slot, opts)
}

// hookGenerate has every handle the fixture hands out call hook before a
// GENERATE reaches the fake. The fixture's own cleanup restores the seam.
func hookGenerate(hook func(slot pivgo.Slot)) {
	inner := openDevice
	openDevice = func(reader string) (device, error) {
		d, err := inner(reader)
		if err != nil {
			return nil, err
		}
		return &hookedDevice{fakeDevice: d.(*fakeDevice), onGenerate: hook}, nil
	}
}

// A reset under GENERATE, and the slot cannot be read afterwards: Generate
// ends with that error and sends no second GENERATE into a slot it knows
// nothing of (ruled 2026-12-07: never two GENERATE commands over a key this
// call made). The card that went away again is the same end. In both the
// one GENERATE the reset swallowed is the only one the card was sent.
func TestAResetThenAnUnreadableSlotSendsNoSecondGenerate(t *testing.T) {
	for name, after := range map[string]error{
		"the slot cannot be read": errors.New("command failed: smart card error 6f00: no precise diagnosis"),
		"the card went again":     errors.New("transmitting request: the smart card has been removed, so further communication is not possible"),
	} {
		t.Run(name, func(t *testing.T) {
			fx := newFixture(t)
			fx.dev.resetAfterGenerate = true // the card made the key; the answer was lost
			hookGenerate(func(pivgo.Slot) { fx.dev.failKeyInfo = after })
			c := open(t)
			defer c.Close()
			info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82})
			if err == nil || errors.Is(err, ErrCannotGenerate) || errors.Is(err, ErrManagementKey) || errors.Is(err, ErrOccupied) {
				t.Fatalf("%+v %v", info, err)
			}
			if info.Algorithm != AlgorithmUnknown || info.PublicKey != nil {
				t.Fatalf("a key's info came back with the error: %+v", info)
			}
			if fx.dev.generates != 1 {
				t.Fatalf("generates=%d: a GENERATE was sent into a slot that could not be read", fx.dev.generates)
			}
			if !fx.dev.slots[0x82].hasKey() {
				t.Fatal("the key the card made is gone")
			}
		})
	}
}

// A reset swallows the GENERATE, and when the card is read again the slot
// that was empty holds a certificate another program stored meanwhile.
// Without Overwrite the slot is occupied, and no GENERATE may be sent into
// it: the refusal decided before the reset is decided again after it (the
// token-app review of 2026-12-07, F2).
func TestAResetNeverLeadsToAGenerateIntoASlotFoundOccupied(t *testing.T) {
	fx := newFixture(t)
	fx.dev.resetBeforeGenerate = true
	first := true
	hookGenerate(func(slot pivgo.Slot) {
		if first {
			first = false
			fx.dev.slots[slot.Key] = &fakeSlot{cert: true}
		}
	})
	c := open(t)
	defer c.Close()
	info, err := c.Generate(fx.dev.mgmtKey, GenerateOptions{Slot: 0x82})
	var occ *OccupiedError
	if !errors.As(err, &occ) || !errors.Is(err, ErrOccupied) || info.Algorithm != AlgorithmUnknown {
		t.Fatalf("a slot found occupied after the reset: %+v, %v", info, err)
	}
	if !occ.Key.Certificate || occ.Key.Algorithm != AlgorithmUnknown {
		t.Fatalf("the refusal does not say what is there: %+v", occ.Key)
	}
	if fx.dev.generates != 0 || fx.dev.slots[0x82].hasKey() {
		t.Fatalf("generates=%d: a GENERATE went into a slot found occupied after the reset", fx.dev.generates)
	}
}
