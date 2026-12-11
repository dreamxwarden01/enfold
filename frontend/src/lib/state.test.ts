import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ArchiveStat, ArchiveSummary, DragOutResult, FileRow, OpView, Page, VaultStatus } from "./api";
import { railChildren } from "./rail";

// The store's ordering rules (APP.md §2.4, §6, ruled 2026-09-10): which
// reply is applied and which is dropped, what a navigation clears, and
// when the boot gate opens. The services are mocked at the binding, so
// each test hands the store the replies in the order it chooses — a
// delayed one after a newer one, an event before the first reply — and
// the runtime is a stub that records the handlers boot() subscribes.

const m = vi.hoisted(() => ({
  handlers: {} as Record<string, (e: { data: unknown }) => void>,
  Stat: vi.fn(),
  Page: vi.fn(),
  Children: vi.fn(),
  Status: vi.fn(),
  List: vi.fn(),
  Leave: vi.fn(),
  Open: vi.fn(),
  OpenPath: vi.fn(),
  DragOut: vi.fn(),
  CloseDecided: vi.fn(),
  QuitDecided: vi.fn(),
  PendingOpen: vi.fn(),
  invoke: vi.fn(),
  Lock: vi.fn(),
  Close: vi.fn(),
  CloseAll: vi.fn(),
  BackupStatus: vi.fn(),
  LastExportAt: vi.fn(),
  Slots: vi.fn(),
  SettingsGet: vi.fn(),
  SettingsSet: vi.fn(),
  CheckFiles: vi.fn(),
  CancelOp: vi.fn(),
  ReclaimSpace: vi.fn(),
}));

vi.mock("@wailsio/runtime", () => ({
  Events: {
    On: (name: string, fn: (e: { data: unknown }) => void) => {
      m.handlers[name] = fn;
    },
  },
  System: { invoke: m.invoke },
  Call: { ByID: vi.fn() },
  CancellablePromise: Promise,
  Create: new Proxy({}, { get: () => () => (v: unknown) => v }),
}));

vi.mock("./api", async () => {
  const actual = await vi.importActual<typeof import("./api")>("./api");
  const never = () => new Promise(() => {});
  return {
    ...actual,
    Archive: { Stat: m.Stat, Page: m.Page, Children: m.Children, CancelOp: m.CancelOp },
    Archives: { List: m.List, Leave: m.Leave, Open: m.Open, OpenPath: m.OpenPath, Close: m.Close, CloseAll: m.CloseAll, CheckFiles: m.CheckFiles, ReclaimSpace: m.ReclaimSpace },
    Shell: { DragOut: m.DragOut, CloseDecided: m.CloseDecided, QuitDecided: m.QuitDecided, PendingOpen: m.PendingOpen },
    Vault: { Status: m.Status, Activity: vi.fn(), LastExportAt: m.LastExportAt, Lock: m.Lock, BackupStatus: m.BackupStatus },
    Keys: { Slots: m.Slots, EntangledState: never },
    Settings: { Get: m.SettingsGet, Set: m.SettingsSet },
  };
});

type Store = typeof import("./state.svelte").store;
// The grace a self-drop's flight waits for its landing (the store's own
// SELF_DROP_GRACE; the module is re-imported per test, so the number is
// pinned here).
const SELF_DROP_GRACE = 1000;

const ROOT = "0".repeat(32);

function deferred<T>() {
  let resolve!: (v: T) => void;
  let reject!: (e: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function row(id: string, isDir = false): FileRow {
  return { id, parentId: ROOT, isDir, name: id, path: id, size: 1, storage: "raw", savedPercent: 0, modifiedAt: 1 };
}

function reply(seq: number, ids: string[], total: number, crumbs = [{ id: ROOT, name: "A" }]): Page {
  return { seq, rows: ids.map((id) => row(id, id.startsWith("d"))), total, crumbs };
}

function stat(seq: number): ArchiveStat {
  return { seq, id: "a", name: "A", size: 0, files: 0, records: 0, freeSpace: 0, keyVersion: 1, lastSavedAt: 0, state: "open", receiptOwed: false } as ArchiveStat;
}

function status(seq: number, state: string): VaultStatus {
  return { seq, state, openArchives: 0, ops: [] } as unknown as VaultStatus;
}

// A fresh store for every test: the module is a singleton.
let store: Store;
beforeEach(async () => {
  vi.resetModules();
  for (const k of Object.keys(m.handlers)) delete m.handlers[k];
  m.Stat.mockReset();
  m.Page.mockReset();
  m.Children.mockReset();
  m.Status.mockReset();
  m.List.mockReset().mockResolvedValue([]);
  m.Leave.mockReset().mockResolvedValue(undefined);
  m.Open.mockReset().mockResolvedValue(stat(1));
  m.OpenPath.mockReset();
  m.DragOut.mockReset();
  m.CloseDecided.mockReset().mockResolvedValue(undefined);
  m.QuitDecided.mockReset().mockResolvedValue(undefined);
  m.PendingOpen.mockReset().mockResolvedValue({ seq: 0, path: "", rest: null });
  m.invoke.mockReset();
  m.Lock.mockReset().mockResolvedValue(undefined);
  m.Close.mockReset().mockResolvedValue(undefined);
  m.CloseAll.mockReset().mockResolvedValue([]);
  m.BackupStatus.mockReset().mockResolvedValue({ at: 0, archives: 0, missing: 0, rekeyed: 0, vaultRekeyed: false, keysReplaced: false });
  // Both answer nothing unless a test says otherwise, as they always did.
  m.LastExportAt.mockReset().mockImplementation(() => new Promise(() => {}));
  m.Slots.mockReset().mockImplementation(() => new Promise(() => {}));
  m.SettingsGet.mockReset().mockImplementation(() => new Promise(() => {}));
  m.SettingsSet.mockReset().mockResolvedValue(undefined);
  m.CancelOp.mockReset().mockResolvedValue(undefined);
  m.ReclaimSpace.mockReset();
  store = (await import("./state.svelte")).store;
});
afterEach(() => {
  vi.useRealTimers();
});

// open lists the root of archive "a" at Seq 1 with the rows given.
async function open(ids: string[], total = ids.length) {
  store.current = "a";
  m.Page.mockResolvedValueOnce(reply(1, ids, total));
  await store.loadPage();
}

describe("the header's tick and Ctrl+A (selectFolder)", () => {
  it("applies the Children reply only to the selection it was asked over — a change meanwhile stands", async () => {
    await open(["x", "y"], 3);
    store.selectClick("x");
    const d = deferred<{ id: string; isDir: boolean }[]>();
    m.Children.mockReturnValueOnce(d.promise);
    const p = store.selectFolder();
    store.clearSelection(); // the blank click while the reply is on its way
    d.resolve([{ id: "x", isDir: false }, { id: "y", isDir: false }, { id: "z", isDir: true }]);
    await p;
    expect(store.sel.ids.size).toBe(0);
  });

  it("ticks the whole folder — every id Children answers — when nothing changed meanwhile", async () => {
    await open(["x", "y"], 3);
    store.selectClick("x");
    m.Children.mockResolvedValueOnce([{ id: "x", isDir: false }, { id: "y", isDir: false }, { id: "z", isDir: true }]);
    await store.selectFolder();
    expect([...store.sel.ids].sort()).toEqual(["x", "y", "z"]);
    expect(store.sel.anchor).toBe("x");
  });
});

describe("a sort change (setSort)", () => {
  it("makes the listing stale at once: no page is added to it until the new order's first page lands", async () => {
    await open(["a", "b"], 4);
    const first = deferred<Page>();
    m.Page.mockReturnValueOnce(first.promise);
    const sorting = store.setSort({ key: "name", desc: true, nameDesc: true });
    // The scroll asks for more while the first page of the new order is
    // still on its way: nothing is asked, and the pending request is not
    // superseded by a page of the old order.
    await store.loadMore();
    expect(m.Page).toHaveBeenCalledTimes(2);
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "b"]); // the old rows, kept until then
    first.resolve(reply(1, ["b", "a"], 4));
    await sorting;
    expect(store.page?.rows.map((r) => r.id)).toEqual(["b", "a"]);
    // Now the listing is the new order's, and paging goes on from it.
    m.Page.mockResolvedValueOnce(reply(1, ["d", "c"], 4));
    await store.loadMore();
    expect(m.Page).toHaveBeenLastCalledWith("a", ROOT, "-name", 2, 1000);
    expect(store.page?.rows.map((r) => r.id)).toEqual(["b", "a", "d", "c"]);
  });
});

describe("paging (loadMore)", () => {
  it("is one request at a time, and pages on once the reply is applied", async () => {
    await open(["a", "b"], 4);
    const d = deferred<Page>();
    m.Page.mockReturnValueOnce(d.promise);
    const p = store.loadMore();
    await store.loadMore(); // refused while one is in flight
    expect(m.Page).toHaveBeenCalledTimes(2);
    d.resolve(reply(1, ["c", "d"], 4));
    await p;
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "b", "c", "d"]);
  });

  it("clears its in-flight mark when a navigation supersedes it, so the new folder pages", async () => {
    await open(["a", "b"], 4);
    const stale = deferred<Page>();
    m.Page.mockReturnValueOnce(stale.promise);
    const p = store.loadMore();
    m.Page.mockResolvedValueOnce(reply(1, ["e", "f"], 3, [{ id: ROOT, name: "A" }, { id: "d1", name: "d1" }]));
    await store.enterDir("d1", "d1");
    stale.resolve(reply(1, ["c", "d"], 4)); // the old folder's page, answered late
    await p;
    expect(store.page?.rows.map((r) => r.id)).toEqual(["e", "f"]); // dropped
    m.Page.mockResolvedValueOnce(reply(1, ["g"], 3, [{ id: ROOT, name: "A" }, { id: "d1", name: "d1" }]));
    await store.loadMore();
    expect(m.Page).toHaveBeenCalledTimes(4);
    expect(store.page?.rows.map((r) => r.id)).toEqual(["e", "f", "g"]);
  });

  it("clears it on an error, so the next scroll asks again", async () => {
    await open(["a", "b"], 4);
    m.Page.mockRejectedValueOnce(new Error("internal"));
    await store.loadMore();
    m.Page.mockResolvedValueOnce(reply(1, ["c", "d"], 4));
    await store.loadMore();
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "b", "c", "d"]);
  });

  it("clears it when the archive is left, so the next archive pages", async () => {
    await open(["a", "b"], 4);
    const stale = deferred<Page>();
    m.Page.mockReturnValueOnce(stale.promise);
    const p = store.loadMore();
    store.leaveArchive();
    stale.resolve(reply(1, ["c", "d"], 4));
    await p;
    expect(store.page).toBeNull();
    await open(["x", "y"], 3);
    m.Page.mockResolvedValueOnce(reply(1, ["z"], 3));
    await store.loadMore();
    expect(store.page?.rows.map((r) => r.id)).toEqual(["x", "y", "z"]);
  });
});

describe("re-reading the archive (refreshArchive)", () => {
  it("drops a reply to a superseded request, so an older Stat never stands over a newer one", async () => {
    await open(["a"]);
    const s1 = deferred<ArchiveStat>();
    const s2 = deferred<ArchiveStat>();
    m.Stat.mockReturnValueOnce(s1.promise).mockReturnValueOnce(s2.promise);
    m.Page.mockResolvedValue(reply(12, ["a", "n"], 2));
    const p1 = store.refreshArchive();
    const p2 = store.refreshArchive();
    s2.resolve(stat(12));
    await p2;
    expect(store.stat?.seq).toBe(12);
    s1.resolve(stat(11)); // answered late, for the request before
    await p1;
    expect(store.stat?.seq).toBe(12);
    expect(store.page?.seq).toBe(12);
  });

  it("drops a Stat older than the revision archive.changed announced, which the handler records", async () => {
    vi.useFakeTimers();
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
    await open(["a"]);
    const s = deferred<ArchiveStat>();
    m.Stat.mockReturnValueOnce(s.promise);
    m.handlers["archive.changed"]({ data: { id: "a", seq: 12 } });
    expect(m.Stat).toHaveBeenCalledTimes(1);
    s.resolve(stat(11)); // a Stat taken before the change it was asked after
    await s.promise;
    await Promise.resolve();
    expect(store.stat).toBeNull(); // nothing accepted: the tree it describes is older than the one announced
    expect(m.Page).toHaveBeenCalledTimes(1); // and no listing was re-read off it
  });
});

// The list fills as an add goes (APP.md §2.3, §6; ruled 2026-11-03): the
// core commits an add at checkpoints, each with its archive.changed, and the
// page re-reads the open folder on every one, its own running add's
// included — the selection kept, the operation still running and the busy
// state it draws unchanged.
describe("an add's checkpoints (archive.changed while the page's own add runs)", () => {
  const running = { id: "op1", archiveId: "a", kind: "add", items: 4, done: 10, total: 40, finished: false, startedAt: 1, results: [] } as unknown as OpView;

  it("re-reads the folder at each one, keeping the selection and the running operation", async () => {
    vi.useFakeTimers();
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
    await open(["x"]);
    store.selectClick("x");
    m.handlers["op.progress"]({ data: running });
    for (const [seq, rows] of [
      [2, ["n1", "x"]],
      [3, ["n1", "n2", "x"]],
    ] as [number, string[]][]) {
      m.Stat.mockResolvedValueOnce(stat(seq));
      m.Page.mockResolvedValueOnce(reply(seq, rows, rows.length));
      m.handlers["archive.changed"]({ data: { id: "a", seq } });
      for (let i = 0; i < 6; i++) await Promise.resolve();
      expect(store.page?.rows.map((r) => r.id)).toEqual(rows);
      expect(store.stat?.seq).toBe(seq);
      expect([...store.sel.ids]).toEqual(["x"]);
      expect(store.ops["op1"]?.finished).toBe(false);
    }
    expect(m.Stat).toHaveBeenCalledTimes(2);
    expect(m.Page).toHaveBeenCalledTimes(3);
  });
});

// A re-read after archive.changed keeps the listing's depth (the outside
// audit of 2026-11-03, finding 3): with more than the first page held, the
// newer listing is read to as many rows before it replaces the old, so the
// deeper rows, the current row (keyed by id) and the scroll stay. The pages
// here are two rows, standing for PAGE_LIMIT's thousand.
describe("a re-read of a listing deeper than one page (refill)", () => {
  async function twoPages() {
    vi.useFakeTimers();
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
    await open(["a", "b"], 4);
    m.Page.mockResolvedValueOnce(reply(1, ["c", "d"], 4));
    await store.loadMore();
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "b", "c", "d"]);
    store.selectClick("d"); // the current row, on the second page
  }

  it("reads the newer listing to the rows held before it replaces them", async () => {
    await twoPages();
    m.Stat.mockResolvedValueOnce(stat(2));
    m.Page.mockResolvedValueOnce(reply(2, ["a", "n"], 5)).mockResolvedValueOnce(reply(2, ["b", "c"], 5));
    m.Children.mockResolvedValue(["a", "n", "b", "c", "d"].map((id) => row(id)));
    const seen: string[][] = [];
    m.handlers["archive.changed"]({ data: { id: "a", seq: 2 } });
    for (let i = 0; i < 10; i++) {
      seen.push(store.page?.rows.map((r) => r.id) ?? []);
      await Promise.resolve();
    }
    // Never the first page alone on the way: the old listing stands until
    // the new one is as deep.
    expect(seen.every((rows) => rows.length >= 4)).toBe(true);
    expect(store.page?.seq).toBe(2);
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "n", "b", "c"]);
    expect(m.Page).toHaveBeenNthCalledWith(3, "a", ROOT, "name", 0, 1000);
    expect(m.Page).toHaveBeenNthCalledWith(4, "a", ROOT, "name", 2, 1000);
    expect(m.Page).toHaveBeenCalledTimes(4);
    expect([...store.sel.ids]).toEqual(["d"]); // still in the folder, though past the rows read
    // And paging goes on from there.
    m.Page.mockResolvedValueOnce(reply(2, ["d"], 5));
    await store.loadMore();
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "n", "b", "c", "d"]);
  });

  it("starts again when the folder changes under the refill", async () => {
    await twoPages();
    m.Stat.mockResolvedValueOnce(stat(2));
    m.Page.mockResolvedValueOnce(reply(2, ["a", "n"], 5))
      .mockResolvedValueOnce(reply(3, ["n", "b"], 6)) // a newer Seq: not one listing with the page before
      .mockResolvedValueOnce(reply(3, ["a", "m"], 6))
      .mockResolvedValueOnce(reply(3, ["n", "b"], 6));
    m.handlers["archive.changed"]({ data: { id: "a", seq: 2 } });
    for (let i = 0; i < 16; i++) await Promise.resolve();
    expect(store.page?.seq).toBe(3);
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "m", "n", "b"]);
    expect(m.Page).toHaveBeenCalledTimes(6);
  });

  it("reads one page when one was held, as before", async () => {
    await open(["a", "b"], 4);
    m.Page.mockResolvedValueOnce(reply(2, ["a", "n"], 5));
    m.Stat.mockResolvedValueOnce(stat(2));
    await store.refreshArchive();
    expect(store.page?.rows.map((r) => r.id)).toEqual(["a", "n"]);
    expect(m.Page).toHaveBeenCalledTimes(2);
  });
});

describe("going up (focusAfter)", () => {
  const inD = [{ id: ROOT, name: "A" }, { id: "d1", name: "d1" }];

  it("keeps the folder just left until its row appears in a later page, and the next navigation clears it", async () => {
    store.current = "a";
    m.Page.mockResolvedValueOnce(reply(1, [], 0, inD));
    await store.enterDir("d1", "d1");
    m.Page.mockResolvedValueOnce(reply(1, ["x"], 2)); // the parent's first page, without d1
    await store.goUp();
    expect(store.dirId).toBe(ROOT);
    expect(store.focusAfter).toBe("d1"); // waited for, not dropped
    m.Page.mockResolvedValueOnce(reply(1, ["d1"], 2));
    await store.loadMore();
    expect(store.page?.rows.map((r) => r.id)).toEqual(["x", "d1"]);
    expect(store.focusAfter).toBe("d1"); // the page applies it once the row is on screen
    m.Page.mockResolvedValueOnce(reply(1, [], 0, inD));
    await store.enterDir("d1", "d1");
    expect(store.focusAfter).toBeNull();
  });
});

describe("after a Delete (deleted)", () => {
  // The user's real window, 2026-11-03: a run of files deleted below a
  // folder left the folder selected. A Delete leaves nothing selected, no
  // anchor, and no row waiting to select itself when the list is re-read.
  it("leaves the selection empty, with no anchor and no row waited for", async () => {
    store.current = "a";
    m.Page.mockResolvedValueOnce(reply(1, [], 0, [{ id: ROOT, name: "A" }, { id: "d1", name: "d1" }]));
    await store.enterDir("d1", "d1");
    m.Page.mockResolvedValueOnce(reply(1, ["x", "y", "z"], 4)); // the parent, d1 on a later page
    await store.goUp();
    expect(store.focusAfter).toBe("d1");
    store.selectClick("y");
    store.selectClick("z", { shift: true });
    expect(store.sel.ids.size).toBe(2);
    store.deleted();
    expect(store.sel.ids.size).toBe(0);
    expect(store.sel.anchor).toBeNull();
    expect(store.focusAfter).toBeNull();
  });
});

describe("the boot gate (booted)", () => {
  it("opens when the first Status call has answered, not on an event that lands first — and draws the newest status", async () => {
    vi.useFakeTimers();
    const first = deferred<VaultStatus>();
    m.Status.mockReturnValueOnce(first.promise);
    store.boot();
    m.handlers["vault.state"]({ data: status(5, "locked") });
    expect(store.status?.seq).toBe(5); // applied by its Seq
    expect(store.booted).toBe(false); // but the gate stays shut
    first.resolve(status(4, "unlocked")); // the reply, older than the event
    await first.promise;
    await Promise.resolve();
    expect(store.booted).toBe(true);
    expect(store.status?.seq).toBe(5); // the newest accepted, not the reply
  });

  it("opens on the reply itself when nothing landed before it", async () => {
    vi.useFakeTimers();
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await Promise.resolve();
    await Promise.resolve();
    expect(store.booted).toBe(true);
    expect(store.status?.state).toBe("unlocked");
  });

  it("shows the Retry line, not the lock scene, when the first call fails with nothing accepted", async () => {
    vi.useFakeTimers();
    m.Status.mockRejectedValueOnce(new Error("internal"));
    store.boot();
    await Promise.resolve();
    await Promise.resolve();
    expect(store.booted).toBe(false);
    expect(store.bootFailed).not.toBe("");
    expect(store.status).toBeNull();
  });

  it("opens on a failed call when an event was accepted meanwhile — there is a scene to draw", async () => {
    vi.useFakeTimers();
    const first = deferred<VaultStatus>();
    m.Status.mockReturnValueOnce(first.promise);
    store.boot();
    m.handlers["vault.state"]({ data: status(5, "locked") });
    first.reject(new Error("internal"));
    await first.promise.catch(() => {});
    await Promise.resolve();
    expect(store.booted).toBe(true);
    expect(store.bootFailed).toBe("");
    expect(store.status?.seq).toBe(5);
  });
});

// The operations a status carries (APP.md §2.4, ruled 2026-09-12): the
// snapshot is taken under the core's lock and emitted after it, so a
// newer op.progress may already have landed — a status carried by an
// event fills in what the page does not know and never overwrites what it
// tracks, and only a status the page asked for replaces them.
describe("the operations a status carries", () => {
  const op = (id: string, done: number, finished = false) =>
    ({ id, kind: "add", done, total: 100, items: 0, dragItems: 0, phase: "", startedAt: 1, finished, returned: 0 }) as unknown as OpView;
  const withOps = (seq: number, ops: OpView[]) => ({ seq, state: "unlocked", openArchives: 0, ops }) as unknown as VaultStatus;

  // The store booted on an empty status, ready to be told about ops.
  async function booted() {
    vi.useFakeTimers();
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await Promise.resolve();
    await Promise.resolve();
  }

  // A Status the page asks for, applied.
  async function asked(s: VaultStatus) {
    m.Status.mockResolvedValueOnce(s);
    void store.refreshAll();
    await Promise.resolve();
    await Promise.resolve();
  }

  it("fills in an operation the page has never seen", async () => {
    await booted();
    m.handlers["vault.state"]({ data: withOps(2, [op("o1", 10)]) });
    expect(store.ops["o1"]?.done).toBe(10);
  });

  it("leaves the progress the page already tracks alone", async () => {
    await booted();
    m.handlers["op.progress"]({ data: op("o1", 50) });
    m.handlers["vault.state"]({ data: withOps(2, [op("o1", 10), op("o2", 5)]) });
    expect(store.ops["o1"].done).toBe(50); // the event's older figure is not written back
    expect(store.ops["o2"].done).toBe(5); // and the one it did not know is filled in
  });

  it("replaces them from a status the page asked for", async () => {
    await booted();
    m.handlers["op.progress"]({ data: op("o1", 50) });
    await asked(withOps(3, [op("o1", 70)]));
    expect(store.ops["o1"].done).toBe(70);
  });

  it("never un-finishes an operation that has ended, asked for or not", async () => {
    await booted();
    m.handlers["op.progress"]({ data: op("o1", 100, true) });
    m.handlers["vault.state"]({ data: withOps(2, [op("o1", 60)]) });
    expect(store.ops["o1"].finished).toBe(true);
    await asked(withOps(3, [op("o1", 60)]));
    expect(store.ops["o1"].finished).toBe(true);
    expect(store.ops["o1"].done).toBe(100);
  });
});

// The one gesture's flight (APP.md §3, §6, ruled 2026-09-11, lib/dragout.ts):
// the store calls Shell.DragOut once and keeps the ids in flight until the
// answer and, for a self-drop, the WebView's landing add up to a verdict —
// a Move handed to the page, or nothing.
describe("the drag out in flight (beginDragOut)", () => {
  // The drag's folder Shell.DragOut answers, the manifest at its top, and
  // the items folder beneath it where every path handed out lies.
  const STAGING = "C:\\Users\\me\\AppData\\Local\\Enfold\\drag\\1a2b3c4d";
  const ITEMS = `${STAGING}\\items`;
  const went = (selfDrop: boolean): DragOutResult => ({ selfDrop, extracted: !selfDrop, effect: selfDrop ? 0 : 2, folder: STAGING, opId: "op9" });

  it("calls Shell.DragOut once with the archive and the ids, and ignores a second gesture meanwhile", async () => {
    await open(["x", "y", "d1"]);
    const d = deferred<DragOutResult>();
    m.DragOut.mockReturnValueOnce(d.promise);
    const first = store.beginDragOut(["x", "y"]);
    expect(store.dragOut?.ids).toEqual(["x", "y"]);
    expect(store.dragOut?.names).toEqual(["x", "y"]); // the loaded rows name them
    expect(store.dragOut?.from).toBe(ROOT);
    await store.beginDragOut(["d1"]); // ignored: one is in flight
    expect(m.DragOut).toHaveBeenCalledTimes(1);
    expect(m.DragOut).toHaveBeenCalledWith("a", ["x", "y"]);
    d.resolve(went(false));
    await first;
    expect(store.dragOut).toBeNull(); // the strip follows the operation from here
    expect(store.selfDrop).toBeNull();
  });

  it("starts nothing for an empty selection", async () => {
    await open(["x"]);
    await store.beginDragOut([]);
    expect(m.DragOut).not.toHaveBeenCalled();
    expect(store.dragOut).toBeNull();
  });

  it("hands the page the Move when a self-drop is answered and then lands on a folder row", async () => {
    await open(["x", "d1"]);
    const d = deferred<DragOutResult>();
    m.DragOut.mockReturnValueOnce(d.promise);
    const p = store.beginDragOut(["x"]);
    d.resolve(went(true));
    await p;
    expect(store.dragOut).not.toBeNull(); // waiting for the landing
    expect(store.dragOut?.opId).toBe("op9");
    store.dragLanded({ id: "d1", at: "row", isDir: true });
    expect(store.selfDrop).toEqual({ ids: ["x"], to: "d1", at: "row" });
    expect(store.dragOut).toBeNull();
  });

  it("hands the page the same Move when the landing comes before the answer", async () => {
    await open(["x", "d1"]);
    const d = deferred<DragOutResult>();
    m.DragOut.mockReturnValueOnce(d.promise);
    const p = store.beginDragOut(["x"]);
    store.dragLanded({ id: "d1", at: "row", isDir: true });
    expect(store.selfDrop).toBeNull(); // not yet: the answer may say it went out
    d.resolve(went(true));
    await p;
    expect(store.selfDrop).toEqual({ ids: ["x"], to: "d1", at: "row" });
    expect(store.dragOut).toBeNull();
  });

  it("moves nothing when the self-drop landed elsewhere, or on a file", async () => {
    await open(["x", "y"]);
    m.DragOut.mockResolvedValueOnce(went(true));
    await store.beginDragOut(["x"]);
    store.dragLanded("elsewhere");
    expect(store.selfDrop).toBeNull();
    expect(store.dragOut).toBeNull();
    m.DragOut.mockResolvedValueOnce(went(true));
    await store.beginDragOut(["x"]);
    store.dragLanded({ id: "y", at: "row", isDir: false });
    expect(store.selfDrop).toBeNull();
    expect(store.dragOut).toBeNull();
  });

  it("names only the ids the loaded rows can: a whole folder taken past them keeps its count", async () => {
    await open(["x"], 3);
    m.DragOut.mockResolvedValueOnce(went(false));
    const p = store.beginDragOut(["x", "y", "z"]);
    expect(store.dragOut?.ids).toEqual(["x", "y", "z"]);
    expect(store.dragOut?.names).toEqual(["x"]);
    await p;
  });

  it("ends the flight as nothing when someone else's files land on the page meanwhile", async () => {
    await open(["x", "d1"]);
    m.DragOut.mockResolvedValueOnce(went(true));
    await store.beginDragOut(["x"]);
    expect(store.dragOut).not.toBeNull(); // the grace: waiting for the landing
    store.dragLanded("foreign");
    expect(store.dragOut).toBeNull();
    expect(store.selfDrop).toBeNull();
  });

  it("lets a self-drop that never lands on the page go after a moment", async () => {
    vi.useFakeTimers();
    await open(["x"]);
    m.DragOut.mockResolvedValueOnce(went(true));
    await store.beginDragOut(["x"]);
    expect(store.dragOut).not.toBeNull();
    vi.advanceTimersByTime(SELF_DROP_GRACE + 1);
    expect(store.dragOut).toBeNull();
    expect(store.selfDrop).toBeNull();
  });

  it("says why when the call is refused, and the flight is over", async () => {
    await open(["x"]);
    m.DragOut.mockRejectedValueOnce(new Error("drag.busy"));
    await store.beginDragOut(["x"]);
    expect(store.dragOut).toBeNull();
    expect(store.notices.map((t) => t.kind)).toEqual(["error"]);
  });

  it("lands nothing without a flight", async () => {
    await open(["x", "d1"]);
    store.dragLanded({ id: "d1", at: "row", isDir: true });
    expect(store.selfDrop).toBeNull();
  });

  it("goes with the page when the archive is left", async () => {
    await open(["x"]);
    const d = deferred<DragOutResult>();
    m.DragOut.mockReturnValueOnce(d.promise);
    const p = store.beginDragOut(["x"]);
    store.leaveArchive();
    expect(store.dragOut).toBeNull();
    d.resolve(went(true));
    await p;
    store.dragLanded({ id: "d1", at: "row", isDir: true });
    expect(store.selfDrop).toBeNull();
  });

  // The shell's drop (APP.md §3): a self-drop's own paths come back as a
  // drop too — under the drag's folder, files that never exist — and are
  // never an add; real files from Explorer go on being one, a flight
  // waiting for its landing notwithstanding (the review's finding 3).
  describe("and the shell's drop", () => {
    const drop = (paths: string[]) => m.handlers["shell.drop"]({ data: { paths, isDir: paths.map(() => false), archiveId: "a", dirId: ROOT } });

    it("is never an add while the drag is in flight and the paths name its items", async () => {
      m.Status.mockResolvedValueOnce(status(1, "unlocked"));
      store.boot();
      await open(["x"]);
      const d = deferred<DragOutResult>();
      m.DragOut.mockReturnValueOnce(d.promise);
      const p = store.beginDragOut(["x"]);
      drop([`${ITEMS}\\x`]); // before the answer: told by its name
      expect(store.drop).toBeNull();
      d.resolve(went(true));
      await p;
      drop([`${ITEMS}\\x`]); // in the grace: under the drag's folder
      expect(store.drop).toBeNull();
    });

    it("is never an add after the flight when the paths lie under the drag's folder", async () => {
      m.Status.mockResolvedValueOnce(status(1, "unlocked"));
      store.boot();
      await open(["x"]);
      m.DragOut.mockResolvedValueOnce(went(true));
      await store.beginDragOut(["x"]);
      store.dragLanded("elsewhere");
      expect(store.dragOut).toBeNull();
      drop([`${ITEMS}\\x`]);
      expect(store.drop).toBeNull();
    });

    it("is the add of §3 for a real file dropped while a self-drop still waits for its landing", async () => {
      m.Status.mockResolvedValueOnce(status(1, "unlocked"));
      store.boot();
      await open(["x"]);
      m.DragOut.mockResolvedValueOnce(went(true));
      await store.beginDragOut(["x"]);
      expect(store.dragOut).not.toBeNull(); // the grace
      drop(["D:\\Pictures\\a.jpg"]);
      expect(store.drop?.paths).toEqual(["D:\\Pictures\\a.jpg"]);
    });

    it("is the add of §3 for real files, before and after a drag", async () => {
      m.Status.mockResolvedValueOnce(status(1, "unlocked"));
      store.boot();
      await open(["x"]);
      const dropped = () => store.drop?.paths;
      drop(["D:\\Pictures\\a.jpg"]);
      expect(dropped()).toEqual(["D:\\Pictures\\a.jpg"]);
      store.drop = null;
      m.DragOut.mockResolvedValueOnce(went(false));
      await store.beginDragOut(["x"]);
      drop(["D:\\Pictures\\b.jpg"]);
      expect(dropped()).toEqual(["D:\\Pictures\\b.jpg"]);
    });
  });
});

// The close question (APP.md §2.4, ruled 2026-09-13): the shell cancels the
// first close and emits shell.close; the page asks, and the answer goes
// back as Shell.CloseDecided(action, remember). Esc calls nothing at all.
describe("the close the shell cancelled", () => {
  const close = () => m.handlers["shell.close"]({ data: undefined });

  beforeEach(() => {
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
  });

  it("puts the question up, and a second close while it is up is nothing", () => {
    expect(store.closeAsked).toBe(false);
    close();
    expect(store.closeAsked).toBe(true);
    close();
    expect(store.closeAsked).toBe(true);
    expect(m.CloseDecided).not.toHaveBeenCalled();
  });

  it("tells the shell nothing when Esc takes it away — the window stays", () => {
    close();
    store.dismissClose();
    expect(store.closeAsked).toBe(false);
    expect(m.CloseDecided).not.toHaveBeenCalled();
  });

  it("sends the answer and whether to remember it", async () => {
    close();
    await store.decideClose("quit", true);
    expect(m.CloseDecided).toHaveBeenCalledWith("quit", true);
    expect(store.closeAsked).toBe(false);
    expect(store.closeBusy).toBe(false);
  });

  it("does not remember an answer the user did not tick", async () => {
    close();
    await store.decideClose("tray", false);
    expect(m.CloseDecided).toHaveBeenCalledWith("tray", false);
  });

  it("answers once: a second press while the first is on its way is nothing", async () => {
    close();
    const d = deferred<void>();
    m.CloseDecided.mockReturnValueOnce(d.promise);
    const p = store.decideClose("tray", false);
    expect(store.closeBusy).toBe(true);
    await store.decideClose("quit", true); // the second press
    expect(m.CloseDecided).toHaveBeenCalledTimes(1);
    d.resolve();
    await p;
    expect(store.closeAsked).toBe(false);
  });

  it("keeps the question up and says why when the shell refused", async () => {
    close();
    m.CloseDecided.mockRejectedValueOnce({ cause: { code: "params" } });
    await store.decideClose("tray", false);
    expect(store.closeAsked).toBe(true);
    expect(store.closeBusy).toBe(false);
    expect(store.notices.length).toBe(1);
  });
});

// The two questions while an operation runs (APP.md §2.4; ruled 2026-11-03,
// the user's). The close question names what runs and what each answer
// does; a quit asked for while something runs — the window's close under
// the Quit setting, the tray's Quit — is the shell's `shell.quit` with the
// operations, and the page asks Quit or Keep running, answered as
// Shell.QuitDecided. Either question, once up, stays until it is answered:
// an operation that ends meanwhile changes its sentence, nothing more.
describe("the questions while an operation runs", () => {
  const close = () => m.handlers["shell.close"]({ data: undefined });
  const quit = (ops: OpView[] | null) => m.handlers["shell.quit"]({ data: ops });
  const progress = (o: OpView) => m.handlers["op.progress"]({ data: o });
  const done = (o: OpView) => m.handlers["op.done"]({ data: o });
  const add = (x: Partial<OpView> = {}): OpView =>
    ({ id: "op-add", kind: "add", archiveId: "a1", done: 40, total: 100, items: 20, dragItems: 0, phase: "", startedAt: 100, finished: false, returned: 0, ...x }) as OpView;

  beforeEach(async () => {
    m.List.mockResolvedValue([{ id: "a1", name: "Photos 2024" } as ArchiveSummary]);
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await new Promise((r) => setTimeout(r, 0));
  });

  it("names the running add in the close question, and says it has finished when it ends, still asking", () => {
    progress(add());
    close();
    expect(store.closeAsked).toBe(true);
    expect(store.askedLine).toBe("Adding 20 files to Photos 2024 is still running. Quit stops it; in the tray it goes on.");
    done(add({ finished: true }));
    expect(store.closeAsked).toBe(true);
    expect(store.askedLine).toBe("Adding 20 files to Photos 2024 has finished.");
    expect(m.CloseDecided).not.toHaveBeenCalled();
  });

  it("adds nothing to the close question while nothing runs", () => {
    close();
    expect(store.askedLine).toBe("");
  });

  it("forgets what it named once the question is answered or dismissed", async () => {
    progress(add());
    close();
    store.dismissClose();
    expect(store.asked).toEqual([]);
    close();
    await store.decideClose("tray", false);
    expect(store.asked).toEqual([]);
  });

  it("asks the quit question with the operations the shell named, before the page has heard of them", () => {
    quit([add()]);
    expect(store.quitAsked).toBe(true);
    expect(store.closeAsked).toBe(false);
    expect(store.askedLine).toBe("Adding 20 files to Photos 2024 is still running. Quit stops it.");
  });

  it("keeps the quit question up when the operation ends, saying it has finished, and quits nothing", () => {
    progress(add());
    quit([add()]);
    done(add({ finished: true }));
    expect(store.quitAsked).toBe(true);
    expect(store.askedLine).toBe("Adding 20 files to Photos 2024 has finished.");
    expect(m.QuitDecided).not.toHaveBeenCalled();
  });

  it("takes the close question's place, keeping what it named, and a close meanwhile is nothing", () => {
    progress(add());
    close();
    quit([add()]);
    expect(store.closeAsked).toBe(false);
    expect(store.quitAsked).toBe(true);
    expect(store.asked.length).toBe(1);
    close();
    expect(store.closeAsked).toBe(false);
    // A second shell.quit keeps it as it stands and adds what it names.
    quit([add(), add({ id: "op-b", kind: "extract", archiveId: "a1", items: 3, startedAt: 120 })]);
    expect(store.asked.length).toBe(2);
    expect(store.askedLine).toBe("Extracting 3 files from Photos 2024 and 1 other operation are still running. Quit stops them.");
  });

  it("answers Quit and Keep running through QuitDecided, once each, and takes the question down", async () => {
    quit([add()]);
    await store.decideQuit(false);
    expect(m.QuitDecided).toHaveBeenCalledWith(false);
    expect(store.quitAsked).toBe(false);
    expect(store.asked).toEqual([]);
    // No question up: an answer is nothing.
    await store.decideQuit(true);
    expect(m.QuitDecided).toHaveBeenCalledTimes(1);
    quit([add()]);
    const d = deferred<void>();
    m.QuitDecided.mockReturnValueOnce(d.promise);
    const p = store.decideQuit(true);
    expect(store.quitBusy).toBe(true);
    await store.decideQuit(false); // the second press
    expect(m.QuitDecided).toHaveBeenCalledTimes(2);
    expect(m.QuitDecided).toHaveBeenLastCalledWith(true);
    d.resolve();
    await p;
    expect(store.quitAsked).toBe(false);
  });

  it("keeps the quit question up and says why when the call was refused", async () => {
    quit([add()]);
    m.QuitDecided.mockRejectedValueOnce({ cause: { code: "internal" } });
    await store.decideQuit(true);
    expect(store.quitAsked).toBe(true);
    expect(store.quitBusy).toBe(false);
    expect(store.notices.length).toBe(1);
  });
});

// Opening an archive from Explorer (APP.md §14, decision 4): the shell
// hands the page a request — the launch's own, taken from the shell at
// boot, or a second launch's, which arrives as `shell.open` — and the
// page turns Archives.OpenPath's four answers into the archive's page,
// the lock scene, the key's dialog, or a toast.
describe("a file opened from Explorer (APP.md §14)", () => {
  const FILE = "D:\\Archives\\holiday.efd";
  const request = (seq: number, path = FILE, rest: string[] | null = null) => ({ seq, path, rest });
  const refusal = (code: string) => Object.assign(new Error(code), { cause: { code } });

  // A store booted on a vault in the state given, with the shell holding
  // the pending request given. The refreshes after the list never settle
  // in these mocks, which is as far as this needs to run.
  async function booted(state = "unlocked", pending = { seq: 0, path: "", rest: null as string[] | null }) {
    m.Status.mockResolvedValueOnce(status(1, state));
    m.PendingOpen.mockResolvedValueOnce(pending);
    m.Page.mockResolvedValue(reply(1, [], 0)); // an opened archive lists its empty root
    store.boot();
    for (let i = 0; i < 20; i++) await Promise.resolve();
  }

  it("asks the shell at boot and opens what it was given", async () => {
    m.OpenPath.mockResolvedValueOnce({ archiveId: "a", relocated: true });
    await booted("unlocked", { seq: 1, path: FILE, rest: null });
    expect(m.PendingOpen).toHaveBeenCalledTimes(1);
    expect(m.OpenPath).toHaveBeenCalledWith(FILE);
    expect(m.Open).toHaveBeenCalledWith("a"); // the route a row's double-click takes
    expect(store.route).toBe("archive");
    expect(store.current).toBe("a");
  });

  it("opens a second launch's file off the event, and empties the slot it was staged in", async () => {
    await booted();
    m.OpenPath.mockResolvedValueOnce({ archiveId: "b", relocated: false });
    // The shell stages every request and emits this one too: a page that
    // heard it takes the slot as well, or the next window would open the
    // same file again.
    m.PendingOpen.mockResolvedValueOnce({ seq: 1, path: FILE, rest: null });
    await m.handlers["shell.open"]({ data: request(1) });
    for (let i = 0; i < 20; i++) await Promise.resolve();
    expect(store.route).toBe("archive");
    expect(store.current).toBe("b");
    expect(m.PendingOpen).toHaveBeenCalledTimes(2); // the boot's, and this one
    expect(m.OpenPath).toHaveBeenCalledTimes(1); // the numbered request, opened once
  });

  it("opens one request once, however many ways it reached the page", async () => {
    m.OpenPath.mockResolvedValue({ archiveId: "a", relocated: false });
    await booted("unlocked", { seq: 3, path: FILE, rest: null });
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
    // The same launch, arriving again as an event: a second launch that
    // had to recreate a window fills both the slot and the event.
    await store.openFromShell(request(3));
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
    // An older one is past, and the next launch is its own request.
    await store.openFromShell(request(2, "D:\\Archives\\old.efd"));
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
    await store.openFromShell(request(4, "D:\\Archives\\next.efd"));
    expect(m.OpenPath).toHaveBeenCalledTimes(2);
    expect(m.OpenPath).toHaveBeenLastCalledWith("D:\\Archives\\next.efd");
  });

  it("opens the first of several and counts the rest", async () => {
    m.OpenPath.mockResolvedValueOnce({ archiveId: "a", relocated: false });
    await booted();
    await store.openFromShell(request(1, FILE, ["D:\\Archives\\b.efd", "D:\\Archives\\c.efd"]));
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
    expect(m.OpenPath).toHaveBeenCalledWith(FILE);
    expect(store.notices.length).toBe(1);
    // Named, not only counted (APP.md §14), and by their leaves.
    expect(store.notices[0].text).toContain("2 more archives were not opened: b.efd, c.efd.");
  });

  it("goes to the lock scene with the path kept, and finishes the open on the unlock — once", async () => {
    await booted("locked");
    m.OpenPath.mockRejectedValueOnce(refusal("vault.needs_unlock"));
    await store.openFromShell(request(1));
    expect(store.route).toBe("lock");
    expect(store.openWhenUnlocked).toBe(FILE);
    expect(store.keyNotInVault).toBeNull();
    // The unlock lands: the open is made again, and the path is let go.
    m.OpenPath.mockResolvedValueOnce({ archiveId: "a", relocated: false });
    m.handlers["vault.state"]({ data: status(2, "unlocked") });
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(m.OpenPath).toHaveBeenCalledTimes(2);
    expect(store.openWhenUnlocked).toBe("");
    expect(store.current).toBe("a");
  });

  // The unlock can land while the call that is about to be refused is
  // still in flight: the refusal was decided before it, and there is no
  // transition left to wait for (the review's finding 3).
  it("retries at once when Unlocked landed while the call was still in flight", async () => {
    await booted("locked");
    const late = deferred<{ archiveId: string; relocated: boolean }>();
    m.OpenPath.mockReturnValueOnce(late.promise);
    const p = store.openFromShell(request(1));
    m.handlers["vault.state"]({ data: status(2, "unlocked") }); // the unlock, first
    m.OpenPath.mockResolvedValueOnce({ archiveId: "a", relocated: false });
    late.reject(refusal("vault.needs_unlock")); // the stale refusal, after it
    await p;
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(m.OpenPath).toHaveBeenCalledTimes(2); // asked again at once
    expect(store.openWhenUnlocked).toBe(""); // not left waiting for an unlock that has been
    expect(store.current).toBe("a");
  });

  // Opening one archive over another never changes route, so the handle
  // the page held would stay mounted with nothing holding it (the
  // review's finding 4).
  it("leaves the archive already on the page before opening another", async () => {
    await booted();
    m.OpenPath.mockResolvedValueOnce({ archiveId: "one", relocated: false });
    await store.openFromShell(request(1));
    expect(store.current).toBe("one");
    m.OpenPath.mockResolvedValueOnce({ archiveId: "two", relocated: false });
    await store.openFromShell(request(2, "D:\\Archives\\two.efd"));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(m.Leave).toHaveBeenCalledWith("one");
    expect(store.current).toBe("two");
    expect(store.route).toBe("archive");
  });

  it("does not leave the archive when the same one is opened again", async () => {
    await booted();
    m.OpenPath.mockResolvedValue({ archiveId: "one", relocated: false });
    await store.openFromShell(request(1));
    await store.openFromShell(request(2, "D:\\Archives\\same.efd"));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(m.Leave).not.toHaveBeenCalled();
    expect(store.current).toBe("one");
  });

  // Two requests in flight and the older one answering last: it must not
  // land its route, or its dialog, over what the newer one put there (the
  // review's finding 5).
  it("serialises the opens and drops a result a newer request has overtaken", async () => {
    await booted();
    const slow = deferred<{ archiveId: string; relocated: boolean }>();
    m.OpenPath.mockReturnValueOnce(slow.promise);
    m.OpenPath.mockResolvedValueOnce({ archiveId: "newer", relocated: false });
    const first = store.openFromShell(request(1, "D:\\Archives\\slow.efd"));
    for (let i = 0; i < 5; i++) await Promise.resolve();
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
    const second = store.openFromShell(request(2, "D:\\Archives\\quick.efd"));
    for (let i = 0; i < 5; i++) await Promise.resolve();
    // The newer one is queued behind the older one and has not been asked.
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
    slow.resolve({ archiveId: "older", relocated: false });
    await first;
    await second;
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(m.Open).toHaveBeenCalledTimes(1); // the overtaken result opened nothing
    expect(m.Open).toHaveBeenCalledWith("newer");
    expect(store.current).toBe("newer");
  });

  // A superseded success has already mounted the archive in the core: a
  // mount no page will show is an orphan, and the next open of that
  // archive would meet archive.open_elsewhere against a handle nobody
  // wanted (the second review's finding 2).
  it("gives back the mount of a success a newer request overtook", async () => {
    await booted();
    const slow = deferred<{ archiveId: string; relocated: boolean }>();
    m.OpenPath.mockReturnValueOnce(slow.promise);
    m.OpenPath.mockResolvedValueOnce({ archiveId: "newer", relocated: false });
    const first = store.openFromShell(request(1, "D:\\Archives\\slow.efd"));
    for (let i = 0; i < 5; i++) await Promise.resolve();
    const second = store.openFromShell(request(2, "D:\\Archives\\quick.efd"));
    slow.resolve({ archiveId: "stale", relocated: false }); // the core mounted it
    await first;
    await second;
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(m.Leave).toHaveBeenCalledWith("stale");
    expect(store.current).toBe("newer");
  });

  it("never asks the core for a request already overtaken in the queue", async () => {
    await booted();
    const slow = deferred<{ archiveId: string; relocated: boolean }>();
    m.OpenPath.mockReturnValueOnce(slow.promise);
    m.OpenPath.mockResolvedValueOnce({ archiveId: "second", relocated: false });
    const first = store.openFromShell(request(1, "D:\\Archives\\a.efd"));
    for (let i = 0; i < 5; i++) await Promise.resolve();
    const second = store.openFromShell(request(2, "D:\\Archives\\b.efd"));
    const third = store.openFromShell(request(3, "D:\\Archives\\c.efd"));
    slow.resolve({ archiveId: "first", relocated: false });
    await first;
    await second;
    await third;
    for (let i = 0; i < 10; i++) await Promise.resolve();
    // Three requests, and the middle one was overtaken before its turn
    // came: it never reached the core, so it mounted nothing to give back.
    expect(m.OpenPath).toHaveBeenCalledTimes(2);
    expect(m.OpenPath).toHaveBeenLastCalledWith("D:\\Archives\\c.efd");
    expect(m.Leave).toHaveBeenCalledWith("first"); // the one that did mount
    expect(m.Leave).not.toHaveBeenCalledWith("second");
  });

  // The Open is a second call of its own, and the check before it is not
  // the check after it (the second review's finding 3).
  it("applies nothing of a request overtaken while the core's Open was in flight", async () => {
    await booted();
    m.OpenPath.mockResolvedValueOnce({ archiveId: "stale", relocated: false });
    const slowOpen = deferred<ArchiveStat>();
    m.Open.mockReturnValueOnce(slowOpen.promise);
    const first = store.openFromShell(request(1, "D:\\Archives\\a.efd"));
    for (let i = 0; i < 5; i++) await Promise.resolve();
    expect(m.Open).toHaveBeenCalledWith("stale");
    // B is accepted while A's Open is still travelling.
    m.OpenPath.mockResolvedValueOnce({ archiveId: "fresh", relocated: false });
    const second = store.openFromShell(request(2, "D:\\Archives\\b.efd"));
    slowOpen.resolve(stat(9));
    await first;
    await second;
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(store.current).toBe("fresh"); // not the stale one's id
    expect(store.route).toBe("archive");
    expect(store.notices.length).toBe(0); // and it said nothing
    expect(m.Leave).toHaveBeenCalledWith("stale"); // its mount went back
  });

  // A → B → A with the leave of the first A still travelling: it would
  // reach the core after the second A had been opened and close the
  // archive the page is showing (the second review's finding 4).
  it("waits for the leave before the next open, so A → B → A leaves A open", async () => {
    await booted();
    const order: string[] = [];
    const leaveA = deferred<void>();
    m.Leave.mockImplementation((id: string) => {
      order.push(`leave:${id}`);
      return id === "A" ? leaveA.promise : Promise.resolve();
    });
    m.Open.mockImplementation((id: string) => {
      order.push(`open:${id}`);
      return Promise.resolve(stat(1));
    });
    m.OpenPath.mockResolvedValueOnce({ archiveId: "A", relocated: false });
    await store.openFromShell(request(1, "D:\\Archives\\a.efd"));
    m.OpenPath.mockResolvedValueOnce({ archiveId: "B", relocated: false });
    const second = store.openFromShell(request(2, "D:\\Archives\\b.efd"));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    // B cannot be opened while the leave of A is unanswered.
    expect(order).toEqual(["open:A", "leave:A"]);
    leaveA.resolve();
    await second;
    m.OpenPath.mockResolvedValueOnce({ archiveId: "A", relocated: false });
    await store.openFromShell(request(3, "D:\\Archives\\a.efd"));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(order).toEqual(["open:A", "leave:A", "open:B", "leave:B", "open:A"]);
    expect(store.current).toBe("A");
  });

  // The core mounts the archive before the page waits for the leave of
  // the one it is showing: a request overtaken inside that wait must
  // still give its mount back (the third review's finding 2).
  it("gives back the mount of a request overtaken while the displayed archive was being left", async () => {
    await booted();
    const order: string[] = [];
    const leaveA = deferred<void>();
    m.Open.mockImplementation((id: string) => {
      order.push(`open:${id}`);
      return Promise.resolve(stat(1));
    });
    m.Leave.mockImplementation((id: string) => {
      order.push(`leave:${id}`);
      return id === "A" ? leaveA.promise : Promise.resolve();
    });
    m.OpenPath.mockResolvedValueOnce({ archiveId: "A", relocated: false });
    await store.openFromShell(request(1, "D:\\Archives\\a.efd"));
    expect(store.current).toBe("A");
    // B: the core mounts it, and then the leave of A is waited for.
    m.OpenPath.mockResolvedValueOnce({ archiveId: "B", relocated: false });
    const second = store.openFromShell(request(2, "D:\\Archives\\b.efd"));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(order).toEqual(["open:A", "leave:A"]);
    // C arrives inside that wait.
    m.OpenPath.mockResolvedValueOnce({ archiveId: "C", relocated: false });
    const third = store.openFromShell(request(3, "D:\\Archives\\c.efd"));
    leaveA.resolve();
    await second;
    await third;
    for (let i = 0; i < 15; i++) await Promise.resolve();
    // B's mount went back before C was opened, and C is what is shown.
    expect(order).toEqual(["open:A", "leave:A", "leave:B", "open:C"]);
    expect(store.current).toBe("C");
  });

  // The stale cleanup's own leave is waited for in the chain, or a newer
  // request opening the same archive could finish first and the leave
  // arrive afterwards, closing what the page is showing (the third
  // review's finding 3).
  it("waits for the stale mount to go back before the next open of the same archive", async () => {
    await booted();
    const order: string[] = [];
    const openA = deferred<ArchiveStat>();
    const leaveA = deferred<void>();
    let firstOpen = true;
    m.Open.mockImplementation((id: string) => {
      order.push(`open:${id}`);
      if (id === "A" && firstOpen) {
        firstOpen = false;
        return openA.promise;
      }
      return Promise.resolve(stat(1));
    });
    m.Leave.mockImplementation((id: string) => {
      order.push(`leave:${id}`);
      return id === "A" ? leaveA.promise : Promise.resolve();
    });
    m.OpenPath.mockResolvedValueOnce({ archiveId: "A", relocated: false });
    const first = store.openFromShell(request(1, "D:\\Archives\\a.efd"));
    for (let i = 0; i < 5; i++) await Promise.resolve();
    expect(order).toEqual(["open:A"]); // with the core, unanswered
    // A newer request — for the very same archive — is accepted while
    // that Open is still in flight.
    m.OpenPath.mockResolvedValueOnce({ archiveId: "A", relocated: false });
    const second = store.openFromShell(request(2, "D:\\Archives\\a-again.efd"));
    openA.resolve(stat(1));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    // The stale mount is going back, and nothing has been opened again.
    expect(order).toEqual(["open:A", "leave:A"]);
    leaveA.resolve();
    await first;
    await second;
    for (let i = 0; i < 15; i++) await Promise.resolve();
    expect(order).toEqual(["open:A", "leave:A", "open:A"]);
    expect(store.current).toBe("A");
  });

  it("drops an overtaken refusal too: no dialog from a request the page has moved past", async () => {
    await booted();
    const slow = deferred<{ archiveId: string; relocated: boolean }>();
    m.OpenPath.mockReturnValueOnce(slow.promise);
    m.OpenPath.mockResolvedValueOnce({ archiveId: "newer", relocated: false });
    const first = store.openFromShell(request(1, "D:\\Archives\\slow.efd"));
    // The older request is with the core before the newer one is
    // accepted: its refusal is on its way back, not still in the queue.
    for (let i = 0; i < 5; i++) await Promise.resolve();
    expect(m.OpenPath).toHaveBeenCalledWith("D:\\Archives\\slow.efd");
    const second = store.openFromShell(request(2, "D:\\Archives\\quick.efd"));
    slow.reject(refusal("archive.key_not_in_vault"));
    await first;
    await second;
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(store.keyNotInVault).toBeNull();
    expect(store.current).toBe("newer");
  });

  // A dialog is about the file it was raised for: a new request is the
  // user asking for something else (the review's finding 8).
  it("clears the dialog and the waiting path the previous request left", async () => {
    await booted();
    m.OpenPath.mockRejectedValueOnce(refusal("archive.key_not_in_vault"));
    await store.openFromShell(request(1));
    expect(store.keyNotInVault).toBe(FILE);
    m.OpenPath.mockResolvedValueOnce({ archiveId: "a", relocated: false });
    await store.openFromShell(request(2, "D:\\Archives\\other.efd"));
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(store.keyNotInVault).toBeNull();
    expect(store.openWhenUnlocked).toBe("");
    expect(store.current).toBe("a");
  });

  // archive.open_elsewhere carries the file the handle is on, and the
  // toast names it (APP.md §14, the review's finding 1).
  it("names the open file when the archive is already open from another copy", async () => {
    await booted();
    const open = "D:\\Archives\\photos.efd";
    m.OpenPath.mockRejectedValueOnce(Object.assign(new Error("archive.open_elsewhere"), { cause: { code: "archive.open_elsewhere", path: open } }));
    await store.openFromShell(request(1, "D:\\Downloads\\photos (1).efd"));
    expect(store.keyNotInVault).toBeNull();
    expect(store.notices.length).toBe(1);
    expect(store.notices[0].text).toBe(`This archive is already open from ${open}. Close it there first.`);
  });

  it("says so and stops when the retry after an unlock is refused again", async () => {
    await booted("locked");
    m.OpenPath.mockRejectedValueOnce(refusal("vault.needs_unlock"));
    await store.openFromShell(request(1));
    expect(store.openWhenUnlocked).toBe(FILE);
    m.OpenPath.mockRejectedValueOnce(refusal("vault.needs_unlock"));
    m.handlers["vault.state"]({ data: status(2, "unlocked") });
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(store.openWhenUnlocked).toBe(""); // not armed for a second unlock
    expect(store.notices.length).toBe(1);
  });

  it("puts up the key's dialog when no record here holds the archive", async () => {
    await booted();
    m.OpenPath.mockRejectedValueOnce(refusal("archive.key_not_in_vault"));
    await store.openFromShell(request(1));
    expect(store.keyNotInVault).toBe(FILE);
    expect(store.route).toBe("archives"); // nowhere new: nothing was opened
    expect(store.notices.length).toBe(0);
    // Its one action hands Import records… to the Archives page.
    store.askImportRecords();
    expect(store.keyNotInVault).toBeNull();
    expect(store.importRecordsAsked).toBe(true);
    expect(store.route).toBe("archives");
  });

  it("toasts a file that is not an archive, and every other refusal", async () => {
    await booted();
    m.OpenPath.mockRejectedValueOnce(refusal("archive.not_an_archive"));
    await store.openFromShell(request(1));
    expect(store.keyNotInVault).toBeNull();
    expect(store.notices.length).toBe(1);
    expect(store.notices[0].kind).toBe("error");
    m.OpenPath.mockRejectedValueOnce(refusal("archive.forgotten"));
    await store.openFromShell(request(2));
    expect(store.notices.length).toBe(2);
  });

  it("asks for nothing when the launch carried no file", async () => {
    await booted();
    expect(m.PendingOpen).toHaveBeenCalledTimes(1);
    expect(m.OpenPath).not.toHaveBeenCalled();
    expect(store.route).toBe("archives");
  });
});

// New archive… ends on the new archive's empty root with the Add menu open
// (APP.md §13, ruled 2026-10-14): the store holds the ask, and the page of
// that archive takes it once as it mounts.
describe("a created archive opened with the Add menu asked for (openNew)", () => {
  const refusal = (code: string) => Object.assign(new Error(code), { cause: { code } });

  it("opens it on its root and asks for the menu once — a later visit opens nothing", async () => {
    m.Page.mockResolvedValueOnce(reply(1, [], 0));
    expect(await store.openNew("a")).toBe(true);
    expect(m.Open).toHaveBeenCalledWith("a");
    expect(store.route).toBe("archive");
    expect(store.current).toBe("a");
    expect(store.dirId).toBe(ROOT);
    expect(store.takeAddAsked("a")).toBe(true);
    expect(store.takeAddAsked("a")).toBe(false);
  });

  it("asks for nothing when the open is refused", async () => {
    m.Open.mockRejectedValueOnce(refusal("vault.locked"));
    expect(await store.openNew("a")).toBe(false);
    expect(store.route).toBe("archives");
    expect(store.addAsked).toBeNull();
    expect(store.takeAddAsked("a")).toBe(false);
  });

  it("is spent by any page that takes it, so another archive never inherits it", async () => {
    m.Page.mockResolvedValueOnce(reply(1, [], 0));
    await store.openNew("a");
    expect(store.takeAddAsked("b")).toBe(false);
    expect(store.takeAddAsked("a")).toBe(false);
    expect(store.takeAddAsked("")).toBe(false);
  });
});

// The Tampered banner's *Replace with a copy…* on a page (direction 9,
// ruled 2026-10-18): the vault is locked first, the route is the lock
// screen, and the lock screen takes the ask once.
describe("replacing a tampered vault from a page (askReplaceVault)", () => {
  const refusal = (code: string) => Object.assign(new Error(code), { cause: { code } });

  it("locks an unlocked vault, goes to the lock screen, and is taken once", async () => {
    store.status = status(1, "unlocked");
    store.go("keys");
    await store.askReplaceVault();
    expect(m.Lock).toHaveBeenCalledTimes(1);
    expect(store.route).toBe("lock");
    expect(store.takeReplaceAsked()).toBe(true);
    expect(store.takeReplaceAsked()).toBe(false);
  });

  // A lock of a Locked vault still runs its every-state half in the core
  // (lockLocked: the token.reset_failed notice, a pending touch, a merge's
  // records), so Settings opened from the lock screen's gear asks for no
  // second lock: the route alone ends the visit.
  it("asks a Locked vault for no lock: it ends the gear's Settings visit and goes to the lock screen", async () => {
    store.status = status(1, "locked");
    store.openSettingsLocked();
    await store.askReplaceVault();
    expect(m.Lock).not.toHaveBeenCalled();
    expect(store.route).toBe("lock");
    expect(store.settingsLocked).toBe(false);
    expect(store.takeReplaceAsked()).toBe(true);
  });

  it("is withdrawn when the route leaves the lock screen before it is taken", async () => {
    store.status = status(1, "locked");
    await store.askReplaceVault();
    store.go("archives");
    expect(store.replaceAsked).toBe(false);
    expect(store.takeReplaceAsked()).toBe(false);
  });

  it("asks for nothing and stays where it was when the lock is refused", async () => {
    store.status = status(1, "unlocked");
    store.go("settings");
    m.Lock.mockRejectedValueOnce(refusal("internal"));
    await store.askReplaceVault();
    expect(store.route).toBe("settings");
    expect(store.replaceAsked).toBe(false);
    expect(store.notices.length).toBe(1);
  });
});

// The locked banners' and the lock screen's close (direction 9): one
// archive by its id, or every open one; the page that showed a closed
// archive is dropped as closed, so nothing is left to Leave.
describe("closing what a lock left open (closeOpened)", () => {
  it("closes the one archive and drops its page when it is the one shown", async () => {
    await open(["x"]);
    store.go("lock");
    await store.closeOpened("a");
    expect(m.Close).toHaveBeenCalledWith("a");
    expect(m.Leave).not.toHaveBeenCalled();
    expect(store.current).toBeNull();
    expect(m.List).toHaveBeenCalled();
  });

  it("keeps the page of another archive", async () => {
    await open(["x"]);
    await store.closeOpened("b");
    expect(store.current).toBe("a");
  });

  it("closes them all, and says so when one could not be closed", async () => {
    await open(["x"]);
    m.CloseAll.mockResolvedValueOnce(["a"]);
    await store.closeOpened();
    expect(m.CloseAll).toHaveBeenCalledTimes(1);
    // the archive still open keeps its page
    expect(store.current).toBe("a");
    expect(store.notices.at(-1)?.kind).toBe("error");
    await store.closeOpened();
    expect(store.current).toBeNull();
  });
});

// The backups card's status is read again when the archives change: a
// create, a re-key or a forget moves its counts (direction 9).
describe("the backup status", () => {
  it("is read again on archives.changed", async () => {
    store.boot();
    m.BackupStatus.mockResolvedValueOnce({ at: 5, archives: 2, missing: 1, rekeyed: 0 });
    m.handlers["archives.changed"]({ data: { purged: [] } });
    await vi.waitFor(() => expect(store.backup).toEqual({ at: 5, archives: 2, missing: 1, rekeyed: 0 }));
  });

  it("is dropped when the state changes, so no count of nothing reads as current", async () => {
    store.boot();
    m.handlers["vault.state"]({ data: status(1, "unlocked") });
    store.backup = { at: 5, archives: 2, missing: 0, rekeyed: 0, vaultRekeyed: false, keysReplaced: false };
    // The lock's read is held back: until it lands the card says the date alone.
    m.BackupStatus.mockReturnValue(new Promise(() => {}));
    m.handlers["vault.state"]({ data: status(2, "locked") });
    expect(store.backup).toBeNull();
  });

  it("is no status when the call is refused", async () => {
    m.BackupStatus.mockRejectedValueOnce(new Error("internal"));
    await store.refreshBackup();
    expect(store.backup).toBeNull();
  });
});

// The acts that may re-key the vault (APP.md §13, ruled 2026-10-27): what
// the store reads again at their end, what it keeps of a replacement that
// showed keys and did not replace with them, and the chain of acts begun
// from one another's ends (lib/rekey.ts).
describe("the acts that may re-key the vault", () => {
  const event = (data: Record<string, unknown>) => m.handlers["vault.ceremony"]({ data: { promptId: "", choose: false, error: "", rekey: false, backedUp: false, keepIndex: 0, keepCount: 0, ...data } });
  const slot = (recoveryId: string, type = "recovery") => ({ recipientId: recoveryId || type, type, label: recoveryId || type, createdAt: 1, removable: true, recoveryId });

  beforeEach(() => {
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
    m.handlers["vault.state"]({ data: status(1, "unlocked") });
    m.LastExportAt.mockClear();
    m.Slots.mockClear();
  });

  it("reads the backups card again when an act that can re-key ends", () => {
    event({ seq: 10, kind: "remove", step: "done", rekey: true });
    expect(m.LastExportAt).toHaveBeenCalledTimes(1);
    event({ seq: 11, kind: "replace", step: "done", rekey: true, newIds: ["NEW1-0001"] });
    expect(m.LastExportAt).toHaveBeenCalledTimes(2);
    event({ seq: 12, kind: "unlock", step: "done" });
    expect(m.LastExportAt).toHaveBeenCalledTimes(2);
    // and the unlock methods, for the acts that change them
    expect(m.Slots).toHaveBeenCalledTimes(2);
  });

  it("reads the backups card and the unlock methods again at the Done of exactly the acts that move them", () => {
    // The card: an export's date, a re-key's VaultRekeyed, a replacement's
    // KeysReplaced, the backup an act takes after its change. The unlock
    // methods and the switch: every act that changes them, an enrolment
    // included and an export not.
    const card = ["export", "remove", "password", "entangle", "rotate", "replace"];
    const methods = ["remove", "password", "entangle", "rotate", "enroll", "replace"];
    let seq = 10;
    for (const kind of ["export", "remove", "password", "entangle", "rotate", "enroll", "replace", "unlock", "reveal", "verify"]) {
      m.LastExportAt.mockClear();
      m.Slots.mockClear();
      event({ seq: seq++, kind, step: "deriving", phase: "commit", rekey: kind !== "rotate" });
      expect(m.LastExportAt, kind).not.toHaveBeenCalled();
      expect(m.Slots, kind).not.toHaveBeenCalled();
      event({ seq: seq++, kind, step: "done", rekey: kind !== "rotate" });
      expect(m.LastExportAt, kind).toHaveBeenCalledTimes(card.includes(kind) ? 1 : 0);
      expect(m.Slots, kind).toHaveBeenCalledTimes(methods.includes(kind) ? 1 : 0);
    }
  });

  it("marks the chain changed at a re-keying turn-on's Done, so the replacement after it offers no Change", () => {
    store.noteAct({ act: "on", rekey: true, fromFollow: false });
    expect(store.chain).toEqual({ id: 1, replaced: [], changed: false });
    event({ seq: 10, kind: "entangle", step: "done", rekey: true, after: { recoveryIds: ["OLD1-0001", "OLD2-0002"], entangled: true, setupNeeded: false } });
    expect(store.chain).toEqual({ id: 1, replaced: [], changed: true });
    expect(store.lastAct?.chain?.changed).toBe(true);
    expect(store.followUp?.act).toBe("replace");
    store.noteAct({ act: "replace", rekey: true, fromFollow: true });
    event({ seq: 11, kind: "replace", step: "done", rekey: true, keepCount: 2, newIds: ["NEW1-0001", "NEW2-0002"], after: { recoveryIds: ["NEW1-0001", "NEW2-0002"], entangled: true, setupNeeded: false } });
    expect(store.followUp).toBeNull();
  });

  it("leaves the chain as it was at a Done that turned the password off", () => {
    store.noteAct({ act: "remove", type: "hardware", rekey: true, fromFollow: false });
    event({ seq: 10, kind: "entangle", step: "done", rekey: false, after: { recoveryIds: ["OLD1-0001"], entangled: false, setupNeeded: false } });
    expect(store.chain).toEqual({ id: 1, replaced: [], changed: false });
  });

  it("ends a recovery key's enrolment where the core ends it, at the new key's showing", () => {
    // A YubiKey's removal left recovery keys alone; the end's Add an unlock
    // method… then added a recovery key, which leaves the vault so still.
    store.noteAct({ act: "remove", type: "hardware", rekey: true, fromFollow: false });
    event({ seq: 10, kind: "remove", step: "done", rekey: true, after: { recoveryIds: ["AAAA-0001", "AAAA-0002"], entangled: false, setupNeeded: true } });
    expect(store.followUp?.act).toBe("add");
    store.noteAct({ act: "enroll", type: "recovery", fromFollow: true });
    m.Slots.mockClear();
    event({ seq: 11, kind: "enroll", step: "deriving", phase: "commit" });
    expect(m.Slots).not.toHaveBeenCalled();
    expect(store.followUp).toBeNull();
    event({ seq: 12, kind: "enroll", step: "recovery", slotLabel: "/once/1", recoveryId: "AAAA-0003", after: { recoveryIds: ["AAAA-0001", "AAAA-0002", "AAAA-0003"], entangled: false, setupNeeded: true } });
    expect(m.Slots).toHaveBeenCalledTimes(1);
    expect(store.followUp?.act).toBe("add");
    // A reveal's showing ends no act.
    m.Slots.mockClear();
    event({ seq: 13, kind: "reveal", step: "recovery", slotLabel: "/once/2", recoveryId: "AAAA-0001" });
    expect(m.Slots).not.toHaveBeenCalled();
  });

  it("names the recovery keys a replacement showed and never added, across a lock", () => {
    event({ seq: 10, kind: "replace", step: "waiting_for_key", rekey: true });
    event({ seq: 11, kind: "replace", step: "keep_key", rekey: true, promptId: "k1", keepIndex: 1, keepCount: 2, oldIds: ["OLD1-0001", "OLD2-0002"], newIds: ["NEW1-0001"] });
    event({ seq: 12, kind: "replace", step: "keep_key", rekey: true, promptId: "k2", keepIndex: 2, keepCount: 2, oldIds: ["OLD1-0001", "OLD2-0002"], newIds: ["NEW1-0001", "NEW2-0002"] });
    expect(store.replaceNotice).toBeNull();
    event({ seq: 13, kind: "replace", step: "failed", error: "ceremony.cancelled", rekey: true, newIds: ["NEW1-0001", "NEW2-0002"] });
    expect(store.ceremony).toBeNull(); // a cancel is over at once
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001", "NEW2-0002"], known: true });
    m.handlers["vault.state"]({ data: status(2, "locked") });
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001", "NEW2-0002"], known: true });
    // The next replacement's first event clears it, and its Done says nothing.
    m.handlers["vault.state"]({ data: status(3, "unlocked") });
    event({ seq: 14, kind: "replace", step: "waiting_for_key", rekey: true });
    expect(store.replaceNotice).toBeNull();
    event({ seq: 15, kind: "replace", step: "done", rekey: true, newIds: ["NEW3-0003"] });
    expect(store.replaceNotice).toBeNull();
  });

  // Switch to a YubiKey… (ruled 2026-11-07): a cancel is over at once, but
  // one after a key was made on the YubiKey stays on its dialog, as an end
  // that says so, until it is closed or the vault locks; and its Done reads
  // the unlock methods again and moves the chain like every act's.
  it("keeps a cancelled switch that made a key, while unlocked, as an end", () => {
    store.noteAct({ act: "toToken", rekey: true, keepPassword: true, fromFollow: false });
    event({ seq: 10, kind: "toToken", step: "pin", promptId: "p1", keepPassword: true, rekey: true });
    event({ seq: 11, kind: "toToken", step: "failed", error: "ceremony.cancelled", promptId: "p1", keepPassword: true, rekey: true });
    expect(store.ceremony).toBeNull();
    event({ seq: 12, kind: "toToken", step: "touch", keepPassword: true, rekey: true, generated: true });
    event({ seq: 13, kind: "toToken", step: "failed", error: "ceremony.cancelled", promptId: "p2", keepPassword: true, rekey: true, generated: true });
    expect(store.ceremony?.step).toBe("failed");
    expect(store.ceremonyIsOver).toBe(true);
    m.handlers["vault.state"]({ data: status(2, "locked") });
    expect(store.ceremony).toBeNull();
  });

  it("reads the unlock methods again at a switch's Done, and counts its new password as the chain's change", () => {
    store.noteAct({ act: "toToken", rekey: true, keepPassword: false, fromFollow: false });
    m.Slots.mockClear();
    event({ seq: 10, kind: "toToken", step: "deriving", phase: "commit", rekey: true });
    expect(m.Slots).not.toHaveBeenCalled();
    event({ seq: 11, kind: "toToken", step: "done", rekey: true, slotLabel: "Desk YubiKey", after: { recoveryIds: ["AAAA-0001"], entangled: true, setupNeeded: false } });
    expect(m.Slots).toHaveBeenCalledTimes(1);
    expect(store.chain?.changed).toBe(true);
    expect(store.followUp?.act).toBe("replace");
  });

  it("keeps the IDs it saw when the end does not repeat them", () => {
    event({ seq: 10, kind: "replace", step: "keep_key", rekey: true, promptId: "k1", keepIndex: 1, keepCount: 1, newIds: ["NEW1-0001"] });
    event({ seq: 11, kind: "replace", step: "failed", error: "ceremony.cancelled", rekey: true });
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: true });
  });

  it("says an unknown replacement as unknown, never never-added, until the reopened vault lists its keys", async () => {
    event({ seq: 10, kind: "replace", step: "keep_key", rekey: true, promptId: "k1", keepIndex: 1, keepCount: 1, newIds: ["NEW1-0001"] });
    event({ seq: 11, kind: "replace", step: "failed", error: "vault.conflict", rekey: true, newIds: ["NEW1-0001"] });
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: false });
    // A read of the slots made before the reopen settles nothing.
    m.Slots.mockResolvedValue([slot("OLD1-0001"), slot("", "hardware")]);
    await store.refreshSlots();
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: false });
    m.handlers["vault.state"]({ data: status(2, "broken") });
    m.handlers["vault.state"]({ data: status(3, "locked") }); // Reopen
    await vi.waitFor(() => expect(m.Slots).toHaveBeenCalledTimes(2));
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: false });
    m.Slots.mockResolvedValue([slot("NEW1-0001"), slot("", "hardware")]);
    m.handlers["vault.state"]({ data: status(4, "unlocked") });
    await vi.waitFor(() => expect(store.replaceNotice).toBeNull());
  });

  it("makes an unknown replacement known never added when the reopened vault lists none of its keys", async () => {
    event({ seq: 10, kind: "replace", step: "failed", error: "vault.indeterminate", rekey: true, newIds: ["NEW1-0001", "NEW2-0002"] });
    m.handlers["vault.state"]({ data: status(2, "broken") });
    m.handlers["vault.state"]({ data: status(3, "locked") });
    m.Slots.mockResolvedValue([slot("OLD1-0001"), slot("OLD2-0002"), slot("", "hardware")]);
    m.handlers["vault.state"]({ data: status(4, "unlocked") });
    await vi.waitFor(() => expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001", "NEW2-0002"], known: true }));
  });

  it("settles nothing on a slot read the core refused, and waits for one it answers", async () => {
    event({ seq: 10, kind: "replace", step: "failed", error: "vault.indeterminate", rekey: true, newIds: ["NEW1-0001"] });
    m.handlers["vault.state"]({ data: status(2, "broken") });
    m.handlers["vault.state"]({ data: status(3, "locked") });
    m.Slots.mockRejectedValue(new Error("internal"));
    m.handlers["vault.state"]({ data: status(4, "unlocked") });
    await vi.waitFor(() => expect(m.Slots).toHaveBeenCalledTimes(2));
    await Promise.resolve();
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: false });
    m.Slots.mockResolvedValue([slot("NEW1-0001")]);
    await store.refreshSlots();
    expect(store.replaceNotice).toBeNull();
  });

  it("drops the notice with the vault it was about", () => {
    event({ seq: 10, kind: "replace", step: "failed", error: "ceremony.cancelled", rekey: true, newIds: ["NEW1-0001"] });
    m.handlers["vault.state"]({ data: status(2, "locked") });
    event({ seq: 11, kind: "import", step: "done" });
    expect(store.replaceNotice).toBeNull();
    event({ seq: 12, kind: "replace", step: "failed", error: "ceremony.cancelled", rekey: true, newIds: ["NEW2-0002"] });
    expect(store.replaceNotice).not.toBeNull();
    m.handlers["vault.state"]({ data: { ...status(3, "locked"), path: "E:/other.eks" } });
    expect(store.replaceNotice).toBeNull();
  });

  it("drops the notice when a create at the same path ends with its new recovery key", async () => {
    event({ seq: 10, kind: "replace", step: "failed", error: "vault.indeterminate", rekey: true, newIds: ["NEW1-0001"] });
    m.handlers["vault.state"]({ data: status(2, "broken") });
    m.handlers["vault.state"]({ data: status(3, "locked") });
    // A rebuild over the vault, at the same path: the path check cannot drop it.
    event({ seq: 11, kind: "create", step: "deriving" });
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: false });
    // The create opens the new vault, then shows its recovery key: its end.
    m.Slots.mockResolvedValue([slot("C0DE-0001"), slot("", "hardware")]);
    m.handlers["vault.state"]({ data: status(4, "unlocked") });
    event({ seq: 12, kind: "create", step: "recovery", slotLabel: "/once/1", recoveryId: "C0DE-0001" });
    expect(store.replaceNotice).toBeNull();
    // The new vault's unlock methods never settle a notice about the old one
    // (read at the lock, then at the create's unlock).
    await vi.waitFor(() => expect(m.Slots).toHaveBeenCalledTimes(2));
    await Promise.resolve();
    expect(store.replaceNotice).toBeNull();
  });

  it("drops the notice at a create's Done too, a lock having landed before its key was shown", () => {
    event({ seq: 10, kind: "replace", step: "failed", error: "ceremony.cancelled", rekey: true, newIds: ["NEW1-0001"] });
    m.handlers["vault.state"]({ data: status(2, "locked") });
    event({ seq: 11, kind: "create", step: "done" });
    expect(store.replaceNotice).toBeNull();
  });

  it("never settles a new replacement's unknown notice with the read armed for the one before", async () => {
    // An unknown notice, the reopen, and an unlock whose read the core
    // refused: that read settled nothing, and the settle stays armed.
    event({ seq: 10, kind: "replace", step: "failed", error: "vault.indeterminate", rekey: true, newIds: ["NEW1-0001"] });
    m.handlers["vault.state"]({ data: status(2, "broken") });
    m.handlers["vault.state"]({ data: status(3, "locked") });
    m.Slots.mockRejectedValue(new Error("internal"));
    m.handlers["vault.state"]({ data: status(4, "unlocked") });
    await vi.waitFor(() => expect(m.Slots).toHaveBeenCalledTimes(2));
    await Promise.resolve();
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: false });
    // A new replacement shows a key and fails unknown, before any reopen.
    event({ seq: 11, kind: "replace", step: "waiting_for_key", rekey: true });
    expect(store.replaceNotice).toBeNull();
    event({ seq: 12, kind: "replace", step: "keep_key", rekey: true, promptId: "k1", keepIndex: 1, keepCount: 1, newIds: ["NEW2-0002"] });
    event({ seq: 13, kind: "replace", step: "failed", error: "vault.conflict", rekey: true, newIds: ["NEW2-0002"] });
    expect(store.replaceNotice).toEqual({ ids: ["NEW2-0002"], known: false });
    // The slots read now are the ones from before it: they settle nothing.
    m.Slots.mockResolvedValue([slot("OLD1-0001"), slot("", "hardware")]);
    await store.refreshSlots();
    expect(store.replaceNotice).toEqual({ ids: ["NEW2-0002"], known: false });
  });

  it("decides the end from the committed facts, not stale slots", async () => {
    // The vault: two YubiKeys and one recovery key, the password off; the
    // recovery key removed with a re-key.
    const late = deferred<unknown>();
    m.Slots.mockReturnValueOnce(late.promise);
    store.noteAct({ act: "remove", type: "recovery", rekey: true, fromFollow: false });
    event({ seq: 10, kind: "remove", step: "waiting_for_key", rekey: true });
    event({ seq: 11, kind: "remove", step: "done", rekey: true, after: { recoveryIds: [], entangled: false, setupNeeded: false } });
    // The slots are still the ones read before the act, the removed key among them.
    store.slots = [slot("", "hardware"), { ...slot("", "hardware"), recipientId: "h2" }, slot("OLD1-0001")];
    expect(store.followUp).toBeNull();
    late.resolve([slot("", "hardware"), { ...slot("", "hardware"), recipientId: "h2" }]);
    await vi.waitFor(() => expect(store.slots).toHaveLength(2));
    expect(store.followUp).toBeNull();
  });

  it("believes the later of two slot reads whose replies arrive out of order", async () => {
    const first = deferred<unknown>();
    const second = deferred<unknown>();
    m.Slots.mockReturnValueOnce(first.promise).mockReturnValueOnce(second.promise);
    const a = store.refreshSlots();
    const b = store.refreshSlots();
    second.resolve([slot("NEW1-0001")]);
    await b;
    first.resolve([slot("OLD1-0001")]);
    await a;
    expect(store.slots.map((s) => s.recoveryId)).toEqual(["NEW1-0001"]);
  });

  it("offers the next step from the act's end, along its chain", () => {
    store.noteAct({ act: "remove", type: "hardware", rekey: true, fromFollow: false });
    expect(store.chain).toEqual({ id: 1, replaced: [], changed: false });
    event({ seq: 10, kind: "remove", step: "done", rekey: true, after: { recoveryIds: ["OLD1-0001"], entangled: true, setupNeeded: false } });
    expect(store.followUp?.act).toBe("change");
    // The end's Change… continues the chain; its re-keying change marks it.
    store.noteAct({ act: "password", rekey: true, fromFollow: true });
    expect(store.chain?.id).toBe(1);
    event({ seq: 11, kind: "password", step: "done", rekey: true, after: { recoveryIds: ["OLD1-0001"], entangled: true, setupNeeded: false } });
    expect(store.chain).toEqual({ id: 1, replaced: [], changed: true });
    expect(store.lastAct?.chain?.changed).toBe(true);
    expect(store.followUp?.act).toBe("replace");
    // Its Replace recovery keys… goes on in the chain, and the chain ends there.
    store.noteAct({ act: "replace", rekey: true, fromFollow: true });
    event({ seq: 12, kind: "replace", step: "done", rekey: true, keepCount: 1, newIds: ["NEW1-0001"], after: { recoveryIds: ["NEW1-0001"], entangled: true, setupNeeded: false } });
    expect(store.chain?.replaced).toEqual(["NEW1-0001"]);
    expect(store.followUp).toBeNull();
    // An act begun from the page that does not re-key ends the chain.
    store.noteAct({ act: "remove", type: "hardware", rekey: false, fromFollow: false });
    expect(store.chain).toBeNull();
    store.noteAct({ act: "rotate", fromFollow: false });
    expect(store.chain?.id).toBe(2);
    store.noteAct(null);
    expect([store.chain, store.lastAct]).toEqual([null, null]);
  });

  it("keeps the act's chain and start when it is begun again with a recovery key", () => {
    store.noteAct({ act: "remove", type: "hardware", rekey: true, fromFollow: false });
    store.noteAct({ act: "enroll", type: "token", fromFollow: true });
    store.noteRecoverySwitch();
    expect(store.lastAct).toMatchObject({ act: "enroll", type: "token", withRecoveryKey: true, fromFollow: true, chain: { id: 1 } });
  });

  it("ends the chain at a lock, and keeps the replacement's notice", () => {
    store.noteAct({ act: "remove", type: "hardware", rekey: true, fromFollow: false });
    event({ seq: 10, kind: "replace", step: "failed", error: "ceremony.cancelled", rekey: true, newIds: ["NEW1-0001"] });
    expect(store.chain).not.toBeNull();
    m.handlers["vault.state"]({ data: status(2, "locked") });
    expect(store.chain).toBeNull();
    expect(store.lastAct).toBeNull();
    expect(store.replaceNotice).toEqual({ ids: ["NEW1-0001"], known: true });
    store.dismissReplaceNotice();
    expect(store.replaceNotice).toBeNull();
  });
});

// The password chosen in the create, restore and finish-setup dialogs
// (APP.md §6, ruled 2026-10-17): held by the store from the dialog's
// Continue, sent at once on the ceremony's first Choose password prompt of
// that kind, and dropped at every other end.
describe("the dialog's chosen password, held for the Choose prompt (holdChosen)", () => {
  const event = (seq: number, kind: string, step: string, promptId = "", choose = false, error = "") =>
    m.handlers["vault.ceremony"]({ data: { seq, kind, step, promptId, choose, error } });
  const sent = () => m.invoke.mock.calls.map((c) => c[0]);

  beforeEach(() => {
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
  });

  it("answers the create's first Choose prompt at once, and only that one", () => {
    store.holdChosen("create", "long enough");
    event(2, "create", "");
    expect(sent()).toEqual([]);
    event(3, "create", "password", "p1", true);
    expect(sent()).toEqual(["secret password p1 long enough"]);
    expect(store.chosenSent).toBe("p1");
    // Spent: a second Choose prompt (the first refused, asked anew) is
    // the panel's password step's to ask.
    event(4, "create", "password", "p2", true);
    expect(sent()).toHaveLength(1);
  });

  it("waits through an import's recovery key for the Choose prompt after it", () => {
    store.holdChosen("import", "long enough");
    event(2, "import", "recovery", "r1");
    expect(sent()).toEqual([]);
    event(3, "import", "deriving");
    event(4, "import", "password", "p1", true);
    expect(sent()).toEqual(["secret password p1 long enough"]);
  });

  it("answers from a status that carries the prompt as well as from the event", () => {
    store.holdChosen("setup", "long enough");
    m.handlers["vault.state"]({
      data: { ...status(5, "unlocking"), ceremony: { seq: 6, kind: "setup", step: "password", promptId: "p1", choose: true } },
    });
    expect(sent()).toEqual(["secret password p1 long enough"]);
    event(6, "setup", "password", "p1", true); // the same event, already applied
    expect(sent()).toHaveLength(1);
  });

  it("never answers another ceremony's prompt, nor a password asked to prove one", () => {
    store.holdChosen("create", "long enough");
    event(2, "entangle", "password", "p1", true);
    event(3, "unlock", "password", "p2", false);
    event(4, "create", "password", "p3", false);
    expect(sent()).toEqual([]);
    event(5, "create", "password", "p4", true);
    expect(sent()).toEqual(["secret password p4 long enough"]);
  });

  it("drops it unsent when the ceremony ends before the prompt — failed, cancelled, blocked", () => {
    for (const [i, end] of [["failed", "token.no_service"], ["failed", "ceremony.cancelled"], ["blocked", ""]].entries()) {
      store.holdChosen("import", "long enough");
      event(10 * i + 2, "import", end[0], "", false, end[1]);
      event(10 * i + 3, "import", "password", "p1", true);
    }
    expect(sent()).toEqual([]);
  });

  it("drops it when the call that would start the ceremony is refused, or the panel is dismissed", () => {
    store.holdChosen("create", "long enough");
    store.dropChosen();
    event(2, "create", "password", "p1", true);
    store.holdChosen("create", "long enough");
    store.dismissCeremony();
    event(3, "create", "password", "p2", true);
    expect(sent()).toEqual([]);
  });

  it("holds nothing for a YubiKey without the tick", () => {
    store.holdChosen("create", "");
    event(2, "create", "password", "p1", true);
    expect(sent()).toEqual([]);
  });

  it("gives the prompt back to card 2 when the core refuses the answer, and forgets it at the end", () => {
    store.holdChosen("create", "long enough");
    event(2, "create", "password", "p1", true);
    expect(store.chosenSent).toBe("p1");
    m.handlers["secret.refused"]({ data: { code: "vault.password_short" } });
    expect(store.chosenSent).toBe("");
    store.holdChosen("create", "long enough");
    event(3, "create", "password", "p2", true);
    expect(store.chosenSent).toBe("p2");
    event(4, "create", "done");
    expect(store.chosenSent).toBe("");
  });
});

// Delete archive… on the Archive page is asked over that page, and the
// archive is let go of only on consent (APP.md §13, ruled 2026-10-14). Its
// dialog stands over the page until it closes, so nothing more is read of
// the archive meanwhile: a Stat would answer archive.not_open and drop the
// page, and the dialog with it, mid-act.
describe("an archive let go of for Delete archive… (releasedForDelete)", () => {
  const cancelled = { id: "op1", archiveId: "a", kind: "add", items: 1, finished: true, error: "op.cancelled", results: [] } as unknown as OpView;

  it("reads nothing more of it while the dialog is up — not an op's end, not archive.changed", async () => {
    vi.useFakeTimers();
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
    await open(["x"]);
    store.route = "archive";
    store.releasedForDelete = "a";
    m.handlers["archive.changed"]({ data: { id: "a", seq: 5 } });
    m.handlers["op.done"]({ data: cancelled }); // the op the close cancelled
    await store.refreshArchive();
    expect(m.Stat).not.toHaveBeenCalled();
    expect(store.current).toBe("a"); // the page, and the dialog over it, stay
    expect(store.route).toBe("archive");
  });

  it("is over when the page is left: the dialog's leave, a fresh list, and the archive read again on its next visit", async () => {
    await open(["x"]);
    store.route = "archive";
    store.releasedForDelete = "a";
    m.List.mockClear();
    store.leaveArchive(); // the dialog's close (a route change leaves nothing)
    expect(store.current).toBeNull();
    expect(store.releasedForDelete).toBeNull();
    expect(m.Leave).toHaveBeenCalledWith("a");
    for (let i = 0; i < 5; i++) await Promise.resolve();
    expect(m.List).toHaveBeenCalled();
    await open(["x"]);
    m.Stat.mockResolvedValueOnce(stat(2));
    m.Page.mockResolvedValueOnce(reply(2, ["x"], 1));
    await store.refreshArchive();
    expect(m.Stat).toHaveBeenCalledWith("a");
  });
});

// Whether the running ceremony has left its opening WaitingForKey (APP.md
// §6, ruled 2026-10-17): followed on every event the store accepts, so a
// create's SwapKey and the WaitingForKey after it, dispatched in one tick,
// still leave the lock screen drawing the wait for the YubiKey.
describe("the ceremony's opening step, passed (ceremonyPassed)", () => {
  const event = (seq: number, kind: string, step: string, method = "") =>
    m.handlers["vault.ceremony"]({ data: { seq, kind, step, method, promptId: "", choose: false, error: "" } });

  beforeEach(() => {
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
  });

  it("is passed once any step but the opening WaitingForKey is seen, back to back", () => {
    event(2, "create", "waiting_for_key");
    expect(store.ceremonyPassed.passed).toBe(false);
    event(3, "create", "swap_key");
    event(4, "create", "waiting_for_key");
    expect(store.ceremonyPassed).toMatchObject({ kind: "create", passed: true });
  });

  it("starts afresh after the end, a cancel and a dismissal", () => {
    event(2, "setup", "recovery", "recovery");
    event(3, "setup", "failed");
    expect(store.ceremonyPassed.passed).toBe(false);
    event(4, "unlock", "pin", "token");
    expect(store.ceremonyPassed.passed).toBe(true);
    store.dismissCeremony();
    expect(store.ceremonyPassed.passed).toBe(false);
  });
});

// Leaving is explicit (APP.md §2.3, ruled 2026-10-18): a route change keeps
// the archive open and mounted, and coming back shows the same folder,
// sort and selection, read again from the core. It is left by its rail
// row's ×, the head's Close, opening another, Delete archive… and the
// window closing.
describe("an archive kept open across pages (explicit leave)", () => {
  const D = "d".repeat(32);
  const sorted = { key: "size", desc: true, nameDesc: false } as const;

  // In folder D of archive "a", sorted by size, "x" selected, on its page.
  async function inFolder() {
    store.current = "a";
    store.route = "archive";
    store.dirId = D;
    m.Page.mockResolvedValueOnce(reply(1, ["x", "y"], 2, [{ id: ROOT, name: "A" }, { id: D, name: "Trips" }]));
    await store.loadPage();
    store.sort = { ...sorted };
    store.selectClick("x");
  }
  const settle = async () => {
    for (let i = 0; i < 10; i++) await Promise.resolve();
  };

  it("keeps the archive, its folder, sort and selection through Vault and Settings", async () => {
    await inFolder();
    store.go("settings");
    store.go("keys");
    store.go("archives");
    await settle();
    expect(m.Leave).not.toHaveBeenCalled();
    expect(store.current).toBe("a");
    expect(store.dirId).toBe(D);
    expect(store.sort).toEqual(sorted);
    expect([...store.sel.ids]).toEqual(["x"]);
  });

  it("asks the core for the same folder under the same sort when the page comes back", async () => {
    await inFolder();
    store.go("settings");
    m.Stat.mockResolvedValueOnce(stat(2));
    m.Page.mockResolvedValueOnce(reply(2, ["x", "y", "z"], 3, [{ id: ROOT, name: "A" }, { id: D, name: "Trips" }]));
    store.go("archive");
    await settle();
    expect(store.route).toBe("archive");
    expect(m.Stat).toHaveBeenCalledWith("a");
    expect(m.Page).toHaveBeenLastCalledWith("a", D, store.sortBy, 0, expect.any(Number));
    expect(store.page?.rows.map((r) => r.id)).toEqual(["x", "y", "z"]);
    expect([...store.sel.ids]).toEqual(["x"]);
  });

  it("shows the archive already open on its row's Open, without opening it again or starting at the root", async () => {
    await inFolder();
    store.go("archives");
    m.Stat.mockResolvedValueOnce(stat(1));
    m.Page.mockResolvedValueOnce(reply(1, ["x", "y"], 2, [{ id: ROOT, name: "A" }, { id: D, name: "Trips" }]));
    expect(await store.openArchive("a")).toBe(true);
    expect(m.Open).not.toHaveBeenCalled();
    expect(store.route).toBe("archive");
    expect(store.dirId).toBe(D);
    expect(store.sort).toEqual(sorted);
  });

  it("leaves the archive open when another is opened over it — once the new one is mounted", async () => {
    await inFolder();
    store.go("archives");
    const order: string[] = [];
    m.Open.mockImplementationOnce(async (id: string) => {
      order.push(`open:${id}`);
      return stat(1);
    });
    m.Leave.mockImplementationOnce(async (id: string) => {
      order.push(`leave:${id}`);
    });
    m.Page.mockResolvedValueOnce(reply(1, [], 0));
    expect(await store.openArchive("b")).toBe(true);
    expect(order).toEqual(["open:b", "leave:a"]);
    expect(store.current).toBe("b");
    expect(store.dirId).toBe(ROOT);
    expect(store.route).toBe("archive");
  });

  it("closes by its Close: left, and back to the list when the core holds it no more", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [] });
    await store.closeArchive("a");
    expect(m.Leave).toHaveBeenCalledWith("a");
    expect(store.current).toBeNull();
    expect(store.draining).toBeNull();
    expect(store.route).toBe("archives");
  });

  it("closes a second open archive by its rail row without touching the page's", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }] });
    await store.closeArchive("b");
    expect(m.Leave).toHaveBeenCalledWith("b");
    expect(store.current).toBe("a");
    expect(store.draining).toBeNull();
    expect(store.route).toBe("archive");
  });

  it("stands draining while the core still names it, reads nothing meanwhile, and goes when the status lets it go", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }] });
    await store.closeArchive("a");
    expect(store.draining).toBe("a");
    expect(store.current).toBe("a");
    expect(store.route).toBe("archive");
    m.Stat.mockClear();
    await store.refreshArchive();
    expect(m.Stat).not.toHaveBeenCalled();
    // The core's next status, as the vault.state event carries it.
    (store as unknown as { applyStatus(s: VaultStatus): void }).applyStatus({ ...status(6, "unlocked"), opened: [] } as unknown as VaultStatus);
    expect(store.draining).toBeNull();
    expect(store.current).toBeNull();
    expect(store.route).toBe("archives");
  });

  it("goes as soon as the list says the core closed it, before a status does", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }] });
    await store.closeArchive("a");
    expect(store.draining).toBe("a");
    m.List.mockResolvedValueOnce([{ id: "a", name: "A", path: "D:/a.efd", open: false }]);
    await store.refreshArchives();
    expect(store.draining).toBeNull();
    expect(store.current).toBeNull();
  });

  it("mounts a draining archive again on Open, where it stood", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }] });
    await store.closeArchive("a");
    store.go("archives");
    m.Stat.mockResolvedValueOnce(stat(2));
    m.Page.mockResolvedValueOnce(reply(2, ["x", "y"], 2, [{ id: ROOT, name: "A" }, { id: D, name: "Trips" }]));
    expect(await store.openArchive("a")).toBe(true);
    await settle();
    expect(m.Open).toHaveBeenCalledWith("a");
    expect(store.draining).toBeNull();
    expect(store.dirId).toBe(D);
    expect([...store.sel.ids]).toEqual(["x"]);
  });

  // The review of 2026-10-18: a kill switch that did not go through the
  // store (the inspector's, as it was) left store.current naming a closed
  // handle — a rail row for it, and an Open that showed a page bouncing
  // back to the list.
  it("lets the page's archive go once the list says the core closed it outside the store", async () => {
    await inFolder();
    store.go("archives");
    m.List.mockResolvedValueOnce([{ id: "a", name: "A", path: "D:/a.efd", open: false }]);
    await store.refreshArchives(); // archives.changed after Archives.Close
    expect(store.current).toBeNull();
    expect(railChildren(store.current, "A", [])).toEqual([]);
    m.Page.mockResolvedValueOnce(reply(1, [], 0));
    expect(await store.openArchive("a")).toBe(true);
    expect(m.Open).toHaveBeenCalledWith("a");
    expect(store.current).toBe("a");
    expect(store.dirId).toBe(ROOT);
  });

  it("lets it go once a status that named it stops naming it", async () => {
    await inFolder();
    store.go("archives");
    const apply = (s: unknown) => (store as unknown as { applyStatus(s: VaultStatus): void }).applyStatus(s as VaultStatus);
    apply({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }] });
    expect(store.current).toBe("a");
    apply({ ...status(6, "unlocked"), opened: [] });
    expect(store.current).toBeNull();
  });

  it("does not take a status that never named it, or a list read before an open landed, as a close", async () => {
    await inFolder();
    const apply = (s: unknown) => (store as unknown as { applyStatus(s: VaultStatus): void }).applyStatus(s as VaultStatus);
    apply({ ...status(5, "unlocked"), opened: [] });
    expect(store.current).toBe("a");
    // A list asked for while an Open of "a" travels, answered after it.
    let answer: (v: unknown) => void = () => {};
    m.List.mockReturnValueOnce(new Promise((r) => (answer = r)));
    const listed = store.refreshArchives();
    m.Stat.mockResolvedValueOnce(stat(1));
    m.Page.mockResolvedValueOnce(reply(1, ["x", "y"], 2, [{ id: ROOT, name: "A" }, { id: D, name: "Trips" }]));
    store.archives = [{ id: "a", name: "A", path: "D:/a.efd", open: false } as ArchiveSummary];
    const opened = store.openArchive("a");
    answer([{ id: "a", name: "A", path: "D:/a.efd", open: false }]);
    await listed;
    await opened;
    expect(store.current).toBe("a");
  });

  it("keeps an archive let go of for Delete archive… under its dialog", async () => {
    await inFolder();
    store.releasedForDelete = "a";
    m.List.mockResolvedValueOnce([{ id: "a", name: "A", path: "D:/a.efd", open: false }]);
    await store.refreshArchives();
    expect(store.current).toBe("a");
    expect(store.route).toBe("archive");
  });

  it("holds another archive a Close left still held as lingering, until the status lets it go", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }, { id: "b", name: "B" }] });
    await store.closeArchive("b");
    expect(store.leftHeld("b")).toBe(true);
    expect(store.current).toBe("a");
    (store as unknown as { applyStatus(s: VaultStatus): void }).applyStatus({ ...status(6, "unlocked"), opened: [{ id: "a", name: "A" }] } as unknown as VaultStatus);
    expect(store.leftHeld("b")).toBe(false);
    expect(store.current).toBe("a");
  });

  it("forgets the lingering mark when the kill switch closes it", async () => {
    await inFolder();
    m.Status.mockResolvedValueOnce({ ...status(5, "unlocked"), opened: [{ id: "a", name: "A" }, { id: "b", name: "B" }] });
    await store.closeArchive("b");
    await store.closeOpened("b");
    expect(m.Close).toHaveBeenCalledWith("b");
    expect(store.leftHeld("b")).toBe(false);
    expect(store.current).toBe("a");
  });
});

// Phase 4a (direction 3): getting back to where you were. The archive
// opened last is remembered per vault in memory only, the list focuses
// its row after an unlock, a file opened from Explorer while locked can be
// forgotten from the lock screen, an Import-archives merge reached from
// such a file opens it once it succeeds, and View › Preview pane writes
// Settings.previewPane through the whole-struct Set.
describe("getting back to the archive (direction 3, phase 4a)", () => {
  const VAULT = "D:/Vaults/personal.eks";
  const FILE = "D:\Archives\holiday.efd";
  const at = (seq: number, state: string, path = VAULT) => ({ ...status(seq, state), path }) as unknown as VaultStatus;
  const refusal = (code: string) => Object.assign(new Error(code), { cause: { code } });
  const settle = async () => {
    for (let i = 0; i < 20; i++) await Promise.resolve();
  };

  async function bootAt(state: string) {
    m.Status.mockResolvedValueOnce(at(1, state));
    m.Page.mockResolvedValue(reply(1, [], 0));
    store.boot();
    await settle();
  }

  async function openThenClose() {
    await store.openArchive("a");
    m.Status.mockResolvedValueOnce(at(2, "unlocked"));
    await store.closeArchive("a");
    expect(store.current).toBeNull();
  }

  it("remembers the archive opened last and asks the list to focus it after an unlock", async () => {
    await bootAt("unlocked");
    await openThenClose();
    expect(store.remembered).toBe("a");
    m.handlers["vault.state"]({ data: at(3, "locked") });
    expect(store.focusArchiveAsked).toBeNull();
    m.handlers["vault.state"]({ data: at(4, "unlocked") });
    expect(store.route).toBe("archives");
    expect(store.focusArchiveAsked).toBe("a");
    // Taken once.
    expect(store.takeFocusAsked()).toBe("a");
    expect(store.takeFocusAsked()).toBeNull();
  });

  it("asks nothing when the archive is still open: the unlock goes back to its page", async () => {
    await bootAt("unlocked");
    await store.openArchive("a");
    m.handlers["vault.state"]({ data: at(3, "locked") });
    m.handlers["vault.state"]({ data: at(4, "unlocked") });
    expect(store.current).toBe("a");
    expect(store.focusArchiveAsked).toBeNull();
  });

  it("asks nothing before anything was opened in this process", async () => {
    await bootAt("unlocked");
    m.handlers["vault.state"]({ data: at(3, "locked") });
    m.handlers["vault.state"]({ data: at(4, "unlocked") });
    expect(store.remembered).toBe("");
    expect(store.focusArchiveAsked).toBeNull();
  });

  it("drops what it remembered when the vault is another one", async () => {
    await bootAt("unlocked");
    await openThenClose();
    m.handlers["vault.state"]({ data: at(3, "locked", "E:/Other/vault.eks") });
    m.handlers["vault.state"]({ data: at(4, "unlocked", "E:/Other/vault.eks") });
    expect(store.remembered).toBe("");
    expect(store.focusArchiveAsked).toBeNull();
    // Back on the first vault, nothing comes back: it was forgotten.
    m.handlers["vault.state"]({ data: at(5, "unlocked") });
    expect(store.remembered).toBe("");
  });

  it("forgets a file opened from Explorer while locked, so the unlock opens nothing", async () => {
    await bootAt("locked");
    m.OpenPath.mockRejectedValueOnce(refusal("vault.needs_unlock"));
    await store.openFiles([FILE]);
    await settle();
    expect(store.openWhenUnlocked).toBe(FILE);
    store.forgetOpenWhenUnlocked();
    expect(store.openWhenUnlocked).toBe("");
    m.handlers["vault.state"]({ data: at(2, "unlocked") });
    await settle();
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
  });

  it("opens the file that led to an Import-archives merge once the merge succeeds", async () => {
    await bootAt("unlocked");
    m.OpenPath.mockRejectedValueOnce(refusal("archive.key_not_in_vault"));
    await store.openFiles([FILE]);
    await settle();
    expect(store.keyNotInVault).toBe(FILE);
    store.askImportRecords();
    m.OpenPath.mockResolvedValueOnce({ archiveId: "a", relocated: false });
    store.mergeDone();
    await settle();
    expect(m.OpenPath).toHaveBeenCalledTimes(2);
    expect(m.OpenPath).toHaveBeenLastCalledWith(FILE);
    expect(store.current).toBe("a");
    // Once: a later merge by hand opens nothing.
    store.mergeDone();
    await settle();
    expect(m.OpenPath).toHaveBeenCalledTimes(2);
  });

  it("opens nothing after a merge when the import was abandoned first", async () => {
    await bootAt("unlocked");
    m.OpenPath.mockRejectedValueOnce(refusal("archive.key_not_in_vault"));
    await store.openFiles([FILE]);
    await settle();
    store.askImportRecords();
    store.forgetImport(); // the picker closed with nothing, or the merge dialog did
    store.mergeDone();
    await settle();
    expect(m.OpenPath).toHaveBeenCalledTimes(1);
  });

  it("writes the preview pane through the whole settings, changing nothing else", async () => {
    const saved = { vaultPath: VAULT, displayName: "Personal vault", closeAction: "ask", theme: "dark", previewPane: true, idleMinutes: 5 };
    m.SettingsGet.mockReset().mockResolvedValueOnce(saved).mockResolvedValueOnce({ ...saved, previewPane: false });
    store.settings = { ...saved } as never;
    expect(store.previewPane).toBe(true);
    const p = store.setPreviewPane(false);
    expect(store.previewPane).toBe(false); // shown at once
    await p;
    expect(m.SettingsSet).toHaveBeenCalledWith({ ...saved, previewPane: false });
    expect(store.previewPane).toBe(false);
  });

  it("shows the pane until the settings say otherwise", () => {
    store.settings = null;
    expect(store.previewPane).toBe(true);
  });
});

// Vault things in one place (direction 10, phase 4a): a choice applies the
// moment it is made, through one chain of whole-struct writes; the Vault
// page's test of a backup locks and hands the lock screen its ask; the
// merge dialog stands above every route and goes with a lock.
describe("choices that apply at once (applySettings, choose)", () => {
  const saved = { vaultPath: "D:/v.eks", displayName: "Personal vault", closeAction: "ask", theme: "system", previewPane: true, idleMinutes: 0, absoluteMinutes: 0, dictionaryBelow: 262144 };
  const refusal = (code: string) => Object.assign(new Error(code), { cause: { code } });
  const settle = async () => {
    for (let i = 0; i < 30; i++) await Promise.resolve();
  };

  it("shows the choice at once and writes the whole settings with only that field changed", async () => {
    m.SettingsGet.mockReset().mockResolvedValueOnce(saved).mockResolvedValueOnce({ ...saved, idleMinutes: 5 });
    store.settings = { ...saved } as typeof store.settings;
    const p = store.choose("idleMinutes", 5);
    expect(store.settings?.idleMinutes).toBe(5);
    expect(store.choosing.idleMinutes).toBeDefined();
    await p;
    expect(m.SettingsSet).toHaveBeenCalledWith({ ...saved, idleMinutes: 5 });
    expect(store.choosing.idleMinutes).toBeUndefined();
    expect(store.choiceRefused.idleMinutes).toBeUndefined();
    expect(store.notices.length).toBe(0); // a choice that applied is its own confirmation
  });

  it("puts the old value back and says the refusal under the control, with no toast", async () => {
    m.SettingsGet.mockReset().mockResolvedValue(saved);
    m.SettingsSet.mockRejectedValueOnce(refusal("params"));
    store.settings = { ...saved } as typeof store.settings;
    await store.choose("absoluteMinutes", 480);
    expect(store.settings?.absoluteMinutes).toBe(0);
    expect(store.choiceRefused.absoluteMinutes).toBeTruthy();
    expect(store.choosing.absoluteMinutes).toBeUndefined();
    expect(store.notices.length).toBe(0);
  });

  it("lands two quick choices in order, neither putting the other's field back", async () => {
    let core = { ...saved };
    m.SettingsGet.mockReset().mockImplementation(async () => ({ ...core }));
    m.SettingsSet.mockReset().mockImplementation(async (v: typeof saved) => {
      core = { ...v };
    });
    store.settings = { ...saved } as typeof store.settings;
    const a = store.choose("theme", "dark");
    const b = store.setPreviewPane(false);
    expect(store.settings?.theme).toBe("dark");
    expect(store.settings?.previewPane).toBe(false);
    await Promise.all([a, b]);
    expect(core.theme).toBe("dark");
    expect(core.previewPane).toBe(false);
    expect(store.settings?.theme).toBe("dark");
    expect(store.settings?.previewPane).toBe(false);
  });

  it("keeps a later choice shown while an earlier one is refused", async () => {
    let core = { ...saved };
    m.SettingsGet.mockReset().mockImplementation(async () => ({ ...core }));
    m.SettingsSet.mockReset()
      .mockImplementationOnce(async () => {
        throw refusal("io");
      })
      .mockImplementation(async (v: typeof saved) => {
        core = { ...v };
      });
    store.settings = { ...saved } as typeof store.settings;
    const a = store.choose("closeAction", "quit");
    const b = store.choose("theme", "light");
    await a;
    // The first is back to what the core holds; the second still shows.
    expect(store.settings?.closeAction).toBe("ask");
    expect(store.settings?.theme).toBe("light");
    expect(store.choiceRefused.closeAction).toBeTruthy();
    await b;
    expect(core.theme).toBe("light");
    expect(store.choiceRefused.theme).toBeUndefined();
  });

  it("says a refusal only for the latest choice of a control", async () => {
    let core = { ...saved };
    m.SettingsGet.mockReset().mockImplementation(async () => ({ ...core }));
    m.SettingsSet.mockReset()
      .mockImplementationOnce(async () => {
        throw refusal("io");
      })
      .mockImplementation(async (v: typeof saved) => {
        core = { ...v };
      });
    store.settings = { ...saved } as typeof store.settings;
    const a = store.choose("idleMinutes", 2);
    const b = store.choose("idleMinutes", 15);
    await Promise.all([a, b]);
    await settle();
    expect(store.choiceRefused.idleMinutes).toBeUndefined();
    expect(core.idleMinutes).toBe(15);
    expect(store.settings?.idleMinutes).toBe(15);
  });

  it("drops a refusal's line when the page changes", async () => {
    m.SettingsGet.mockReset().mockResolvedValue(saved);
    m.SettingsSet.mockRejectedValueOnce(refusal("params"));
    store.settings = { ...saved } as typeof store.settings;
    store.go("settings");
    await store.choose("theme", "dark");
    expect(store.choiceRefused.theme).toBeTruthy();
    store.go("keys");
    expect(store.choiceRefused.theme).toBeUndefined();
  });
});

describe("testing that a backup opens, from the Vault page (askTestBackup)", () => {
  const refusal = (code: string) => Object.assign(new Error(code), { cause: { code } });

  it("locks an unlocked vault, goes to the lock screen, and hands the path over once", async () => {
    store.status = status(1, "unlocked");
    store.go("keys");
    await store.askTestBackup("E:/backup.eks");
    expect(m.Lock).toHaveBeenCalledTimes(1);
    expect(store.route).toBe("lock");
    expect(store.takeTestAsked()).toBe("E:/backup.eks");
    expect(store.takeTestAsked()).toBe("");
  });

  it("asks a Locked vault for no lock", async () => {
    store.status = status(1, "locked");
    store.go("keys");
    await store.askTestBackup("E:/backup.eks");
    expect(m.Lock).not.toHaveBeenCalled();
    expect(store.route).toBe("lock");
    expect(store.testAsked).toBe("E:/backup.eks");
  });

  it("asks for nothing without a file", async () => {
    store.status = status(1, "unlocked");
    store.go("keys");
    await store.askTestBackup("");
    expect(m.Lock).not.toHaveBeenCalled();
    expect(store.route).toBe("keys");
  });

  it("is withdrawn when the route leaves the lock screen before it is taken", async () => {
    store.status = status(1, "locked");
    await store.askTestBackup("E:/backup.eks");
    store.go("keys");
    expect(store.takeTestAsked()).toBe("");
  });

  it("asks for nothing and stays where it was when the lock is refused", async () => {
    store.status = status(1, "unlocked");
    store.go("keys");
    m.Lock.mockRejectedValueOnce(refusal("internal"));
    await store.askTestBackup("E:/backup.eks");
    expect(store.route).toBe("keys");
    expect(store.testAsked).toBe("");
    expect(store.notices.length).toBe(1);
  });
});

describe("the summary's export, taken by the Vault page (askExport)", () => {
  it("goes to the Vault page and is taken once", () => {
    store.status = status(1, "unlocked");
    store.go("archives");
    store.askExport();
    expect(store.route).toBe("keys");
    expect(store.takeExportAsked()).toBe(true);
    expect(store.takeExportAsked()).toBe(false);
  });

  it("is withdrawn when the route leaves the Vault page before it is taken", () => {
    store.status = status(1, "unlocked");
    store.askExport();
    store.go("archives");
    expect(store.takeExportAsked()).toBe(false);
  });
});

describe("the merge dialog over every route, and the list's notes", () => {
  it("closes the merge dialog when the vault locks", async () => {
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    for (let i = 0; i < 20; i++) await Promise.resolve();
    store.merging = "E:/backup.eks";
    m.handlers["vault.state"]({ data: status(2, "locked") });
    expect(store.merging).toBe("");
  });

  // The Vault page's "Archive files:" line claims presence only on the
  // word of a pass of this unlock (lib/vaultfiles.ts): the answer is kept
  // while Unlocked and dropped when the vault leaves Unlocked, since the
  // presence it measured was the session's.
  it("keeps Find missing files' answer for this unlock only", async () => {
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    for (let i = 0; i < 20; i++) await Promise.resolve();
    expect(store.filesCheck).toBe(null);
    m.CheckFiles.mockResolvedValueOnce({ probed: 3, missing: 1 });
    expect(await store.checkFiles()).toEqual({ probed: 3, missing: 1 });
    expect(store.filesCheck).toEqual({ probed: 3, missing: 1 });
    m.handlers["vault.state"]({ data: status(2, "locked") });
    expect(store.filesCheck).toBe(null);
    // An answer that lands after a lock is not kept.
    m.CheckFiles.mockResolvedValueOnce({ probed: 3, missing: 0 });
    await store.checkFiles();
    expect(store.filesCheck).toBe(null);
  });

  // The name Rename… gave is the one shown (store.vaultName), even in the
  // moment before the core's status follows it.
  it("names the vault by its setting first, then its status", async () => {
    m.Status.mockResolvedValueOnce({ ...status(1, "unlocked"), displayName: "Personal vault", path: "C:/v.eks" });
    m.SettingsGet.mockResolvedValue({ displayName: "Personal vault" });
    store.boot();
    for (let i = 0; i < 40; i++) await Promise.resolve();
    expect(store.vaultName).toBe("Personal vault");
    m.SettingsGet.mockResolvedValue({ displayName: "Home vault" });
    m.SettingsSet.mockResolvedValueOnce(undefined);
    await store.applySettings({ displayName: "Home vault" });
    expect(store.status?.displayName).toBe("Personal vault");
    expect(store.vaultName).toBe("Home vault");
  });

  // Another vault file opened (a switch, an import) carries the name the
  // core wrote into the settings: they are read again, so the old
  // vault's name is not shown over the new one.
  it("reads the settings again when the vault file changes", async () => {
    m.Status.mockResolvedValueOnce({ ...status(1, "locked"), displayName: "Personal vault", path: "C:/v.eks" });
    m.SettingsGet.mockResolvedValue({ displayName: "Personal vault" });
    store.boot();
    for (let i = 0; i < 40; i++) await Promise.resolve();
    expect(store.vaultName).toBe("Personal vault");
    m.SettingsGet.mockResolvedValue({ displayName: "Travel vault" });
    m.handlers["vault.state"]({ data: { ...status(2, "locked"), displayName: "Travel vault", path: "E:/t.eks" } });
    for (let i = 0; i < 10; i++) await Promise.resolve();
    expect(store.vaultName).toBe("Travel vault");
  });
});

// The InfoBars (direction 4, phase 4b; lib/infobar.ts): what toasts were.
// The store keeps them and their clock; the hosts only draw them.
describe("the InfoBars", () => {
  it("lets a success go after its lifetime and keeps an error", () => {
    vi.useFakeTimers();
    store.notice("Details copied", "success");
    store.notice("The disk is full.", "error");
    vi.advanceTimersByTime(3000 + 50 * 14 + 5);
    expect(store.notices.map((n) => n.kind)).toEqual(["error"]);
    vi.advanceTimersByTime(60_000);
    expect(store.notices).toHaveLength(1);
    store.dismissNotice(store.notices[0].id);
    expect(store.notices).toEqual([]);
  });

  it("stops the clock while the bars are hovered or the window is away", () => {
    vi.useFakeTimers();
    store.notice("Saved");
    vi.advanceTimersByTime(1000);
    store.pauseNotices({ hovered: true });
    vi.advanceTimersByTime(20_000);
    expect(store.notices).toHaveLength(1);
    store.pauseNotices({ hovered: false, away: true });
    vi.advanceTimersByTime(20_000);
    expect(store.notices).toHaveLength(1);
    store.pauseNotices({ away: false });
    vi.advanceTimersByTime(3250 - 1000 - 10);
    expect(store.notices).toHaveLength(1);
    vi.advanceTimersByTime(20);
    expect(store.notices).toEqual([]);
  });

  it("holds a page's bar under a dialog, and gives a dialog's bar to the page once it closes", async () => {
    vi.useFakeTimers();
    store.notice("On the page");
    store.noticeHost(1);
    vi.advanceTimersByTime(20_000);
    expect(store.notices).toHaveLength(1);
    store.notices = [...store.notices, { id: 99, text: "In the dialog", kind: "error", inDialog: true, left: Infinity }];
    store.noticeHost(-1);
    await Promise.resolve();
    expect(store.notices.every((n) => !n.inDialog)).toBe(true);
    vi.advanceTimersByTime(3000 + 50 * 11 + 5);
    expect(store.notices.map((n) => n.text)).toEqual(["In the dialog"]);
  });

  // A dialog covered by another unmounts its host as the covering one
  // mounts its own, in one flush: the count touches zero between them,
  // and the lower dialog's bars stay the dialogs'.
  // The recovery key's screen holds the bars (ruled 2026-12-10, in the
  // real window; lib/infobar.ts holds): the factory management key's
  // warning, raised as a new vault ends, waits for the screen to close and
  // is then shown on the page, in the order it came; the screen's own
  // error is shown where it always was.
  it("holds a bar raised while the recovery key's screen is up, and shows it once the screen closes", async () => {
    store.holdNotices(1);
    store.notice("This YubiKey still has its factory management key.", "error");
    store.notice("Second", "info");
    store.notice("The save failed.", "error", true);
    expect(store.notices.map((n) => [n.text, !!n.held])).toEqual([
      ["This YubiKey still has its factory management key.", true],
      ["Second", true],
      ["The save failed.", false],
    ]);
    store.holdNotices(-1);
    expect(store.notices.filter((n) => n.held)).toHaveLength(2);
    await Promise.resolve();
    expect(store.notices.map((n) => [n.text, !!n.held])).toEqual([
      ["This YubiKey still has its factory management key.", false],
      ["Second", false],
      ["The save failed.", false],
    ]);
  });

  it("keeps the bars held from one key's screen to the next, as keep mode mounts them in one flush", async () => {
    store.holdNotices(1);
    store.notice("Held", "error");
    store.holdNotices(-1);
    store.holdNotices(1);
    await Promise.resolve();
    expect(store.notices[0].held).toBe(true);
    store.holdNotices(-1);
    await Promise.resolve();
    expect(store.notices[0].held).toBe(false);
  });

  it("holds nothing when no such screen is up", () => {
    store.notice("Saved", "success");
    expect(store.notices[0].held).toBe(false);
  });

  it("keeps a dialog's bars in the dialogs when one covers another", async () => {
    store.noticeHost(1);
    store.notices = [{ id: 99, text: "In the dialog", kind: "error", inDialog: true, left: Infinity }];
    store.noticeHost(-1);
    store.noticeHost(1);
    await Promise.resolve();
    expect(store.notices[0].inDialog).toBe(true);
    store.noticeHost(-1);
    await Promise.resolve();
    expect(store.notices[0].inDialog).toBe(false);
  });

  it("holds the page's bars while the viewer stands", () => {
    vi.useFakeTimers();
    store.notice("Saved");
    store.pauseNotices({ viewerUp: true });
    vi.advanceTimersByTime(20_000);
    expect(store.notices).toHaveLength(1);
    store.pauseNotices({ viewerUp: false });
    vi.advanceTimersByTime(3250 + 10);
    expect(store.notices).toEqual([]);
  });
});

// The list's wash (direction 4, list motion): the ids an add on the
// archive shown made, from its outcomes, for a while.
describe("the rows an operation added", () => {
  it("keeps the added and created ids of an add on the archive shown", async () => {
    vi.useFakeTimers();
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await open(["x"]);
    m.Stat.mockResolvedValue(stat(2));
    m.Page.mockResolvedValue(reply(2, ["x", "n1", "d2"], 3));
    const results = [
      { path: "C:/a", name: "n1", isDir: false, outcome: "added", id: "n1", size: 1, modifiedAt: 1 },
      { path: "C:/d", name: "d2", isDir: true, outcome: "created", id: "d2", size: 0, modifiedAt: 1 },
      { path: "C:/s", name: "s", isDir: false, outcome: "skipped", size: 0, modifiedAt: 0 },
    ];
    m.handlers["op.done"]({ data: { id: "o9", archiveId: "a", kind: "add", done: 1, total: 1, items: 2, dragItems: 0, phase: "", startedAt: 1, finished: true, returned: 0, results } });
    expect([...store.fresh].sort()).toEqual(["d2", "n1"]);
    vi.advanceTimersByTime(4001);
    expect(store.fresh.size).toBe(0);
  });

  it("forgets them on a change of folder", async () => {
    await open(["x", "d1"]);
    store.markFresh(["x"]);
    m.Page.mockResolvedValueOnce(reply(2, [], 0, [{ id: ROOT, name: "A" }, { id: "d1", name: "d1" }]));
    await store.enterDir("d1", "d1");
    expect(store.fresh.size).toBe(0);
  });
});

// The results dialog opens by itself on the page where the batch ran only
// when something failed (APP.md §6, ruled 2026-11-03): a batch whose only
// leftovers are the skips the user chose says them in the done line, whose
// Details opens the same dialog.
describe("the results dialog after a batch", () => {
  const added = { path: "C:/a", name: "a", isDir: false, outcome: "added", id: "n1", size: 1, modifiedAt: 1 };
  const skipped = { path: "C:/s", name: "s", isDir: false, outcome: "skipped", size: 0, modifiedAt: 0 };
  const failed = { path: "C:/f", name: "f", isDir: false, outcome: "failed", code: "io", size: 0, modifiedAt: 0 };
  const ended = (id: string, results: unknown[]) => ({ id, archiveId: "a", kind: "add", done: 1, total: 1, items: results.length, dragItems: 0, phase: "", startedAt: 1, finished: true, returned: 0, results });

  // Fake timers, so the done line's hold and the op's forgetting are
  // left behind with the test rather than running into the next one.
  async function shown() {
    vi.useFakeTimers();
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await open(["x"]);
    m.Stat.mockResolvedValue(stat(2));
    m.Page.mockResolvedValue(reply(2, ["x"], 1));
  }

  it("stays shut after a skip the user chose, and the done line offers its Details", async () => {
    await shown();
    m.handlers["op.done"]({ data: ended("o1", [added, added, skipped]) });
    expect(store.results).toBeNull();
    expect(store.done?.text).toBe("Added 2 of 3 files");
    expect(store.done?.action?.kind).toBe("details");
  });

  it("opens at once when something failed, with or without skips", async () => {
    await shown();
    // Read through a function: after the assignment below, the checker
    // would take store.results for null.
    const opened = (): string | undefined => store.results?.id;
    m.handlers["op.done"]({ data: ended("o2", [added, failed]) });
    expect(opened()).toBe("o2");
    store.results = null;
    m.handlers["op.done"]({ data: ended("o3", [added, skipped, failed]) });
    expect(opened()).toBe("o3");
  });
});

// The busy archive (APP.md §6; ruled 2026-11-03): the adds the page started
// that have said nothing yet, and Delete archive…'s stop.
describe("the adds the page started that have said nothing yet (starting)", () => {
  const view = (id: string, archiveId = "a", finished = false) =>
    ({ id, archiveId, kind: "add", done: 0, total: 10, items: 2, dragItems: 0, phase: "", startedAt: 1, finished, returned: 0 }) as unknown as OpView;
  const withOps = (seq: number, ops: OpView[]) => ({ seq, state: "unlocked", openArchives: 0, ops }) as unknown as VaultStatus;

  async function booted() {
    vi.useFakeTimers();
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await Promise.resolve();
    await Promise.resolve();
  }

  it("keeps the id AddFiles answered, by archive, until the operation's first op.progress", async () => {
    await booted();
    store.noteStarting("a", "s1");
    store.noteStarting("b", "s2");
    expect(store.starting).toEqual({ a: ["s1"], b: ["s2"] });
    m.handlers["op.progress"]({ data: view("s1") });
    expect(store.starting).toEqual({ b: ["s2"] });
    expect(store.runningOps.map((o) => o.id)).toEqual(["s1"]);
  });

  it("lets it go with its op.done, for an add cancelled before its plan was made", async () => {
    await booted();
    store.noteStarting("a", "s1");
    m.handlers["op.done"]({ data: view("s1", "a", true) });
    expect(store.starting).toEqual({});
  });

  it("lets it go with a status that names it, which puts it in ops", async () => {
    await booted();
    store.noteStarting("a", "s1");
    m.handlers["vault.state"]({ data: withOps(2, [view("s1")]) });
    expect(store.starting).toEqual({});
    expect(store.ops["s1"]).toBeTruthy();
  });

  it("does not keep one the core has already spoken of, so a quick add never reads as starting for good", async () => {
    await booted();
    m.handlers["op.done"]({ data: view("s1", "a", true) });
    store.noteStarting("a", "s1");
    expect(store.starting).toEqual({});
  });
});

describe("Delete archive…'s stop (stopOps)", () => {
  const view = (id: string, kind = "add", finished = false, archiveId = "a") =>
    ({ id, archiveId, kind, done: 0, total: 10, items: 2, dragItems: 0, phase: kind === "compact" ? "compacting" : "", startedAt: 1, finished, returned: 0 }) as unknown as OpView;
  const coded = (code: string) => Object.assign(new Error(code), { code });

  async function booted() {
    vi.useFakeTimers();
    m.Status.mockResolvedValueOnce(status(1, "unlocked"));
    store.boot();
    await Promise.resolve();
    await Promise.resolve();
  }
  const flush = async () => {
    for (let i = 0; i < 6; i++) await Promise.resolve();
  };

  it("cancels what runs on the archive, the foot's own Cancel, and ends only once each op.done is heard", async () => {
    await booted();
    m.handlers["op.progress"]({ data: view("o1") });
    m.handlers["op.progress"]({ data: view("o2", "extract") });
    m.handlers["op.progress"]({ data: view("o3", "add", false, "b") });
    let ended = false;
    void store.stopOps("a").then(() => (ended = true));
    await flush();
    expect(m.CancelOp.mock.calls.map((c) => c[0])).toEqual(["o1", "o2"]);
    expect(ended).toBe(false);
    m.handlers["op.done"]({ data: view("o1", "add", true) });
    await flush();
    expect(ended).toBe(false);
    m.handlers["op.done"]({ data: view("o2", "extract", true) });
    await flush();
    expect(ended).toBe(true);
  });

  it("stops an add still starting too, and waits for its op.done", async () => {
    await booted();
    store.noteStarting("a", "s1");
    let ended = false;
    void store.stopOps("a").then(() => (ended = true));
    await flush();
    expect(m.CancelOp).toHaveBeenCalledWith("s1");
    expect(ended).toBe(false);
    m.handlers["op.done"]({ data: view("s1", "add", true) });
    await flush();
    expect(ended).toBe(true);
  });

  it("leaves a compaction alone, which runs to the end", async () => {
    await booted();
    m.handlers["op.progress"]({ data: view("c1", "compact") });
    await store.stopOps("a");
    expect(m.CancelOp).not.toHaveBeenCalled();
  });

  it("waits through a cancel refused for a commit, and counts an operation the core no longer knows as ended", async () => {
    await booted();
    m.handlers["op.progress"]({ data: view("o1") });
    m.handlers["op.progress"]({ data: view("o2") });
    m.CancelOp.mockRejectedValueOnce(coded("op.committing")).mockRejectedValueOnce(coded("op.not_found"));
    let ended = false;
    void store.stopOps("a").then(() => (ended = true));
    await flush();
    expect(ended).toBe(false);
    m.handlers["op.done"]({ data: view("o1", "add", true) });
    await flush();
    expect(ended).toBe(true);
  });

  it("throws any other refusal, for the dialog to say, and waits for nothing", async () => {
    await booted();
    m.handlers["op.progress"]({ data: view("o1") });
    m.CancelOp.mockRejectedValueOnce(coded("archive.not_open"));
    await expect(store.stopOps("a")).rejects.toMatchObject({ code: "archive.not_open" });
  });

  it("resolves at once with nothing running", async () => {
    await booted();
    await store.stopOps("a");
    expect(m.CancelOp).not.toHaveBeenCalled();
  });
});

// Reclaim space (APP.md §2.3, §6; the reclaim study's ruling of
// 2026-11-03): the figure the pane reads, the later of the row's and the
// Stat's, and the user's run, busy from the press.
describe("the in-place run's figure and Reclaim space", () => {
  const fig = (atSeq: number, back: number) => ({ back, move: back * 4, complete: true, atSeq });
  const summary = (id: string, open: boolean, reclaim: ReturnType<typeof fig> | null) => ({ id, name: id, open, reclaim }) as unknown as ArchiveSummary;

  it("takes the later of the list row's figure and the Stat's, and none for a closed archive", () => {
    store.archives = [summary("a", true, fig(4, 100)), summary("b", false, fig(9, 5))];
    expect(store.reclaimOf("a")?.atSeq).toBe(4);
    expect(store.reclaimOf("a", fig(3, 7))?.atSeq).toBe(4); // the row's is fresher
    expect(store.reclaimOf("a", fig(5, 7))?.back).toBe(7); // the Stat's is
    expect(store.reclaimOf("b")).toBeNull(); // closed: no figure, whatever the row says
    expect(store.reclaimOf("b", fig(2, 1))?.atSeq).toBe(2);
    expect(store.reclaimOf("zz")).toBeNull();
  });

  it("holds the run as a reclaim from the press, until the core's own event replaces it", async () => {
    store.boot();
    m.ReclaimSpace.mockResolvedValueOnce("op7");
    expect(await store.reclaimSpace("a")).toBe(true);
    expect(m.ReclaimSpace).toHaveBeenCalledWith("a");
    // Busy as the reclaim it is, never as an add that has said nothing.
    expect(store.starting).toEqual({});
    expect(store.runningOps.map((o) => [o.id, o.kind, o.archiveId, o.requested])).toEqual([["op7", "reclaim", "a", true]]);
    m.handlers["op.progress"]({ data: { id: "op7", kind: "reclaim", archiveId: "a", done: 5, total: 10, items: 0, dragItems: 0, phase: "moving", startedAt: 1, finished: false, returned: 3, requested: true, moved: 5 } });
    expect(store.runningOps.map((o) => [o.id, o.done, o.returned])).toEqual([["op7", 5, 3]]);
    expect(store.notices.length).toBe(0);
  });

  it("leaves a run the core has already spoken of as it was heard", async () => {
    store.boot();
    m.handlers["op.progress"]({ data: { id: "op8", kind: "reclaim", archiveId: "a", done: 9, total: 10, items: 0, dragItems: 0, phase: "moving", startedAt: 1, finished: false, returned: 4, requested: true, moved: 9 } });
    m.ReclaimSpace.mockResolvedValueOnce("op8");
    await store.reclaimSpace("a");
    expect(store.runningOps.map((o) => [o.id, o.done])).toEqual([["op8", 9]]);
  });

  it("says a refusal in the code's words and starts nothing", async () => {
    m.ReclaimSpace.mockRejectedValueOnce({ message: "archive.nothing_to_reclaim", cause: { code: "archive.nothing_to_reclaim" } });
    expect(await store.reclaimSpace("a")).toBe(false);
    expect(store.starting).toEqual({});
    expect(store.notices.map((t) => [t.kind, t.text])).toEqual([["error", "Moving files would give no space back. Only Compact reaches the unused space that is left."]]);
  });
});

// Use recovery key instead begins any act again through the closure its
// dialog handed the page (ruled 2026-11-29; KeysPage begin): the wrappers
// of lib/api.ts read asRecoveryProof's flag as the bound call is made, so
// the closure's own arguments need not say it. Read on the real wrappers,
// the binding's call mocked.
describe("the recovery key's proof asked around an act's begin (api asRecoveryProof)", () => {
  it("sends withRecoveryKey true inside it, false outside it, and an explicit argument as given", async () => {
    const runtime = await import("@wailsio/runtime");
    const byId = runtime.Call.ByID as unknown as ReturnType<typeof vi.fn>;
    const api = await vi.importActual<typeof import("./api")>("./api");
    byId.mockReset().mockReturnValue(Promise.resolve(undefined));
    const last = () => byId.mock.calls[byId.mock.calls.length - 1];
    void api.Keys.RotateNow("E:/b.eks");
    expect(last().slice(1)).toEqual(["E:/b.eks", false]);
    void api.asRecoveryProof(() => api.Keys.RotateNow("E:/b.eks"));
    expect(last().slice(1)).toEqual(["E:/b.eks", true]);
    void api.asRecoveryProof(() => api.Keys.SetEntangled(true, true, ""));
    expect(last().slice(1)).toEqual([true, true, "", true]);
    void api.asRecoveryProof(() => api.Keys.RemoveSlot("ab", true, ""));
    expect(last().slice(1)).toEqual(["ab", true, "", true]);
    void api.asRecoveryProof(() => api.Keys.BeginRename("ab", "Paper"));
    expect(last().slice(1)).toEqual(["ab", "Paper", true]);
    void api.asRecoveryProof(() => api.Vault.InspectRecords("E:/b.eks"));
    expect(last().slice(1)).toEqual(["E:/b.eks", true]);
    // The flag is down again once the begin has returned, and a thrown
    // begin leaves it down too.
    void api.Keys.ExportBackup("E:/b.eks");
    expect(last().slice(1)).toEqual(["E:/b.eks", false]);
    expect(() =>
      api.asRecoveryProof(() => {
        throw new Error("refused");
      }),
    ).toThrow("refused");
    void api.Keys.ReplaceRecoveryKeys("");
    expect(last().slice(1)).toEqual(["", false]);
    // A caller that says it is given what it says.
    void api.asRecoveryProof(() => api.Keys.RevealRecoveryKey("ab", false));
    expect(last().slice(1)).toEqual(["ab", false]);
  });
});

// The lock screen's outcome line (ruled 2026-12-10, from the owner's
// window: "Created, but it did not open on its own" stood at the first
// lock after a creation that HAD opened). No outcome is kept while the
// vault is unlocked, in either order of the status and the ceremony's
// events, for every kind the outcome holds. The orders are the core's,
// read from internal/app: a creation's status Unlocked (keys.go:2976,
// enterCreated) comes BEFORE its recovery key's event (keys.go:2918) and
// the final event the ceremony's end repeats (ceremony.go:404), and the
// last status after them (ceremony.go:408) is Unlocked again, no
// transition at all.
describe("the lock screen's outcome, kept only while the vault is not open (ruled 2026-12-10)", () => {
  const ev = (seq: number, kind: string, step: string, extra: Record<string, unknown> = {}) =>
    m.handlers["vault.ceremony"]({ data: { seq, kind, step, method: "", promptId: "", choose: false, error: "", archives: 0, ...extra } });
  const st = (seq: number, state: string) => m.handlers["vault.state"]({ data: status(seq, state) });

  beforeEach(() => {
    m.Status.mockReturnValue(new Promise(() => {}));
    store.boot();
  });

  // The first run to the creation's last ceremony event: the status
  // Unlocking (keys.go:2862), the chosen password's prompt (firstWayIn),
  // Deriving (keys.go:2882), the status Unlocked (keys.go:2976), the
  // recovery key's screen (keys.go:2918), the final event (ceremony.go:404)
  // and the status after it (ceremony.go:408).
  function createdAndOpened() {
    st(1, "none");
    st(2, "unlocking");
    ev(3, "create", "waiting_for_key");
    ev(4, "create", "password", { promptId: "p-1", choose: true });
    ev(5, "create", "deriving");
    st(6, "unlocked");
    ev(7, "create", "recovery", { slotLabel: "/s/x", recoveryId: "4F2A-91C3" });
    ev(8, "create", "recovery", { slotLabel: "/s/x", recoveryId: "4F2A-91C3" });
    st(9, "unlocked");
  }

  it("keeps nothing after a creation that opened, in the core's order, and draws nothing at the first lock", () => {
    createdAndOpened();
    expect(store.unlocked).toBe(true);
    expect(store.outcome).toBeNull();
    st(10, "locked");
    expect(store.outcome).toBeNull();
  });

  it("keeps nothing either when the recovery key's events come before the status says Unlocked", () => {
    st(1, "none");
    st(2, "unlocking");
    ev(3, "create", "deriving");
    ev(4, "create", "recovery", { slotLabel: "/s/x" });
    st(5, "unlocked");
    ev(6, "create", "recovery", { slotLabel: "/s/x" });
    expect(store.outcome).toBeNull();
    st(7, "locked");
    expect(store.outcome).toBeNull();
  });

  it("keeps the creation's line for a creation that ended with the vault never opened", () => {
    // A lock that landed before the key was shown (keys.go:2909-2913):
    // Done, the vault Locked.
    st(1, "none");
    st(2, "unlocking");
    ev(3, "create", "deriving");
    ev(4, "create", "done");
    ev(5, "create", "done");
    st(6, "locked");
    expect(store.outcome).toEqual({ kind: "create", archives: 0 });
  });

  it("keeps it too when the key was shown and the vault did not open (enterCreated returned early)", () => {
    // keys.go:2952-2969: the recovery key's screen over a Locked vault.
    st(1, "none");
    st(2, "unlocking");
    ev(3, "create", "deriving");
    ev(4, "create", "recovery", { slotLabel: "/s/x" });
    ev(5, "create", "recovery", { slotLabel: "/s/x" });
    st(6, "locked");
    expect(store.outcome).toEqual({ kind: "create", archives: 0 });
    // And the unlock that follows drops it.
    st(7, "unlocked");
    expect(store.outcome).toBeNull();
  });

  it("keeps a backup's test, which runs only while Locked, and drops it at the next unlock", () => {
    // The Vault page's Test locks first (askTestBackup); the core checks a
    // backup only while Locked (vaultfile.go VerifyBackup's gate).
    st(1, "locked");
    st(2, "unlocking");
    ev(3, "verify", "recovery", { promptId: "vrk-1", method: "recovery" });
    ev(4, "verify", "done", { archives: 3 });
    st(5, "locked");
    expect(store.outcome).toEqual({ kind: "verify", archives: 3 });
    st(6, "unlocked");
    expect(store.outcome).toBeNull();
  });

  for (const kind of ["create", "import", "verify"]) {
    it(`never takes ${kind === "import" ? "an" : "a"} ${kind}'s end while the vault is unlocked, nor keeps it for the next lock`, () => {
      st(1, "locked");
      st(2, "unlocked");
      ev(3, kind, "done", { archives: 2 });
      ev(4, kind, "recovery", { slotLabel: "/s/x" });
      expect(store.outcome).toBeNull();
      st(5, "locked");
      expect(store.outcome).toBeNull();
    });
  }

  it("keeps an import's end, which lands the vault Locked", () => {
    st(1, "none");
    st(2, "unlocking");
    ev(3, "import", "recovery", { promptId: "rk-1", method: "recovery" });
    ev(4, "import", "done");
    st(5, "locked");
    expect(store.outcome).toEqual({ kind: "import", archives: 0 });
  });

  it("drops it with a status that carries the end and says Unlocked at once", () => {
    st(1, "none");
    m.handlers["vault.state"]({ data: { ...status(2, "unlocked"), ceremony: { seq: 2, kind: "create", step: "recovery", method: "", promptId: "", choose: false, error: "", archives: 0 } } });
    expect(store.outcome).toBeNull();
  });
});
