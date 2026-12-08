package keystore

import (
	"bytes"
	"crypto/ecdh"
	"crypto/mlkem"
	"crypto/rand"
	"errors"
	"fmt"
	"io"

	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// Token is a P-384 key held elsewhere — a YubiKey's PIV slot — seen through
// the one operation the hardware slot needs (FORMAT Revision 3, R42: a
// slot_type 1 record is on P-384 whatever its key_source). The PIV layer
// implements it; tests use a software key.
type Token interface {
	// PublicKey is the token's key in uncompressed X9.62 form (97 bytes). It
	// is what a slot record stores as slot_pubkey and what an unlock matches
	// on.
	PublicKey() []byte
	// ECDH returns the 48-byte big-endian X coordinate of the shared point
	// with epk, leading zero bytes kept (R5), for epk an uncompressed P-384
	// point (97 bytes) the caller has already validated. An answer of any
	// other length is refused by the keystore, never padded or trimmed. On a
	// token this is where the PIN and touch happen; the keystore calls it
	// once per unlock, from one goroutine, and passes its error through
	// unchanged. A Token may stop working once whoever made it closes the
	// connection behind it.
	ECDH(epk []byte) ([]byte, error)
}

// Credential is what Unlock takes: one of PasswordCredential,
// RecoveryCredential or HardwareCredential.
type Credential interface {
	credential()
}

// PasswordCredential opens a standalone password slot.
type PasswordCredential struct {
	Password string
}

// RecoveryCredential opens a recovery slot. Unlock takes it as a value or as
// a pointer: a value is copied into the Credential interface, where no
// caller can reach the copy to erase it, so a caller that erases the key
// after the unlock (the app's ceremony, for a key the user typed) hands in a
// pointer to storage it owns, which the keystore reads in place and never
// keeps (SCOPE.md: every secret buffer the application owns is zeroed
// best-effort).
type RecoveryCredential struct {
	Key kdf.RecoveryKey
}

// Erase zeroes the key.
func (c *RecoveryCredential) Erase() { kdf.Zero(c.Key[:]) }

// HardwareCredential opens the hardware slot enrolled for Token, with the
// vault's entangled password when the slot region header's entangle is 1
// (§6, §18.1). A password handed in while the switch is off is ignored, not
// refused: R4's "never inferred from length" is about the file, not about
// what a caller offers.
type HardwareCredential struct {
	Token    Token
	Password string
}

func (PasswordCredential) credential() {}
func (RecoveryCredential) credential() {}
func (HardwareCredential) credential() {}

// SlotSpec describes a slot to add: one of PasswordSlot, RecoverySlot or
// HardwareSlot.
type SlotSpec interface {
	spec()
}

// PasswordSlot is a standalone password slot (§3.1, slot_type 2).
type PasswordSlot struct {
	Password string
	Argon2   kdf.Argon2Params
	Label    string
}

// RecoverySlot is a recovery slot (§3.1, slot_type 3). The caller draws the
// key with kdf.NewRecoveryKey so that it can show the digits to the user.
type RecoverySlot struct {
	Key   kdf.RecoveryKey
	Label string
}

// HardwareSlot is a hardware slot (§3.1, slot_type 1) for the token whose
// public key this is; the token itself need not be present. It carries no
// password and no Argon2 parameters since Revision 2 (§18.1): an enrolled key
// inherits the vault's switch from the slot region header and is wrapped from
// the K_P the vault already keeps.
type HardwareSlot struct {
	PublicKey []byte
	Source    format.KeySource // 0 means KeySourceYubiKeyPIV
	Label     string
}

func (PasswordSlot) spec() {}
func (RecoverySlot) spec() {}
func (HardwareSlot) spec() {}

// SlotInfo describes a slot without revealing anything secret. Whether a
// hardware slot needs the vault password is not a slot fact since Revision 2:
// it is Keystore.Entangled (§6, §18.1).
type SlotInfo struct {
	RecipientID [16]byte
	Type        format.SlotType
	Label       string
	CreatedAt   int64
	// PublicKey is the token's key for a hardware slot, nil otherwise.
	PublicKey []byte
}

func infoOf(s *format.SlotRecord) SlotInfo {
	info := SlotInfo{
		RecipientID: s.RecipientID,
		Type:        s.Type,
		Label:       s.Label,
		CreatedAt:   s.CreatedAt,
	}
	if s.Type == format.SlotExternalECDH {
		info.PublicKey = bytes.Clone(s.SlotPubkey)
	}
	return info
}

// secrets is a slot's required-secret set (§6.4): the names of everything
// needed to open it, under the header hdr. While the vault is entangled every
// active hardware slot also needs the vault's password — the one name "pwd"
// for all of them, since there is one password. Slots of type 2 and 3 are
// never entangled, which is what keeps a recovery slot disjoint from every
// token.
func secrets(hdr format.SlotRegionHeader, s *format.SlotRecord) []string {
	switch s.Type {
	case format.SlotExternalECDH:
		set := []string{"token:" + string(s.SlotPubkey)}
		if hdr.Entangle {
			set = append(set, "pwd")
		}
		return set
	case format.SlotStandalonePassword:
		return []string{"password"}
	case format.SlotRecovery:
		return []string{"recovery:" + string(s.RecipientID[:])}
	}
	return nil
}

// freshSecrets is secrets for a stand-in whose identity is not known yet
// (checkSet): its token or its recovery key is its own, a name no record
// in a file can carry, since every other name is a prefix and a key. No
// region an act reaches today turns on it (a legal region already holds a
// disjoint pair, and where the header changes the active records left are
// recovery keys), but it keeps the check from reading a placeholder as a
// secret some record shares, which is the identity mistake of the switch
// audit's finding 3; it is not dead code.
func freshSecrets(hdr format.SlotRegionHeader, s *format.SlotRecord) []string {
	switch s.Type {
	case format.SlotExternalECDH:
		set := []string{"token?"}
		if hdr.Entangle {
			set = append(set, "pwd")
		}
		return set
	case format.SlotRecovery:
		return []string{"recovery?"}
	}
	return secrets(hdr, s)
}

func disjoint(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			if x == y {
				return false
			}
		}
	}
	return true
}

// checkInvariant applies §6.4 and DESIGN.md §5 to a proposed slot set: two
// active slots with disjoint secret sets must exist, and a standalone
// password slot may not coexist with a hardware slot. Its inputs are the
// records and the header, so every caller passes the header the commit would
// write: a 0→1 switch of entangle is evaluated over the sets the new value
// would make, before the header is written and before any slot is re-wrapped.
func checkInvariant(hdr format.SlotRegionHeader, slots []format.SlotRecord) error {
	return checkSet(hdr, slots, -1)
}

// checkSet is checkInvariant with slots[fresh] a stand-in whose identity is
// not known yet (fresh -1: none): a YubiKey's public key before the card
// has shown it, a password's or a recovery key's before the commit draws
// it. Its stand-in key is a placeholder for the encoding's size alone, so
// it takes no part in R34's comparison — a file holding a record with the
// placeholder's value must not refuse every other card — and its secret
// set is named so that no record shares it, as the real one's will not; the
// one name every standalone password shares stays. The policy and the
// disjointness are decided as for any record (the switch audit of
// 2026-11-07, second pass, finding 3). The identity itself is checked at
// the commit, with the real key, by checkInvariant.
func checkSet(hdr format.SlotRegionHeader, slots []format.SlotRecord, fresh int) error {
	var active []*format.SlotRecord
	var sets [][]string
	hardware, password := false, false
	for i := range slots {
		if slots[i].State != format.SlotActive {
			continue
		}
		active = append(active, &slots[i])
		set := secrets(hdr, &slots[i])
		if i == fresh {
			set = freshSecrets(hdr, &slots[i])
		}
		sets = append(sets, set)
		hardware = hardware || slots[i].Type == format.SlotExternalECDH
		password = password || slots[i].Type == format.SlotStandalonePassword
	}
	if hardware && password {
		return ErrPolicy
	}
	// R34: a token is enrolled once. The decoder refuses a region in which
	// two non-empty records share a slot_pubkey; this keeps Create and every
	// mutation from producing one. Every non-empty record counts, as in the
	// decoder — an empty one carries no key.
	seenPub := make(map[string]struct{}, len(slots))
	for i := range slots {
		if slots[i].State == format.SlotEmpty || i == fresh {
			continue
		}
		if _, dup := seenPub[string(slots[i].SlotPubkey)]; dup {
			return ErrDuplicate
		}
		seenPub[string(slots[i].SlotPubkey)] = struct{}{}
	}
	for i := range active {
		for j := i + 1; j < len(active); j++ {
			if disjoint(sets[i], sets[j]) {
				return nil
			}
		}
	}
	return ErrInvariant
}

// requireEntangleKey refuses a wrap that would need K_P and does not have it.
// Since Revision 2 no wrap can ask for a password (§8, "No rotation is
// deferred"): reaching one with the header's entangle 1 and no K_P is an
// internal invariant violation, never a prompt. That is what "no rotation is
// deferred" rests on.
func requireEntangleKey(hdr format.SlotRegionHeader, kp *[32]byte) error {
	if hdr.Entangle && kp == nil {
		return fmt.Errorf("%w: the vault is entangled and K_P is not held", ErrParams)
	}
	return nil
}

// newRecord builds a slot record for spec, wrapping vmk at generation gen
// into it. kp is the vault's K_P, nil while the header's entangle is 0; a
// hardware slot inherits the vault's switch and reads nothing about it from
// its own record (§18.1).
func newRecord(spec SlotSpec, vaultID [16]byte, kp *[32]byte, vmk [32]byte, gen uint64) (format.SlotRecord, error) {
	// A recovery slot is made by the half a replacement shares, which draws
	// its own recipient ID, and is then wrapped at once.
	if rs, ok := spec.(RecoverySlot); ok {
		s, err := recoveryRecord(rs.Key, rs.Label, vaultID)
		if err != nil {
			return s, err
		}
		return s, wrapHybrid(&s, kdf.HybridRecovery, vaultID, vmk, gen)
	}
	s := format.SlotRecord{State: format.SlotActive, CreatedAt: now()}
	if _, err := rand.Read(s.RecipientID[:]); err != nil {
		return s, err
	}
	switch sp := spec.(type) {
	case PasswordSlot:
		pw, err := kdf.NormalizePassword(sp.Password)
		if err != nil {
			return s, fmt.Errorf("%w: %v", ErrParams, err)
		}
		if err := sp.Argon2.Validate(); err != nil {
			return s, fmt.Errorf("%w: %v", ErrParams, err)
		}
		s.Type, s.Curve, s.Label = format.SlotStandalonePassword, format.CurveX25519, sp.Label
		s.Argon2M, s.Argon2T, s.Argon2P = sp.Argon2.MemKiB, sp.Argon2.Time, sp.Argon2.Threads
		if _, err := rand.Read(s.Salt[:]); err != nil {
			return s, err
		}
		if _, err := rand.Read(s.SlotSalt[:]); err != nil {
			return s, err
		}
		skX, dk, err := passwordKeys(&s, pw, vaultID)
		kdf.Zero(pw)
		if err != nil {
			return s, err
		}
		s.SlotPubkey, s.MLKEMEK = kdf.HybridPublic(skX, dk)
		return s, wrapHybrid(&s, kdf.HybridPassword, vaultID, vmk, gen)

	case HardwareSlot:
		// R42: a hardware record is on P-384, so the token's key must be a
		// P-384 point; a P-256 key, Revision 2's, is refused here, before
		// any derivation.
		if _, err := ecdh.P384().NewPublicKey(sp.PublicKey); err != nil {
			return s, fmt.Errorf("%w: token public key: %v", ErrParams, err)
		}
		s.Type, s.Curve, s.Label = format.SlotExternalECDH, format.CurveP384, sp.Label
		s.KeySource = sp.Source
		if s.KeySource == 0 {
			s.KeySource = format.KeySourceYubiKeyPIV
		}
		s.SlotPubkey = bytes.Clone(sp.PublicKey)
		// salt and argon2_m/t/p stay zero on a hardware slot (R13, R24): the
		// vault's are the slot region header's.
		return s, wrapHardware(&s, kp, vaultID, vmk, gen)
	}
	return s, fmt.Errorf("%w: unknown slot spec %T", ErrParams, spec)
}

// recipientIDs is where recoveryRecord draws a recovery slot's recipient ID:
// crypto/rand's reader, replaced only by a test whose reader returns a
// colliding prefix first, which is how PrepareRecovery's redraw is shown.
// Package-level, as now is: a test that sets it does not run in parallel.
var recipientIDs io.Reader = rand.Reader

// recoveryRecord is a recovery slot's record with nothing wrapped into it yet
// (§3.1, §6.3): its recipient ID and slot_salt drawn and its public keys
// derived from r. newRecord wraps the VMK into it at once; a replacement keeps
// it unwrapped until its rotation wraps the new VMK into it, so that no new
// recovery slot ever holds the retiring one (§8).
func recoveryRecord(r kdf.RecoveryKey, label string, vaultID [16]byte) (format.SlotRecord, error) {
	s := format.SlotRecord{State: format.SlotActive, CreatedAt: now()}
	if _, err := io.ReadFull(recipientIDs, s.RecipientID[:]); err != nil {
		return s, err
	}
	s.Type, s.Curve, s.Label = format.SlotRecovery, format.CurveX25519, label
	if _, err := rand.Read(s.SlotSalt[:]); err != nil {
		return s, err
	}
	skX, dk, err := recoveryKeys(&s, &r, vaultID)
	if err != nil {
		return s, err
	}
	s.SlotPubkey, s.MLKEMEK = kdf.HybridPublic(skX, dk)
	return s, nil
}

// passwordSlotIKM is kdf.PasswordSlotIKM behind a variable, as entangledKey
// is, so that a test counts a standalone password's Argon2id beside K_P's:
// a refusal that must come before any derivation is shown to (the switch
// audit of 2026-11-07, second pass, finding 5).
var passwordSlotIKM = kdf.PasswordSlotIKM

// passwordKeys derives a password slot's key pair from the password and the
// record's salts.
func passwordKeys(s *format.SlotRecord, pw []byte, vaultID [16]byte) (*ecdh.PrivateKey, *mlkem.DecapsulationKey1024, error) {
	p := kdf.Argon2Params{MemKiB: s.Argon2M, Time: s.Argon2T, Threads: s.Argon2P}
	ikm, err := passwordSlotIKM(pw, kdf.Salt(s.Salt), vaultID, s.RecipientID, p)
	if err != nil {
		return nil, nil, err
	}
	defer kdf.Zero(ikm)
	seedX, seedK, err := kdf.HybridSeeds(kdf.HybridPassword, ikm, kdf.SlotSalt(s.SlotSalt), vaultID, s.RecipientID)
	if err != nil {
		return nil, nil, err
	}
	defer kdf.Zero(seedX[:])
	defer kdf.Zero(seedK[:])
	skX, dk, err := kdf.HybridKeys(seedX, seedK)
	return skX, dk, err
}

// recoveryKeys derives a recovery slot's key pair from R and the record's
// slot_salt.
func recoveryKeys(s *format.SlotRecord, r *kdf.RecoveryKey, vaultID [16]byte) (*ecdh.PrivateKey, *mlkem.DecapsulationKey1024, error) {
	seedX, seedK, err := kdf.HybridSeeds(kdf.HybridRecovery, r[:], kdf.SlotSalt(s.SlotSalt), vaultID, s.RecipientID)
	if err != nil {
		return nil, nil, err
	}
	defer kdf.Zero(seedX[:])
	defer kdf.Zero(seedK[:])
	skX, dk, err := kdf.HybridKeys(seedX, seedK)
	return skX, dk, err
}

// wrapHybrid wraps vmk into a software slot from its stored public halves
// (§3.1, "wrapping — offline"): fresh E and ML-KEM ciphertext, then the VMK
// under the slot's IK. The record is changed only once everything succeeded.
func wrapHybrid(s *format.SlotRecord, kind kdf.HybridKind, vaultID [16]byte, vmk [32]byte, gen uint64) error {
	pre, E, ct, err := kdf.HybridWrap(kind, s.SlotPubkey, s.MLKEMEK, vaultID, s.RecipientID)
	if err != nil {
		return err
	}
	defer kdf.Zero(pre[:])
	next := *s
	next.EPK, next.MLKEMCT = E, ct
	ik := kdf.DeriveIK(pre, vaultID, s.RecipientID)
	defer kdf.Zero(ik)
	if err := wrapVMK(&next, ik, vaultID, vmk, gen); err != nil {
		return err
	}
	*s = next
	return nil
}

// wrapHardware wraps vmk into a hardware slot from the token's public key:
// a fresh ephemeral P-384 pair, ECDH against slot_pubkey (48 bytes, R5), then
// the token-only or entangled derivation. kp is the vault's K_P, nil while
// the header's entangle is 0. No token need be present and no password
// typed, which is what makes enrolment, the switch and every rotation
// offline (§18.1). The record is changed only once everything succeeded, so
// a refused re-wrap leaves the slot exactly as it was (§8).
func wrapHardware(s *format.SlotRecord, kp *[32]byte, vaultID [16]byte, vmk [32]byte, gen uint64) error {
	pub, err := ecdh.P384().NewPublicKey(s.SlotPubkey)
	if err != nil {
		return corrupt("slot_pubkey: %v", err)
	}
	e, err := ecdh.P384().GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	h, err := e.ECDH(pub)
	if err != nil {
		return err
	}
	defer kdf.Zero(h)
	next := *s
	next.EPK = e.PublicKey().Bytes()
	pre, err := hardwarePre(&next, h, kp, vaultID)
	if err != nil {
		return err
	}
	defer kdf.Zero(pre[:])
	ik := kdf.DeriveIK(pre, vaultID, s.RecipientID)
	defer kdf.Zero(ik)
	if err := wrapVMK(&next, ik, vaultID, vmk, gen); err != nil {
		return err
	}
	*s = next
	return nil
}

// hardwarePre is the hardware slot's pre for the 48-byte shared secret h:
// HKDF(H, …"Enfold/v1/p384/token"…) while kp is nil, else HKDF(H ‖ K_P,
// …"Enfold/v1/p384/entangle"…) (§3.1, R3, R5). Both branches bind vault_id
// and the record's recipient_id in the info string, since Revision 3 H is
// never pre itself. Which branch is decided by the caller from the slot
// region header, never from the record: the record's own salt and Argon2
// fields are zero on a hardware slot since Revision 2 and are never read
// (R13, R24). An h of any other length than kdf.HardwareHSize is
// kdf.ErrKeySize.
func hardwarePre(s *format.SlotRecord, h []byte, kp *[32]byte, vaultID [16]byte) ([32]byte, error) {
	if kp == nil {
		return kdf.HardwarePreToken(h, vaultID, s.RecipientID)
	}
	return kdf.HardwarePreEntangled(h, *kp, vaultID, s.RecipientID)
}

// wrapVMK draws the record's wrap_nonce, computes the AAD over the record as
// it will be written (R14), and seals VMK ‖ generation.
func wrapVMK(s *format.SlotRecord, ik []byte, vaultID [16]byte, vmk [32]byte, gen uint64) error {
	if _, err := rand.Read(s.WrapNonce[:]); err != nil {
		return err
	}
	s.WrappedVMK = [format.WrappedVMKSize]byte{}
	aad, err := s.AAD(vaultID)
	if err != nil {
		return err
	}
	wrapped, err := kdf.WrapVMKWithNonce(ik, vmk, gen, s.WrapNonce, aad)
	if err != nil {
		return err
	}
	s.WrappedVMK = wrapped
	return nil
}

// unwrapVMK opens a record's wrapped VMK under ik.
func unwrapVMK(s *format.SlotRecord, ik []byte, vaultID [16]byte) ([32]byte, uint64, error) {
	aad, err := s.AAD(vaultID)
	if err != nil {
		return [32]byte{}, 0, err
	}
	vmk, gen, err := kdf.UnwrapVMK(ik, s.WrappedVMK, s.WrapNonce, aad)
	if err != nil {
		return [32]byte{}, 0, ErrAuth
	}
	return vmk, gen, nil
}

// openSlot derives a slot's IK from the credential and unwraps its VMK. A
// credential that does not fit the record is ErrNoSlot; one that fits but
// does not produce its key is ErrVerifier; a key that does not open the
// record is ErrAuth. kp is the vault's K_P, derived once per unlock from the
// header and the password before the slot loop (§3.1), nil while entangle is
// 0; nothing here reads a record for entanglement.
func openSlot(s *format.SlotRecord, c Credential, kp *[32]byte, vaultID [16]byte) ([32]byte, uint64, error) {
	var zero [32]byte
	switch cr := c.(type) {
	case PasswordCredential:
		if s.Type != format.SlotStandalonePassword {
			return zero, 0, ErrNoSlot
		}
		pw, err := kdf.NormalizePassword(cr.Password)
		if err != nil {
			return zero, 0, fmt.Errorf("%w: %v", ErrParams, err)
		}
		defer kdf.Zero(pw)
		skX, dk, err := passwordKeys(s, pw, vaultID)
		if err != nil {
			return zero, 0, err
		}
		return openHybrid(s, kdf.HybridPassword, skX, dk, vaultID)

	case RecoveryCredential:
		return openRecovery(s, &cr.Key, vaultID)

	case *RecoveryCredential:
		if cr == nil {
			return zero, 0, fmt.Errorf("%w: a nil recovery credential", ErrParams)
		}
		// Read in place, never copied: the caller's erase of it after the
		// unlock erases the only copy it handed in.
		return openRecovery(s, &cr.Key, vaultID)

	case HardwareCredential:
		if s.Type != format.SlotExternalECDH || cr.Token == nil || !bytes.Equal(s.SlotPubkey, cr.Token.PublicKey()) {
			return zero, 0, ErrNoSlot
		}
		// Trap 2: the epk comes from the file; validate it before it reaches
		// the token. format.SlotRecord.Validate did so on decode; do it here
		// too, so this function cannot be reached with an unvalidated point
		// (R42: check (3) runs again on epk immediately before the token).
		if _, err := ecdh.P384().NewPublicKey(s.EPK); err != nil {
			return zero, 0, corrupt("epk: %v", err)
		}
		h, err := cr.Token.ECDH(s.EPK)
		if err != nil {
			return zero, 0, err
		}
		defer kdf.Zero(h)
		pre, err := hardwarePre(s, h, kp, vaultID)
		if err != nil {
			return zero, 0, err
		}
		defer kdf.Zero(pre[:])
		ik := kdf.DeriveIK(pre, vaultID, s.RecipientID)
		defer kdf.Zero(ik)
		return unwrapVMK(s, ik, vaultID)
	}
	return zero, 0, fmt.Errorf("%w: unknown credential %T", ErrParams, c)
}

// openRecovery is openSlot for a recovery key, read through the pointer so
// that no copy of it is made on the way to the derivation.
func openRecovery(s *format.SlotRecord, r *kdf.RecoveryKey, vaultID [16]byte) ([32]byte, uint64, error) {
	if s.Type != format.SlotRecovery {
		return [32]byte{}, 0, ErrNoSlot
	}
	skX, dk, err := recoveryKeys(s, r, vaultID)
	if err != nil {
		return [32]byte{}, 0, err
	}
	return openHybrid(s, kdf.HybridRecovery, skX, dk, vaultID)
}

// openHybrid is the software-slot half of openSlot: the X25519 verifier
// (§6.3), then the hybrid unwrap and the VMK.
func openHybrid(s *format.SlotRecord, kind kdf.HybridKind, skX *ecdh.PrivateKey, dk *mlkem.DecapsulationKey1024, vaultID [16]byte) ([32]byte, uint64, error) {
	if !kdf.VerifyX25519(skX, s.SlotPubkey) {
		return [32]byte{}, 0, ErrVerifier
	}
	pre, err := kdf.HybridUnwrap(kind, skX, dk, s.EPK, s.MLKEMCT, vaultID, s.RecipientID)
	if err != nil {
		if errors.Is(err, kdf.ErrHybridInput) {
			return [32]byte{}, 0, corrupt("slot %x: %v", s.RecipientID, err)
		}
		return [32]byte{}, 0, err
	}
	defer kdf.Zero(pre[:])
	ik := kdf.DeriveIK(pre, vaultID, s.RecipientID)
	defer kdf.Zero(ik)
	return unwrapVMK(s, ik, vaultID)
}
