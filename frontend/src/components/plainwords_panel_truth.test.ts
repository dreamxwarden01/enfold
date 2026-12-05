// The review panel's truth lens on the plain-words build (2026-12-04): the
// never-hidden vitest reads KeysPage's removal dialog through its pickers
// and a wire, the bar's markup alone, so a component that kept the markup
// and narrowed the condition it stands under (the last-protector bar drawn
// for a YubiKey only) passed all of it. This pins the condition too: the
// bar stands under `last`, and `last` is lastProtector over the page's own
// slots and the card being removed, which is what the kit computes for the
// password's state (the plain-words ruling, 2026-11-29: "Removing the last
// YubiKey or password leaves only the recovery keys", never hidden).
import { describe, expect, it } from "vitest";
import { openSource } from "./plainwords.kit";
import { lastProtector } from "../lib/rekey";

describe("the removal's last-protector bar stands under the kit's own condition", () => {
  const src = openSource("KeysPage");
  const at = src.indexOf("{dialogCopy.removeUnlockMethod.lastProtector}");

  it("is drawn in KeysPage's removal dialog", () => {
    expect(at).toBeGreaterThan(-1);
  });

  it("stands directly under {#if last}, with no other condition", () => {
    const before = src.slice(0, at);
    const open = before.lastIndexOf("{#if ");
    expect(before.slice(open, before.indexOf("}", open) + 1)).toBe("{#if last}");
  });

  it("takes last from lastProtector over the page's slots and the card removed", () => {
    expect(src).toContain("{@const last = lastProtector(store.slots, target)}");
  });

  it("is true for the only password beside recovery keys, as the ruled state has it", () => {
    const slots = [
      { recipientId: "p", type: "password" },
      { recipientId: "r1", type: "recovery" },
      { recipientId: "r2", type: "recovery" },
    ];
    expect(lastProtector(slots, slots[0])).toBe(true);
  });
});
