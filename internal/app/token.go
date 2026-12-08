package app

import (
	"errors"
	"fmt"

	"github.com/dreamxwarden01/enfold/internal/keystore"
)

// The token surface the core drives, declared app-side so that the core
// compiles and is tested everywhere and only one windows-tagged adapter
// imports internal/piv (APP.md §10). The names mirror internal/piv; the
// adapter is a straight translation.

// Cards enumerates readers and opens one.
type Cards interface {
	Readers() ([]string, error)
	Open(reader string) (Card, error)
}

// Card is one open, exclusively held token.
type Card interface {
	Serial() uint32
	// PINState: retries and whether the card is verified; no retry consumed.
	PINState() (PINStatus, error)
	// VerifyPIN sends one VERIFY — the PIN alone, no touch — so that the
	// ceremony knows a wrong PIN before anything else moves (APP.md §2.2
	// Probing). A right PIN stands for the agreement that follows, which
	// then sends none; a wrong one costs a retry and answers
	// *TokenPINError, a card with none left ErrTokenPINBlocked. No second
	// attempt inside: the ceremony asks again.
	VerifyPIN(pin string) (PINStatus, error)
	// Keys lists every allowlisted slot holding a key; no PIN, no touch.
	Keys() ([]KeyInfo, error)
	Inspect(slot Slot) (KeyInfo, error)
	FirstEmptySlot() (Slot, error)
	// DeletesKeys: the card's firmware can delete one key from a slot
	// (YubiKey 5.7 or later), which Yubico Authenticator offers; read when
	// the card was opened, with no PIN. Enfold itself never deletes a key:
	// the fact only chooses which words a full card is refused with
	// (Amendment A of FORMAT Revision 3, ruled 2026-12-07).
	DeletesKeys() bool
	ProtectedManagementKey(pin string) ([]byte, error)
	Generate(mgmtKey []byte, o GenerateOptions) (KeyInfo, error)
	// GenerateWithFactoryKey is Generate with the factory management key,
	// which only the adapter names (the core does not import internal/piv,
	// and the key reaches no log line, no error and no bound call). The
	// call is the try: a YubiKey has no way to test a management key alone,
	// and a refused key (ErrTokenManagementKey) has written nothing (FORMAT
	// Revision 3, the owner's ruling 5 a of 2026-12-07).
	GenerateWithFactoryKey(o GenerateOptions) (KeyInfo, error)
	// Token binds the slot holding pub to a Prompter; the result is what the
	// keystore's HardwareCredential takes.
	Token(pub []byte, p Prompter) (keystore.Token, error)
	// Close releases and resets the card; ErrTokenResetFailed when the reset
	// could not be done and the card is still verified.
	Close() error
}

// PINStatus mirrors piv.PINStatus.
type PINStatus struct {
	Verified     bool `json:"verified"`
	Retries      int  `json:"retries"`
	RetriesKnown bool `json:"retriesKnown"`
}

// Blocked: no retries remain.
func (s PINStatus) Blocked() bool { return s.RetriesKnown && s.Retries == 0 }

// Slot is a PIV key slot number; only 9d and 82–95 are valid.
type Slot uint8

func (s Slot) String() string { return fmt.Sprintf("%02x", uint8(s)) }

// KeyInfo describes what a slot holds, as the core needs it.
type KeyInfo struct {
	Slot Slot
	// PublicKey is the 97-byte uncompressed point of a P-384 key, the one
	// curve of the hardware slot (FORMAT R42); nil for every other key, a
	// P-256 key included, so that such a key never matches a slot.
	PublicKey []byte
	// Usable: the key may unlock (piv.KeyInfo.Usable): P-384, touch always,
	// PIN once or always.
	Usable bool
	// Adoptable: Usable, and generated on the YubiKey by its own report
	// (piv.KeyInfo.Adoptable). Only such a key is taken for a new unlock
	// method without being made by this unlock (FORMAT Revision 3, the
	// owner's ruling 3 a of 2026-12-07): an imported key may be known to
	// somebody else.
	Adoptable   bool
	WhyNot      string
	Certificate bool
	Algorithm   string
	PINPolicy   string
	TouchPolicy string
}

// GenerateOptions mirrors piv.GenerateOptions with the PIN policy fixed to
// once (the design's policy, DESIGN §3).
type GenerateOptions struct {
	Slot      Slot
	Overwrite bool
}

// Prompter is the ceremony's side of the token: the PIN with its status,
// and the touch cue.
type Prompter interface {
	PIN(status PINStatus) (string, error)
	Touch(req TouchRequest)
}

// TouchRequest numbers the operation about to wait for a touch.
type TouchRequest struct {
	N        int
	PINAsked bool
}

// TokenPINError: wrong PIN, with the retries left.
type TokenPINError struct {
	Retries int
}

func (e *TokenPINError) Error() string { return fmt.Sprintf("token: wrong PIN (%d left)", e.Retries) }

// TokenOccupiedError: the slot holds something and Overwrite was not given.
type TokenOccupiedError struct {
	Slot Slot
	Key  KeyInfo
}

func (e *TokenOccupiedError) Error() string { return "token: slot " + e.Slot.String() + " occupied" }

// Sentinels the adapter wraps piv's into. The core never imports piv.
var (
	ErrTokenNoService      = errors.New("token: smart card service not running")
	ErrTokenNoReader       = errors.New("token: no reader")
	ErrTokenReset          = errors.New("token: the card was reset under the connection")
	ErrTokenNoCard         = errors.New("token: no card, or the card went away")
	ErrTokenBusy           = errors.New("token: in use by another program")
	ErrTokenNoPIV          = errors.New("token: no PIV application")
	ErrTokenUnsupported    = errors.New("token: not supported")
	ErrTokenNoKey          = errors.New("token: holds none of this vault's keys")
	ErrTokenNotUsable      = errors.New("token: key not usable")
	ErrTokenPINBlocked     = errors.New("token: PIN blocked")
	ErrTokenPINRequired    = errors.New("token: PIN wanted again")
	ErrTokenTouch          = errors.New("token: not touched in time")
	ErrTokenTooMany        = errors.New("token: operation limit for this handle")
	ErrTokenResetFailed    = errors.New("token: released but still verified")
	ErrTokenFull           = errors.New("token: no empty slot")
	ErrTokenNoProtectedKey = errors.New("token: no PIN-protected management key")
	ErrTokenManagementKey  = errors.New("token: management key refused")
	ErrTokenCancelled      = errors.New("token: cancelled")
	ErrTokenClosed         = errors.New("token: closed")
	// ErrTokenCannotMake: the card refused GENERATE itself, after the
	// management key was accepted (piv.ErrCannotGenerate): nothing was made.
	ErrTokenCannotMake = errors.New("token: the card cannot make the key")
	// ErrTokenGeneratedUnusable: a key was made and reads back as one Enfold
	// may not adopt (piv.ErrGeneratedUnusable). Generate returns the key's
	// KeyInfo beside it: the key stays in its slot.
	ErrTokenGeneratedUnusable = errors.New("token: the key made reads back as one Enfold may not use")
	// ErrTokenBadAnswer: the card answered a key agreement with something
	// other than 48 bytes (piv.ErrBadAnswer, FORMAT R5).
	ErrTokenBadAnswer = errors.New("token: the key agreement's answer is not 48 bytes")
)
