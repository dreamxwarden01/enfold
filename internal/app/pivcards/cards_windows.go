//go:build windows

// Package pivcards adapts internal/piv to the app core's token interfaces.
// It is the only importer of internal/piv (APP.md §10): everything the
// core needs is translated here, error by error, so the core stays
// buildable and testable on every platform.
package pivcards

import (
	"errors"
	"fmt"

	"github.com/dreamxwarden01/enfold/internal/app"
	"github.com/dreamxwarden01/enfold/internal/keystore"
	"github.com/dreamxwarden01/enfold/internal/piv"
)

type cards struct{}

// New returns the hardware token source.
func New() app.Cards { return cards{} }

func (cards) Readers() ([]string, error) {
	r, err := piv.Readers()
	return r, wrap(err)
}

func (cards) Open(reader string) (app.Card, error) {
	c, err := piv.Open(reader)
	if err != nil {
		return nil, wrap(err)
	}
	return &card{c: c}, nil
}

type card struct {
	c *piv.Card
}

func (k *card) Serial() uint32 { return k.c.Serial() }

func (k *card) PINState() (app.PINStatus, error) {
	st, err := k.c.PINState()
	return app.PINStatus{Verified: st.Verified, Retries: st.Retries, RetriesKnown: st.RetriesKnown}, wrap(err)
}

func (k *card) VerifyPIN(pin string) (app.PINStatus, error) {
	st, err := k.c.VerifyPIN(pin)
	return app.PINStatus{Verified: st.Verified, Retries: st.Retries, RetriesKnown: st.RetriesKnown}, wrap(err)
}

func (k *card) Keys() ([]app.KeyInfo, error) {
	keys, err := k.c.Keys()
	if err != nil {
		return nil, wrap(err)
	}
	out := make([]app.KeyInfo, 0, len(keys))
	for _, ki := range keys {
		out = append(out, info(ki))
	}
	return out, nil
}

func info(ki piv.KeyInfo) app.KeyInfo {
	return app.KeyInfo{
		Slot: app.Slot(ki.Slot), PublicKey: ki.PublicKey, Usable: ki.Usable(), Adoptable: ki.Adoptable(), WhyNot: ki.WhyNotUsable(),
		Certificate: ki.Certificate, Algorithm: ki.Algorithm.String(), PINPolicy: ki.PINPolicy.String(), TouchPolicy: ki.TouchPolicy.String(),
	}
}

func (k *card) Inspect(slot app.Slot) (app.KeyInfo, error) {
	ki, err := k.c.Inspect(piv.Slot(slot))
	if err != nil {
		return app.KeyInfo{}, wrap(err)
	}
	return info(ki), nil
}

func (k *card) FirstEmptySlot() (app.Slot, error) {
	s, err := k.c.FirstEmptySlot()
	return app.Slot(s), wrap(err)
}

// DeletesKeys is the firmware's answer, read when the card was opened (no
// PIN): YubiKey 5.7 or later can delete one key from a slot (Amendment A of
// FORMAT Revision 3). Nothing here deletes anything.
func (k *card) DeletesKeys() bool { return k.c.Version().DeletesKeys() }

func (k *card) ProtectedManagementKey(pin string) ([]byte, error) {
	b, err := k.c.ProtectedManagementKey(pin)
	return b, wrap(err)
}

func (k *card) Generate(mgmtKey []byte, o app.GenerateOptions) (app.KeyInfo, error) {
	ki, err := k.c.Generate(mgmtKey, piv.GenerateOptions{Slot: piv.Slot(o.Slot), PINPolicy: piv.PINPolicyOnce, Overwrite: o.Overwrite})
	if errors.Is(err, piv.ErrGeneratedUnusable) {
		// The key was made and stays in its slot: its info goes on with the
		// error, so that the core remembers it (FORMAT Revision 3, Q3 step 6).
		return info(ki), wrap(err)
	}
	if err != nil {
		return app.KeyInfo{}, wrap(err)
	}
	return info(ki), nil
}

// GenerateWithFactoryKey is Generate with the factory management key, the
// one place it is named outside internal/piv (FORMAT Revision 3, the owner's
// ruling 5 a of 2026-12-07). The copy is cleared when the call returns, as
// the core clears a typed key.
func (k *card) GenerateWithFactoryKey(o app.GenerateOptions) (app.KeyInfo, error) {
	key := piv.DefaultManagementKey()
	defer clear(key)
	return k.Generate(key, o)
}

func (k *card) Token(pub []byte, p app.Prompter) (keystore.Token, error) {
	t, err := k.c.Token(pub, &prompter{p: p})
	if err != nil {
		return nil, wrap(err)
	}
	return &token{t: t}, nil
}

func (k *card) Close() error { return wrap(k.c.Close()) }

// Fallback is why the release went the long way, or nil (DESIGN.md §11
// trap 27); the core logs it.
func (k *card) Fallback() error { return k.c.Fallback() }

// token wraps the piv Token so that its errors are the core's.
type token struct {
	t *piv.Token
}

func (t *token) PublicKey() []byte { return t.t.PublicKey() }

func (t *token) ECDH(epk []byte) ([]byte, error) {
	h, err := t.t.ECDH(epk)
	return h, wrap(err)
}

// prompter adapts the core's Prompter to piv's.
type prompter struct {
	p app.Prompter
}

func (p *prompter) PIN(st piv.PINStatus) (string, error) {
	return p.p.PIN(app.PINStatus{Verified: st.Verified, Retries: st.Retries, RetriesKnown: st.RetriesKnown})
}

func (p *prompter) Touch(req piv.TouchRequest) {
	p.p.Touch(app.TouchRequest{N: req.N, PINAsked: req.PINAsked})
}

// wrap translates piv's errors into the core's sentinels, keeping the
// original — and whatever it wraps, such as the core's own error that a
// prompter answered with — in the chain.
func wrap(err error) error {
	if err == nil {
		return nil
	}
	var pe *piv.PINError
	if errors.As(err, &pe) {
		return &app.TokenPINError{Retries: pe.Retries}
	}
	var oe *piv.OccupiedError
	if errors.As(err, &oe) {
		return &app.TokenOccupiedError{Slot: app.Slot(oe.Key.Slot), Key: info(oe.Key)}
	}
	for _, m := range table {
		if errors.Is(err, m.from) {
			return fmt.Errorf("%w: %w", m.to, err)
		}
	}
	return err
}

var table = []struct {
	from, to error
}{
	{piv.ErrNoService, app.ErrTokenNoService},
	{piv.ErrNoReader, app.ErrTokenNoReader},
	{piv.ErrNoCard, app.ErrTokenNoCard},
	{piv.ErrCardReset, app.ErrTokenReset},
	{piv.ErrBusy, app.ErrTokenBusy},
	{piv.ErrInUse, app.ErrTokenBusy},
	{piv.ErrNoPIVApplet, app.ErrTokenNoPIV},
	{piv.ErrUnsupported, app.ErrTokenUnsupported},
	{piv.ErrClosed, app.ErrTokenClosed},
	{piv.ErrNoKey, app.ErrTokenNoKey},
	{piv.ErrNotUsable, app.ErrTokenNotUsable},
	{piv.ErrPINBlocked, app.ErrTokenPINBlocked},
	{piv.ErrPINRequired, app.ErrTokenPINRequired},
	{piv.ErrTouch, app.ErrTokenTouch},
	{piv.ErrTooManyOperations, app.ErrTokenTooMany},
	{piv.ErrResetFailed, app.ErrTokenResetFailed},
	{piv.ErrFull, app.ErrTokenFull},
	{piv.ErrNoProtectedKey, app.ErrTokenNoProtectedKey},
	{piv.ErrManagementKey, app.ErrTokenManagementKey},
	{piv.ErrCancelled, app.ErrTokenCancelled},
	{piv.ErrCannotGenerate, app.ErrTokenCannotMake},
	{piv.ErrGeneratedUnusable, app.ErrTokenGeneratedUnusable},
	{piv.ErrBadAnswer, app.ErrTokenBadAnswer},
	{piv.ErrEmpty, app.ErrTokenNoKey},
	// piv.ErrParams (an argument piv refuses before anything reaches the
	// card: a PIN empty or over 8 bytes, a key not on P-384, a management
	// key of the wrong length) and piv.ErrForbiddenSlot (a slot outside
	// 9d and 82 to 95) have no row: each is a programming error of the
	// core, never the user's to fix, so it passes through as it is and the
	// core's classify ends it as its internal failure, which the ceremony
	// logs with its cause (ruled 2026-12-10). Mapped to ErrTokenUnsupported
	// they were worded as firmware too old. piv.ErrUnsupported stays
	// mapped (above), a YubiKey older than 5.3 included. The page keeps
	// every PIN the card would refuse from being sent (frontend
	// lib/validate.ts secretProblem).
}
