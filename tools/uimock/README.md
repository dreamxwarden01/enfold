# uimock: the page without the app

`server.py` stands in for the Wails backend: it serves the built page (`frontend/dist`) and
answers the bindings with canned data, so the interface can be exercised in a browser with no
vault, no YubiKey and no shell. Its docstring is the manual: every staged state, every preview
and every knob is described there.

`cdp.mjs` is the headless Edge driver the project's tours use, and `shoot.mjs` is a small tour
built on it. What they shoot is headless Edge's own drawing, its scrollbar included; whether a
WebView2 window lays out and draws the same is for a screenshot of the real window to confirm.

## Running the mock by hand

```
cd frontend && npm run build && cd ..
python -I tools/uimock/server.py 8125
```

Then open `http://127.0.0.1:8125/`. A tour does not use this copy: it starts its own.

## Shooting a tour

```
node tools/uimock/shoot.mjs --out <dir> --profile <dir> --mock-port <port> --cdp-port <port>
```

Run it after `npm run build`. Give it ports and an Edge profile that nothing else on the machine
is using; the driver refuses a port that already answers, and the tour refuses 8125. It shoots
the lock stage, the Archives page and an archive's file list, scrolled, in light and dark and in
the two contrast palettes Chromium can emulate, then the lock stage under each palette with
the other Theme setting, at 1086 x 694 CSS px and 125 %. Beside the shots it writes enlarged
crops of the mark and the scrollbar and a `tour.json` with the measurements, and it exits with 1
if either lesson below has come undone, or if the file list's bar is not the one its look draws:
the app's own in light and dark (app.css: a 12 px gutter with no arrows, its line on whole
device pixels), the system's under a contrast palette.

In each of the four looks it also points at the Vault page's 'i' with a real mouse move and
fails unless the flyout stands faded in, reads `passwordInfo` and takes no pointer; 400 ms after
the pointer has left, it must be gone or stand at opacity 0, not open (no `data-popover`) and
taking no pointer, and it must leave the document within 2 s, which the tour polls rather than
racing the flyout's own timer.

Last, in light, the password stage: from the first-run lock stage (the mock's vault state
`none`) it opens *Create a vault*, chooses the YubiKey's card with a real press, takes the
password tick off with a second press and opens the dialog again, and fails unless the tick
starts ticked, comes off with nothing asked, the line under it reads `entangleHint` and then
`entangleOff`, and the second opening starts ticked; and unless, at the window's first size, the
dialog does not scroll, ticked or not, and keeps at least `FIT_SPARE` px to spare ticked, the open
card draws no field besides the tick and the pair (the name field left the cards, ruled
2026-12-10), the tick's label, the line under it and the Next line each stand on one line, and
the two password fields stand on two rows, each the card's full width, 12 apart, both wholly
above the fold, each with its 24 x 24 eye 4 px inside its right end (ruled 2026-12-10, in the
real window; with the name field above the tick the ticked dialog scrolled by 51 px, and from
2026-12-06, the fields side by side, it fitted with 16 px to spare). It writes `create-ticked-light.png` and `create-unticked-light.png`, and the
`password` entry of `tour.json`. Opened once more, the pair must open masked with both eyes out of
the Tab order (`tabindex="-1"`), and a real press on the first row's eye must show that row alone
(ruled 2026-12-10, the second hardware pass: each eye turns its own row and takes no Tab stop;
`create-eye-first-row-light.png`).

Then the typing motion of a secret's field (ruled 2026-12-11: design C, *step and trace*, at its
plain strength; `lib/secretMotion.ts`), in light and in dark, in the first field of that pair,
which has an eye and so both states. With real keys (`press`, `hold`) it types 40 characters past
the field's width, holds a key and then Backspace at 30 a second, and fails unless each ends at
rest (the caret at the end, the browser's own scroll, no padding held, no trace, the field's own
ink), each stepped the row (a frame between two advances) and drew its trace, and the Backspace
held the row by the padding's allowance. With four characters selected, the eye turned by Alt+F8
and back must keep the caret, the selection with its direction and the scroll, the field
`type="password"` in both states and the shown row drawing exactly its value, and the layer must
draw nothing over the selection; the eye pressed and the window left while the turn runs must
leave the row hidden, its layer empty and its eye unpressed (a reset during the turn is the last
word). The field wholly selected, hidden and shown, must wear the app's own selection
(`::selection`, the accent's line; hidden under the ink, shown with the bullets' ink transparent
and the drawn row in the ink): its computed colours, and the colour most of the selected content
box shows. Last, a key at the end in each state: the trace's
cell must stand centred on the new glyph's ink within half a CSS px once the row is at rest. The
`typing` entry of `tour.json` holds the numbers.

Then, in light, a secret field stays a password field and takes no Chinese, Japanese or Korean
text (ruled 2026-12-11; `lib/secretMotion.ts`, `lib/secretChars.ts`): in *Create a vault*'s first
field, shown by its eye, the input must be `type="password"` with its layer drawing exactly its
value; a page paste event holding a Han character must be cancelled and an inserted ideographic
full stop must change nothing, the field's line reading `charsRefused` on one line
(`secret-refused-light.png`); the next key must land and drop the line; given `dir="rtl"`, the
field must stay left to right, its row drawn from the content box's left and the whole selection's
ground under the drawn cells; with the first row shown and long and the focus in the second field,
a refused character there must bring its line and the dialog's scroll bar, and the first row's
layer must stand on its input's box (within 0.05 px); the window left, the layer must hold nothing
in that same task. On the lock screen's merged card (the preview `pin`), a
fullwidth digit in the PIN must change nothing and say the line in the reserved line without
growing it. On the Vault page, the management key (the preview `dialog`, scene `mgmt_key`) is
always drawn: with a 37 px block put above its form and nothing typed after, the drawn key must
still stand on its field, on its line and from its content box's left within half a pixel; then,
32 hex digits typed by real keys and sent by Enter (a `beforeinput` that no `input` follows), its
layer must hold exactly its emptied value in a task queued at the submit and in the next frame.
Throughout these, a watch at every frame must find no layer with text that does not hold exactly
its input's value over a shown password field (the security re-review, 2026-12-12). The
paste is a page event: the system clipboard is the person's own and is never touched. The
`secretField` entry of `tour.json` holds the numbers.

Then the sequence the owner ran (ruled 2026-12-10, the line after a creation): from the first
run it creates a vault with a password, closes the recovery key's screen with real presses on its
button, locks with Ctrl+L, and fails unless the vault was open once the screen closed and the lock
screen at rest draws no bar at all (`locked-after-create-light.png`, the `afterCreate` entry of
`tour.json`). It means something only because `server.py` sends a creation's end in the core's
order: the Unlocked status before the recovery key's events, as keys.go and ceremony.go send them.

A copy of `cdp.mjs` outside the repository, such as the one each of the workflow's agents keeps
in its own folder, cannot tell where the repository is. Pass `--repo <root>` to a copied
`shoot.mjs`, and `root` to `startMock()` in a copied tour; without it `startMock()` says so and
starts nothing. A tour can also import the repository's own `cdp.mjs` by its file URL instead of
copying it.

## The driver

`launch({ port, profile, scale, width, height })` starts `msedge --headless=new` and returns a
`Page`:

- `goto(url, { waitFor })`: load, wait for the fonts and the selector, and start the mock's
  event drain;
- `setTheme("light" | "dark")`, and `setForcedColors("black" | "white" | null, { theme })`,
  where `theme` is the app's Theme setting under the palette: `"system"` (the default, no
  `data-theme`) or `"light"` or `"dark"`, kept across `goto`;
- `measure(selector)`: the box in CSS px and in device px;
- `screenshot(file, clip, { zoom })`: the viewport or a clip of it, cut on whole device pixels;
- `pixels()`, with `strokeProfile()`: the device pixels, and where a vertical stroke falls on
  them. Pass `ink`, the colour the stroke is painted with (`resolveColor(selector, value)` gives
  it): without it a stroke split evenly over two columns reads as two full ones, so `whole` is
  then `null`;
- `snapCheck()`: whether SVG boxes land on whole device pixels at all (`whole` is `null` at a
  whole factor, where it proves nothing);
- `scrollMetrics(selector)`, and real input: `click`, `dblclick`, `rightClick`, `wheel`, `key`,
  `type` (a paste: `Input.insertText`), `press(key, { repeat, up, modifiers })`, one real key with
  its text as a keyboard gives it (a lowercase letter, a digit, a space, a hyphen, or an editing
  key by name: Backspace, Delete, Home, End, the arrows, Tab), and `hold(key, n, rate)`, a key held
  for n repeats at rate a second; `hover(selector or point, { steps })`, a real mouse move that makes `:hover` true and
  gives the page its pointerenter and pointermove (the 'i' shows on hover, ruled 2026-12-06); and
  `tap(x, y)`, a touch, which Chromium delivers only while touch is emulated: send
  `Emulation.setTouchEmulationEnabled` before it and turn it off after.

`startMock({ port, root })` checks that `root` holds `server.py` and the built page, runs
`server.py` on the tour's own port, and stops at once with the server's last words if it exits;
its `state()` and `preview()` post to `/mock/state` and `/mock/preview`.

Two lessons are built into it, and its header comment gives the detail:

1. **The native scale.** The factor goes on Edge's command line
   (`--force-device-scale-factor=1.25`) and the viewport override passes `deviceScaleFactor: 0`.
   Emulating the factor in the override instead lays the page out in CSS px, and a bitmap or a
   stroke in a box at a fractional device position blurs or smears over three pixels. A WebView2
   window at 125 % lays the page out in device px, as recalled; one look at the real window is
   still owed to confirm it.
2. **No `--hide-scrollbars`.** Chromium reads the switch by its presence, so even
   `--hide-scrollbars=false` hides every scrollbar, and on Windows it takes the switch in any
   case and after one dash or a slash too. The tours of phases 4a-4e showed no scrollbar
   because of it. `launch()` refuses the switch in every such form.
