// An example tour on the driver (cdp.mjs): the lock stage, the Archives
// page and an archive's file list scrolled, each in light and dark and in
// the two contrast palettes Chromium can emulate (black and white); then the
// lock stage under each palette with the other Theme setting (Light under
// black, Dark under white), a pair the app really meets. It also checks the
// driver's two lessons on every run, and exits with 1 if either has come
// undone:
//
//   - the page lays SVG out on whole device pixels (Page.snapCheck: strokes
//     in boxes at fractional device positions stay two full columns), which
//     only the native scale gives; and the lock stage's 96 px mark (fork D's
//     drawing, Art.svelte) has its left vertical on whole device pixels.
//     That is measured against the colour the stroke is painted with: full
//     columns side by side and no partial one, and ink as wide as the
//     geometry gives, centred where it gives;
//   - the scrolled file list draws a scrollbar, which --hide-scrollbars
//     would take away, and it is the right one. In light and dark it is
//     the app's own (app.css, the scrollbars): a 12 px gutter with no
//     arrow at either end and nothing down its middle, and at rest a line
//     on whole device pixels at its right, as wide and as far in from the
//     edge as the thumb's borders give once Chromium floors them to device
//     pixels (3 px and 3 px in the design, 4 and 3 device px at 125 %);
//     the line does not grow under the pointer (ruled 2026-11-03 in the
//     real window; it darkens on the thumb instead). In a contrast palette it
//     is the system's, which app.css leaves to the theme: not the app's
//     12 px, an arrow at each end and a thumb between them (15 px, as
//     headless Edge's own bar measured before the app drew its own).
//
// In those four looks it also points at the Vault page's 'i' beside the
// password setting by a real mouse move, with no click, and exits with 1
// unless its flyout stands at full opacity once faded in, reads
// strings.ts passwordInfo and takes no pointer; 400 ms after the pointer
// has left it, is gone or stands at opacity 0, not open (no data-popover)
// and taking no pointer; and is gone from the document within 2 s (the
// 'i' on hover, ruled 2026-12-06). The leaving is polled, never raced
// against the flyout's own timer.
//
// Last, in light, it opens Create a vault from the first-run lock stage
// (the mock's vault state "none") and exits with 1 unless the password
// with every YubiKey starts ticked, is taken off by one press with nothing
// asked, the line under the tick reads strings.ts entangleHint and then
// entangleOff, and a second opening starts ticked again (the password on
// by default, ruled 2026-12-06); and unless, at the window's first size,
// the dialog with the YubiKey's card open does not scroll, ticked or not,
// and keeps at least FIT_SPARE px to spare ticked, its tick's label, the
// line under the tick and the Next line each stand on one line ticked,
// and the two password fields stand on two rows, each the card's full
// width, 12 apart, each with its eye inside its right end, both wholly
// above the fold (ruled 2026-12-10: the pair on two rows in the real
// window, which let the ticked dialog scroll by 51 px with the YubiKey's
// name field above the tick; then the name field left the cards, and the
// dialog fits again: "it may scroll; of course not scrolling is better").
// Opened once more, the pair opens masked with both eyes out of the Tab
// order, and a real press on the first row's eye shows that row alone
// (ruled 2026-12-10, the second hardware pass).
//
// Then, in light and in dark, the typing motion of a secret's field (ruled
// 2026-12-11; lib/secretMotion) in that pair's first field, by real keys:
// a held key and a held Backspace in a full field step the row, trace,
// and end at rest; the eye's turn keeps the caret, the selection and the
// scroll, the field a password field throughout, and a reset during it
// (the window left) is the last word; the selection is the app's own,
// hidden and shown; and a key's trace stands on its glyph within half a CSS
// px (the block's comment).
//
// Then, in light, a secret field stays a password field and takes no
// Chinese, Japanese or Korean text (ruled 2026-12-11): shown by its eye, the
// field is type=password and its layer draws its value; a refused paste and
// a refused inserted text change nothing and say strings.ts charsRefused on
// one line; given dir=rtl, the field stays left to right and its selection
// stands under the drawn row; a shown row that is not focused follows its
// field when the dialog's scroll bar arrives; the window left, the layer
// holds nothing in that same task; the lock screen's PIN says the refusal
// in its reserved line without growing it; and the management key, sent by
// Enter, leaves its layer empty in that same task. Throughout, a watch at
// every frame requires that a layer with text holds exactly its input's
// value (the security re-review, 2026-12-12).
//
// Then the owner's sequence (ruled 2026-12-10, the line after a creation):
// from the first run it creates a vault, closes the recovery key's screen,
// locks with Ctrl+L, and exits with 1 unless the lock screen at rest draws
// no bar at all; the mock sends a creation's end in the core's order.
//
// Usage, after npm run build in frontend/ (the mock serves frontend/dist):
//
//   node tools/uimock/shoot.mjs --out <dir> --profile <dir> --mock-port <port> --cdp-port <port>
//
// Pick ports and a profile no other session uses; the mock's default 8125 is
// refused. Optional: --scale 1.25, --size 1086x694, and --repo <root>, the
// repository's root, which a copy of this tour and cdp.mjs outside the
// repository must pass (the repository's own copy finds it). It writes,
// under <dir>: lock-, archives- and files-<look>.png for the looks light,
// dark, forced-black and forced-white, and lock-<look>.png for
// forced-black-light-setting and forced-white-dark-setting; vault-tip-<look>.png
// for the four looks, the 'i''s flyout shown; create-ticked-light.png and
// create-unticked-light.png, the password tick on and off;
// mark-zoom-<look>.png and scrollbar-zoom-<look>.png, enlarged so each
// device pixel shows; and tour.json, the measurements.
import { readFileSync, writeFileSync, mkdirSync } from "node:fs";
import path from "node:path";
import { launch, startMock, strokeProfile, sleep, REPO } from "./cdp.mjs";

function args() {
  const a = {};
  const v = process.argv.slice(2);
  for (let i = 0; i < v.length; i += 2) {
    if (!v[i].startsWith("--") || v[i + 1] === undefined) throw new Error(`bad argument ${v[i]}`);
    a[v[i].slice(2)] = v[i + 1];
  }
  for (const k of ["out", "profile", "mock-port", "cdp-port"]) if (!a[k]) throw new Error(`pass --${k}`);
  if (+a["mock-port"] === 8125) throw new Error("--mock-port 8125 is the mock's default, which a person's own session uses");
  if (!a.repo && !REPO) throw new Error("pass --repo <the repository's root>: this cdp.mjs is a copy outside the repository");
  return a;
}

const A = args();
const OUT = path.resolve(A.out);
const ROOT = A.repo ? path.resolve(A.repo) : REPO;
const SCALE = A.scale ? +A.scale : 1.25;
const [W, H] = (A.size || "1086x694").split("x").map(Number);
const now = Math.floor(Date.now() / 1000);
const ROW = `tbody tr[data-id="${"a1".repeat(16)}"]`; // Photos 2024 on the Archives page
const LIST = ".file-split .tablewrap"; // the archive's file list, beside the preview pane
// The Vault page's 'i' beside the password setting, its name and its
// paragraph as frontend/src/lib/strings.ts holds them, and what its flyout
// shows when it stands.
const STRINGS = readFileSync(path.join(ROOT, "frontend", "src", "lib", "strings.ts"), "utf8");
const copy = (key) => {
  const m = STRINGS.match(new RegExp(`^\\s*${key}: ("(?:[^"\\\\]|\\\\.)*"),\\r?$`, "m"));
  if (!m) throw new Error(`strings.ts holds no ${key}`);
  return JSON.parse(m[1]);
};
const TIP = { name: copy("passwordInfoName"), text: copy("passwordInfo") };
// The first unlock method's password tick, as strings.ts words it.
const PW = { createVault: copy("createVault"), entangleHint: copy("entangleHint"), entangleOff: copy("entangleOff"), createPrimary: copy("createPrimary") };
// A secret field's refusal line (ruled 2026-12-11; lib/secretChars).
const CHARS = copy("charsRefused");
// The least the ticked Create a vault keeps to spare at the window's first
// size, as this tour measured it once the name field left the cards
// (ruled 2026-12-10); from 2026-12-06 to the pair's two rows it was 16.
const FIT_SPARE = 16;
const TIP_B = `.itip-b[aria-label=${JSON.stringify(TIP.name)}]`;
const FLY = `(() => { const f = document.querySelector(".itip-fly"); if (!f) return null;
  const cs = getComputedStyle(f); return { text: f.textContent, opacity: +cs.opacity, pointer: cs.pointerEvents, popover: f.hasAttribute("data-popover") }; })()`;
// The lock stage's mark: fork D's 96 px folded sheet, Sheet(96) cropped to
// 96 x 72 (Art.svelte, held to internal/brand by art_test.go). It replaced
// the header's 20 px i-mark, which went with the brand row (2026-11-01).
const MARK = ".unlock .stage-mark .idart";
// How far the mark's drawn ink may stray from the geometry's width and
// centre, in device px: a quarter pixel, well over the rasteriser's own
// error (within 0.01 in every look here) and half the half pixel a box off
// the grid is out by.
const TOL = 0.25;
// The app's scrollbar (app.css, the scrollbars), in CSS px: the gutter, the
// thumb's right border and its left border. Chromium floors each border to
// whole device pixels, so the line's width in device px is the gutter's
// less the two floors: at 125 %, 15 less 8 and 3. The left border is 6.6,
// clear of a device pixel's edge at 125 % (8.25), so the floor here is not
// a matter of rounding.
const BAR = 12;
const THUMB = { right: 3, left: 6.6 };

// setting is the app's Theme setting under a palette (setForcedColors'
// theme): System for the first two forced looks, the other one for the
// last two, which shoot the lock stage only.
const LOOKS = [
  { name: "light", theme: "light", palette: null },
  { name: "dark", theme: "dark", palette: null },
  { name: "forced-black", theme: "dark", palette: "black" },
  { name: "forced-white", theme: "light", palette: "white" },
  { name: "forced-black-light-setting", theme: "light", palette: "black", setting: "light", lockOnly: true },
  { name: "forced-white-dark-setting", theme: "dark", palette: "white", setting: "dark", lockOnly: true },
];

const LOCKED = { state: "locked", locksAt: 0, absoluteAt: 0, idleEffectiveMinutes: 0, absoluteEffectiveMinutes: 0 };
const UNLOCKED = { state: "unlocked", locksAt: now + 3000, absoluteAt: now + 3 * 3600, idleEffectiveMinutes: 60, absoluteEffectiveMinutes: 180 };

// Photos 2024's root, lengthened so the list scrolls at 1086 x 694: the
// mock stages nine rows, which fit. Two folders and 36 photos; the ids are
// 32 hex digits, as the core's are.
function longList() {
  const root = "0".repeat(32);
  const rows = [
    { id: "f0".repeat(16), parentId: root, isDir: true, name: "2024", size: 0, storage: "", savedPercent: 0, modifiedAt: now - 900000 },
    { id: "fa".repeat(16), parentId: root, isDir: true, name: "Empty folder", size: 0, storage: "", savedPercent: 0, modifiedAt: now - 30000 },
  ];
  for (let i = 1; i <= 36; i++) {
    rows.push({ id: (0xa000 + i).toString(16).padStart(32, "c"), parentId: root, isDir: false, name: `IMG_${7200 + i}.HEIC`,
      size: 3_500_000 + i * 83_000, storage: "raw", savedPercent: 0, modifiedAt: now - 90000 + i * 60 });
  }
  return rows;
}

// The pointer parked in the window's bottom-right corner, so no hover
// colours a row or wakes a scrollbar in the shot.
const park = (p) => p.mouse(W - 2, H - 2);

// The scrollbar in the pixels: a column down the middle of the bar's
// gutter, and the runs in it that differ from the track. A run that lies
// wholly within a bar's width of the gutter's top or bottom is an arrow
// button's glyph; the others are the thumb, so a bar that draws its arrows
// and no thumb is caught.
function barPixels(img, list, bar, dpr) {
  const right = Math.round((list.css.x + list.css.width) * dpr);
  const x = right - Math.max(1, Math.round((bar * dpr) / 2)) - 1;
  const y0 = Math.ceil(list.css.y * dpr), y1 = Math.floor((list.css.y + list.css.height) * dpr);
  const counts = new Map();
  const col = [];
  for (let y = y0; y < y1; y++) {
    const c = img.at(x, y).slice(0, 3);
    col.push(c);
    const k = c.join(",");
    counts.set(k, (counts.get(k) || 0) + 1);
  }
  const track = [...counts.entries()].sort((a, b) => b[1] - a[1])[0][0].split(",").map(Number);
  const ends = Math.ceil(bar * dpr);
  const arrows = [], thumbs = [];
  let start = -1;
  col.forEach((c, i) => {
    const off = Math.abs(c[0] - track[0]) + Math.abs(c[1] - track[1]) + Math.abs(c[2] - track[2]) > 24;
    if (off && start < 0) start = i;
    if ((!off || i === col.length - 1) && start >= 0) {
      const end = off ? i + 1 : i;
      if (end - start >= 6) {
        const run = { top: y0 + start, height: end - start, rgb: col[start + ((end - start) >> 1)] };
        (run.top + run.height <= y0 + ends || run.top >= y1 - ends ? arrows : thumbs).push(run);
      }
      start = -1;
    }
  });
  return { x, track, arrows, thumbs };
}

// The app's line in the pixels: the rows where the gutter holds anything
// but its own ground (its first column, row by row), and across the middle
// half of their longest run the columns read against the thumb's colour,
// token ([r, g, b, a], --ctl-strong) laid over that ground (strokeProfile).
// A line on whole device pixels is full columns side by side and no
// partial one; its width and its gap to the gutter's right edge are held
// to the borders' floors. right is the list's right border in CSS px.
function linePixels(img, list, bar, right, dpr, token, left) {
  const gx1 = Math.round((list.css.x + list.css.width - right) * dpr);
  const gx0 = Math.round((list.css.x + list.css.width - right - bar) * dpr);
  const y0 = Math.ceil(list.css.y * dpr), y1 = Math.floor((list.css.y + list.css.height) * dpr);
  const off = (a, b) => Math.abs(a[0] - b[0]) + Math.abs(a[1] - b[1]) + Math.abs(a[2] - b[2]);
  let best = [0, 0], start = -1;
  for (let y = y0; y <= y1; y++) {
    let ink = false;
    if (y < y1) {
      const g = img.at(gx0, y);
      for (let x = gx0 + 1; x < gx1 && !ink; x++) ink = off(img.at(x, y), g) > 24;
    }
    if (ink && start < 0) start = y;
    if (!ink && start >= 0) {
      if (y - start > best[1] - best[0]) best = [start, y];
      start = -1;
    }
  }
  const floor = (v) => Math.floor(v * dpr + 1e-6);
  const expected = { width: gx1 - gx0 - floor(left) - floor(THUMB.right), right: floor(THUMB.right) };
  if (best[1] - best[0] < 8) return { gutter: [gx0, gx1], expected, found: false };
  const len = best[1] - best[0];
  const ya = best[0] + Math.floor(len / 4), yb = best[0] + Math.ceil((3 * len) / 4);
  const ground = [0, 1, 2].map((i) => {
    let t = 0;
    for (let y = ya; y < yb; y++) t += img.at(gx0, y)[i];
    return t / (yb - ya);
  });
  const ink = [0, 1, 2].map((i) => Math.round(token[i] * token[3] + ground[i] * (1 - token[3])));
  const prof = strokeProfile(img, { x0: gx0, x1: gx1, y0: ya, y1: yb, ink });
  const gap = prof.centre === null ? null : +(gx1 - (prof.centre + prof.sum / 2)).toFixed(3);
  return { gutter: [gx0, gx1], expected, found: true, rows: [best[0], best[1]], ink, full: prof.full, partial: prof.partial,
    sum: prof.sum, centre: prof.centre, gap, whole: prof.whole };
}

// Whether a line read by linePixels is the one the borders give.
function lineProblems(name, l) {
  if (!l.found) return [`${name}: no line found in the bar's gutter`];
  const out = [];
  if (l.whole !== true) out.push(`${name}: the bar's line is not on whole device pixels: full ${l.full.join(" ") || "none"}, partial ${l.partial.join(" ") || "none"}`);
  if (Math.abs(l.sum - l.expected.width) > TOL) out.push(`${name}: the bar's line is ${l.sum} device px wide, not ${l.expected.width}`);
  if (l.gap === null || Math.abs(l.gap - l.expected.right) > TOL) out.push(`${name}: the bar's line stands ${l.gap} device px in from the gutter's edge, not ${l.expected.right}`);
  return out;
}

const mock = await startMock({ port: +A["mock-port"], root: ROOT });
let p;
const tour = { size: [W, H], scale: SCALE, looks: {}, mockRetries: [] };
// The mock's own posts (state, preview), tried up to three times when the
// connection itself fails: under load one post failed so in 10 runs
// (2026-12-06, "fetch failed" while staging a look; server.py listens
// with socketserver's default queue of 5). A post sets state and is safe
// to repeat; every retry is kept in tour.json.
const post = mock.post.bind(mock);
mock.post = async (route, body) => {
  for (let i = 0; ; i++) {
    try {
      return await post(route, body);
    } catch (e) {
      if (i >= 2 || !/fetch failed/.test(String(e))) throw e;
      tour.mockRetries.push({ route, cause: String((e.cause && (e.cause.code || e.cause.message)) || e.cause || e) });
      await sleep(250);
    }
  }
};
const problems = [];
try {
  p = await launch({ port: +A["cdp-port"], profile: A.profile, scale: SCALE, width: W, height: H });
  mkdirSync(OUT, { recursive: true });
  tour.edge = p.version;
  tour.dpr = await p.ev("devicePixelRatio");
  await mock.state({ records: longList() });
  for (const look of LOOKS) {
    const r = {};
    tour.looks[look.name] = r;
    await p.setTheme(look.theme);
    await p.setForcedColors(look.palette, { theme: look.setting || "system" });

    // The lock stage, the vault locked and nothing left open.
    await mock.state({ vault: LOCKED, openNames: [] });
    await p.goto(mock.url, { waitFor: ".unlock" });
    await park(p);
    await sleep(300);
    r.systemColors = await p.systemColors();
    r.root = await p.ev(`({ dataTheme: document.documentElement.dataset.theme || null,
      prefersDark: matchMedia("(prefers-color-scheme: dark)").matches })`);
    await p.screenshot(path.join(OUT, `lock-${look.name}.png`));
    const mark = await p.measure(MARK);
    const img = await p.pixels();
    r.capture = [img.w, img.h];
    // The mark's left side is in the .art-line path, stroked with
    // var(--accent) (app.css, the identity drawings), and in a contrast
    // theme with CanvasText (the forced-colours block); its colour is
    // resolved in the drawing's own context. The side runs at x 17.6 of the
    // box's 96 units, from y 18.449 to 53.551 of its 72, 1.6 units wide.
    // Rows at 26-50 units miss the diagonal and the lowest edges, and
    // columns 0-24 units hold the ground on the left and the wash on the
    // right, short of the lines of writing at 25.6. A box that layout puts
    // at a half device pixel (a window an odd number of device pixels
    // narrower than this one) still paints on whole ones, half a pixel to
    // the right, so the box's origin is read rounded.
    const ink = await p.resolveColor(MARK, look.palette ? "CanvasText" : "var(--accent)");
    const u = mark.device.width / 96;
    const x0 = Math.round(mark.device.x), y0 = Math.round(mark.device.y);
    const expected = { centre: +(x0 + 17.6 * u).toFixed(3), width: +(1.6 * u).toFixed(3) };
    r.mark = { box: mark, ink, expected };
    if (!ink || ink[3] !== 1) {
      problems.push(`${look.name}: the mark's stroke colour is not an opaque colour (${JSON.stringify(ink)}), so its columns cannot be scored`);
    } else {
      const s = strokeProfile(img, { x0, x1: x0 + Math.ceil(24 * u), y0: y0 + Math.ceil(26 * u), y1: y0 + Math.floor(50 * u), ink });
      r.mark.stroke = s;
      if (s.whole !== true) problems.push(`${look.name}: the mark's left side is not on whole device pixels: full ${s.full.join(" ") || "none"}, partial ${s.partial.join(" ") || "none"}`);
      if (Math.abs(s.sum - expected.width) > TOL) problems.push(`${look.name}: the mark's left side draws ${s.sum} device px of ink, not ${expected.width}`);
      if (s.centre === null || Math.abs(s.centre - expected.centre) > TOL) problems.push(`${look.name}: the mark's left side is centred at ${s.centre}, not ${expected.centre}`);
    }
    await p.screenshot(path.join(OUT, `mark-zoom-${look.name}.png`), MARK, { pad: 2, zoom: 6 });
    r.snap = await p.snapCheck();
    if (r.snap.whole === false) problems.push(`${look.name}: SVG boxes do not land on whole device pixels: ${JSON.stringify(r.snap.boxes)}`);

    if (look.lockOnly) continue;

    // The Archives page.
    await mock.state({ vault: UNLOCKED });
    await p.goto(mock.url, { waitFor: ROW });
    await park(p);
    await sleep(300);
    await p.screenshot(path.join(OUT, `archives-${look.name}.png`));

    // Photos 2024 opened by a double-click on its row, its list scrolled
    // by the wheel.
    const row = await p.measure(ROW);
    await p.dblclick(row.css.x + 140, row.css.y + row.css.height / 2);
    await p.waitFor(LIST);
    await sleep(700);
    const list = await p.measure(LIST);
    await p.wheel(list.css.x + list.css.width / 2, list.css.y + list.css.height / 2, 360);
    await sleep(900);
    await park(p);
    await sleep(400);
    const m = await p.scrollMetrics(LIST);
    await p.screenshot(path.join(OUT, `files-${look.name}.png`));
    const bar = Math.round(m.bar);
    r.list = { box: list, metrics: m, bar };
    const zoom = { x: list.css.x + list.css.width - bar - 6, y: list.css.y, width: bar + 6, height: list.css.height };
    if (bar <= 0) {
      problems.push(`${look.name}: the file list draws no scrollbar (bar ${m.bar})`);
    } else {
      const img = await p.pixels();
      r.list.pixels = barPixels(img, list, bar, tour.dpr);
      await p.screenshot(path.join(OUT, `scrollbar-zoom-${look.name}.png`), zoom, { zoom: 3 });
      const px = r.list.pixels;
      if (look.palette) {
        // The system's bar, which app.css leaves to a contrast theme.
        if (bar === BAR) problems.push(`${look.name}: the file list wears the app's ${BAR} px bar under a contrast palette, where the system's belongs`);
        if (px.arrows.length !== 2) problems.push(`${look.name}: the system's bar shows ${px.arrows.length} arrow runs, not one at each end`);
        if (!px.thumbs.length) problems.push(`${look.name}: no thumb found in the system bar's pixels`);
      } else {
        // The app's bar.
        if (bar !== BAR) problems.push(`${look.name}: the file list's bar is ${bar} px, not the app's ${BAR} (the system's is 15, with arrows)`);
        if (px.arrows.length || px.thumbs.length) problems.push(`${look.name}: the gutter's middle column holds runs (arrows ${px.arrows.length}, others ${px.thumbs.length}), where the app's bar draws nothing at rest`);
        const right = await p.ev(`parseFloat(getComputedStyle(document.querySelector(${JSON.stringify(LIST)})).borderRightWidth)`);
        const token = await p.resolveColor(LIST, "var(--ctl-strong)", "color");
        r.list.line = linePixels(img, list, bar, right, tour.dpr, token, THUMB.left);
        problems.push(...lineProblems(look.name, r.list.line));
      }
    }
    if (m.scrollTop <= 0) problems.push(`${look.name}: the wheel did not scroll the list`);

    // The Vault page's 'i' beside the password setting, shown by pointing
    // at it and gone when the pointer leaves (ruled 2026-12-06, in the real
    // window): a real mouse move, no click, then the fade's end. The Vault
    // is the rail's second page; the open archive's own row stands between.
    await park(p);
    await p.ev(`[...document.querySelectorAll(".rail-item:not(.rail-child)")].filter((b) => b.offsetParent)[1].click()`);
    await p.waitFor(TIP_B);
    await p.ev(`document.querySelector(${JSON.stringify(TIP_B)}).scrollIntoView({ block: "center" })`);
    await sleep(300);
    await p.hover(TIP_B, { steps: 3 });
    await sleep(400);
    const tip = await p.ev(FLY);
    r.tip = { shown: tip };
    await p.screenshot(path.join(OUT, `vault-tip-${look.name}.png`));
    if (!tip) problems.push(`${look.name}: pointing at the Vault page's 'i' showed no flyout`);
    else {
      if (tip.text !== TIP.text) problems.push(`${look.name}: the 'i''s flyout reads ${JSON.stringify(tip.text)}, not strings.ts passwordInfo`);
      if (tip.opacity !== 1) problems.push(`${look.name}: the 'i''s flyout stands at opacity ${tip.opacity} once faded in, not 1`);
      if (tip.pointer !== "none") problems.push(`${look.name}: the 'i''s flyout takes the pointer (pointer-events ${tip.pointer})`);
    }
    // The pointer leaves: 400 ms on, the flyout is gone or stands at
    // opacity 0, not open and taking no pointer (the layer's promise);
    // then it is polled until it has left the document, within 2 s.
    await park(p);
    const leftAt = Date.now();
    await sleep(400);
    r.tip.left = await p.ev(FLY);
    const l = r.tip.left;
    if (l && (l.opacity !== 0 || l.popover || l.pointer !== "none")) problems.push(`${look.name}: 400 ms after the pointer left the 'i', its flyout still stands (opacity ${l.opacity}, ${l.popover ? "open" : "not open"}, pointer-events ${l.pointer})`);
    let still = l;
    while (still && Date.now() - leftAt < 2000) {
      await sleep(50);
      still = await p.ev(FLY);
    }
    r.tip.goneMs = still ? null : Date.now() - leftAt;
    if (still) problems.push(`${look.name}: the 'i''s flyout is still in the document 2 s after the pointer left it`);
  }

  // The password with every YubiKey, on by default (ruled 2026-12-06):
  // Create a vault opens with the tick ticked, the line under it the
  // vault's reach once the YubiKey's card is chosen; one real press takes
  // it off, with nothing asked, and the line under it then says what is
  // given up; Escape and a second opening start ticked again. Once, in
  // light, after the looks, because the first-run state it stages stays in
  // the mock; the cards are the same in every look, and the vitest suites
  // pin each dialog.
  {
    await p.setTheme("light");
    await p.setForcedColors(null, { theme: "system" });
    const TICK = ".dialog .tick input[type=checkbox]";
    const pw = async () => p.ev(`(() => { const b = document.querySelector(${JSON.stringify(TICK)}); if (!b) return null;
      const d = document.getElementById(b.getAttribute("aria-describedby") || "");
      return { checked: b.checked, line: d ? d.textContent : null, asked: document.querySelectorAll(".dialog").length > 1 }; })()`);
    // The fit at the window's first size (ruled 2026-12-06): the dialog
    // body's height against the most the dialog may take, and the lines
    // counted by where their words stand.
    const fit = async () => p.ev(`(() => {
      const body = document.querySelector(".dialog-body"); const dlg = body && body.closest(".dialog");
      if (!body || !dlg) return null;
      const lines = (el) => { if (!el) return null; const mids = new Set(); const w = document.createTreeWalker(el, NodeFilter.SHOW_TEXT);
        for (let n = w.nextNode(); n; n = w.nextNode()) { if (!n.textContent.trim()) continue; const g = document.createRange(); g.selectNodeContents(n);
          for (const q of g.getClientRects()) if (q.width > 0.5) mids.add(Math.round((q.top + q.bottom) / 2)); }
        return mids.size; };
      const room = parseFloat(getComputedStyle(dlg).maxHeight) - (dlg.getBoundingClientRect().height - body.clientHeight);
      const tops = (sel) => [...document.querySelectorAll(sel)].map((e) => Math.round(e.getBoundingClientRect().top));
      const fold = body.getBoundingClientRect().top + body.clientHeight;
      const ins = [...document.querySelectorAll(".dialog .pair input")].map((e) => e.getBoundingClientRect());
      const blocks = [...document.querySelectorAll(".dialog .pair > .field")].map((e) => e.getBoundingClientRect());
      const card = document.querySelector(".dialog .mcard.open .mbody");
      const cw = card ? card.getBoundingClientRect().width - parseFloat(getComputedStyle(card).paddingLeft) - parseFloat(getComputedStyle(card).paddingRight) : 0;
      const eyes = [...document.querySelectorAll(".dialog .pair .peek")].map((e, i) => { const r = e.getBoundingClientRect(), q = ins[i]; return q ? { w: r.width, h: r.height, right: Math.round((q.right - r.right) * 100) / 100, top: Math.round((r.top - q.top) * 100) / 100 } : null; });
      // A field in the open card besides the tick and the pair: the name
      // field the cards no longer draw (ruled 2026-12-10).
      const named = card ? [...card.querySelectorAll("input")].filter((i) => i.type !== "checkbox" && !i.closest(".pair")).length : -1;
      return { sh: body.scrollHeight, ch: body.clientHeight, spare: Math.floor(room - body.scrollHeight), named,
        tick: lines(document.querySelector(".dialog .tick label")), hint: lines(document.querySelector(".dialog .tickhint")),
        next: lines(document.querySelector(".dialog .next")),
        stacked: ins.length === 2 && blocks.length === 2 ? { rows: ins[1].top >= ins[0].bottom, left: Math.abs(ins[0].left - ins[1].left) < 0.5, width: ins.map((r) => Math.round(r.width * 100) / 100), card: Math.round(cw * 100) / 100,
          apart: Math.round((blocks[1].top - blocks[0].bottom) * 100) / 100, inView: ins.every((r) => r.bottom <= fold + 0.5), eyes } : null };
    })()`);
    const openCreate = async () => {
      // A dialog closed by Escape leaves the document once its fade ends;
      // until then the tick read here would be the closing dialog's.
      for (let i = 0; i < 60 && (await p.ev(`!!document.querySelector(".dialog")`)); i++) await sleep(50);
      await p.ev(`[...document.querySelectorAll("button")].find((b) => b.textContent.trim() === ${JSON.stringify(PW.createVault)}).click()`);
      await p.waitFor(TICK);
      await sleep(400);
    };
    const r = (tour.password = {});
    // First run, no vault yet: the lock stage's own Create a vault.
    await mock.state({ vault: { state: "none" } });
    await p.goto(mock.url, { waitFor: "button.btn.accent.wide" });
    await sleep(300);
    await openCreate();
    // No card is chosen as the dialog opens; the YubiKey's card, chosen
    // by a real press on its head, shows the tick.
    const head = await p.measure(".dialog .mcard:first-child .mhead");
    await p.click(head.css.x + 24, head.css.y + head.css.height / 2);
    await sleep(600);
    r.opened = await pw();
    r.fitTicked = await fit();
    await p.screenshot(path.join(OUT, `create-ticked-light.png`));
    const box = await p.measure(TICK);
    await p.click(box.css.x + box.css.width / 2, box.css.y + box.css.height / 2);
    await sleep(400);
    r.unticked = await pw();
    r.fitUnticked = await fit();
    await p.screenshot(path.join(OUT, `create-unticked-light.png`));
    await p.key("Escape", "Escape", 27);
    await sleep(400);
    await openCreate();
    r.reopened = await pw();
    await p.key("Escape", "Escape", 27);
    await sleep(400);
    const o = r.opened, u = r.unticked, a = r.reopened;
    if (!o || !o.checked) problems.push(`create: Create a vault opened with the password tick off (${JSON.stringify(o)})`);
    else if (o.line !== PW.entangleHint) problems.push(`create: the ticked line reads ${JSON.stringify(o.line)}, not strings.ts entangleHint`);
    if (!u || u.checked) problems.push(`create: one press did not take the password tick off (${JSON.stringify(u)})`);
    else {
      if (u.line !== PW.entangleOff) problems.push(`create: the unticked line reads ${JSON.stringify(u.line)}, not strings.ts entangleOff`);
      if (u.asked) problems.push(`create: taking the password tick off asked something`);
    }
    if (!a || !a.checked) problems.push(`create: Create a vault opened a second time with the password tick off (${JSON.stringify(a)})`);
    const ft = r.fitTicked, fu = r.fitUnticked;
    if (!ft) problems.push("create: the ticked dialog could not be measured");
    else {
      // Ticked, the dialog fits the first size again, with the spare this
      // tour measured once the name field left the cards (ruled
      // 2026-12-10); both fields stand in view as it opens, on two rows.
      if (ft.sh > ft.ch) problems.push(`create: the ticked dialog scrolls (${ft.sh} in ${ft.ch})`);
      if (ft.spare < FIT_SPARE) problems.push(`create: the ticked dialog keeps ${ft.spare} px to spare, not ${FIT_SPARE}`);
      if (ft.named !== 0) problems.push(`create: the YubiKey's open card draws ${ft.named} field(s) besides the tick and the pair`);
      for (const k of ["tick", "hint", "next"]) if (ft[k] !== 1) problems.push(`create: the ${k === "tick" ? "tick's label" : k === "hint" ? "line under the tick" : "Next line"} takes ${ft[k]} lines, not 1`);
      const st = ft.stacked;
      if (!st) problems.push("create: the two password fields could not be measured");
      else {
        if (!st.rows || !st.left) problems.push(`create: the two password fields do not stand on two rows (${JSON.stringify(st)})`);
        if (st.width.some((w) => Math.abs(w - st.card) > 0.5)) problems.push(`create: a password field is not the card's full width (${st.width.join(", ")} in ${st.card})`);
        if (Math.abs(st.apart - 12) > 0.5) problems.push(`create: the two password fields stand ${st.apart} px apart, not 12`);
        if (!st.inView) problems.push(`create: a password field stands below the fold as the ticked dialog opens (${ft.sh} in ${ft.ch})`);
        if (st.eyes.length !== 2 || st.eyes.some((e) => !e || e.w !== 24 || e.h !== 24 || e.right !== 4 || e.top !== 4)) problems.push(`create: the eyes are not 24 x 24, 4 px inside each field's right end (${JSON.stringify(st.eyes)})`);
      }
    }
    if (!fu) problems.push("create: the unticked dialog could not be measured");
    else {
      if (fu.sh > fu.ch) problems.push(`create: the dialog scrolls with the tick off (${fu.sh} in ${fu.ch})`);
      if (fu.hint !== 1) problems.push(`create: the unticked line takes ${fu.hint} lines, not 1`);
    }
    // Each eye turns its own row and takes no Tab stop (ruled 2026-12-10,
    // the second hardware pass: one state for the pair, and the eye a Tab
    // stop after its field, until then). Pressed by a real mouse on the
    // first row's eye: that row shows, the second stays masked, the focus
    // stays where it was; both eyes carry tabindex -1.
    await openCreate();
    const h2 = await p.measure(".dialog .mcard:first-child .mhead");
    await p.click(h2.css.x + 24, h2.css.y + h2.css.height / 2);
    await sleep(600);
    const rows = async () => p.ev(`[...document.querySelectorAll(".dialog .pair input")].map((i) => i.type + (i.hasAttribute("data-shown") ? "+shown" : "") + "/" + (i.parentElement.querySelector(".peek") || {}).getAttribute?.("aria-pressed") + "/" + (i.parentElement.querySelector(".peek") || {}).getAttribute?.("tabindex"))`);
    r.eyesAtRest = await rows();
    const e1 = await p.measure(".dialog .pair .field:first-child .peek");
    await p.click(e1.css.x + e1.css.width / 2, e1.css.y + e1.css.height / 2);
    await sleep(300);
    r.eyesAfterFirst = await rows();
    await p.screenshot(path.join(OUT, `create-eye-first-row-light.png`));
    if (JSON.stringify(r.eyesAtRest) !== JSON.stringify(["password/false/-1", "password/false/-1"])) problems.push(`create: the pair does not open masked with both eyes out of the Tab order (${JSON.stringify(r.eyesAtRest)})`);
    // Shown, the row is still a password field, drawn over (ruled
    // 2026-12-11; it turned to type=text until then).
    if (JSON.stringify(r.eyesAfterFirst) !== JSON.stringify(["password+shown/true/-1", "password/false/-1"])) problems.push(`create: the first row's eye did not turn its own row alone (${JSON.stringify(r.eyesAfterFirst)})`);
    await p.key("Escape", "Escape", 27);
    await sleep(400);
  }

  // The typing motion of a secret's field (ruled 2026-12-11: design C of
  // the study, "step and trace", at its plain strength; lib/secretMotion),
  // in light and in dark, in the first field of Create a vault's pair,
  // which has an eye and so both states. With real keys it fills the field
  // past its width, then holds a key and then Backspace at 30 a second,
  // and exits with 1 unless each ends at rest — the caret at the end, the
  // browser's own scroll, no padding held, no trace, the ink the field's
  // own — and unless each stepped the row (a frame between two advances)
  // and drew its trace, and the Backspace held the row by the padding's
  // allowance. Then, a selection of four in the full field, the eye turned
  // by Alt+F8 and back must keep the caret, the selection with its
  // direction and the scroll (they jumped until then), and the layer must
  // draw nothing while text is selected; the eye pressed and the window
  // left before the turn's midpoint must leave the row hidden, its eye
  // unpressed. The selection is the app's own
  // in both states (app.css ::selection, ruled 2026-10-17: the accent's
  // line under the ink, never the browser's blue): its computed colours,
  // and the colour most of a field wholly selected shows. Last, a key at
  // the end in each state: the trace's cell must stand centred on the new
  // glyph's ink within half a CSS px, the row at rest.
  {
    const F = ".dialog .pair .field:nth-child(1) input";
    const S = JSON.stringify(F);
    const r = (tour.typing = {});
    // A balloon some antivirus draws over a password field in a page served
    // over http is not the app's, and can take a click: it goes first.
    const unballoon = () => p.ev(`document.querySelectorAll("[class*=KlBalloon]").forEach((n) => n.remove())`);
    const st = () => p.ev(`(() => { const e = document.querySelector(${S}); const fx = e.parentElement.querySelector(".secret-fx"); const tr = fx.querySelector(".trace"), ed = fx.querySelector(".edge");
      return { type: e.type, shown: e.hasAttribute("data-shown"), drawn: e.nextElementSibling.textContent.length, n: e.value.length, sl: e.scrollLeft, max: e.scrollWidth - e.clientWidth, ss: e.selectionStart, se: e.selectionEnd, dir: e.selectionDirection,
        pad: e.style.paddingRight, color: e.style.color, trace: +(tr.style.opacity || 0), edge: +(ed.style.opacity || 0), focus: document.activeElement === e }; })()`);
    const REC = `(() => { const e = document.querySelector(${S}); const tr = e.parentElement.querySelector(".secret-fx .trace"); window.__typing = { rec: [], on: true };
      const f = () => { if (!__typing.on) return; __typing.rec.push({ sl: e.scrollLeft, o: +(tr.style.opacity || 0), pad: e.style.paddingRight }); requestAnimationFrame(f); }; requestAnimationFrame(f); return true; })()`;
    const STOP = `(() => { __typing.on = false; return __typing.rec; })()`;
    const alt = async () => {
      await p.send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: "F8", code: "F8", windowsVirtualKeyCode: 119, modifiers: 1 });
      await p.send("Input.dispatchKeyEvent", { type: "keyUp", key: "F8", code: "F8", windowsVirtualKeyCode: 119, modifiers: 1 });
    };
    const rgb = (c) => (c ? `rgb(${c[0]}, ${c[1]}, ${c[2]})` : null);
    // The field's state polled until want holds or ms pass: headless Edge
    // now and then gives no frame for some 400 ms, the app's own and the
    // motion's alike (measured 2026-12-11, at HEAD too), and the motion is
    // timed by the clock, so it ends on the next frame. How long it took
    // is kept beside the state.
    const until = async (want, ms = 1500) => {
      const t0 = Date.now();
      let s = await st();
      while (!want(s) && Date.now() - t0 < ms) { await sleep(25); s = await st(); }
      return { ...s, waited: Date.now() - t0 };
    };
    const still = (s) => !s.pad && s.trace === 0 && !s.color;
    for (const theme of ["light", "dark"]) {
      const t = (r[theme] = {});
      const fail = (s) => problems.push(`typing ${theme}: ${s}`);
      await p.setTheme(theme);
      await p.setForcedColors(null, { theme: "system" });
      await mock.state({ vault: { state: "none" } });
      await p.goto(mock.url, { waitFor: "button.btn.accent.wide" });
      await sleep(300);
      await p.ev(`[...document.querySelectorAll("button")].find((b) => b.textContent.trim() === ${JSON.stringify(PW.createVault)}).click()`);
      await p.waitFor(".dialog .mcard");
      await sleep(400);
      const hd = await p.measure(".dialog .mcard:first-child .mhead");
      await p.click(hd.css.x + 24, hd.css.y + hd.css.height / 2);
      await sleep(600);
      await unballoon();
      const f = await p.measure(F);
      await p.click(f.css.x + 12, f.css.y + f.css.height / 2);
      await sleep(100);
      const adv = await p.ev(`(() => { const s = getComputedStyle(document.querySelector(${S})); const c = document.createElement("canvas").getContext("2d"); c.font = s.font; c.letterSpacing = s.letterSpacing; return c.measureText("0").width; })()`);
      for (const ch of "abcdefghijklmnopqrstuvwxyz0123456789abcd") await p.press(ch);
      await sleep(400);
      t.full = await st();
      if (!(t.full.n === 40 && t.full.max > 0)) fail(`40 keys did not fill the field past its width (${JSON.stringify(t.full)})`);
      // A held key, then a held Backspace, every frame's scroll and trace.
      const held = async (key, n) => {
        await p.ev(REC);
        await p.hold(key, n);
        const rest = await until((s) => still(s) && Math.abs(s.sl - s.max) <= 1 && s.ss === s.n);
        const rec = await p.ev(STOP);
        let partial = 0, traced = 0, padded = 0;
        for (let i = 1; i < rec.length; i++) {
          const d = Math.abs(rec[i].sl - rec[i - 1].sl);
          if (d > 0.5 && d < adv - 0.5) partial++;
          if (rec[i].o > 0) traced++;
          if (rec[i].pad) padded++;
        }
        return { frames: rec.length, partial, traced, padded, rest };
      };
      t.heldKey = await held("o", 30);
      t.heldBackspace = await held("Backspace", 20);
      for (const [name, h] of [["a held key", t.heldKey], ["a held Backspace", t.heldBackspace]]) {
        const z = h.rest;
        if (Math.abs(z.sl - z.max) > 1 || z.ss !== z.n || z.pad || z.trace !== 0 || z.color) fail(`${name} in a full field did not end at rest (${JSON.stringify(z)})`);
        if (!h.partial) fail(`${name} in a full field never stepped the row: no frame stood between two advances (${JSON.stringify(h)})`);
        if (!h.traced) fail(`${name} drew no trace`);
      }
      if (!t.heldBackspace.padded) fail(`a held Backspace at the end of a full field never held the row by the padding's allowance`);
      // The eye's turn keeps the caret, the selection and the scroll.
      for (let i = 0; i < 10; i++) await p.press("ArrowLeft");
      for (let i = 0; i < 4; i++) await p.press("ArrowLeft", { modifiers: 8 });
      await sleep(300);
      t.eye = [];
      for (const want of [true, false]) {
        const before = await st();
        await alt();
        const after = await until((s) => s.shown === want && still(s));
        t.eye.push({ before, after });
        const moved = ["ss", "se", "dir", "focus"].filter((k) => after[k] !== before[k]);
        if (Math.abs(after.sl - before.sl) > 0.5) moved.push("sl");
        // A secret field stays a password field (ruled 2026-12-11): the
        // shown row is drawn over its bullets, the type never turns.
        if (after.type !== "password" || before.type !== "password") fail(`the eye's turn left type=password (${JSON.stringify({ before, after })})`);
        if (after.shown !== want || moved.length || after.color) fail(`the eye's turn to ${want ? "shown" : "hidden"} did not keep ${moved.join(", ") || "its state"} (${JSON.stringify({ before, after })})`);
        if (want ? after.drawn !== after.n : after.drawn !== 0) fail(`the eye's turn to ${want ? "shown" : "hidden"} left ${after.drawn} characters drawn for ${after.n}`);
        if (after.ss === after.se || after.trace !== 0 || after.edge !== 0) fail(`the layer draws over a selection, or the selection was lost (${JSON.stringify(after)})`);
      }
      // A reset during the turn is the last word (found in the typing
      // motion's review, 2026-12-11): the press tells the form at once, and
      // the window left before the turn's midpoint hides the row, which
      // the midpoint must not overturn. The eye's state is read in the
      // same call that leaves the window, before the midpoint.
      // A try whose blur came only after the midpoint (a headless stall)
      // proves nothing and is made again, three times at most.
      t.resetInTurn = [];
      for (let i = 0; i < 3; i++) {
        await alt();
        // The turn to shown runs while the drawn row is below its full ink.
        const pressed = await p.ev(`(() => { const e = document.querySelector(${S}); const b = e.parentElement.querySelector(".peek").getAttribute("aria-pressed"); const turning = e.nextElementSibling.style.opacity !== ""; window.dispatchEvent(new Event("blur")); return { pressed: b, type: e.type, turning }; })()`);
        await sleep(400);
        const after = await until((s) => still(s));
        const eye = await p.ev(`document.querySelector(${S}).parentElement.querySelector(".peek").getAttribute("aria-pressed")`);
        t.resetInTurn.push({ pressed, after: { type: after.type, shown: after.shown, drawn: after.drawn, eye } });
        if (pressed.pressed !== "true") fail(`the eye's press did not reach its row at once (${JSON.stringify(pressed)})`);
        if (after.type !== "password" || after.shown || after.drawn || eye !== "false") fail(`a reset during the eye's turn was overturned: the field ends ${JSON.stringify(after)} with the eye ${eye}`);
        if (pressed.pressed !== "true" || pressed.turning || after.shown) break;
      }
      if (!t.resetInTurn.some((x) => x.pressed.turning)) fail(`the reset never came while the eye's turn ran (${JSON.stringify(t.resetInTurn)})`);
      // The selection's colours, hidden and shown: the app's own.
      // Resolved in the field's own block (an input holds no child to
      // resolve them in).
      const FIELD = ".dialog .pair .field:nth-child(1)";
      const line = await p.resolveColor(FIELD, "var(--accent-line)", "color");
      const ink = await p.resolveColor(FIELD, "var(--ink)", "color");
      await p.send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 2, commands: ["selectAll"] });
      await p.send("Input.dispatchKeyEvent", { type: "keyUp", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 2 });
      await sleep(300);
      t.selection = [];
      for (const want of [false, true]) {
        if ((await st()).shown !== want) { await alt(); await until((z) => z.shown === want && still(z)); }
        const s = await p.ev(`(() => { const e = document.querySelector(${S}); const c = getComputedStyle(e, "::selection"), b = getComputedStyle(e);
          return { type: e.type, shown: e.hasAttribute("data-shown"), layer: getComputedStyle(e.nextElementSibling).color, bg: c.backgroundColor, color: c.color, all: e.selectionStart === 0 && e.selectionEnd === e.value.length,
            left: parseFloat(b.borderLeftWidth) + parseFloat(b.paddingLeft), right: parseFloat(b.borderRightWidth) + parseFloat(b.paddingRight) }; })()`);
        // The colour most of the selected content box shows, its middle rows.
        const img = await p.pixels();
        const box = await p.measure(F);
        const k = tour.dpr;
        const count = new Map();
        const y0 = Math.round((box.css.y + box.css.height / 2 - 6) * k), y1 = Math.round((box.css.y + box.css.height / 2 + 6) * k);
        for (let y = y0; y < y1; y++) for (let x = Math.ceil((box.css.x + s.left + 2) * k); x < Math.floor((box.css.x + box.css.width - s.right - 2) * k); x++) {
          const c = img.at(x, y).slice(0, 3).join(",");
          count.set(c, (count.get(c) || 0) + 1);
        }
        const most = [...count.entries()].sort((a, b) => b[1] - a[1])[0][0].split(",").map(Number);
        s.most = most;
        t.selection.push(s);
        const name = want ? "shown" : "hidden";
        if (!s.all) fail(`Ctrl+A did not select the ${name} field's value`);
        // Hidden, the app's own selection (ruled 2026-10-17); shown, the same
        // ground, the bullets' ink taken (transparent) and the drawn
        // characters in the ink (ruled 2026-12-11).
        const wantColor = want ? "rgba(0, 0, 0, 0)" : rgb(ink);
        if (s.bg !== rgb(line) || s.color !== wantColor) fail(`the ${name} field's selection is ${s.bg} under ${s.color}, not the app's ${rgb(line)} under ${wantColor}`);
        if (want && s.layer !== rgb(ink)) fail(`the shown row is drawn in ${s.layer}, not the ink ${rgb(ink)}`);
        if (most.some((v, i) => Math.abs(v - line[i]) > 3)) fail(`the ${name} field wholly selected shows ${rgb(most)} most, not the app's ${rgb(line)}`);
      }
      if ((await st()).shown) { await alt(); await until((z) => !z.shown && still(z)); }
      // The trace on the glyph: a key at the end, in each state, the cell's
      // centre against the new glyph's ink once the row is at rest. The
      // caret is painted clear for the measure, and the layer hidden.
      await p.press("End");
      await sleep(300);
      await p.ev(`(() => { const s = document.createElement("style"); s.id = "__tour_caret"; s.textContent = ${JSON.stringify(F + " { caret-color: transparent !important; }")}; document.head.append(s); })()`);
      t.align = [];
      for (const want of [false, true]) {
        if ((await st()).shown !== want) { await alt(); await until((z) => z.shown === want && still(z)); }
        await p.press("o");
        const cell = await p.ev(`(async () => { const e = document.querySelector(${S}); const fx = e.parentElement.querySelector(".secret-fx"); const tr = fx.querySelector(".trace");
          for (let i = 0; i < 6 && !(+(tr.style.opacity || 0) > 0); i++) await new Promise((r) => requestAnimationFrame(r));
          const b = tr.getBoundingClientRect(); const out = { left: b.left, width: b.width, o: +(tr.style.opacity || 0), sl: e.scrollLeft }; fx.style.visibility = "hidden"; return out; })()`);
        const rest = await until((z) => still(z) && Math.abs(z.sl - z.max) <= 1);
        const img = await p.pixels();
        await p.ev(`document.querySelector(${S}).parentElement.querySelector(".secret-fx").style.visibility = ""`);
        const box = await p.measure(F);
        const pr = await p.ev(`(() => { const s = getComputedStyle(document.querySelector(${S})); return parseFloat(s.borderRightWidth) + parseFloat(s.paddingRight); })()`);
        const k = tour.dpr;
        const right = box.css.x + box.css.width - pr;
        const mid = box.css.y + box.css.height / 2;
        const ground = img.at(Math.round((right + 2) * k), Math.round(mid * k));
        const inkAt = (x) => {
          let s = 0;
          for (let y = Math.round((mid - 7) * k); y < Math.round((mid + 7) * k); y++) { const c = img.at(x, y); s += Math.max(Math.abs(c[0] - ground[0]), Math.abs(c[1] - ground[1]), Math.abs(c[2] - ground[2])) / 255; }
          return s;
        };
        let x = Math.floor((right + 1) * k);
        while (x > 0 && inkAt(x) < 0.3) x--;
        let sum = 0, at = 0;
        for (; x > 0 && inkAt(x) >= 0.05; x--) { const v = inkAt(x); sum += v; at += (x + 0.5) * v; }
        const glyph = sum ? at / sum / k : null;
        const centre = cell.left + cell.width / 2 + (cell.sl - rest.sl);
        const off = glyph === null ? null : Math.round((centre - glyph) * 1000) / 1000;
        t.align.push({ shown: want, cell, glyph, centre, off });
        if (!(cell.o > 0)) fail(`a key at the end of the ${want ? "shown" : "hidden"} field drew no trace`);
        else if (off === null || Math.abs(off) > 0.5) fail(`the ${want ? "shown" : "hidden"} field's trace stands ${off} CSS px from its glyph's ink, not within 0.5`);
      }
      await p.ev(`document.getElementById("__tour_caret")?.remove()`);
      await p.key("Escape", "Escape", 27);
      await sleep(400);
    }
    await p.setTheme("light");
  }

  // A secret field stays a password field, and takes no Chinese, Japanese
  // or Korean text by any road (ruled 2026-12-11; lib/secretMotion,
  // lib/secretChars). In light, in Create a vault's first field: shown by
  // its eye, the field is still type=password and its layer draws exactly
  // its value; a paste holding a Han character is cancelled whole and an
  // inserted ideographic full stop changes nothing, the field's line says
  // strings.ts charsRefused on one line, and the value and the drawn row are
  // what they were; the window left, the layer holds nothing in that same
  // task. On the lock screen's PIN (the mock's preview "pin"), the refusal
  // stands in the reserved line without growing it. The paste is a page
  // event: the system clipboard is the person's own and is never touched.
  {
    const r = (tour.secretField = {});
    const F = ".dialog .pair .field:nth-child(1) input";
    const S = JSON.stringify(F);
    const lines = (sel) => `(() => { const e = document.querySelector(${JSON.stringify(sel)}); const box = e.closest(".field") || e.closest("form"); const ls = [...box.querySelectorAll(".field-error")];
      return { value: e.value, type: e.type, shown: e.hasAttribute("data-shown"), drawn: e.nextElementSibling.textContent, lines: ls.map((l) => l.textContent),
        tall: ls.map((l) => Math.round(l.getBoundingClientRect().height * 100) / 100), lh: ls.map((l) => parseFloat(getComputedStyle(l).lineHeight)) }; })()`;
    const oneLine = (x) => x.tall.length === 1 && x.tall[0] <= x.lh[0] + 0.5;
    // The watch (the security re-review, 2026-12-12): at every frame, every
    // layer that holds text must hold exactly its input's value, over a
    // password field marked shown. It keeps counts and lengths only, never
    // a character. Started again after each page load.
    const watchOn = () => p.ev(`(() => { window.__layerWatch = { frames: 0, breaches: 0, first: null, on: true };
      const f = () => { const w = window.__layerWatch; if (!w.on) return; w.frames++;
        for (const L of document.querySelectorAll(".secret-text")) { const t = L.textContent; if (!t) continue; const e = L.previousElementSibling;
          if (!e || t !== e.value || e.type !== "password" || !e.hasAttribute("data-shown")) { w.breaches++; if (!w.first) w.first = { layer: t.length, value: e ? e.value.length : -1, type: e ? e.type : null, shown: e ? e.hasAttribute("data-shown") : null }; } }
        requestAnimationFrame(f); };
      requestAnimationFrame(f); return true; })()`);
    const watchOff = async (where) => {
      const w = await p.ev(`(() => { const w = window.__layerWatch; if (!w) return null; w.on = false; return { frames: w.frames, breaches: w.breaches, first: w.first }; })()`);
      (r.watch ||= {})[where] = w;
      if (!w || !(w.frames > 0)) problems.push(`secret field: the layer's watch saw no frame (${where})`);
      else if (w.breaches) problems.push(`secret field: a layer with text did not hold exactly its input's value at ${w.breaches} frames (${where}: ${JSON.stringify(w.first)})`);
    };
    await p.setTheme("light");
    await p.setForcedColors(null, { theme: "system" });
    await mock.state({ vault: { state: "none" } });
    await p.goto(mock.url, { waitFor: "button.btn.accent.wide" });
    await sleep(300);
    await p.ev(`[...document.querySelectorAll("button")].find((b) => b.textContent.trim() === ${JSON.stringify(PW.createVault)}).click()`);
    await p.waitFor(".dialog .mcard");
    await sleep(400);
    const hd = await p.measure(".dialog .mcard:first-child .mhead");
    await p.click(hd.css.x + 24, hd.css.y + hd.css.height / 2);
    await sleep(600);
    await p.ev(`document.querySelectorAll("[class*=KlBalloon]").forEach((n) => n.remove())`);
    await watchOn();
    const f = await p.measure(F);
    await p.click(f.css.x + 12, f.css.y + f.css.height / 2);
    for (const ch of "tour-7") await p.press(ch);
    await p.send("Input.insertText", { text: "secret" });
    const eye = await p.measure(".dialog .pair .field:nth-child(1) .peek");
    await p.click(eye.css.x + eye.css.width / 2, eye.css.y + eye.css.height / 2);
    await sleep(400);
    r.shown = await p.ev(lines(F));
    if (r.shown.type !== "password" || !r.shown.shown || r.shown.drawn !== r.shown.value || r.shown.value !== "tour-7secret") problems.push(`secret field: shown by its eye, the field is not a password field drawing its value (${JSON.stringify(r.shown)})`);
    r.paste = await p.ev(`(() => { const e = document.querySelector(${S}); const dt = new DataTransfer(); dt.setData("text/plain", "pass" + String.fromCodePoint(0x5bc6) + "word");
      return { cancelled: !e.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true })) }; })()`);
    await p.send("Input.insertText", { text: "x" + String.fromCodePoint(0x3002) });
    await sleep(400);
    r.refused = await p.ev(lines(F));
    if (!r.paste.cancelled) problems.push("secret field: a paste holding a Han character was not cancelled");
    if (r.refused.value !== r.shown.value || r.refused.drawn !== r.shown.value) problems.push(`secret field: a refused insertion changed the field (${JSON.stringify(r.refused)})`);
    if (JSON.stringify(r.refused.lines) !== JSON.stringify([CHARS]) || !oneLine(r.refused)) problems.push(`secret field: the refusal does not stand on one line as strings.ts charsRefused (${JSON.stringify(r.refused)})`);
    await p.screenshot(path.join(OUT, "secret-refused-light.png"), ".dialog .pair", { pad: 8 });
    await p.press("q");
    await sleep(400);
    r.accepted = await p.ev(lines(F));
    if (r.accepted.lines.length || r.accepted.value !== r.shown.value + "q") problems.push(`secret field: the next accepted key did not land and drop the line (${JSON.stringify(r.accepted)})`);
    // Given dir=rtl (what Chromium's Ctrl+Right Shift sets where a
    // right-to-left layout is installed), the field stays left to right by
    // the stylesheet: its computed direction ltr, the row drawn from the
    // content box's left, and the whole selection's ground under the drawn
    // cells (found in the security re-review, 2026-12-12: the selection
    // stood at the right and the characters at the left).
    {
      const FIELD = ".dialog .pair .field:nth-child(1)";
      const line = await p.resolveColor(FIELD, "var(--accent-line)", "color");
      await p.ev(`document.querySelector(${S}).setAttribute("dir", "rtl")`);
      await p.press("r");
      await p.send("Input.dispatchKeyEvent", { type: "rawKeyDown", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 2, commands: ["selectAll"] });
      await p.send("Input.dispatchKeyEvent", { type: "keyUp", key: "a", code: "KeyA", windowsVirtualKeyCode: 65, modifiers: 2 });
      await sleep(300);
      const d = await p.ev(`(() => { const e = document.querySelector(${S}); const L = e.nextElementSibling; const row = L.firstElementChild; const s = getComputedStyle(e); const b = e.getBoundingClientRect();
        const cells = row ? [...row.children].map((c) => c.getBoundingClientRect()) : [];
        return { dir: s.direction, attr: e.getAttribute("dir"), shown: e.hasAttribute("data-shown"), drawn: L.textContent === e.value, n: e.value.length, all: e.selectionStart === 0 && e.selectionEnd === e.value.length,
          left: b.left + parseFloat(s.borderLeftWidth) + parseFloat(s.paddingLeft) - e.scrollLeft, from: cells.length ? cells[0].left : null, to: cells.length ? cells[cells.length - 1].right : null,
          y: b.top + b.height / 2 }; })()`);
      const img = await p.pixels();
      const k = tour.dpr;
      let lo = Infinity, hi = -Infinity, hits = 0;
      if (d.from !== null) {
        for (let y = Math.round((d.y - 6) * k); y < Math.round((d.y + 6) * k); y++) {
          for (let x = Math.ceil((f.css.x + 1) * k); x < Math.floor((f.css.x + f.css.width - 1) * k); x++) {
            const c = img.at(x, y);
            if (c[0] === undefined || [0, 1, 2].some((i) => Math.abs(c[i] - line[i]) > 3)) continue;
            hits++;
            lo = Math.min(lo, x / k);
            hi = Math.max(hi, x / k);
          }
        }
      }
      d.ground = hits ? { from: Math.round(lo * 100) / 100, to: Math.round(hi * 100) / 100, hits } : null;
      r.rtl = d;
      if (d.dir !== "ltr" || d.attr !== "rtl" || !d.shown || !d.drawn || !d.all) problems.push(`secret field: given dir=rtl, the field is not a left-to-right shown field drawing its value, wholly selected (${JSON.stringify(d)})`);
      else if (d.from === null || Math.abs(d.from - d.left) > 0.5) problems.push(`secret field: given dir=rtl, the row is not drawn from the content box's left (${JSON.stringify(d)})`);
      else if (!d.ground || d.ground.from < d.from - 1.5 || d.ground.to > d.to + 1.5) problems.push(`secret field: given dir=rtl, the selection's ground does not stand under the drawn cells (${JSON.stringify(d)})`);
      await p.ev(`document.querySelector(${S}).removeAttribute("dir")`);
      await p.press("End");
      await sleep(200);
    }
    // A shown row that is not focused follows its field when the dialog's
    // scroll bar arrives (found in the security re-review, 2026-12-12: it
    // kept the width its field had, and one more character stood against
    // the eye): the first row shown and long, the focus in the second field,
    // a refused character there brings its line and the dialog's scroll
    // bar; the first row's layer must stand on its input's box.
    {
      for (const ch of "-a-long-row-1234") await p.press(ch);
      await p.press("Home");
      await sleep(200);
      const F2 = ".dialog .pair .field:nth-child(2) input";
      await p.ev(`document.querySelectorAll("[class*=KlBalloon]").forEach((n) => n.remove())`);
      const f2 = await p.measure(F2);
      await p.click(f2.css.x + 12, f2.css.y + f2.css.height / 2);
      await sleep(200);
      const boxes = `(() => { const e = document.querySelector(${S}); const L = e.nextElementSibling; const a = e.getBoundingClientRect(), b = L.getBoundingClientRect();
        const scrolls = [...e.closest(".dialog").querySelectorAll("*")].some((n) => n.scrollHeight > n.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(n).overflowY));
        return { focused: document.activeElement === e, shown: e.hasAttribute("data-shown"), drawn: L.textContent === e.value, input: [a.left, a.top, a.width, a.height].map((v) => Math.round(v * 1000) / 1000), layer: [b.left, b.top, b.width, b.height].map((v) => Math.round(v * 1000) / 1000), scrolls }; })()`;
      r.barBefore = await p.ev(boxes);
      await p.send("Input.insertText", { text: String.fromCodePoint(0x3002) });
      await sleep(500);
      r.barAfter = await p.ev(boxes);
      const B = r.barBefore, A = r.barAfter;
      if (B.focused || A.focused || !B.shown || !A.shown || !A.drawn) problems.push(`secret field: the scroll bar's check did not hold a shown row that is not focused (${JSON.stringify([B, A])})`);
      else if (B.scrolls || !A.scrolls || Math.abs(A.input[2] - B.input[2]) < 1) problems.push(`secret field: the refusal line did not bring the dialog's scroll bar, so its check proves nothing (${JSON.stringify([B, A])})`);
      else if (A.layer.some((v, i) => Math.abs(v - A.input[i]) > 0.05)) problems.push(`secret field: a shown row that is not focused did not follow its field when the scroll bar arrived (${JSON.stringify(A)})`);
      // The line goes with the next accepted key there.
      await p.press("z");
      await sleep(400);
    }
    r.reset = await p.ev(`(async () => { const e = document.querySelector(${S}); window.dispatchEvent(new Event("blur")); await Promise.resolve(); await Promise.resolve();
      return { type: e.type, shown: e.hasAttribute("data-shown"), drawn: e.nextElementSibling.textContent.length, nodes: e.nextElementSibling.childNodes.length, eye: e.parentElement.querySelector(".peek").getAttribute("aria-pressed") }; })()`);
    if (r.reset.type !== "password" || r.reset.shown || r.reset.drawn || r.reset.nodes || r.reset.eye !== "false") problems.push(`secret field: the window left, the layer still holds something in the same task (${JSON.stringify(r.reset)})`);
    await watchOff("create");
    await p.key("Escape", "Escape", 27);
    await sleep(400);
    // The lock screen's merged card: the PIN's reserved line holds the refusal.
    await mock.state({ vault: { state: "locked" } });
    await p.goto(mock.url, { waitFor: "button" });
    await mock.preview({ name: "pin" });
    await p.goto(mock.url, { waitFor: "#secret-pin-1-pin" });
    await sleep(600);
    await p.ev(`document.querySelectorAll("[class*=KlBalloon]").forEach((n) => n.remove())`);
    const pin = await p.measure("#secret-pin-1-pin");
    await p.click(pin.css.x + 12, pin.css.y + pin.css.height / 2);
    for (const ch of "1234") await p.press(ch);
    const lineBox = `(() => { const l = document.querySelector("#secret-pin-1-pin").closest("form").querySelector(".fieldline"); return Math.round(l.getBoundingClientRect().height * 100) / 100; })()`;
    r.pinLineBefore = await p.ev(lineBox);
    await p.send("Input.insertText", { text: String.fromCodePoint(0xff15) });
    await sleep(500);
    r.pin = await p.ev(lines("#secret-pin-1-pin"));
    r.pinLineAfter = await p.ev(lineBox);
    if (r.pin.value !== "1234" || r.pin.type !== "password" || JSON.stringify(r.pin.lines) !== JSON.stringify([CHARS])) problems.push(`secret field: the lock screen's PIN took a fullwidth digit or said nothing (${JSON.stringify(r.pin)})`);
    if (Math.abs(r.pinLineAfter - r.pinLineBefore) > 0.01) problems.push(`secret field: the refusal grew the PIN's reserved line from ${r.pinLineBefore} to ${r.pinLineAfter}`);
    // The management key (the mock's preview dialog "mgmt_key"), always
    // drawn: a block put above its form moves the field, and with no key,
    // edit or focus between, the drawn key stands on the field still, on its
    // own line and from its content box's left (found in the review,
    // 2026-12-11: it stood 49 px above, over the label, while the field
    // looked empty).
    await mock.state({ vault: { state: "unlocked" } });
    await p.goto(mock.url, { waitFor: ".rail" });
    await p.ev(`[...document.querySelectorAll(".rail button, .rail a")][2].click()`);
    await sleep(500);
    await mock.preview({ name: "dialog", scene: "mgmt_key" });
    for (let i = 0; i < 120 && !(await p.ev(`!!document.querySelector("#secret-dmk-1")`)); i++) await sleep(100);
    await sleep(1200);
    await p.ev(`document.querySelector("#secret-dmk-1").focus()`);
    await p.send("Input.insertText", { text: "0123456789abcdef" });
    await sleep(200);
    const keyAt = `(() => { const e = document.querySelector("#secret-dmk-1"); const L = e.nextElementSibling; const row = L.firstElementChild; const s = getComputedStyle(e); const b = e.getBoundingClientRect();
      const left = b.left + parseFloat(s.borderLeftWidth) + parseFloat(s.paddingLeft) - e.scrollLeft; const c = row && row.firstElementChild ? row.firstElementChild.getBoundingClientRect() : null;
      return { type: e.type, drawn: L.textContent === e.value, top: Math.round(b.top * 100) / 100, dx: c ? Math.round((row.getBoundingClientRect().left - left) * 100) / 100 : null, dy: c ? Math.round((c.top + c.height / 2 - (b.top + b.height / 2)) * 100) / 100 : null }; })()`;
    r.keyBefore = await p.ev(keyAt);
    await p.ev(`(() => { const f = document.querySelector("#secret-dmk-1").closest("form"); const d = document.createElement("div"); d.id = "__tourGrow"; d.style.height = "37px"; f.parentElement.insertBefore(d, f); return true; })()`);
    await sleep(300);
    r.keyAfter = await p.ev(keyAt);
    await p.ev(`document.getElementById("__tourGrow").remove()`);
    for (const k of [r.keyBefore, r.keyAfter]) {
      if (k.type !== "password" || !k.drawn || k.dx === null || Math.abs(k.dx) > 0.5 || Math.abs(k.dy) > 0.5) problems.push(`secret field: the management key's drawn row does not stand on its field (${JSON.stringify(k)})`);
    }
    if (r.keyAfter.top - r.keyBefore.top < 30) problems.push(`secret field: the block above the management key did not move it (${JSON.stringify([r.keyBefore, r.keyAfter])})`);
    // The management key sent by Enter (found in the security re-review,
    // 2026-12-12: Enter is a beforeinput with no input after it, and the
    // layer kept all 32 characters over the emptied field until the next
    // key): 32 hex digits by real keys, then Enter; the layer must hold
    // exactly the value, empty, in a task queued at the submit and in the
    // next frame, and the watch must see no frame where it differed.
    {
      await p.ev(`document.querySelectorAll("[class*=KlBalloon]").forEach((n) => n.remove())`);
      await p.ev(`(() => { const e = document.querySelector("#secret-dmk-1"); e.focus(); e.setSelectionRange(e.value.length, e.value.length); return true; })()`);
      for (const ch of "0123456789abcdef") await p.press(ch);
      await sleep(200);
      await watchOn();
      await p.ev(`(() => { const e = document.querySelector("#secret-dmk-1"); window.__sent = null;
        const look = () => { const x = document.querySelector("#secret-dmk-1"); if (!x) return { gone: true }; const L = x.nextElementSibling; return { value: x.value.length, layer: L.textContent.length, same: L.textContent === x.value }; };
        e.form.addEventListener("submit", () => { window.__sent = { at: look() }; setTimeout(() => { window.__sent.task = look(); }, 0); requestAnimationFrame(() => { window.__sent.frame = look(); }); }, { once: true });
        return true; })()`);
      r.keyTyped = await p.ev(`(() => { const e = document.querySelector("#secret-dmk-1"); const L = e.nextElementSibling; return { value: e.value.length, same: L.textContent === e.value, shown: e.hasAttribute("data-shown") }; })()`);
      await p.send("Input.dispatchKeyEvent", { type: "keyDown", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, text: "\r", unmodifiedText: "\r" });
      await p.send("Input.dispatchKeyEvent", { type: "keyUp", key: "Enter", code: "Enter", windowsVirtualKeyCode: 13 });
      await sleep(400);
      r.keySent = await p.ev(`window.__sent`);
      await watchOff("management key");
      const ok = (x) => x && (x.gone || (x.same && x.value === 0 && x.layer === 0));
      if (r.keyTyped.value !== 32 || !r.keyTyped.same || !r.keyTyped.shown) problems.push(`secret field: the management key did not stand drawn at 32 digits before Enter (${JSON.stringify(r.keyTyped)})`);
      else if (!r.keySent) problems.push("secret field: Enter in the management key did not send its form");
      else if (!ok(r.keySent.task) || !ok(r.keySent.frame)) problems.push(`secret field: the management key sent by Enter left its layer drawn over the emptied field (${JSON.stringify(r.keySent)})`);
    }
    await mock.preview({ name: "dialog", scene: "end" });
    await sleep(800);
  }

  // The line after a creation (ruled 2026-12-10, from the owner's window):
  // the sequence the owner ran. From the first run, create a vault with a
  // password, close the recovery key's screen, lock: the lock screen at
  // rest draws no outcome bar, since the creation opened the vault and no
  // outcome is kept while it is open. Meaningful only because the mock
  // sends the creation's events in the core's order (server.py
  // create_vault: the Unlocked status, then the recovery key's event and
  // its final repeat, as internal/app keys.go and ceremony.go send them);
  // in the mock's old order the store dropped the line by itself.
  {
    const r = (tour.afterCreate = {});
    await mock.state({ vault: { state: "none" } });
    await p.goto(mock.url, { waitFor: "button.btn.accent.wide" });
    await sleep(300);
    for (let i = 0; i < 60 && (await p.ev(`!!document.querySelector(".dialog")`)); i++) await sleep(50);
    await p.ev(`[...document.querySelectorAll("button")].find((b) => b.textContent.trim() === ${JSON.stringify(PW.createVault)}).click()`);
    await p.waitFor(".dialog .mcard");
    await sleep(400);
    const hd = await p.measure(".dialog .mcard:nth-child(2) .mhead");
    await p.click(hd.css.x + 24, hd.css.y + hd.css.height / 2);
    await sleep(600);
    for (const sel of [".dialog .pair .field:nth-child(1) input", ".dialog .pair .field:nth-child(2) input"]) {
      const f = await p.measure(sel);
      await p.click(f.css.x + 12, f.css.y + f.css.height / 2);
      await p.type("tour password 1");
    }
    await p.ev(`[...document.querySelectorAll(".dialog button")].find((b) => b.textContent.trim() === ${JSON.stringify(PW.createPrimary)}).click()`);
    for (let i = 0; i < 100 && !(await p.ev(`!!document.querySelector(".dialog .btn.played")`)); i++) await sleep(100);
    r.revealed = await p.ev(`!!document.querySelector(".dialog .btn.played")`);
    await sleep(600);
    // The band's button: its first press plays it to Done, the second closes.
    for (let i = 0; i < 4 && (await p.ev(`!!document.querySelector(".dialog .btn.played")`)); i++) {
      const b = await p.measure(".dialog .btn.played");
      await p.click(b.css.x + b.css.width / 2, b.css.y + b.css.height / 2);
      await sleep(1200);
    }
    r.closed = !(await p.ev(`!!document.querySelector(".dialog")`));
    r.unlockedBefore = await p.ev(`!document.querySelector(".unlock")`);
    await p.key("l", "KeyL", 76, 2); // Ctrl+L, Lock now
    for (let i = 0; i < 40 && !(await p.ev(`!!document.querySelector(".unlock .lead")`)); i++) await sleep(100);
    await sleep(800);
    r.lead = await p.ev(`(document.querySelector(".unlock .lead h2") || {}).textContent || null`);
    r.bars = await p.ev(`[...document.querySelectorAll(".unlock .bar")].filter((b) => b.offsetParent).map((b) => b.className.replace(/svelte-\\w+/g, "").trim() + ": " + b.textContent.trim())`);
    await p.screenshot(path.join(OUT, `locked-after-create-light.png`));
    if (!r.revealed) problems.push("after a creation: the recovery key's screen never came");
    if (!r.closed) problems.push("after a creation: the recovery key's screen did not close");
    if (!r.unlockedBefore) problems.push("after a creation: the vault was not open once the recovery key's screen closed");
    if (!r.lead) problems.push("after a creation: Ctrl+L did not bring the lock screen at rest");
    if (r.bars.length) problems.push(`after a creation and a lock: the lock screen at rest draws ${JSON.stringify(r.bars)}, not nothing`);
  }
} catch (e) {
  problems.push(String((e && e.stack) || e) + (e && e.cause ? ` (cause: ${String(e.cause.code || e.cause.message || e.cause)})` : ""));
} finally {
  tour.problems = problems;
  mkdirSync(OUT, { recursive: true });
  writeFileSync(path.join(OUT, "tour.json"), JSON.stringify(tour, null, 1));
  if (p) await p.close();
  await mock.stop();
}
const runs = (list) => list.map((t) => `${t.top}+${t.height}`).join(" ") || "none";
for (const [name, r] of Object.entries(tour.looks)) {
  const snap = !r.snap ? "not run" : r.snap.whole === null ? "not checkable at this factor" : r.snap.whole ? "whole" : "smeared";
  const s = r.mark && r.mark.stroke;
  const mark = s ? `mark full ${s.full.join(",") || "none"} partial ${s.partial.join(",") || "none"}, ink ${s.sum} px at ${s.centre}` : "mark not measured";
  const px = r.list && r.list.pixels;
  const line = (l) => !l ? "" : !l.found ? "none" : `${l.sum} px (${l.expected.width}) ${l.gap} in (${l.expected.right})`;
  const own = r.list && r.list.line ? `, line ${line(r.list.line)}` : "";
  const list = r.list ? `; list bar ${r.list.bar} px, scrollTop ${r.list.metrics.scrollTop}, thumb ${px ? runs(px.thumbs) : "none"}, arrows ${px ? runs(px.arrows) : "none"}${own}` : "";
  console.log(`${name}: snap ${snap}; ${mark}${list}`);
}
if (problems.length) {
  console.log("PROBLEMS:\n" + problems.join("\n"));
  process.exitCode = 1;
}
