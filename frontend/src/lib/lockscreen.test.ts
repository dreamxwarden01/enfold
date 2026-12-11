import { describe, expect, it } from "vitest";
import { CeremonyStep } from "./api";
import type { CeremonyState } from "./api";
import { methodAfter, outcomeAfter, wordedForToken } from "./outcome";
import { samePath } from "./paths";
import { firstRunCard, retiredAt } from "./firstrun";
import type { VaultStatus } from "./api";
import { VaultState } from "./api";
import { FOUND_HOLD, NOT_PASSED, NO_HALVES, NO_PHASE, PAST, addKindFor, addOpensOn, anotherAsked, keptAfterCancel, twoHalves, blockedMeansOf, addKinds, choosesVaultPassword, enrolledAlready, mergesPassword, recoverySwitchAt, dialogFoot, derivingOf, dialogViewOf, dialogWay, discs, endsWithMore, explicitMethod, finishGreyed, halvesAfter, failedShown, green, holdBefore, insertLed, lastTry, lineKind, markAfter, markRoom, nothingChanged, offersRecoverySwitch, openLineAfter, padlockOpen, madeKeyShown, passedAfter, phaseAfter, phaseOf, pinLeads, provesFirst, retriesTone, shownAfter, typedProofLeads, viewOf, wayOf } from "./lockscreen";
import { ceremonyCopy, codeText } from "./strings";
import { NO_TRACK, track } from "./pinform";
import type { Tracked } from "./pinform";
import type { Mark, View, Way } from "./lockscreen";

function ev(kind: string, step: CeremonyStep, promptId = "", archives = 0, method = ""): CeremonyState {
  return { seq: 1, kind, method, step, promptId, choose: false, slotLabel: "", recoveryId: "", retries: 0, retriesKnown: false, verified: false, readerCount: 0, n: 0, pinAsked: false, error: "" as never, removeLabel: "", insertLabel: "", archives, rekey: false, backedUp: false, keepIndex: 0, keepCount: 0 };
}

describe("samePath", () => {
  it("compares like the core's samePath", () => {
    expect(samePath("C:/Users/me/AppData/Local/Enfold/vault.eks", "c:\\users\\me\\appdata\\local\\enfold\\vault.eks")).toBe(true);
    expect(samePath("C:\\data\\.\\vault.eks", "C:\\data\\\\vault.eks")).toBe(true);
    expect(samePath("C:\\data\\x\\..\\vault.eks", "C:\\data\\vault.eks\\")).toBe(true);
    expect(samePath("C:\\data\\vault.eks", "D:\\data\\vault.eks")).toBe(false);
    expect(samePath("", "C:\\data\\vault.eks")).toBe(false);
  });
});

describe("outcomeAfter", () => {
  it("keeps an import's outcome until a new ceremony opens, and clears it then", () => {
    let o = outcomeAfter(null, ev("import", CeremonyStep.StepWaitingForKey));
    o = outcomeAfter(o, ev("import", CeremonyStep.StepPassword, "p1"));
    o = outcomeAfter(o, ev("import", CeremonyStep.StepDone));
    expect(o).toEqual({ kind: "import", archives: 0 });
    o = outcomeAfter(o, ev("unlock", CeremonyStep.StepWaitingForKey));
    expect(o).toBeNull();
  });
  it("takes a verify's archive count and a create's reveal, not a recovery prompt", () => {
    expect(outcomeAfter(null, ev("verify", CeremonyStep.StepDone, "", 3))).toEqual({ kind: "verify", archives: 3 });
    expect(outcomeAfter(null, ev("create", CeremonyStep.StepRecovery))).toEqual({ kind: "create", archives: 0 });
    expect(outcomeAfter(null, ev("create", CeremonyStep.StepRecovery, "p2"))).toBeNull();
    expect(outcomeAfter(null, ev("enroll", CeremonyStep.StepDone))).toBeNull();
  });
  it("keeps nothing while the vault is unlocked, for every kind and whatever was kept (ruled 2026-12-10)", () => {
    const kept = { kind: "create", archives: 0 };
    for (const kind of ["create", "import", "verify"]) {
      for (const step of [CeremonyStep.StepDone, CeremonyStep.StepRecovery]) {
        expect(outcomeAfter(null, ev(kind, step, "", 2), true)).toBeNull();
        expect(outcomeAfter(kept, ev(kind, step, "", 2), true)).toBeNull();
        // Not unlocked, the same event is kept as before.
        expect(outcomeAfter(null, ev(kind, step, "", 2), false)).toEqual({ kind, archives: 2 });
      }
    }
    expect(outcomeAfter(kept, ev("enroll", CeremonyStep.StepDone), true)).toBeNull();
  });
});

describe("tokenWording", () => {
  it("keeps the method the core named for the rest of the ceremony, and forgets it at the next opening", () => {
    let m = methodAfter("", ev("unlock", CeremonyStep.StepWaitingForKey));
    expect(m).toBe("");
    m = methodAfter(m, ev("unlock", CeremonyStep.StepProbing, "", 0, "token"));
    expect(m).toBe("token");
    m = methodAfter(m, ev("unlock", CeremonyStep.StepPassword, "p1")); // no method on this event
    expect(m).toBe("token");
    m = methodAfter(m, ev("unlock", CeremonyStep.StepWaitingForKey)); // a new ceremony
    expect(m).toBe("");
    m = methodAfter(m, ev("unlock", CeremonyStep.StepPassword, "p2", 0, "password"));
    expect(m).toBe("password");
  });

  it("words the strip for the key through an entangled vault's password prompt", () => {
    // The silent breakage this replaces: with VaultStatus.Entangled on, a
    // token unlock reaches StepPassword before the touch, and the old rule
    // read that as "a secret was asked" and stopped describing the flow the
    // user is in.
    const c = ev("unlock", CeremonyStep.StepPassword, "p1", 0, "token");
    expect(wordedForToken(methodAfter("token", c), c)).toBe(true);
    const pin = ev("unlock", CeremonyStep.StepPIN, "p2", 0, "token");
    expect(wordedForToken("token", pin)).toBe(true);
  });

  it("never words a password or recovery way in, a check or a setup for the key", () => {
    expect(wordedForToken("password", ev("unlock", CeremonyStep.StepPassword, "p1", 0, "password"))).toBe(false);
    expect(wordedForToken("recovery", ev("unlock", CeremonyStep.StepRecovery, "p1", 0, "recovery"))).toBe(false);
    expect(wordedForToken("token", ev("verify", CeremonyStep.StepRecovery, "p1", 0, "token"))).toBe(false);
    expect(wordedForToken("token", ev("setup", CeremonyStep.StepRecovery, "p1", 0, "token"))).toBe(false);
  });

  it("falls back to the step until the core names a method, and to the key with no ceremony at all", () => {
    expect(wordedForToken("", ev("unlock", CeremonyStep.StepWaitingForKey))).toBe(true);
    expect(wordedForToken("", ev("unlock", CeremonyStep.StepPassword, "p1"))).toBe(false);
    expect(wordedForToken("", ev("unlock", CeremonyStep.StepRecovery, "p1"))).toBe(false);
    expect(wordedForToken("", null)).toBe(true);
  });
});

describe("firstRunCard", () => {
  const st = (over: Partial<VaultStatus>): VaultStatus => ({ state: VaultState.StateNone, missingPath: "", damaged: false, ...over }) as unknown as VaultStatus;
  it("offers a create only on first run, and a rebuild only over a file that is there and not a keystore", () => {
    expect(firstRunCard(null)).toBeNull();
    expect(firstRunCard(st({ state: VaultState.StateLocked }))).toBeNull();
    expect(firstRunCard(st({ state: VaultState.StateBroken, missingPath: "C:\\v.eks", damaged: true }))).toBeNull();
    expect(firstRunCard(st({}))).toBe("fresh");
    expect(firstRunCard(st({ missingPath: "C:\\v.eks" }))).toBe("absent");
    expect(firstRunCard(st({ missingPath: "C:\\v.eks", damaged: true }))).toBe("damaged");
  });
});

// The stage (APP.md §6, ruled 2026-10-17): one panel changing in place.
describe("the stage's views", () => {
  const S = CeremonyStep;
  const at = (step: CeremonyStep, o: Partial<{ kind: string; error: string; promptId: string }> = {}) => ({ kind: "unlock", step, error: "", promptId: "", ...o });
  const run = (way: Way, c: ReturnType<typeof at> | null, running = true) => viewOf({ running, firstRun: false, way, c });

  it("rests when nothing runs, and at first run shows the first-run panel", () => {
    expect(viewOf({ running: false, firstRun: false, way: "", c: null })).toBe("rest");
    expect(viewOf({ running: false, firstRun: true, way: "", c: null })).toBe("firstrun");
    // A cancelled unlock is no failure to keep on the panel.
    expect(run("token", at(S.StepFailed, { error: "ceremony.cancelled" }), false)).toBe("rest");
  });
  it("draws the key art only for a YubiKey's way in, and holds for the others' first instant", () => {
    expect(run("token", at(S.StepWaitingForKey))).toBe("insert");
    expect(run("password", at(S.StepWaitingForKey))).toBe("hold");
    expect(run("recovery", at(S.StepWaitingForKey))).toBe("hold");
    expect(run("token", at(S.StepTwoKeys))).toBe("insert");
    expect(run("token", at(S.StepProbing))).toBe("insert");
    expect(run("token", at(S.StepNoMatch))).toBe("edge");
  });
  it("keeps the touch, the derivation, the release and Done of a YubiKey on one green view", () => {
    for (const s of [S.StepTouch, S.StepDeriving, S.StepReleasing, S.StepDone]) {
      expect(run("token", at(s))).toBe("touch");
      expect(green(run("token", at(s)))).toBe(true);
    }
    // A typed way in derives on the neutral panel.
    expect(run("password", at(S.StepDeriving))).toBe("opening");
    expect(run("recovery", at(S.StepDone))).toBe("done");
    expect(green(run("recovery", at(S.StepDone)))).toBe(false);
  });
  it("asks for secrets in the secret view and the recovery key in its cells", () => {
    expect(run("token", at(S.StepPIN, { promptId: "p" }))).toBe("secret");
    expect(run("password", at(S.StepPassword, { promptId: "p" }))).toBe("secret");
    expect(run("recovery", at(S.StepRecovery, { promptId: "r" }))).toBe("recovery");
    expect(run("", at(S.StepRecovery, { kind: "create" }))).toBe("wait");
    expect(run("token", at(S.StepBlocked))).toBe("blocked");
  });
  it("keeps an unlock's failure on the panel after the state went back to Locked", () => {
    expect(run("token", at(S.StepFailed, { error: "token.touch" }), false)).toBe("failed");
    expect(run("token", at(S.StepFailed, { error: "token.touch" }), true)).toBe("failed");
    // An import's failure is said on the rest panel, as a bar.
    expect(run("", at(S.StepFailed, { kind: "import", error: "vault.auth" }), false)).toBe("rest");
    expect(failedShown({ running: false, firstRun: false, way: "token", c: at(S.StepFailed, { error: "token.touch" }) })).toBe(true);
  });
  it("holds what is on the panel, and the found LED before the PIN", () => {
    expect(shownAfter("insert", "hold")).toBe("insert");
    expect(shownAfter(null, "hold")).toBe("wait");
    expect(shownAfter("rest", "secret")).toBe("secret");
    expect(holdBefore("insert", "secret")).toBe(FOUND_HOLD);
    expect(FOUND_HOLD).toBe(200);
    expect(holdBefore("insert", "failed")).toBe(0);
    expect(holdBefore("insert", "rest")).toBe(0);
    expect(holdBefore("insert", "insert")).toBe(0);
    expect(holdBefore("secret", "touch")).toBe(0);
  });
});

describe("the stage's mark", () => {
  type Card = "fresh" | "absent" | "damaged" | null;
  // The marks a sequence of panels stands under, from a stage that has
  // shown nothing yet: each the view shown, the first-run card, and the
  // kind of the ceremony on the stage ("" for none: a cancelled one is
  // gone the moment it says so).
  const marks = (seq: [View, Card, string][]): Mark[] => {
    let m: Mark = "stage";
    return seq.map(([v, card, kind]) => (m = markAfter(m, v, card, kind)));
  };
  const firstRunViews: View[] = ["insert", "edge", "secret", "recovery", "touch", "opening", "done", "failed", "blocked", "wait", "hold"];

  it("keeps the first run's 128 through a ceremony begun there, and through a cancel back", () => {
    // A create: the first-run panel held over the ceremony's opening
    // instant (the status no longer None, so no card), its YubiKey's wait,
    // the PIN, the last try, the touch, then a cancel.
    expect(marks([["firstrun", "fresh", ""], ["firstrun", null, "create"], ["insert", null, "create"], ["secret", null, "create"], ["secret", null, "create"], ["touch", null, "create"], ["firstrun", "fresh", ""]])).toEqual(
      ["first", "first", "first", "first", "first", "first", "first"],
    );
    // A restore's recovery key, refused and asked again, then a failure
    // said on the panel, back to the first run.
    expect(marks([["firstrun", "fresh", ""], ["recovery", null, "import"], ["recovery", null, "import"], ["opening", null, "import"], ["failed", null, "import"], ["firstrun", "fresh", "import"]])).toEqual(
      ["first", "first", "first", "first", "first", "first"],
    );
    // Every view of a create, a restore or a backup's test, Done among
    // them, and a view with no ceremony to read.
    for (const kind of ["create", "import", "verify", ""]) {
      for (const v of firstRunViews) expect(markAfter("first", v, null, kind)).toBe("first");
    }
  });
  it("takes the 96 once the stage next shows the rest view, a vault that now exists", () => {
    // A restore that lands the vault locked.
    expect(marks([["firstrun", "fresh", ""], ["recovery", null, "import"], ["opening", null, "import"], ["rest", null, "import"]])).toEqual(["first", "first", "first", "stage"]);
    // A create that did not open on its own, at rest.
    expect(marks([["firstrun", "fresh", ""], ["touch", null, "create"], ["opening", null, "create"], ["rest", null, "create"]])).toEqual(["first", "first", "first", "stage"]);
    // And an unlock from there runs under the 96.
    expect(marks([["firstrun", "fresh", ""], ["rest", null, "import"], ["insert", null, "unlock"], ["touch", null, "unlock"]])).toEqual(["first", "stage", "stage", "stage"]);
  });
  it("takes the 96 at an unlock's or a setup's step whatever came before, since only a vault that exists runs either", () => {
    // A restore's landing and the unlock begun at once, reaching the page
    // in one task: the rest view is never on the panel.
    expect(marks([["firstrun", "fresh", ""], ["recovery", null, "import"], ["opening", null, "import"], ["insert", null, "unlock"], ["secret", null, "unlock"], ["touch", null, "unlock"]])).toEqual(
      ["first", "first", "first", "stage", "stage", "stage"],
    );
    for (const v of firstRunViews) {
      expect(markAfter("first", v, null, "unlock")).toBe("stage");
      expect(markAfter("first", v, null, "setup")).toBe("stage");
    }
    // Never on the first-run panel, which an unlock's kind left over from
    // before does not turn: its card says which mark, and held over a
    // ceremony's opening instant, with no card, it keeps the one it had.
    expect(markAfter("stage", "firstrun", "fresh", "unlock")).toBe("first");
    expect(markAfter("first", "firstrun", null, "unlock")).toBe("first");
  });
  it("stands the 96 over an absent or a damaged vault and over a ceremony begun from either", () => {
    expect(marks([["firstrun", "absent", ""], ["firstrun", null, "create"], ["insert", null, "create"], ["touch", null, "create"], ["firstrun", "absent", ""]])).toEqual(
      ["stage", "stage", "stage", "stage", "stage"],
    );
    expect(marks([["firstrun", "damaged", ""], ["secret", null, "create"], ["firstrun", "damaged", "create"]])).toEqual(["stage", "stage", "stage"]);
    // A ceremony begun at the first run that ends at an absent vault's
    // card (a reopen that fails after an install, APP.md §2.1).
    expect(markAfter("first", "firstrun", "absent", "import")).toBe("stage");
  });
  it("runs an unlock begun at rest under the 96, and turns to the 128 when the first run comes", () => {
    expect(marks([["rest", null, ""], ["insert", null, "unlock"], ["secret", null, "unlock"], ["touch", null, "unlock"], ["failed", null, "unlock"], ["rest", null, "unlock"]])).toEqual(
      ["stage", "stage", "stage", "stage", "stage", "stage"],
    );
    expect(marks([["rest", null, ""], ["firstrun", "fresh", ""]])).toEqual(["stage", "first"]);
  });
  it("gives a page that joins a ceremony it did not see begin the 96", () => {
    expect(markAfter("stage", "touch", null, "create")).toBe("stage");
    expect(markAfter("stage", "firstrun", null, "create")).toBe("stage");
  });
});

// The room the mark keeps over the view shown (ruled 2026-12-10, the
// owner: "it is the overall position that is low"; it replaces
// 2026-11-02's 128 on the green of a ceremony begun at the first run): a
// green view stands under the 96's room, every grey view under its
// sequence's mark, and the mark is drawn only where the two agree.
describe("the mark's room over the green", () => {
  type Card = "fresh" | "absent" | "damaged" | null;
  const allViews: View[] = ["firstrun", "rest", "insert", "edge", "secret", "recovery", "touch", "opening", "done", "failed", "blocked", "swap", "confirm", "wait", "hold"];
  // Each step: the view, the first-run card, the ceremony's kind. Gives
  // the sequence's mark, the room laid out, and whether the mark is drawn.
  const walk = (seq: [View, Card, string][]) => {
    let m: Mark = "stage";
    return seq.map(([v, card, kind]) => {
      m = markAfter(m, v, card, kind);
      const room = markRoom(m, v);
      return [m, room, room === m] as const;
    });
  };

  it("is the 96's on every green view and the sequence's on every grey one, whatever the sequence", () => {
    for (const seq of ["first", "stage"] as Mark[]) {
      for (const v of allViews) expect(markRoom(seq, v), `${seq} ${v}`).toBe(green(v) ? "stage" : seq);
    }
    // Only the touch view paints the stage green: the touch, and the
    // derivation, the release and Done after it, which are that view.
    expect(allViews.filter(green)).toEqual(["touch"]);
  });

  it("stands a first-run create's touch under the 96's room, the 128 in one box on every grey step and never drawn at another size", () => {
    // The first card, the held opening, the YubiKey's wait, its PIN, the
    // touch, the derivation and Done on the green, then the recovery
    // key's wait on the grey before the app arrives.
    const steps: [View, Card, string][] = [
      ["firstrun", "fresh", ""], ["firstrun", null, "create"], ["hold", null, "create"], ["insert", null, "create"], ["secret", null, "create"],
      ["touch", null, "create"], ["touch", null, "create"], ["touch", null, "create"], ["wait", null, "create"],
    ];
    const w = walk(steps);
    expect(w.map(([m]) => m)).toEqual(Array(steps.length).fill("first"));
    expect(w.map(([, room]) => room)).toEqual(["first", "first", "first", "first", "first", "stage", "stage", "stage", "first"]);
    // Drawn on every grey step, at the 128; never on the green.
    expect(w.map(([, , drawn]) => drawn)).toEqual([true, true, true, true, true, false, false, false, true]);
    for (const [i, [m, room, drawn]] of w.entries()) if (drawn) expect(room, `step ${i}`).toBe("first");
    // A touch cancelled, or failed, back to the first run: the 128 again.
    expect(walk([["firstrun", "fresh", ""], ["touch", null, "create"], ["firstrun", "fresh", ""]]).map(([, room, drawn]) => [room, drawn])).toEqual([["first", true], ["stage", false], ["first", true]]);
  });

  it("stands a restore's and a backup's test's touch there too, and lands the restore at rest under the 96", () => {
    for (const kind of ["import", "verify"]) {
      const w = walk([["firstrun", "fresh", ""], ["recovery", null, kind], ["opening", null, kind], ["insert", null, kind], ["touch", null, kind], ["rest", null, kind]]);
      expect(w.map(([, room]) => room), kind).toEqual(["first", "first", "first", "first", "stage", "stage"]);
      expect(w.map(([, , drawn]) => drawn), kind).toEqual([true, true, true, true, false, true]);
    }
  });

  it("leaves an unlock, a setup and a rebuild as they stood: the 96, drawn wherever the view is grey", () => {
    for (const [first, kind] of [[["rest", null, ""], "unlock"], [["rest", null, ""], "setup"], [["firstrun", "damaged", ""], "create"]] as [[View, Card, string], string][]) {
      const w = walk([first, ["insert", null, kind], ["secret", null, kind], ["touch", null, kind], ["touch", null, kind], ["failed", null, kind]]);
      expect(w.map(([, room]) => room), kind).toEqual(Array(6).fill("stage"));
      expect(w.every(([m, room]) => m === room), kind).toBe(true);
    }
  });

  it("never draws the 96 on the grey of a ceremony begun at the first run", () => {
    for (const kind of ["create", "import", "verify"]) {
      for (const v of allViews) {
        if (v === "rest" || v === "firstrun") continue;
        const m = markAfter("first", v, null, kind);
        const room = markRoom(m, v);
        if (!green(v)) expect([m, room], `${kind} ${v}`).toEqual(["first", "first"]);
        else expect(room === m, `${kind} ${v}`).toBe(false);
      }
    }
  });
});

describe("the step line", () => {
  const S = CeremonyStep;
  it("is an unlock's alone: the YubiKey's three steps or the recovery key's two", () => {
    expect(lineKind("unlock", "token")).toBe("token");
    expect(lineKind("unlock", "recovery")).toBe("recovery");
    expect(lineKind("unlock", "password")).toBe("");
    expect(lineKind("create", "token")).toBe("");
    expect(lineKind("verify", "recovery")).toBe("");
  });
  it("fills its discs as steps pass", () => {
    expect(discs(3, phaseOf("token", S.StepWaitingForKey, 0))).toEqual(["live", "next", "next"]);
    expect(discs(3, phaseOf("token", S.StepPIN, 0))).toEqual(["done", "live", "next"]);
    expect(discs(3, phaseOf("token", S.StepTouch, 1))).toEqual(["done", "done", "live"]);
    expect(discs(3, phaseOf("token", S.StepDeriving, 2))).toEqual(["done", "done", "done"]);
    expect(discs(2, phaseOf("recovery", S.StepRecovery, 0))).toEqual(["live", "next"]);
    expect(discs(2, phaseOf("recovery", S.StepDeriving, 0))).toEqual(["done", "live"]);
    expect(discs(2, phaseOf("recovery", S.StepDone, 1))).toEqual(["done", "done"]);
  });
  it("stays where the ceremony stopped", () => {
    // A touch that timed out is the touch's, wherever the page joined.
    expect(phaseOf("token", S.StepFailed, 0, "token.touch")).toBe(2);
    expect(phaseOf("token", S.StepFailed, 1, "token.too_many_operations")).toBe(1);
    expect(phaseOf("token", S.StepFailed, PAST, "vault.tampered_generation")).toBe(2);
    expect(phaseOf("token", S.StepBlocked, 1)).toBe(1);
    // A wrong password after the touch goes back to the PIN's step.
    expect(phaseOf("token", S.StepPassword, 2)).toBe(1);
  });
  it("advances once per event", () => {
    let p = phaseAfter(NO_PHASE, "token", { seq: 1, step: S.StepPIN });
    expect(p.phase).toBe(1);
    const same = phaseAfter(p, "token", { seq: 1, step: S.StepPIN });
    expect(same).toBe(p);
    p = phaseAfter(p, "token", { seq: 2, step: S.StepFailed, error: "token.no_card" });
    expect(p.phase).toBe(1);
    expect(phaseAfter(p, "token", null)).toEqual(NO_PHASE);
  });
});

describe("the way in", () => {
  const S = CeremonyStep;
  it("takes the core's method first, then the button pressed, then the step", () => {
    expect(wayOf("recovery", "token", { kind: "unlock", step: S.StepWaitingForKey })).toBe("recovery");
    expect(wayOf("", "password", { kind: "unlock", step: S.StepWaitingForKey })).toBe("password");
    expect(wayOf("", "", { kind: "create", step: S.StepTouch })).toBe("token");
    expect(wayOf("", "", { kind: "verify", step: S.StepRecovery })).toBe("recovery");
    expect(wayOf("", "", null)).toBe("");
  });
});

describe("the PIN's retries", () => {
  it("turn attention at two and danger at one, and the last try is said", () => {
    const r = (retries: number, verified = false, retriesKnown = true) => ({ retries, verified, retriesKnown });
    expect(retriesTone(r(3))).toBe("");
    expect(retriesTone(r(2))).toBe("attention");
    expect(retriesTone(r(1))).toBe("danger");
    expect(lastTry(r(1))).toBe(true);
    expect(lastTry(r(2))).toBe(false);
    // A verified card cannot count, so it warns of nothing.
    expect(retriesTone(r(1, true))).toBe("");
    expect(lastTry(r(1, false, false))).toBe(false);
  });
});

// Every wait for a YubiKey is drawn, whatever the ceremony (APP.md §2.2,
// §6): the views a run of the core's events asks for, as the page tracks
// them — the way in (wayOf) and whether the ceremony has left its opening
// WaitingForKey (passedAfter).
describe("the waits for a YubiKey in every ceremony", () => {
  const S = CeremonyStep;
  type Ev = { kind: string; step: CeremonyStep; method?: string; promptId?: string; removeLabel?: string };
  // views plays the events and returns the view each one leaves on the
  // panel; begun is the button the page pressed (an unlock's alone).
  function views(evs: Ev[], begun: Way = ""): string[] {
    let passed = NOT_PASSED;
    let shown: ReturnType<typeof shownAfter> | null = "rest";
    return evs.map((e) => {
      passed = passedAfter(passed, e);
      const way = wayOf(e.method ?? "", begun, e);
      shown = shownAfter(shown, viewOf({ running: true, firstRun: false, way, c: { ...e, error: "" }, passed: passed.passed, afterTouch: passed.afterTouch }));
      return shown;
    });
  }

  it("draws a create's wait for the YubiKey it adds, with and without the password asked first", () => {
    // The core names no method for a create; its token flow opens at
    // SwapKey with nothing to remove, then waits for a reader.
    expect(views([{ kind: "create", step: S.StepWaitingForKey }, { kind: "create", step: S.StepSwapKey }, { kind: "create", step: S.StepWaitingForKey }])).toEqual(["rest", "insert", "insert"]);
    expect(
      views([
        { kind: "create", step: S.StepWaitingForKey },
        { kind: "create", step: S.StepPassword, promptId: "c" },
        { kind: "create", step: S.StepSwapKey },
        { kind: "create", step: S.StepWaitingForKey },
        { kind: "create", step: S.StepPIN, promptId: "p" },
      ]),
    ).toEqual(["rest", "secret", "insert", "insert", "secret"]);
    // A create whose way in is a password never shows the key art.
    expect(views([{ kind: "create", step: S.StepWaitingForKey }, { kind: "create", step: S.StepPassword, promptId: "c" }, { kind: "create", step: S.StepDeriving }])).toEqual(["rest", "secret", "opening"]);
  });
  it("draws a setup's wait for its YubiKey after the recovery key, though the core named the recovery key's way", () => {
    expect(
      views([
        { kind: "setup", step: S.StepWaitingForKey },
        { kind: "setup", step: S.StepWaitingForKey, method: "recovery" },
        { kind: "setup", step: S.StepRecovery, method: "recovery", promptId: "r" },
        { kind: "setup", step: S.StepDeriving, method: "recovery" },
        { kind: "setup", step: S.StepSwapKey, method: "recovery" },
        { kind: "setup", step: S.StepWaitingForKey, method: "recovery" },
      ]),
    ).toEqual(["rest", "rest", "recovery", "opening", "insert", "insert"]);
    // Even with no SwapKey seen (the page joined late), a wait after
    // another step is a real one.
    expect(views([{ kind: "setup", step: S.StepDeriving, method: "recovery" }, { kind: "setup", step: S.StepWaitingForKey, method: "recovery" }])).toEqual(["opening", "insert"]);
  });
  it("draws a YubiKey pulled during an enrolment's PIN as the wait it is", () => {
    expect(views([{ kind: "create", step: S.StepPIN, promptId: "p" }, { kind: "create", step: S.StepWaitingForKey }])).toEqual(["secret", "insert"]);
  });
  it("still holds over the opening instant of a typed way in", () => {
    expect(views([{ kind: "unlock", step: S.StepWaitingForKey }, { kind: "unlock", step: S.StepWaitingForKey, method: "password" }, { kind: "unlock", step: S.StepPassword, method: "password", promptId: "p" }], "password")).toEqual(["rest", "rest", "secret"]);
    expect(views([{ kind: "unlock", step: S.StepWaitingForKey }, { kind: "unlock", step: S.StepRecovery, method: "recovery", promptId: "r" }], "recovery")).toEqual(["rest", "recovery"]);
  });
  it("starts afresh after a ceremony ends, and on a new kind", () => {
    let p = passedAfter(NOT_PASSED, { kind: "setup", step: S.StepRecovery });
    expect(p.passed).toBe(true);
    p = passedAfter(p, { kind: "setup", step: S.StepFailed });
    expect(p.passed).toBe(false);
    p = passedAfter(passedAfter(NOT_PASSED, { kind: "setup", step: S.StepRecovery }), { kind: "unlock", step: S.StepWaitingForKey });
    expect(p).toMatchObject({ kind: "unlock", passed: false });
    expect(passedAfter(p, null)).toBe(NOT_PASSED);
    // A copy of the empty value is kept, not replaced: the page's effect settles.
    const copy = { ...NOT_PASSED };
    expect(passedAfter(copy, null)).toBe(copy);
    // Unchanged facts keep the same object, so the page's effect settles.
    expect(passedAfter(p, { kind: "unlock", step: S.StepWaitingForKey })).toBe(p);
  });
  // The green holds through whatever follows a touch in the same ceremony
  // (APP.md §6, ruled 2026-10-17): the core derives after a create's and a
  // setup's YubiKey has proved itself by its touch (keys.go CreateVault,
  // vaultfile.go adoptBackup and the setup before AddFirstWayIn), and that
  // derivation was drawn neutral, the wash leaving mid-ceremony.
  it("keeps a create's derivation after its YubiKey's touch on the green", () => {
    expect(
      views([
        { kind: "create", step: S.StepWaitingForKey },
        { kind: "create", step: S.StepSwapKey },
        { kind: "create", step: S.StepWaitingForKey },
        { kind: "create", step: S.StepPIN, promptId: "p" },
        { kind: "create", step: S.StepDeriving }, // a key made on the YubiKey, before its touch
        { kind: "create", step: S.StepTouch },
        { kind: "create", step: S.StepDeriving },
        { kind: "create", step: S.StepRecovery, removeLabel: "" }, // the new recovery key, shown
      ]),
    ).toEqual(["rest", "insert", "insert", "secret", "opening", "touch", "touch", "wait"]);
    // The password ticked first changes nothing after the touch.
    expect(
      views([
        { kind: "create", step: S.StepPassword, promptId: "c" },
        { kind: "create", step: S.StepSwapKey },
        { kind: "create", step: S.StepWaitingForKey },
        { kind: "create", step: S.StepPIN, promptId: "p" },
        { kind: "create", step: S.StepTouch },
        { kind: "create", step: S.StepDeriving },
        { kind: "create", step: S.StepDone },
      ]),
    ).toEqual(["secret", "insert", "insert", "secret", "touch", "touch", "touch"]);
  });
  it("keeps a setup's derivation and Done after its YubiKey's touch on the green, though the core named the recovery key's way", () => {
    expect(
      views([
        { kind: "setup", step: S.StepRecovery, method: "recovery", promptId: "r" },
        { kind: "setup", step: S.StepDeriving, method: "recovery" },
        { kind: "setup", step: S.StepSwapKey, method: "recovery" },
        { kind: "setup", step: S.StepWaitingForKey, method: "recovery" },
        { kind: "setup", step: S.StepPIN, method: "recovery", promptId: "p" },
        { kind: "setup", step: S.StepTouch, method: "recovery" },
        { kind: "setup", step: S.StepDeriving, method: "recovery" },
        { kind: "setup", step: S.StepDone, method: "recovery" },
      ]),
    ).toEqual(["recovery", "opening", "insert", "insert", "secret", "touch", "touch", "touch"]);
  });
  it("lets the green go once something is asked after the touch, and with the ceremony's end", () => {
    let p = passedAfter(NOT_PASSED, { kind: "create", step: S.StepTouch });
    expect(p.afterTouch).toBe(true);
    p = passedAfter(p, { kind: "create", step: S.StepDeriving });
    expect(p.afterTouch).toBe(true);
    expect(passedAfter(p, { kind: "create", step: S.StepPassword }).afterTouch).toBe(false);
    p = passedAfter(p, { kind: "create", step: S.StepDone });
    expect(p.afterTouch).toBe(true); // Done is drawn on the green
    expect(passedAfter(p, { kind: "create", step: S.StepWaitingForKey }).afterTouch).toBe(false);
    // A new kind starts afresh.
    expect(passedAfter(passedAfter(NOT_PASSED, { kind: "unlock", step: S.StepTouch }), { kind: "setup", step: S.StepDeriving }).afterTouch).toBe(false);
  });
  it("leaves a swap proper, with a YubiKey to remove, as a wait that asks nothing", () => {
    expect(viewOf({ running: true, firstRun: false, way: "", c: { kind: "setup", step: S.StepSwapKey, removeLabel: "YubiKey 5C" } })).toBe("wait");
  });
});

describe("the touch done before a password asked again", () => {
  const S = CeremonyStep;
  it("checks the touch while the PIN's step is live again", () => {
    let p = phaseAfter(NO_PHASE, "token", { seq: 1, step: S.StepPIN });
    p = phaseAfter(p, "token", { seq: 2, step: S.StepPassword });
    expect(p.touched).toBe(false); // the password beside the PIN, before the touch
    expect(discs(3, p.phase, p.touched)).toEqual(["done", "live", "next"]);
    p = phaseAfter(p, "token", { seq: 3, step: S.StepTouch, n: 1 });
    p = phaseAfter(p, "token", { seq: 4, step: S.StepDeriving, n: 1 });
    p = phaseAfter(p, "token", { seq: 5, step: S.StepPassword, error: "vault.auth", n: 1 });
    expect(p).toMatchObject({ phase: 1, touched: true });
    expect(discs(3, p.phase, p.touched)).toEqual(["done", "live", "done"]);
    // A failure there keeps it; the derivation after the right password passes all.
    expect(phaseAfter(p, "token", { seq: 6, step: S.StepFailed, error: "ceremony.cancelled" }).touched).toBe(true);
    expect(phaseAfter(p, "token", { seq: 6, step: S.StepDeriving, n: 1 })).toMatchObject({ phase: PAST, touched: false });
  });
  it("knows it from the event for a page that joined at the password", () => {
    const p = phaseAfter(NO_PHASE, "token", { seq: 9, step: S.StepPassword, error: "vault.auth", n: 1 });
    expect(discs(3, p.phase, p.touched)).toEqual(["done", "live", "done"]);
    expect(phaseAfter(NO_PHASE, "token", { seq: 9, step: S.StepPassword, n: 0 }).touched).toBe(false);
  });
  it("is the YubiKey's line alone", () => {
    expect(phaseAfter(NO_PHASE, "recovery", { seq: 1, step: S.StepPassword, n: 1 }).touched).toBe(false);
  });
});

describe("an explicit Unlock", () => {
  const at = (o: Partial<{ state: string; setupNeeded: boolean; hasHardwareSlot: boolean; hasPasswordSlot: boolean }>) => ({ state: "locked", setupNeeded: false, hasHardwareSlot: true, hasPasswordSlot: false, ...o });
  it("begins with the YubiKey, else the password, as the tray does", () => {
    expect(explicitMethod(at({}))).toBe("token");
    expect(explicitMethod(at({ hasHardwareSlot: false, hasPasswordSlot: true }))).toBe("password");
  });
  it("begins nothing where the panel has its own words first", () => {
    expect(explicitMethod(null)).toBe(null);
    expect(explicitMethod(at({ setupNeeded: true }))).toBe(null);
    expect(explicitMethod(at({ state: "unlocking" }))).toBe(null);
    expect(explicitMethod(at({ state: "busy" }))).toBe(null);
    expect(explicitMethod(at({ state: "none" }))).toBe(null);
    expect(explicitMethod(at({ hasHardwareSlot: false, hasPasswordSlot: false }))).toBe(null);
  });
});

describe("an enrolment's two halves", () => {
  const S = CeremonyStep;
  const e = (seq: number, step: CeremonyStep, choose = false, kind = "enroll") => ({ seq, kind, step, choose });
  it("turns at the swap or at the new secret's prompt", () => {
    let h = halvesAfter(NO_HALVES, e(1, S.StepWaitingForKey));
    expect(h.phase).toBe(0);
    h = halvesAfter(h, e(2, S.StepPIN));
    h = halvesAfter(h, e(3, S.StepTouch));
    expect(h.phase).toBe(0);
    h = halvesAfter(h, e(4, S.StepSwapKey));
    expect(h.phase).toBe(1);
    h = halvesAfter(h, e(5, S.StepWaitingForKey));
    expect(h.phase).toBe(1); // the new YubiKey's wait
    h = halvesAfter(h, e(6, S.StepDone));
    expect(h.phase).toBe(PAST);
    expect(halvesAfter(h, e(7, S.StepWaitingForKey)).phase).toBe(0); // the next enrolment
    expect(halvesAfter(halvesAfter(NO_HALVES, e(1, S.StepRecovery)), e(2, S.StepPassword, true)).phase).toBe(1);
  });
  it("is an enrolment's alone", () => {
    expect(halvesAfter(NO_HALVES, e(1, S.StepSwapKey, false, "remove"))).toBe(NO_HALVES);
    expect(halvesAfter({ seq: 3, phase: 1 }, null)).toEqual(NO_HALVES);
  });
});

describe("the ceremony in a dialog", () => {
  const S = CeremonyStep;
  it("heads a typed proof with what to type, and nothing else typed", () => {
    expect(typedProofLeads({ way: "password", shows: "password" })).toBe(true);
    // A password being chosen, or the enrolment's second half, is the line's.
    expect(typedProofLeads({ way: "password", shows: "password", choose: true })).toBe(false);
    expect(typedProofLeads({ way: "password", shows: "password", second: true })).toBe(false);
    // The vault's password beside a YubiKey's PIN heads with the PIN's lead.
    expect(typedProofLeads({ way: "token", shows: "password" })).toBe(false);
    expect(typedProofLeads({ way: "password", shows: "none" })).toBe(false);
  });
  it("holds the act and the way out in the foot band, in that order", () => {
    expect(dialogFoot({ over: false, view: "secret", asks: true, again: true })).toEqual(["continue", "cancel"]);
    expect(dialogFoot({ over: false, view: "insert", asks: false, again: true })).toEqual(["cancel"]);
    // A failure the page can begin again offers Start again, as the lock
    // screen's does; without it, and at Done, Close alone.
    expect(dialogFoot({ over: true, view: "failed", asks: false, again: true })).toEqual(["again", "cancel"]);
    expect(dialogFoot({ over: true, view: "failed", asks: false, again: false })).toEqual(["close"]);
    expect(dialogFoot({ over: true, view: "done", asks: false, again: true })).toEqual(["close"]);
    expect(dialogFoot({ over: true, view: "touch", asks: false, again: true })).toEqual(["close"]);
  });
  const at = (step: CeremonyStep, o: Partial<{ kind: string; error: string; promptId: string; removeLabel: string }> = {}) => ({ kind: "enroll", step, error: "", promptId: "", removeLabel: "", ...o });
  it("proves with a YubiKey where the vault has one, before the core names it", () => {
    expect(dialogWay("", true, at(S.StepWaitingForKey))).toBe("token");
    expect(dialogWay("", false, at(S.StepWaitingForKey))).toBe("");
    // The core's word, then the step's evidence, outrank the guess.
    expect(dialogWay("password", true, at(S.StepWaitingForKey))).toBe("password");
    expect(dialogWay("", true, at(S.StepRecovery, { kind: "records" }))).toBe("recovery");
    expect(dialogWay("", false, at(S.StepPIN))).toBe("token");
  });
  it("draws the lock screen's views", () => {
    expect(dialogViewOf({ c: at(S.StepWaitingForKey), way: "token" })).toBe("insert");
    expect(dialogViewOf({ c: at(S.StepWaitingForKey), way: "password" })).toBe("hold");
    expect(dialogViewOf({ c: at(S.StepPIN, { promptId: "p" }), way: "token" })).toBe("secret");
    expect(dialogViewOf({ c: at(S.StepNoMatch), way: "token" })).toBe("edge");
    expect(dialogViewOf({ c: at(S.StepBlocked), way: "token" })).toBe("blocked");
    expect(dialogViewOf({ c: at(S.StepRecovery, { kind: "records", promptId: "r" }), way: "recovery" })).toBe("recovery");
    // The dialog stands while the ceremony is on it: a failure is said in it.
    expect(dialogViewOf({ c: at(S.StepFailed, { kind: "remove", error: "token.touch" }), way: "token" })).toBe("failed");
    expect(dialogViewOf({ c: at(S.StepFailed, { error: "ceremony.cancelled" }), way: "token" })).toBe("hold");
  });
  // dialogViews plays a dialog's events as CeremonyPanel follows them —
  // the way (dialogWay) and passedAfter — and returns the view each leaves.
  type Ev = { kind?: string; step: CeremonyStep; method?: string; promptId?: string; removeLabel?: string };
  function dialogViews(evs: Ev[], hasHardware = true): string[] {
    let passed = NOT_PASSED;
    let shown: ReturnType<typeof shownAfter> | null = null;
    return evs.map((e) => {
      const c = at(e.step, { kind: e.kind ?? "enroll", promptId: e.promptId ?? "", removeLabel: e.removeLabel ?? "" });
      passed = passedAfter(passed, c);
      const way = dialogWay(e.method ?? "", hasHardware, c);
      shown = shownAfter(shown, dialogViewOf({ c, way, passed: passed.passed, afterTouch: passed.afterTouch }));
      return shown;
    });
  }
  it("turns the box green for the proof's touch, its derivation and a proof's Done", () => {
    expect(
      dialogViews([
        { kind: "rotate", step: S.StepWaitingForKey },
        { kind: "rotate", step: S.StepPIN, promptId: "p" },
        { kind: "rotate", step: S.StepTouch },
        { kind: "rotate", step: S.StepDeriving },
        { kind: "rotate", step: S.StepReleasing },
        { kind: "rotate", step: S.StepDone },
      ]),
    ).toEqual(["insert", "secret", "touch", "touch", "touch", "touch"]);
    // A typed proof is never touched: it derives and ends on the neutral panel.
    expect(
      dialogViews(
        [
          { kind: "rotate", step: S.StepWaitingForKey, method: "password" },
          { kind: "rotate", step: S.StepPassword, method: "password", promptId: "p" },
          { kind: "rotate", step: S.StepDeriving, method: "password" },
          { kind: "rotate", step: S.StepDone, method: "password" },
        ],
        false,
      ),
    ).toEqual(["wait", "secret", "opening", "done"]);
  });
  // The core has the new YubiKey prove itself by its PIN and its touch
  // (keys.go proveKey): the green holds from that touch to Done, as it
  // does after the proof's (ruled 2026-10-17; it used to leave at once).
  it("keeps an enrolment's second-half touch on the green through Done", () => {
    expect(
      dialogViews([
        { step: S.StepWaitingForKey },
        { step: S.StepPIN, promptId: "p" },
        { step: S.StepTouch },
        { step: S.StepDeriving },
        { step: S.StepSwapKey, removeLabel: "YubiKey 5C — desk" },
        { step: S.StepSwapKey },
        { step: S.StepWaitingForKey },
        { step: S.StepPIN, promptId: "n" },
        { step: S.StepDeriving }, // a key made on the new YubiKey, before its touch
        { step: S.StepTouch },
        { step: S.StepDone },
      ]),
    ).toEqual(["insert", "secret", "touch", "touch", "swap", "insert", "insert", "secret", "opening", "touch", "touch"]);
    // After a password's proof, the new YubiKey's touch is the first green.
    expect(
      dialogViews([
        { step: S.StepWaitingForKey, method: "password" },
        { step: S.StepPassword, method: "password", promptId: "p" },
        { step: S.StepDeriving, method: "password" },
        { step: S.StepSwapKey, method: "password" },
        { step: S.StepWaitingForKey, method: "password" },
        { step: S.StepPIN, method: "password", promptId: "n" },
        { step: S.StepTouch, method: "password" },
        { step: S.StepDone, method: "password" },
      ]),
    ).toEqual(["wait", "secret", "opening", "insert", "insert", "secret", "touch", "touch"]);
  });
  it("ends on the neutral panel when something was asked after the proof's touch", () => {
    // A new password chosen after the YubiKey's proof: the green left at
    // the prompt and does not come back for Done.
    expect(
      dialogViews([
        { step: S.StepWaitingForKey },
        { step: S.StepPIN, promptId: "p" },
        { step: S.StepTouch },
        { step: S.StepDeriving },
        { step: S.StepPassword, promptId: "c" },
        { step: S.StepDone },
      ]),
    ).toEqual(["insert", "secret", "touch", "touch", "secret", "done"]);
  });
  it("draws the swap with the key art, and the wait for the new YubiKey as an insert", () => {
    expect(dialogViewOf({ c: at(S.StepSwapKey, { removeLabel: "YubiKey 5C — desk" }), way: "token" })).toBe("swap");
    expect(dialogViewOf({ c: at(S.StepSwapKey), way: "token" })).toBe("insert");
    // After a password's proof the new YubiKey's wait is a real one.
    expect(dialogViewOf({ c: at(S.StepWaitingForKey), way: "password", passed: true })).toBe("insert");
  });
});

// The acts that may re-key the vault in a dialog (APP.md §13, ruled
// 2026-10-27): the password change's views, the replacement's confirmation,
// the end that has more to say, the recovery-key switch, and which acts
// prove first, choose the vault's password, and changed nothing by failing.
describe("the re-keying acts in a dialog", () => {
  const S = CeremonyStep;
  const at = (step: CeremonyStep, o: Partial<{ kind: string; error: string; promptId: string; removeLabel: string }> = {}) => ({ kind: "password", step, error: "", promptId: "", removeLabel: "", ...o });
  type Ev = { kind?: string; step: CeremonyStep; method?: string; promptId?: string };
  function dialogViews(evs: Ev[], hasHardware = true, more = false): string[] {
    let passed = NOT_PASSED;
    let shown: ReturnType<typeof shownAfter> | null = null;
    return evs.map((e) => {
      const c = at(e.step, { kind: e.kind ?? "password", promptId: e.promptId ?? "" });
      passed = passedAfter(passed, c);
      const way = dialogWay(e.method ?? "", hasHardware, c);
      shown = shownAfter(shown, dialogViewOf({ c, way, passed: passed.passed, afterTouch: passed.afterTouch, endsWithMore: more }));
      return shown;
    });
  }
  it("draws a password change proved with a YubiKey as a re-key's, the new password on the neutral panel", () => {
    expect(
      dialogViews([
        { step: S.StepWaitingForKey },
        { step: S.StepPIN, promptId: "p" },
        { step: S.StepTouch },
        { step: S.StepDeriving },
        { step: S.StepPassword, promptId: "c" },
        { step: S.StepDeriving }, // Phase commit: the change and its re-key
        { step: S.StepDone },
      ]),
    ).toEqual(["insert", "secret", "touch", "touch", "secret", "opening", "done"]);
  });
  it("draws a password change proved with a typed password on the neutral panel throughout", () => {
    expect(
      dialogViews(
        [
          { step: S.StepWaitingForKey, method: "password" },
          { step: S.StepPassword, method: "password", promptId: "p" },
          { step: S.StepDeriving, method: "password" },
          { step: S.StepPassword, method: "password", promptId: "c" },
          { step: S.StepDeriving, method: "password" },
          { step: S.StepDone, method: "password" },
        ],
        false,
      ),
    ).toEqual(["wait", "secret", "opening", "secret", "opening", "done"]);
  });
  it("asks the replacement's confirmation in its own view, with Continue and Cancel", () => {
    const c = at(S.StepConfirm, { kind: "replace", promptId: "k3" });
    expect(viewOf({ running: true, firstRun: false, way: "token", c })).toBe("confirm");
    expect(dialogViewOf({ c, way: "token", passed: true })).toBe("confirm");
    expect(dialogFoot({ over: false, view: "confirm", asks: true, again: true })).toEqual(["continue", "cancel"]);
    // The new keys are the recovery key's dialog's to show; the panel waits.
    expect(dialogViewOf({ c: at(S.StepKeepKey, { kind: "replace", promptId: "k1" }), way: "token", passed: true })).toBe("wait");
  });
  it("carries the green from the proof's touch to the confirmation's end only on the neutral panel", () => {
    expect(
      dialogViews([
        { kind: "replace", step: S.StepWaitingForKey },
        { kind: "replace", step: S.StepPIN, promptId: "p" },
        { kind: "replace", step: S.StepTouch },
        { kind: "replace", step: S.StepDeriving },
        { kind: "replace", step: S.StepKeepKey, promptId: "k1" },
        { kind: "replace", step: S.StepConfirm, promptId: "k2" },
        { kind: "replace", step: S.StepDeriving },
        { kind: "replace", step: S.StepDone },
      ]),
    ).toEqual(["insert", "secret", "touch", "touch", "wait", "confirm", "opening", "done"]);
  });
  it("ends on the neutral done view after a touch when the end has more, and on the green without", () => {
    const evs: Ev[] = [
      { kind: "remove", step: S.StepWaitingForKey },
      { kind: "remove", step: S.StepPIN, promptId: "p" },
      { kind: "remove", step: S.StepTouch },
      { kind: "remove", step: S.StepDeriving },
      { kind: "remove", step: S.StepDone },
    ];
    expect(dialogViews(evs)).toEqual(["insert", "secret", "touch", "touch", "touch"]);
    expect(dialogViews(evs, true, true)).toEqual(["insert", "secret", "touch", "touch", "done"]);
  });
  it("says an end has more for a bar, a receipt, a follow-up or the switch's next line, and only at Done", () => {
    const d = { kind: "remove", step: S.StepDone };
    expect(endsWithMore(d)).toBe(false);
    expect(endsWithMore({ ...d, retireError: "io" })).toBe(true);
    expect(endsWithMore({ ...d, backupError: "file.exists" })).toBe(true);
    expect(endsWithMore({ kind: "replace", step: S.StepDone, newIds: ["3F7A-9C21"] })).toBe(true);
    expect(endsWithMore({ kind: "replace", step: S.StepDone, newIds: null })).toBe(false);
    expect(endsWithMore(d, { follow: true })).toBe(true);
    expect(endsWithMore({ kind: "enroll", step: S.StepDone }, { nextLine: true })).toBe(true);
    expect(endsWithMore({ kind: "remove", step: S.StepFailed, retireError: "io" })).toBe(false);
  });
  it("offers Use recovery key at No match only with the switch, and Cancel alone without it", () => {
    expect(dialogFoot({ over: false, view: "edge", asks: false, again: true, recovery: true, step: S.StepNoMatch })).toEqual(["recovery", "cancel"]);
    expect(dialogFoot({ over: false, view: "edge", asks: false, again: true, step: S.StepNoMatch })).toEqual(["cancel"]);
    // The YubiKey in use is not a No match; the wait keeps its own foot.
    expect(dialogFoot({ over: false, view: "edge", asks: false, again: true, recovery: true, step: S.StepBusy })).toEqual(["cancel"]);
    expect(dialogFoot({ over: false, view: "insert", asks: false, again: true, recovery: true, step: S.StepWaitingForKey })).toEqual(["cancel"]);
  });
  it("lists the acts that prove first, choose the vault's password, and changed nothing by failing", () => {
    for (const k of ["enroll", "remove", "rotate", "export", "reveal", "entangle", "password", "records", "replace", "rename"]) expect(provesFirst(k), k).toBe(true);
    for (const k of ["unlock", "create", "import", "setup", "verify", ""]) expect(provesFirst(k), k).toBe(false);
    for (const k of ["entangle", "password"]) expect(choosesVaultPassword(k), k).toBe(true);
    for (const k of ["enroll", "remove", "rotate", "replace", "create", "setup"]) expect(choosesVaultPassword(k), k).toBe(false);
    for (const k of ["remove", "password", "entangle", "rotate", "replace", "rename"]) {
      expect(nothingChanged({ kind: k, error: "token.touch" }), k).toBe(true);
      expect(nothingChanged({ kind: k, error: "ceremony.cancelled" }), k).toBe(true);
      expect(nothingChanged({ kind: k, error: "vault.indeterminate" }), k).toBe(false);
      expect(nothingChanged({ kind: k, error: "vault.conflict" }), k).toBe(false);
    }
    for (const k of ["enroll", "export", "reveal", "records", "unlock", "verify"]) expect(nothingChanged({ kind: k, error: "token.touch" }), k).toBe(false);
  });
});

// The recovery-key switch (ruled 2026-10-27 for an enrolment, 2026-11-29 for
// every act on the page whose proof would be a YubiKey's): one rule for the
// insert view's button and No match's foot, with its three exceptions.
describe("offersRecoverySwitch", () => {
  const vault = [{ type: "hardware" }, { type: "recovery" }];
  const enrol = { kind: "enroll" };
  it("offers it at the enrolment of a YubiKey or a recovery key on a vault with both", () => {
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "token" }, vault, false)).toBe(true);
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "recovery" }, vault, false)).toBe(true);
  });
  it("never in the second half, once taken, or for a password", () => {
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "token" }, vault, true)).toBe(false);
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "token", withRecoveryKey: true }, vault, false)).toBe(false);
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "password" }, vault, false)).toBe(false);
  });
  it("offers it at every act that proves with a YubiKey, whatever the page recorded of it", () => {
    for (const kind of ["remove", "rotate", "export", "entangle", "password", "replace", "records", "rename"]) {
      expect(offersRecoverySwitch({ kind }, null, vault, false), kind).toBe(true);
      expect(offersRecoverySwitch({ kind }, { act: "rotate" }, vault, false), kind).toBe(true);
    }
  });
  it("never for a ceremony that does not prove first, nor in a second half", () => {
    for (const kind of ["unlock", "create", "setup", "import", "verify", ""]) expect(offersRecoverySwitch({ kind }, null, vault, false), kind).toBe(false);
    expect(offersRecoverySwitch({ kind: "rotate" }, null, vault, true)).toBe(false);
  });
  it("never where the only YubiKey is the one a re-keying removal leaves out", () => {
    const slots = [{ type: "hardware", recipientId: "a1" }, { type: "recovery", recipientId: "r1" }, { type: "recovery", recipientId: "r2" }];
    expect(offersRecoverySwitch({ kind: "remove", without: "a1" }, null, slots, false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "remove", without: "a1" }, null, [...slots, { type: "hardware", recipientId: "a2" }], false)).toBe(true);
    // A removal that keeps the vault's key asks for any YubiKey, the one removed too.
    expect(offersRecoverySwitch({ kind: "remove" }, null, slots, false)).toBe(true);
  });
  it("never under a password being chosen, which comes after the proof", () => {
    expect(offersRecoverySwitch({ kind: "password", choose: true }, null, vault, false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "entangle", choose: true }, { act: "on" }, vault, false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "password", choose: false }, null, vault, false)).toBe(true);
  });
  it("never for Show recovery key…, at any view or step: a showing is a protector's (DESIGN §5)", () => {
    const acts = [null, { act: "reveal" }, { act: "rotate" }, { act: "enroll", type: "token" }];
    const many = [...vault, { type: "hardware" }, { type: "recovery" }, { type: "password" }];
    for (const step of Object.values(CeremonyStep)) {
      for (const a of acts) {
        for (const slots of [vault, many]) {
          for (const second of [false, true]) {
            expect(offersRecoverySwitch({ kind: "reveal", step } as { kind: string }, a, slots, second), `${step} ${a?.act}`).toBe(false);
          }
        }
      }
      // The view never draws it there: not under the wait or the PIN's form,
      // not in the last try's bar, not in the foot at Blocked or No match.
      for (const view of ["insert", "secret", "edge", "blocked"] as const) {
        expect(recoverySwitchAt({ offered: offersRecoverySwitch({ kind: "reveal" }, null, many, false), view, step, insertStep: step, found: false, shows: "pin", sends: false, lastTry: true }), `${view} ${step}`).toBe("");
      }
    }
    // The records import's proof does offer it (X2, 2026-11-29).
    expect(offersRecoverySwitch({ kind: "records" }, null, vault, false)).toBe(true);
  });
  it("never for a YubiKey renamed to its default, which that YubiKey alone proves", () => {
    expect(offersRecoverySwitch({ kind: "rename", insertLabel: "YubiKey 5C" }, null, vault, false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "rename", insertLabel: "" }, null, vault, false)).toBe(true);
  });
  it("never for the switch to a YubiKey with the same words, with a new password only", () => {
    expect(offersRecoverySwitch({ kind: "toToken" }, { act: "toToken", keepPassword: true }, [], false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "toToken" }, { act: "toToken", keepPassword: false }, [], false)).toBe(true);
  });
  it("never on a vault without a YubiKey or without a recovery key, nor with no act recorded", () => {
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "token" }, [{ type: "password" }, { type: "recovery" }], false)).toBe(false);
    expect(offersRecoverySwitch(enrol, { act: "enroll", type: "token" }, [{ type: "hardware" }, { type: "hardware" }], false)).toBe(false);
    expect(offersRecoverySwitch(enrol, null, vault, false)).toBe(false);
  });
});

// The lock screen's Finish setting up… while the vault's password is on
// (ruled 2026-10-27): greyed, with the core's refusal as its reason.
describe("finishGreyed", () => {
  it("greys it while setup is needed and the password is on", () => {
    expect(finishGreyed({ setupNeeded: true, entangled: true })).toBe(codeText("vault.setup_password_on"));
  });
  it("leaves it as it was otherwise", () => {
    expect(finishGreyed({ setupNeeded: true, entangled: false })).toBeUndefined();
    expect(finishGreyed({ setupNeeded: false, entangled: true })).toBeUndefined();
    expect(finishGreyed(null)).toBeUndefined();
  });
});

// What a derivation says it does (APP.md §6, ruled 2026-10-17).
describe("derivingOf", () => {
  const S = CeremonyStep;
  it("opens an unlock's and a test's vault, and creates a create's", () => {
    expect(derivingOf("unlock", false)).toBe("opening");
    expect(derivingOf("verify", false)).toBe("opening");
    expect(derivingOf("create", false)).toBe("creating");
    expect(derivingOf("create", true)).toBe("creating");
  });
  it("adds a setup's and an import's first way in after the derivation that opened the vault", () => {
    let p = passedAfter(NOT_PASSED, { kind: "setup", step: S.StepRecovery });
    p = passedAfter(p, { kind: "setup", step: S.StepDeriving });
    expect(derivingOf("setup", p.opened)).toBe("opening");
    // The same derivation said again is still the opening one.
    p = passedAfter(p, { kind: "setup", step: S.StepDeriving });
    expect(p.opened).toBe(false);
    p = passedAfter(p, { kind: "setup", step: S.StepSwapKey });
    p = passedAfter(p, { kind: "setup", step: S.StepTouch });
    p = passedAfter(p, { kind: "setup", step: S.StepDeriving });
    expect(derivingOf("setup", p.opened)).toBe("adding");
    expect(derivingOf("import", true)).toBe("adding");
    // The end forgets it: the next ceremony opens afresh.
    p = passedAfter(p, { kind: "setup", step: S.StepDone });
    expect(p.opened).toBe(false);
  });
});

describe("retiredAt", () => {
  it("dates a retired copy by its name", () => {
    expect(retiredAt("C:/Users/me/AppData/Local/Enfold/vault-replaced-1759276800-1.eks")).toBe(1759276800);
    expect(retiredAt("C:/x/personal.eks")).toBe(0);
    expect(retiredAt("")).toBe(0);
  });
});

describe("the stage's edge states, each where it arises", () => {
  const S = CeremonyStep;
  it("keeps No match, Two keys and Busy on the YubiKey's step and Blocked on the PIN's", () => {
    for (const step of [S.StepNoMatch, S.StepTwoKeys, S.StepBusy, S.StepProbing]) expect(phaseOf("token", step, 0), step).toBe(0);
    expect(phaseOf("token", S.StepBlocked, 0)).toBe(1);
    expect(discs(3, phaseOf("token", S.StepBlocked, 0))).toEqual(["done", "live", "next"]);
  });
  it("draws no step line for first run's flows, a setup, an import or a backup test", () => {
    for (const kind of ["create", "setup", "import", "verify"]) {
      expect(lineKind(kind, "token"), kind).toBe("");
      expect(lineKind(kind, "recovery"), kind).toBe("");
    }
    expect(lineKind("unlock", "recovery")).toBe("recovery");
  });
  it("gives each state its own view, never the rest panel's", () => {
    const f = (step: CeremonyStep, promptId = "") => viewOf({ running: true, firstRun: false, way: "token", c: { kind: "unlock", step, promptId } });
    expect(f(S.StepNoMatch)).toBe("edge");
    expect(f(S.StepTwoKeys)).toBe("insert");
    expect(f(S.StepBlocked)).toBe("blocked");
    expect(viewOf({ running: true, firstRun: false, way: "recovery", c: { kind: "unlock", step: S.StepRecovery, promptId: "rk-1" } })).toBe("recovery");
    expect(viewOf({ running: false, firstRun: true, way: "", c: null })).toBe("firstrun");
  });
});

describe("the key art's LED", () => {
  const S = CeremonyStep;
  it("breathes while listening, holds once found, shows two keys", () => {
    expect(insertLed(S.StepWaitingForKey, false, { step: S.StepWaitingForKey })).toBe("listen");
    expect(insertLed(S.StepWaitingForKey, true, { step: S.StepPIN })).toBe("found");
    expect(insertLed(S.StepTwoKeys, false, { step: S.StepTwoKeys, error: "" })).toBe("two");
    expect(insertLed(S.StepProbing, false, { step: S.StepProbing })).toBe("found");
  });
  it("stops breathing while the Smart Card service is not running", () => {
    expect(insertLed(S.StepWaitingForKey, false, { step: S.StepWaitingForKey, error: "token.no_service" })).toBe("still");
    // Another error at the wait is said on its bar; the LED still listens.
    expect(insertLed(S.StepWaitingForKey, false, { step: S.StepWaitingForKey, error: "token.no_piv" })).toBe("listen");
    // Found wins: the YubiKey answered after all.
    expect(insertLed(S.StepWaitingForKey, true, { step: S.StepWaitingForKey, error: "token.no_service" })).toBe("found");
  });
});

describe("padlockOpen", () => {
  it("is open on arrival and shut once the lock has settled", () => {
    expect(padlockOpen(false, false, null)).toBe(true);
    expect(padlockOpen(true, false, null)).toBe(false);
  });
  it("opens again at an unlock's Done, where the header reads Unlocked", () => {
    expect(padlockOpen(true, true, { kind: "unlock", step: CeremonyStep.StepDone })).toBe(true);
    expect(padlockOpen(true, true, { kind: "unlock", step: CeremonyStep.StepTouch })).toBe(false);
  });
  it("stays shut at the Done of a ceremony that opens nothing", () => {
    for (const kind of ["create", "setup", "verify", "import"]) expect(padlockOpen(true, true, { kind, step: CeremonyStep.StepDone }), kind).toBe(false);
  });
});

describe("pinLeads", () => {
  it("heads a PIN's step with its instruction where no step line names it", () => {
    for (const kind of ["create", "setup", "import", "verify"]) expect(pinLeads(kind, "pin"), kind).toBe(true);
  });
  it("leaves the unlock's PIN step to its step line, and a step that asks no PIN to the act", () => {
    expect(pinLeads("unlock", "pin")).toBe(false);
    expect(pinLeads("unlock", "both")).toBe(false);
    expect(pinLeads("create", "password")).toBe(false);
    expect(pinLeads("create", "none")).toBe(false);
  });
});

// The made-key line under the PIN's lead (FORMAT Revision 3, the owner's
// ruling 4 of 2026-12-07; APP.md §6, The PIN's step): only while the core
// is about to make a key on the YubiKey being read.
describe("madeKeyShown", () => {
  it("stands under the PIN's lead of every act that may make a key, while a key will be made", () => {
    for (const kind of ["create", "setup", "import", "enroll", "toToken"]) {
      expect(madeKeyShown({ kind, willGenerate: true }, "pin"), kind).toBe(true);
      expect(madeKeyShown({ kind, willGenerate: true }, "both"), kind).toBe(true);
    }
  });
  it("is absent when a key already on the YubiKey is adopted, and when the PIN is asked after the key exists", () => {
    // Adopted: the core never sets willGenerate. After Generate: it clears it.
    for (const kind of ["create", "enroll", "toToken"]) {
      expect(madeKeyShown({ kind }, "pin"), kind).toBe(false);
      expect(madeKeyShown({ kind, willGenerate: false }, "pin"), kind).toBe(false);
    }
  });
  it("is never drawn where the PIN's lead is not: an unlock, a step that asks no PIN, no ceremony", () => {
    expect(madeKeyShown({ kind: "unlock", willGenerate: true }, "pin")).toBe(false);
    expect(madeKeyShown({ kind: "enroll", willGenerate: true }, "password")).toBe(false);
    expect(madeKeyShown({ kind: "enroll", willGenerate: true }, "none")).toBe(false);
    expect(madeKeyShown(null, "pin")).toBe(false);
    expect(madeKeyShown(undefined, "pin")).toBe(false);
  });
});

describe("openLineAfter", () => {
  // Folds the views of one sequence, from the rest view, into the line's
  // state after each.
  const run = (views: View[]): boolean[] => {
    let on = false;
    return views.map((v) => (on = openLineAfter(on, v)));
  };
  it("stands at rest and through a YubiKey's first step, and goes at its PIN", () => {
    expect(run(["rest", "hold", "insert", "edge", "insert", "secret", "touch", "opening", "done"])).toEqual([true, true, true, true, true, false, false, false, false]);
  });
  it("goes at the recovery key, the second page of that way in", () => {
    expect(run(["rest", "hold", "wait", "recovery", "opening"])).toEqual([true, true, true, false, false]);
  });
  it("stays gone when a YubiKey is pulled after its PIN, or the unlock fails after it", () => {
    expect(run(["rest", "insert", "secret", "insert", "failed"])).toEqual([true, true, false, false, false]);
    expect(run(["rest", "insert", "secret", "blocked"])).toEqual([true, true, false, false]);
  });
  it("keeps what it was on a failure of the first step, and comes back with the rest view a cancel returns to", () => {
    expect(run(["rest", "insert", "failed", "rest"])).toEqual([true, true, true, true]);
    expect(run(["rest", "insert", "secret", "touch", "rest"])).toEqual([true, true, false, false, true]);
  });
  it("is never drawn on the touch's green or at the first run", () => {
    expect(openLineAfter(true, "touch")).toBe(false);
    expect(openLineAfter(true, "firstrun")).toBe(false);
  });
});

// Where an enrolment's proof offers the recovery key (ruled 2026-11-06,
// R2): wherever the YubiKey's way waits on the user, by one rule, and
// never twice.
describe("recoverySwitchAt", () => {
  const S = CeremonyStep;
  const at = (o: Partial<Parameters<typeof recoverySwitchAt>[0]>) =>
    recoverySwitchAt({ offered: true, view: "insert", step: S.StepWaitingForKey, insertStep: S.StepWaitingForKey, found: false, shows: "none", sends: false, lastTry: false, ...o });
  it("stands under the wait for a YubiKey of the vault, and not while one is read, two are in or its found LED is held", () => {
    expect(at({})).toBe("under");
    expect(at({ step: S.StepProbing, insertStep: S.StepProbing })).toBe("");
    expect(at({ step: S.StepTwoKeys, insertStep: S.StepTwoKeys })).toBe("");
    expect(at({ step: S.StepPIN, found: true })).toBe("");
  });
  it("stands under the PIN's form, alone or merged and after a wrong PIN, and inside the bar on the last try", () => {
    for (const shows of ["pin", "both"]) {
      expect(at({ view: "secret", step: S.StepPIN, shows }), shows).toBe("under");
      expect(at({ view: "secret", step: S.StepPIN, shows, lastTry: true }), shows).toBe("bar");
    }
  });
  it("stands in the foot at No match, and nowhere at a YubiKey in use", () => {
    expect(at({ view: "edge", step: S.StepNoMatch })).toBe("foot");
    expect(at({ view: "edge", step: S.StepBusy })).toBe("");
  });
  it("is never drawn at the touch, the derivation, the password sent by itself, the management key or the swap", () => {
    expect(at({ view: "touch", step: S.StepTouch })).toBe("");
    expect(at({ view: "touch", step: S.StepDeriving })).toBe("");
    expect(at({ view: "opening", step: S.StepDeriving })).toBe("");
    // The prompt an accepted PIN brings, which the merged form answers with
    // the password it holds: no button for the instant before the touch.
    expect(at({ view: "secret", step: S.StepPassword, shows: "password", sends: true })).toBe("");
    expect(at({ view: "secret", step: S.StepPassword, shows: "none" })).toBe("");
    expect(at({ view: "secret", step: S.StepManagementKey, shows: "none" })).toBe("");
    expect(at({ view: "swap", step: S.StepSwapKey })).toBe("");
    expect(at({ view: "opening", step: S.StepReleasing })).toBe("");
  });
  // R9: after an accepted PIN and a wrong vault's password the core asks
  // the password alone, with the card already given back; the switch
  // stands under that form as it does under the PIN's.
  it("stands under the vault's password asked alone after a wrong one", () => {
    expect(at({ view: "secret", step: S.StepPassword, shows: "password" })).toBe("under");
    expect(at({ view: "secret", step: S.StepPassword, shows: "password", lastTry: true })).toBe("under");
  });
  // R8: a blocked PIN offers it in the foot, as No match does.
  it("stands in the foot at a blocked PIN, and not at a Blocked step drawn on another view", () => {
    expect(at({ view: "blocked", step: S.StepBlocked })).toBe("foot");
    expect(at({ view: "blocked", step: S.StepPIN })).toBe("");
    expect(at({ view: "secret", step: S.StepBlocked, shows: "none" })).toBe("");
  });
  it("is nowhere when the switch is not offered: another act, the second half, once taken", () => {
    const places = [
      {},
      { view: "secret" as View, step: S.StepPIN, shows: "pin" },
      { view: "secret" as View, step: S.StepPIN, shows: "both", lastTry: true },
      { view: "edge" as View, step: S.StepNoMatch },
      { view: "blocked" as View, step: S.StepBlocked },
      { view: "secret" as View, step: S.StepPassword, shows: "password" },
    ];
    for (const o of places) expect(at({ ...o, offered: false })).toBe("");
  });
  // The rule joined to offersRecoverySwitch, as the panel joins them: by
  // the act, the half and the vault, at the two places R8 and R9 add.
  it("offers the blocked PIN's and the password retry's switch in every act's proof, never in a second half", () => {
    const vault = [{ type: "hardware" }, { type: "recovery" }];
    const where = (kind: string, act: { act: string; type?: string; withRecoveryKey?: boolean } | null, slots: { type: string }[], second: boolean) => {
      const offered = offersRecoverySwitch({ kind }, act, slots, second);
      return [at({ offered, view: "blocked", step: S.StepBlocked }), at({ offered, view: "secret", step: S.StepPassword, shows: "password" })];
    };
    expect(where("enroll", { act: "enroll", type: "token" }, vault, false)).toEqual(["foot", "under"]);
    expect(where("enroll", { act: "enroll", type: "recovery" }, vault, false)).toEqual(["foot", "under"]);
    // The second half: the new YubiKey's blocked PIN, Cancel alone.
    expect(where("enroll", { act: "enroll", type: "token" }, vault, true)).toEqual(["", ""]);
    // Every other act on the page (ruled 2026-11-29), the same two places.
    expect(where("remove", { act: "remove", type: "hardware" }, vault, false)).toEqual(["foot", "under"]);
    expect(where("rotate", { act: "rotate" }, vault, false)).toEqual(["foot", "under"]);
    expect(where("rename", null, vault, false)).toEqual(["foot", "under"]);
    // Begun with the switch already, a vault without a recovery key.
    expect(where("enroll", { act: "enroll", type: "token", withRecoveryKey: true }, vault, false)).toEqual(["", ""]);
    expect(where("enroll", { act: "enroll", type: "token" }, [{ type: "hardware" }, { type: "hardware" }], false)).toEqual(["", ""]);
    expect(where("rotate", null, [{ type: "hardware" }, { type: "hardware" }], false)).toEqual(["", ""]);
  });
  it("puts Use recovery key beside Cancel at a blocked PIN where it is offered, and Cancel alone where it is not", () => {
    const blocked = { over: false, view: "blocked" as View, asks: false, again: true, step: S.StepBlocked };
    expect(dialogFoot({ ...blocked, recovery: at({ view: "blocked", step: S.StepBlocked }) === "foot" })).toEqual(["recovery", "cancel"]);
    expect(dialogFoot({ ...blocked, recovery: at({ view: "blocked", step: S.StepBlocked, offered: false }) === "foot" })).toEqual(["cancel"]);
    expect(dialogFoot(blocked)).toEqual(["cancel"]);
    // The password retry asks: Continue beside Cancel, the switch under the form.
    expect(dialogFoot({ over: false, view: "secret", asks: true, again: true, recovery: at({ view: "secret", step: S.StepPassword, shows: "password" }) === "foot", step: S.StepPassword })).toEqual(["continue", "cancel"]);
  });
  it("says the blocked PIN's way out on its bar only where the foot offers it", () => {
    expect(blockedMeansOf("foot")).toBe(ceremonyCopy.blockedMeansProve);
    expect(blockedMeansOf("")).toBe(ceremonyCopy.blockedMeans);
    expect(blockedMeansOf(at({ view: "blocked", step: S.StepBlocked }))).toBe("It will not accept a PIN until it is reset; your recovery key can prove it is you instead.");
    expect(blockedMeansOf(at({ view: "blocked", step: S.StepBlocked, offered: false }))).toBe("It will not accept a PIN until it is reset.");
  });
  it("leaves the foot's Use recovery key to No match and Blocked alone", () => {
    expect(dialogFoot({ over: false, view: "secret", asks: true, again: true, recovery: at({ view: "secret", step: S.StepPIN, shows: "pin" }) === "foot", step: S.StepPIN })).toEqual(["continue", "cancel"]);
    expect(dialogFoot({ over: false, view: "secret", asks: true, again: true, recovery: true, step: S.StepPIN })).toEqual(["continue", "cancel"]);
    expect(dialogFoot({ over: false, view: "edge", asks: false, again: true, recovery: at({ view: "edge", step: S.StepNoMatch }) === "foot", step: S.StepNoMatch })).toEqual(["recovery", "cancel"]);
  });
});

// The second half asks the new YubiKey's PIN alone (ruled 2026-11-06, R4):
// the core never asks the vault's password there.
describe("mergesPassword", () => {
  const S = CeremonyStep;
  it("merges only the proof by YubiKey on a vault whose password is on", () => {
    expect(mergesPassword({ entangled: true, way: "token", second: false })).toBe(true);
    expect(mergesPassword({ entangled: true, way: "token", second: true })).toBe(false);
    expect(mergesPassword({ entangled: true, way: "token", choose: true, second: false })).toBe(false);
    expect(mergesPassword({ entangled: false, way: "token", second: false })).toBe(false);
    expect(mergesPassword({ entangled: true, way: "recovery", second: false })).toBe(false);
  });

  // The panel's two pre-effects, in their order: the halves first, then the
  // form with merged read from them (CeremonyPanel).
  function forms(entangled: boolean, way: Way, steps: { step: CeremonyStep; promptId?: string; removeLabel?: string; error?: string }[]): string[] {
    let halves = NO_HALVES;
    let tracked: Tracked = NO_TRACK;
    return steps.map((e, i) => {
      const c = { ...ev("enroll", e.step, e.promptId ?? ""), seq: i + 1, removeLabel: e.removeLabel ?? "", error: (e.error ?? "") as never };
      halves = halvesAfter(halves, c);
      tracked = track(tracked, c, mergesPassword({ entangled, way, choose: c.choose, second: halves.phase >= 1 }));
      return tracked.form.shows;
    });
  }
  it("draws the new YubiKey's PIN alone after the reader was seen empty between the halves (the owner's 33.png)", () => {
    const shows = forms(true, "token", [
      { step: S.StepWaitingForKey },
      { step: S.StepPIN, promptId: "p1" },
      { step: S.StepPassword, promptId: "w1" },
      { step: S.StepDeriving },
      { step: S.StepTouch },
      { step: S.StepDeriving },
      { step: S.StepSwapKey, removeLabel: "Desk" },
      { step: S.StepSwapKey },
      { step: S.StepWaitingForKey },
      { step: S.StepPIN, promptId: "p2" },
    ]);
    expect(shows[1]).toBe("both");
    expect(shows[2]).toBe("password");
    expect(shows.at(-1)).toBe("pin");
  });
  it("draws it alone after an already-unlocks wait, and after a swap with no empty reader", () => {
    const tail = [
      { step: S.StepSwapKey },
      { step: S.StepWaitingForKey },
      { step: S.StepSwapKey, removeLabel: "YubiKey 35678166", error: "vault.duplicate_slot" },
      { step: S.StepSwapKey },
      { step: S.StepWaitingForKey },
      { step: S.StepPIN, promptId: "p2" },
    ];
    expect(forms(true, "token", [{ step: S.StepWaitingForKey }, { step: S.StepPIN, promptId: "p1" }, { step: S.StepSwapKey, removeLabel: "Desk" }, ...tail]).at(-1)).toBe("pin");
    expect(forms(true, "token", [{ step: S.StepWaitingForKey }, { step: S.StepPIN, promptId: "p1" }, { step: S.StepSwapKey, removeLabel: "Desk" }, { step: S.StepPIN, promptId: "p2" }]).at(-1)).toBe("pin");
    // A proof by recovery key never merged; its second half neither.
    expect(forms(true, "recovery", [{ step: S.StepRecovery, promptId: "r1" }, { step: S.StepDeriving }, ...tail]).at(-1)).toBe("pin");
  });
});

// The already-unlocks wait (ruled 2026-11-06, R1 and R5) is told from the
// proving YubiKey's swap by the core's note on it.
describe("enrolledAlready", () => {
  const S = CeremonyStep;
  it("is the swap with an unlock method named and the duplicate note", () => {
    expect(enrolledAlready({ step: S.StepSwapKey, removeLabel: "YubiKey 35678166", error: "vault.duplicate_slot" })).toBe(true);
    expect(enrolledAlready({ step: S.StepSwapKey, removeLabel: "YubiKey 35678166", error: "" })).toBe(false);
    expect(enrolledAlready({ step: S.StepSwapKey, removeLabel: "", error: "" })).toBe(false);
    expect(enrolledAlready({ step: S.StepFailed, removeLabel: "", error: "vault.duplicate_slot" })).toBe(false);
    expect(enrolledAlready(null)).toBe(false);
  });
  it("draws both waits on the swap's view, never a failure's", () => {
    const c = { ...ev("enroll", S.StepSwapKey), removeLabel: "YubiKey 35678166", error: "vault.duplicate_slot" as never };
    expect(dialogViewOf({ c, way: "token", passed: true })).toBe("swap");
    expect(dialogFoot({ over: false, view: "swap", asks: false, again: true, step: S.StepSwapKey })).toEqual(["cancel"]);
  });
});

// Add an unlock method…'s list (ruled 2026-11-06, R6).
describe("addKinds", () => {
  it("has no Password on a vault with a YubiKey, and all three on one without", () => {
    expect(addKinds(true)).toEqual(["token", "recovery"]);
    expect(addKinds(false)).toEqual(["token", "password", "recovery"]);
  });
  it("falls a remembered Password back to the YubiKey where the list has none, and keeps every other choice", () => {
    expect(addKindFor("password", true)).toBe("token");
    expect(addKindFor("password", false)).toBe("password");
    expect(addKindFor("recovery", true)).toBe("recovery");
    expect(addKindFor("token", true)).toBe("token");
  });
  // Ruled 2026-11-29: Add opens on the list's first entry, never the kind
  // chosen last time; a command's preset is kept where the list holds it.
  it("opens on the list's first entry, the YubiKey, unless a command presets the kind", () => {
    expect(addOpensOn(true)).toBe("token");
    expect(addOpensOn(false)).toBe("token");
    expect(addOpensOn(true)).toBe(addKinds(true)[0]);
    expect(addOpensOn(true, "recovery")).toBe("recovery");
    expect(addOpensOn(false, "password")).toBe("password");
    expect(addOpensOn(true, "password")).toBe("token");
  });
});

// Switch to a YubiKey… (ruled 2026-11-07): drawn as an enrolment's two
// halves, its proof's recovery-key switch with a new password only, and the
// refusal another YubiKey could pass answered in the foot.
describe("Switch to a YubiKey… in the dialog's panel", () => {
  const sw = (step: CeremonyStep, o: Partial<CeremonyState> = {}): CeremonyState => ({ ...ev("toToken", step), ...o });
  it("draws the enrolment's two halves, turned by the new password or the new YubiKey's wait", () => {
    expect(twoHalves("toToken")).toBe(true);
    expect(twoHalves("enroll")).toBe(true);
    expect(twoHalves("entangle")).toBe(false);
    let h = halvesAfter(NO_HALVES, { ...sw(CeremonyStep.StepPassword, { promptId: "p1" }), seq: 2 });
    expect(h.phase).toBe(0);
    h = halvesAfter(h, { ...sw(CeremonyStep.StepPassword, { promptId: "p2", choose: true }), seq: 3 });
    expect(h.phase).toBe(1);
    expect(halvesAfter({ seq: 2, phase: 0 }, { ...sw(CeremonyStep.StepSwapKey), seq: 4 }).phase).toBe(1);
    expect(halvesAfter({ seq: 4, phase: 1 }, { ...sw(CeremonyStep.StepDone), seq: 9 }).phase).toBe(PAST);
    // The new YubiKey's wait or PIN turns it even where the SwapKey before
    // it was not seen; the proof's own steps and the opening wait do not.
    expect(halvesAfter({ seq: 3, phase: 0 }, { ...sw(CeremonyStep.StepWaitingForKey, { method: "password" }), seq: 5 }).phase).toBe(1);
    expect(halvesAfter({ seq: 3, phase: 0 }, { ...sw(CeremonyStep.StepPIN, { promptId: "n", method: "recovery" }), seq: 5 }).phase).toBe(1);
    expect(halvesAfter(NO_HALVES, { ...sw(CeremonyStep.StepWaitingForKey), seq: 1 }).phase).toBe(0);
    // The opening wait of an act begun again in the same dialog (Use recovery
    // key instead, Start again) names no way yet, and stays in the first half.
    expect(halvesAfter({ seq: 3, phase: 0 }, { ...sw(CeremonyStep.StepWaitingForKey), seq: 7 }).phase).toBe(0);
    expect(halvesAfter({ seq: 1, phase: 0 }, { ...sw(CeremonyStep.StepDeriving), seq: 3 }).phase).toBe(0);
    expect(halvesAfter({ seq: 1, phase: 0 }, { ...sw(CeremonyStep.StepRecovery, { promptId: "r" }), seq: 3 }).phase).toBe(0);
    // An enrolment keeps its own rule: its proof waits for a YubiKey.
    expect(halvesAfter({ seq: 3, phase: 0 }, { ...ev("enroll", CeremonyStep.StepPIN, "p"), seq: 5 }).phase).toBe(0);
  });
  it("offers the recovery key under the proof's password with a new password only, in the first half", () => {
    const a = { act: "toToken", keepPassword: false };
    expect(offersRecoverySwitch({ kind: "toToken" }, a, [], false)).toBe(true);
    expect(offersRecoverySwitch({ kind: "toToken" }, { ...a, keepPassword: true }, [], false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "toToken" }, { ...a, withRecoveryKey: true }, [], false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "toToken" }, a, [], true)).toBe(false);
    expect(offersRecoverySwitch({ kind: "toToken" }, { act: "enroll", type: "token" }, [], false)).toBe(false);
    expect(offersRecoverySwitch({ kind: "toToken" }, null, [], false)).toBe(false);
    // Where it stands: under the password asked alone, as the house's rule says.
    expect(recoverySwitchAt({ offered: true, view: "secret", step: CeremonyStep.StepPassword, insertStep: CeremonyStep.StepWaitingForKey, found: false, shows: "password", sends: false, lastTry: false })).toBe("under");
  });
  it("asks for another YubiKey at a refusal another could pass, and only there", () => {
    expect(anotherAsked(sw(CeremonyStep.StepBlocked, { promptId: "a1", error: "token.pin_blocked" as never }))).toBe(true);
    // Both no-free-slot codes (Amendment A of FORMAT Revision 3) and a
    // YubiKey that cannot make the key (ruling 4), as keys.go anotherHelps.
    for (const code of ["token.no_empty_slot", "token.no_empty_slot_fixed", "token.not_usable", "token.proof", "token.cannot_make"]) {
      expect(anotherAsked(sw(CeremonyStep.StepFailed, { promptId: "a1", error: code as never })), code).toBe(true);
    }
    // The occupied slot found after all is no refusal another passes.
    expect(anotherAsked(sw(CeremonyStep.StepFailed, { promptId: "a1", error: "token.slot_occupied" as never }))).toBe(false);
    // A final Failed that still names the PIN's prompt is an end.
    expect(anotherAsked(sw(CeremonyStep.StepFailed, { promptId: "pin-1", error: "ceremony.cancelled" as never }))).toBe(false);
    expect(anotherAsked(sw(CeremonyStep.StepFailed, { promptId: "", error: "token.proof" as never }))).toBe(false);
    expect(anotherAsked(sw(CeremonyStep.StepFailed, { promptId: "x", error: "io" as never }))).toBe(false);
    expect(anotherAsked({ ...ev("enroll", CeremonyStep.StepBlocked, "a1"), error: "token.pin_blocked" as never })).toBe(false);
    expect(dialogFoot({ over: false, view: "blocked", asks: false, again: true, another: true, step: CeremonyStep.StepBlocked })).toEqual(["another", "cancel"]);
    expect(dialogFoot({ over: false, view: "failed", asks: false, again: true, another: true, step: CeremonyStep.StepFailed })).toEqual(["another", "cancel"]);
  });
  it("keeps a cancel after a key was made as an end with Close, and lets every other cancel go", () => {
    const kept = sw(CeremonyStep.StepFailed, { error: "ceremony.cancelled" as never, generated: true });
    expect(keptAfterCancel(kept)).toBe(true);
    expect(keptAfterCancel({ ...kept, generated: false })).toBe(false);
    expect(keptAfterCancel({ ...kept, kind: "enroll" })).toBe(false);
    expect(keptAfterCancel({ ...kept, error: "io" as never })).toBe(false);
    expect(dialogViewOf({ c: kept, way: "password" })).toBe("failed");
    expect(dialogFoot({ over: true, view: "failed", asks: false, again: false })).toEqual(["close"]);
  });
  it("ends on the neutral done view, which always says what now opens the vault", () => {
    expect(endsWithMore(sw(CeremonyStep.StepDone))).toBe(true);
    expect(endsWithMore(sw(CeremonyStep.StepFailed))).toBe(false);
    expect(nothingChanged({ kind: "toToken", error: "io" })).toBe(true);
    expect(nothingChanged({ kind: "toToken", error: "vault.indeterminate" })).toBe(false);
  });
});
