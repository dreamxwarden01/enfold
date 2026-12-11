import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { VaultStatus } from "./api";
import { PEEK_DEFAULT, peekAfter, peekKey, peekName } from "./firstwayin";
import type { PeekEvent } from "./firstwayin";

// The review's own checks of the eyes and the outcome (ruled 2026-12-10, the second
// hardware pass), independent of the builder's tests. The store is driven
// with the event orders read from internal/app (keys.go CreateVault and
// enterCreated, ceremony.go finish) and from tools/uimock/server.py, before
// and after its change.

const m = vi.hoisted(() => ({
  handlers: {} as Record<string, (e: { data: unknown }) => void>,
  Status: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: (name: string, fn: (e: { data: unknown }) => void) => {
      m.handlers[name] = fn;
    },
  },
  System: { invoke: vi.fn() },
  Call: { ByID: vi.fn() },
  CancellablePromise: Promise,
  Create: new Proxy({}, { get: () => () => (v: unknown) => v }),
}));

vi.mock("./api", async () => {
  const actual = await vi.importActual<typeof import("./api")>("./api");
  const never = () => new Promise(() => {});
  return {
    ...actual,
    Archive: { Stat: never, Page: never, Children: never, CancelOp: never },
    Archives: { List: async () => [], Leave: never, Open: never, OpenPath: never, Close: never, CloseAll: async () => [], CheckFiles: never, ReclaimSpace: never },
    Shell: { DragOut: never, CloseDecided: never, QuitDecided: never, PendingOpen: async () => ({ seq: 0, path: "", rest: null }) },
    Vault: { Status: m.Status, Activity: vi.fn(), LastExportAt: never, Lock: async () => undefined, BackupStatus: never },
    Keys: { Slots: never, EntangledState: never },
    Settings: { Get: never, Set: async () => undefined },
  };
});

type Store = typeof import("./state.svelte").store;
let store: Store;
beforeEach(async () => {
  vi.resetModules();
  for (const k of Object.keys(m.handlers)) delete m.handlers[k];
  m.Status.mockReset().mockReturnValue(new Promise(() => {}));
  store = (await import("./state.svelte")).store;
  store.boot();
});
afterEach(() => {
  vi.useRealTimers();
});

const cer = (seq: number, kind: string, step: string, extra: Record<string, unknown> = {}) => ({ seq, kind, step, method: "", promptId: "", choose: false, error: "", archives: 0, ...extra });
const ev = (seq: number, kind: string, step: string, extra: Record<string, unknown> = {}) => m.handlers["vault.ceremony"]({ data: cer(seq, kind, step, extra) });
const st = (seq: number, state: string, ceremony: unknown = null) =>
  m.handlers["vault.state"]({ data: { seq, state, openArchives: 0, ops: [], ceremony } as unknown as VaultStatus });

describe("the outcome after a creation, in every order seen", () => {
  it("the mock's new order (server.py create_vault): Unlocked carrying Deriving, the key's event, its repeat, a last status: nothing at the first lock", () => {
    st(1, "none");
    st(2, "unlocking", cer(2, "create", "waiting_for_key"));
    ev(3, "create", "deriving");
    st(4, "unlocked", cer(3, "create", "deriving"));
    ev(5, "create", "recovery", { slotLabel: "/s/a" });
    ev(6, "create", "recovery", { slotLabel: "/s/a" });
    st(7, "unlocked");
    expect(store.outcome).toBeNull();
    st(8, "locked");
    expect(store.outcome).toBeNull();
  });

  it("the mock's old order (the key's event, then Unlocked) also leaves nothing, which is why it hid the bug", () => {
    st(1, "none");
    st(2, "unlocking");
    ev(3, "create", "recovery", { slotLabel: "/s/a" });
    st(4, "unlocked");
    st(5, "locked");
    expect(store.outcome).toBeNull();
  });

  it("a lock landing between the key's event and finish's final event: the final event lands Locked and the line stands (true: created, now locked)", () => {
    st(1, "none");
    st(2, "unlocking");
    ev(3, "create", "deriving");
    st(4, "unlocked");
    ev(5, "create", "recovery", { slotLabel: "/s/a" });
    st(6, "locked");
    ev(7, "create", "recovery", { slotLabel: "/s/a" });
    st(8, "locked");
    expect(store.outcome).toEqual({ kind: "create", archives: 0 });
  });

  it("a finished setup, which ends Unlocked, keeps nothing, and a setup's end is never kept anyway", () => {
    st(1, "locked");
    st(2, "unlocking");
    ev(3, "setup", "recovery", { promptId: "rk", method: "recovery" });
    ev(4, "setup", "done");
    st(5, "unlocked");
    st(6, "locked");
    expect(store.outcome).toBeNull();
  });

  for (const kind of ["import", "verify"]) {
    it(`${kind}: kept at rest while Locked, gone after an unlock and a lock`, () => {
      st(1, "locked");
      st(2, "unlocking");
      ev(3, kind, "recovery", { promptId: "rk", method: "recovery" });
      ev(4, kind, "done", { archives: 4 });
      st(5, "locked");
      expect(store.outcome).toEqual({ kind, archives: 4 });
      st(6, "unlocked");
      expect(store.outcome).toBeNull();
      st(7, "locked");
      expect(store.outcome).toBeNull();
    });
  }

  it("a test of a backup ended while unlocked (not reachable in the core) is not kept for the next lock", () => {
    st(1, "unlocked");
    ev(2, "verify", "done", { archives: 2 });
    st(3, "locked");
    expect(store.outcome).toBeNull();
  });
});

describe("the eyes and the key", () => {
  const events: PeekEvent[] = ["sent", "closed", "untick", "away", "locked"];
  it("each event but the press hides each row, from every state", () => {
    for (const first of [false, true]) {
      for (const again of [false, true]) {
        for (const e of events) expect(peekAfter({ first, again }, e)).toEqual({ first: false, again: false });
      }
    }
  });

  it("a press turns its own row only, never mutates the state it was given, and the default is both hidden", () => {
    expect(PEEK_DEFAULT).toEqual({ first: false, again: false });
    const s = { first: false, again: true };
    expect(peekAfter(s, "press", "first")).toEqual({ first: true, again: true });
    expect(peekAfter(s, "press", "again")).toEqual({ first: false, again: false });
    expect(s).toEqual({ first: false, again: true });
  });

  it("Alt+F8 alone is the key: no other modifier, no other key, not while composing", () => {
    const k = (key: string, alt: boolean, ctrl = false, shift = false, meta = false, composing = false) => peekKey({ key, alt, ctrl, shift, meta, composing });
    expect(k("F8", true)).toBe(true);
    expect(k("F8", false)).toBe(false);
    expect(k("Alt", true)).toBe(false);
    expect(k("F8", true, true)).toBe(false);
    expect(k("F8", true, false, true)).toBe(false);
    expect(k("F8", true, false, false, true)).toBe(false);
    expect(k("F8", true, false, false, false, true)).toBe(false);
    expect(k("F7", true)).toBe(false);
  });

  it("names each eye by its own row with the key", () => {
    expect(peekName(false)).toBe("Show password (Alt+F8)");
    expect(peekName(true)).toBe("Hide password (Alt+F8)");
  });
});
