package app

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// FORMAT Revision 3 at the app (2026-12-07), as the token-app review
// first wrote it: the plays the builders' tests leave out, and the properties of the tree that only the
// source can show. The fake cards stand in for the YubiKeys; nothing here
// opens a real one. None runs in parallel.

// The factory management key and a YubiKey pulled during its GENERATE, the
// key made: the card that comes back is read at the slot remembered, the
// key is taken with no second try of the factory key and no second
// GENERATE, and the act's good end raises the notice once: the memory keeps
// that the factory key was what made it.
func TestTheFactoryKeyAcrossAPullDuringGenerate(t *testing.T) {
	card := factoryCard()
	card.pullInGenerate = pullAfterMade
	h, _, digits := addVault(t, card)
	mark := h.beginAdd(digits)
	h.answerPIN("123456")
	w := h.rec.waitCeremony(t, StepWaitingForKey, false)
	if w.WillGenerate {
		t.Fatalf("the wait says a key will be made: %+v", w)
	}
	if h.factoryWarnings(mark) != 0 {
		t.Fatal("the notice was raised before the act ended")
	}
	card.setRemoved(false)
	h.answerPIN("123456") // the proof's
	st := h.addEnd()
	if st.Step != StepDone || !st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	if card.factoryTryCount() != 1 || card.generateCount() != 1 || card.keyCount() != 1 {
		t.Fatalf("%d tries, %d GENERATEs, %d keys", card.factoryTryCount(), card.generateCount(), card.keyCount())
	}
	for _, s := range h.ceremoniesSince(mark) {
		if s.Step == StepManagementKey {
			t.Fatalf("a management key was asked: %+v", s)
		}
	}
	if n := h.factoryWarnings(mark); n != 1 || !hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatalf("the notice was raised %d times", n)
	}
	h.noFactoryKeyAnywhere()
}

// A lock that lands while the factory key's GENERATE is on the card: the key
// is made and nothing says so afterwards. No notice is raised, by the act
// the lock ended or by the lock, and the next unlock, which adopts the key
// as it adopts any key generated on the card, raises none either.
func TestALockDuringTheFactoryGenerateRaisesNoNotice(t *testing.T) {
	card := factoryCard()
	reached, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	card.onGenerate = func() {
		if held.CompareAndSwap(false, true) {
			close(reached)
			<-release
		}
	}
	h, _, digits := addVault(t, card)
	mark := h.beginAdd(digits)
	h.answerPIN("123456")
	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("the generation was never reached")
	}
	h.c.Lock()
	close(release)
	h.noCeremony()
	h.settleLock()
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("the lock left made with %d serials", n)
	}
	if h.factoryWarnings(mark) != 0 || hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatal("the notice was raised by an act a lock ended")
	}
	h.unlockWithRecovery(digits)
	mark = h.beginAdd(digits)
	h.answerPIN("123456") // the proof's: the key is adopted
	if st := h.addEnd(); st.Step != StepDone || st.Generated {
		t.Fatalf("the next unlock's act: %+v", st)
	}
	if card.factoryTryCount() != 1 || card.generateCount() != 1 || card.keyCount() != 1 {
		t.Fatalf("%d tries, %d GENERATEs, %d keys", card.factoryTryCount(), card.generateCount(), card.keyCount())
	}
	if h.factoryWarnings(mark) != 0 || hasWarning(h.status(), CodeTokenFactoryKey) {
		t.Fatal("the notice was raised for a key the unlock adopted")
	}
}

// Cancel at the first PIN of a YubiKey a key would be made on, and a wrong
// PIN before it: the PIN asked again still says a key will be made, with
// the refusal's note; the cancel writes nothing, remembers nothing, and
// its last state says no key is about to be made.
func TestCancelAtThePINWritesNothing(t *testing.T) {
	card := foreign9dCard()
	h, _, digits := addVault(t, card)
	mark := h.beginAdd(digits)
	p := h.pinPrompt()
	if !p.WillGenerate {
		t.Fatalf("the PIN: %+v", p)
	}
	h.submit("pin", p, "000000")
	again := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Step == StepPIN && s.PromptID != "" && s.PromptID != p.PromptID
	}).(CeremonyState)
	if !again.WillGenerate || again.Error != CodeTokenPIN {
		t.Fatalf("the PIN asked again: %+v", again)
	}
	h.c.CancelUnlock()
	st := h.addEnd()
	if st.Step != StepFailed || st.Error != CodeCancelled || st.WillGenerate || st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	if n, _ := h.madeNow(); n != 0 || card.generateCount() != 0 || card.keyCount() != 0 {
		t.Fatalf("made %d, %d GENERATEs, %d keys", n, card.generateCount(), card.keyCount())
	}
	if in, over := card.generated(); len(in) != 0 || over != 0 {
		t.Fatalf("GENERATE reached %v, Overwrite %d", in, over)
	}
	for _, s := range h.ceremoniesSince(mark) {
		if s.Step == StepManagementKey {
			t.Fatalf("a management key was asked: %+v", s)
		}
	}
	if h.logged("000000") {
		t.Fatal("the log carries a PIN")
	}
}

// 3a, the slot remembered holding another key than the one this unlock made
// there (somebody replaced it between two acts): the memory speaks of
// nothing, so it is dropped and the rules that follow decide. An adoptable
// key there is adopted and not counted as made; nothing is generated over
// it, and the act never says the YubiKey keeps a key Enfold made.
func TestTheSlotRememberedHoldingAnotherKey(t *testing.T) {
	card := foreign9dCard()
	card.proofLies = true
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	if st := h.addEnd(); st.Error != CodeTokenProof || !st.Generated {
		t.Fatalf("the first try: %+v", st)
	}
	lyingProof(card, false)
	replaced := card.addKey(0x82, true) // another program's key now, generated on the card
	card.mu.Lock()
	card.verified = false
	card.mu.Unlock()
	mark := h.beginAdd(digits)
	h.answerPIN("123456")
	st := h.addEnd()
	if st.Step != StepDone || st.Generated {
		t.Fatalf("begun again: %+v", st)
	}
	if card.generateCount() != 1 || string(h.slotKey("Desk YubiKey")) != string(replaced) {
		t.Fatalf("%d GENERATEs; the key in 82 was not the one adopted", card.generateCount())
	}
	for _, s := range h.ceremoniesSince(mark) {
		if s.WillGenerate || s.Generated || s.Step == StepManagementKey {
			t.Fatalf("the act over a replaced key: %+v", s)
		}
	}
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("made lists %d serials", n)
	}
}

// An unlock whose YubiKey answers the agreement with something that is not
// 48 bytes ends as a key that did not open the vault (vault.auth), never as
// old firmware, and leaves the vault locked with the card released.
func TestABadAnswerAtAnUnlockDidNotOpenTheVault(t *testing.T) {
	card, pub := cardWithKey("123456")
	card.badAnswer = true
	cards := readerWith(card)
	h := newHarness(t, cards, pub)
	h.rec.reset()
	if e := h.c.BeginUnlock(MethodToken); e != nil {
		t.Fatal(e)
	}
	h.answerTokenUnlock("123456")
	st := h.rec.waitFor(t, EventVaultCeremony, func(x any) bool {
		s, ok := x.(CeremonyState)
		return ok && s.Kind == "unlock" && s.Step == StepFailed
	}).(CeremonyState)
	if st.Error != CodeAuth {
		t.Fatalf("the end: %+v", st)
	}
	h.c.CancelUnlock()
	h.noCeremony()
	if s := h.status().State; s != StateLocked {
		t.Fatalf("state %s", s)
	}
	card.mu.Lock()
	opened, closes, over := card.opened, card.closes, card.overClose
	card.mu.Unlock()
	if opened == 0 || closes != opened || over != 0 {
		t.Fatalf("the card: %d opens, %d closes, %d closes too many", opened, closes, over)
	}
	if h.logged("unsupported") {
		t.Fatal("a bad answer was logged as unsupported")
	}
}

// sourceRules is what one Go file breaks of three rules of the token
// (ruled 2026-12-07): no code sets Overwrite (the adapter alone passes the
// core's field through, and the core never sets it); the factory
// management key is named by internal/piv, the adapter and tools/pivtool
// alone; and the display-only digest is read by tools/pivtool alone, and
// filled by internal/piv. rel is the file's path from the module root, with
// slashes.
func sourceRules(fset *token.FileSet, f *ast.File, rel string) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.KeyValueExpr:
			if id, ok := x.Key.(*ast.Ident); ok && id.Name == "Overwrite" {
				sel, ok := x.Value.(*ast.SelectorExpr)
				if rel != "internal/app/pivcards/cards_windows.go" || !ok || sel.Sel.Name != "Overwrite" {
					out = append(out, fset.Position(x.Pos()).String()+": Overwrite is set")
				}
			}
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "Overwrite" {
					out = append(out, fset.Position(l.Pos()).String()+": Overwrite is assigned")
				}
			}
		case *ast.SelectorExpr:
			switch x.Sel.Name {
			case "DefaultManagementKey":
				if !slices.Contains([]string{"internal/piv/card.go", "internal/app/pivcards/cards_windows.go", "tools/pivtool/main.go"}, rel) {
					out = append(out, fset.Position(x.Pos()).String()+": the factory management key is named")
				}
			case "PublicKeySHA256":
				if !slices.Contains([]string{"internal/piv/card.go", "tools/pivtool/main.go"}, rel) {
					out = append(out, fset.Position(x.Pos()).String()+": the display-only digest is read")
				}
			}
		}
		return true
	})
	return out
}

// The source is the evidence for the three rules of sourceRules. It is
// read as Go syntax, so that a comment is never what trips it, and the check
// is first shown a file that breaks each rule, so that it cannot pass by
// reading nothing.
func TestTheSourceSetsNoOverwriteAndKeepsTheFactoryKeyAndTheDigestApart(t *testing.T) {
	const probe = `package probe

func f(card Card, o GenerateOptions, k KeyInfo) {
	card.Generate(nil, GenerateOptions{Slot: 0x9d, Overwrite: true})
	o.Overwrite = true
	_ = piv.DefaultManagementKey()
	_ = k.PublicKeySHA256
	// Overwrite: true, DefaultManagementKey and PublicKeySHA256 in a comment
}
`
	fset := token.NewFileSet()
	pf, err := parser.ParseFile(fset, "probe.go", probe, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	if got := sourceRules(fset, pf, "internal/app/keys.go"); len(got) != 4 {
		t.Fatalf("the probe: %d findings, want 4: %v", len(got), got)
	}
	// The adapter may pass the core's field through and name the factory
	// key; it may not set Overwrite itself, nor read the digest.
	if got := sourceRules(fset, pf, "internal/app/pivcards/cards_windows.go"); len(got) != 3 {
		t.Fatalf("the probe as the adapter: %d findings, want 3: %v", len(got), got)
	}

	root := filepath.Join("..", "..")
	files := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case "node_modules", ".git", "bin", "build", "dist", "go-tmp":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		files++
		for _, finding := range sourceRules(fset, f, filepath.ToSlash(rel)) {
			t.Error(finding)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 80 {
		t.Fatalf("only %d files read: the check is not reading the tree", files)
	}
}

// A lock that lands after the management key was read and before GENERATE
// is sent: the memory of 3a is written before GENERATE, under the mutex the
// lock holds, so it is refused, and nothing at all reaches the card (FORMAT
// Revision 3, Q3 step 6). A memory written after the GENERATE instead would
// make a key that no act of this unlock may take (the mutation review of
// 2026-12-07, m16a).
func TestALockBeforeTheGenerateSendsNothing(t *testing.T) {
	card := foreign9dCard()
	reached, release := make(chan struct{}), make(chan struct{})
	var held atomic.Bool
	card.onManagementKey = func() {
		if held.CompareAndSwap(false, true) {
			close(reached)
			<-release
		}
	}
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	select {
	case <-reached:
	case <-time.After(10 * time.Second):
		t.Fatal("the management key was never read")
	}
	h.c.Lock()
	close(release)
	h.noCeremony()
	h.settleLock()
	if slots, _ := card.generated(); len(slots) != 0 || card.generateCount() != 0 {
		t.Fatalf("a GENERATE reached the card after the lock: %v", slots)
	}
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("the lock left made with %d serials", n)
	}
}

// commitRoad is one of the three roads to the GENERATE of 3c: the
// management key behind the PIN, the factory one tried by the GENERATE
// itself, and the one typed as hex after the card refused the factory one.
// at is which pass of generateIn's commit point the test acts before: the
// typed road passes it twice, the factory try first.
type commitRoad struct {
	name  string
	card  func() *fakeCard
	at    int32
	typed bool
}

func commitRoads() []commitRoad {
	return []commitRoad{
		{"the PIN-protected key", foreign9dCard, 1, false},
		{"the factory key", factoryCard, 1, false},
		{"the typed key after a refused factory key", func() *fakeCard {
			card := newFakeCard("123456")
			card.addForeign(0x9d, "P-256")
			card.cardMgmt = mustHex(testHexKey) // changed from the factory one, stored nowhere
			return card
		}, 2, true},
	}
}

// drive answers what the road asks up to its GENERATE: the PIN, and on the
// typed road the management key's prompt.
func (r commitRoad) drive(h *harness) {
	h.t.Helper()
	h.answerPIN("123456")
	if r.typed {
		h.submit("mgmtkey", h.rec.waitCeremony(h.t, StepManagementKey, true), testHexKey)
	}
}

// A cancel or a lock that lands with the management key in hand and before
// the GENERATE's commit point (generateIn): nothing reaches the card, nothing
// is remembered, WillGenerate is clear, and the act ends as a cancelled act
// ends. The seam stands after every card call of the management key and
// before the hold that commits, the interval the test of the lock before the
// GENERATE above leaves out, and the user's own Cancel there is the hole
// the epoch alone did not see (the outside audit, 2026-12-07).
func TestACancelOrALockBeforeTheCommitSendsNothing(t *testing.T) {
	for _, r := range commitRoads() {
		for _, lock := range []bool{false, true} {
			name := r.name + ", a cancel"
			if lock {
				name = r.name + ", a lock"
			}
			t.Run(name, func(t *testing.T) {
				card := r.card()
				h, _, digits := addVault(t, card)
				var passes atomic.Int32
				h.c.seams.committing = func() {
					if passes.Add(1) != r.at {
						return
					}
					if lock {
						h.c.Lock()
					} else {
						h.c.CancelUnlock()
					}
				}
				mark := h.beginAdd(digits)
				r.drive(h)
				if lock {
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
				wantTries := 0
				if r.typed {
					wantTries = 1 // the refused try, before the prompt
				}
				if card.factoryTryCount() != wantTries {
					t.Fatalf("the factory key was tried %d times", card.factoryTryCount())
				}
				if n, _ := h.madeNow(); n != 0 {
					t.Fatalf("made lists %d serials", n)
				}
				if !h.logged("came before the key was made: nothing is made") {
					t.Fatal("the refusal at the commit point is not in the log")
				}
				if h.logged(testHexKey) {
					t.Fatal("the log carries the typed management key")
				}
			})
		}
	}
}

// A cancel or a lock that lands after the commit point, while the GENERATE
// is on the card (the seam inside the fake's Generate, the key made): it
// came during the GENERATE, and ends as one does. Exactly one GENERATE
// reached the card, and nothing more is asked of it: no agreement, so no
// touch is left pending for nobody (ruled 2026-12-10; it was the proof's
// agreement, begun after the cancel and left as the pending touch). A
// cancel keeps the memory, so the act begun again reads the slot rather
// than make a second key; a lock forgets it, and the next unlock adopts the
// key under ruling 3 a with nothing asked of the card's management key.
func TestACancelOrALockAfterTheCommitIsDuringTheGenerate(t *testing.T) {
	for _, r := range commitRoads() {
		for _, lock := range []bool{false, true} {
			name := r.name + ", a cancel"
			if lock {
				name = r.name + ", a lock"
			}
			t.Run(name, func(t *testing.T) {
				card := r.card()
				h, _, digits := addVault(t, card)
				var once atomic.Bool
				card.onGenerate = func() {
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
						t.Fatalf("the cancel during the GENERATE left made with %d serials", n)
					}
				}
				if in, over := card.generated(); !slices.Equal(in, []Slot{0x82}) || over != 0 || card.keyCount() != 1 {
					t.Fatalf("GENERATE reached %v, Overwrite %d, %d keys", in, over, card.keyCount())
				}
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
				st := h.addEnd()
				if st.Step != StepDone {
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

// 3a, the slot remembered with no public half yet (a pull during GENERATE,
// before the card made anything) and found, when the YubiKey is back,
// holding a certificate and no key (another program's): nothing of this
// unlock's making is there, so the memory is dropped as for an empty slot,
// and the key is made in the next empty slot. The act never ends at
// token.cannot_make, and says a key was made only of the one it made (the
// re-review of FORMAT Revision 3, 2026-12-07, N2).
func TestTheSlotRememberedHoldingACertificateAlone(t *testing.T) {
	card := foreign9dCard()
	card.pullInGenerate = pullBeforeMade
	h, _, digits := addVault(t, card)
	h.beginAdd(digits)
	h.answerPIN("123456")
	h.rec.waitCeremony(t, StepWaitingForKey, false)
	if n, _ := h.madeNow(); n != 1 {
		t.Fatalf("the slot written to is not remembered across the pull: %d", n)
	}
	card.addCertOnly(0x82)
	card.setRemoved(false)
	h.answerPIN("123456") // the management key's; the proof finds it verified
	st := h.addEnd()
	if st.Step != StepDone || !st.Generated {
		t.Fatalf("the end: %+v", st)
	}
	if in, over := card.generated(); !slices.Equal(in, []Slot{0x83}) || over != 0 {
		t.Fatalf("GENERATE reached %v, Overwrite %d", in, over)
	}
	if string(h.slotKey("Desk YubiKey")) != string(card.pubIn(0x83)) {
		t.Fatal("the key enrolled is not 83's")
	}
	if !h.logged("holds a certificate and no key: nothing was made there") {
		t.Fatal("the forgotten slot is not in the log")
	}
	if n, _ := h.madeNow(); n != 0 {
		t.Fatalf("made lists %d serials after the commit", n)
	}
}

// decodeHexInto leaves nothing of the typed management key in its buffer
// on any error, whatever it had decoded before it met the error, and
// decodeHexKey answers nil then; a key of the right length decodes whole
// (the outside audit, 2026-12-07). The text of the key is never in the
// error.
func TestDecodingAManagementKeyLeavesNothingOnAnError(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       int // bytes; 0 for an error
	}{
		{"24 bytes", testHexKey, 24},
		{"16 bytes, upper case, spaced", "01 02 03 04 05 06 07 08 09 0A 0B 0C 0D 0E 0F 10", 16},
		{"32 bytes", strings.Repeat("ab", 32), 32},
		{"not hex at the end", testHexKey + "zz", 0},
		{"an odd digit", testHexKey + "1", 0},
		{"too short", strings.Repeat("ab", 20), 0},
		{"too long", strings.Repeat("ab", 33), 0},
		{"far too long", strings.Repeat("cd", 200), 0},
		{"empty", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			buf := make([]byte, maxManagementKey)
			n, err := decodeHexInto(buf, c.text)
			if c.want == 0 {
				if err == nil {
					t.Fatalf("accepted: %d bytes", n)
				}
				if n != 0 || !slices.Equal(buf, make([]byte, maxManagementKey)) {
					t.Fatalf("the buffer keeps %x after the error", buf)
				}
				if c.text != "" && strings.Contains(err.Error(), c.text) {
					t.Fatal("the error carries the text")
				}
				if k, err := decodeHexKey(c.text); err == nil || k != nil {
					t.Fatalf("decodeHexKey answered %x, %v", k, err)
				}
				return
			}
			if err != nil || n != c.want {
				t.Fatalf("%d bytes, %v", n, err)
			}
			want := mustHex(strings.ReplaceAll(strings.ToLower(c.text), " ", ""))
			if !slices.Equal(buf[:n], want) || !slices.Equal(buf[n:], make([]byte, maxManagementKey-n)) {
				t.Fatalf("decoded %x", buf)
			}
			k, err := decodeHexKey(c.text)
			if err != nil || !slices.Equal(k, want) {
				t.Fatalf("decodeHexKey answered %x, %v", k, err)
			}
		})
	}
}

// Every caller of decodeHexKey zeroes what it returned on every way out: the
// variable it is assigned to is zeroed by kdf.Zero in a defer of the same
// function. Read from the source, as Go syntax.
func TestEveryDecodedManagementKeyIsZeroed(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			var assigned []string
			zeroed := map[string]bool{}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					for _, rhs := range x.Rhs {
						if call, ok := rhs.(*ast.CallExpr); ok {
							if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "decodeHexKey" {
								calls++
								if lhs, ok := x.Lhs[0].(*ast.Ident); ok {
									assigned = append(assigned, lhs.Name)
								} else {
									t.Errorf("%s: decodeHexKey's result is not kept in a variable", fset.Position(x.Pos()))
								}
							}
						}
					}
				case *ast.DeferStmt:
					ast.Inspect(x.Call, func(m ast.Node) bool {
						call, ok := m.(*ast.CallExpr)
						if !ok || len(call.Args) != 1 {
							return true
						}
						sel, ok := call.Fun.(*ast.SelectorExpr)
						if !ok || sel.Sel.Name != "Zero" {
							return true
						}
						if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "kdf" {
							if arg, ok := call.Args[0].(*ast.Ident); ok {
								zeroed[arg.Name] = true
							}
						}
						return true
					})
				}
				return true
			})
			for _, name := range assigned {
				if !zeroed[name] {
					t.Errorf("%s: %s takes decodeHexKey's result and no defer zeroes it", path, fn.Name.Name)
				}
			}
		}
	}
	if calls == 0 {
		t.Fatal("no call of decodeHexKey found: the check is not reading the tree")
	}
}
