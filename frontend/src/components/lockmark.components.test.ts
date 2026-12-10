// The stage's mark over the touch's green (APP.md §6, ruled 2026-12-10,
// the owner: "it is the overall position that is low"; it replaces
// 2026-11-02's 128 on the green of a ceremony begun at the first run),
// read as source. Which room the mark keeps is lib/lockscreen's markRoom
// and tested there; these pin the wiring that test cannot see: that the
// stage lays out the room and not the sequence's mark, that the mark is
// away (not drawn, with no fade) wherever the two differ, and that the
// turn to or from that green is a cut, so nothing is seen to jump.
import { describe, expect, it } from "vitest";
import lockSource from "./Lock.svelte?raw";

const src = lockSource.replace(/\r\n/g, "\n");
const markup = src
  .replace(/<script[\s\S]*?<\/script>/g, "")
  .replace(/<style[\s\S]*?<\/style>/g, "")
  .replace(/<!--[\s\S]*?-->/g, "");
// app.css read from the disk, as infotip.components.test.ts reads it: the
// runner hands a stylesheet imported with ?raw back empty, and the project
// has no Node types, so the file module is named at run time.
const { readFileSync } = (await import(/* @vite-ignore */ ["node", "fs"].join(":"))) as { readFileSync: (u: URL, enc: "utf8") => string };
const sheet = readFileSync(new URL("../app.css", import.meta.url), "utf8").replace(/\r\n/g, "\n");

describe("the stage's mark over the green, read as source", () => {
  it("lays out the room over the view shown, and keeps the sequence's mark apart", () => {
    expect(src).toContain("const markShown = $derived(markRoom(markKind, shown));");
    expect(src).toContain("const markAway = $derived(markShown !== markKind);");
    expect(markup).toContain('<div class="stage-mark" class:away={markAway}><Art kind={markShown} /></div>');
    // The sequence's mark is still turned by markAfter alone.
    expect(src).toContain("const next = markAfter(prev, shown, card, c?.kind);");
    expect(markup).not.toContain("<Art kind={markKind}");
  });

  it("draws no mark while it is away, at once and with no fade", () => {
    expect(sheet).toContain(".unlock .stage-mark.away { opacity: 0; transition: none; }");
    // After the green's own rule, which it must win against.
    expect(sheet.indexOf(".unlock .stage-mark.away")).toBeGreaterThan(sheet.indexOf(".unlock.green .stage-mark {"));
  });

  it("cuts the turn to or from that green: the leaving view goes at once, the panel's fill with it", () => {
    expect(src).toMatch(/const turned = room !== roomWas && \(away \|\| awayWas\);/);
    expect(src).toContain("const xout = () => (roomTurning ? { duration: 0 } : motion(FAST, { easing: cubicOut }));");
    expect(markup).toContain('<div class="panel" class:cut>');
    expect(sheet).toContain(".unlock.green .panel.cut { transition: none; }");
  });

  it("lets the arriving view's height apply at once on that turn, so the smallest window does not scroll", () => {
    // The reviewer's measure (2026-12-10): easing the height down from the
    // touch view's on the turn back to grey scrolled 866 x 554 by 40 px
    // for 220 ms. The turn's branch comes before the easing and drops any
    // ease in flight.
    const body = src.slice(src.indexOf("function sized(node: HTMLElement) {"));
    const turn = body.indexOf("if (box && (roomTurning || cut)) {");
    const ease = body.indexOf("} else if (box && from >= 0 && Math.abs(from - viewH) >= 1 && delay(MOVE) > 0) {");
    expect(turn).toBeGreaterThan(0);
    expect(ease).toBeGreaterThan(turn);
    const branch = body.slice(turn, ease);
    expect(branch).toContain('box.classList.remove("easing");');
    expect(branch).toContain('box.style.height = "";');
    expect(branch).toContain("clearTimeout(easeEnd);");
  });
});
