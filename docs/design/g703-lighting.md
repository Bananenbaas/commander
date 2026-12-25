# The G703's lighting in Commander

Status: approved on 2026-12-02, the proposals and
texts below included. The Lighting tab is built, see "As built"; the checklist on
the mouse is not yet done.

## Intent

The G703 has two lights, the logo and the scroll wheel. Today they show
what G HUB last stored: a color cycle of 8 seconds. The goal is to set
them in Commander, stored in the mouse like the buttons, so they stay when
Commander, G HUB and the PC are not involved (a laptop, through the USB
switch).

## What is measured

On our mouse on 2026-12-02, 16:08 to 16:17, each write only after an
explicit start:

- The profile sector holds four LED entries of 11 bytes at offsets 208,
  219, 230 and 241. Layout from libratbag: a mode byte, then the mode's
  fields, big endian. Mode `01` fixed color: R G B. Mode `03` color
  cycle: the period in ms at bytes 6 and 7, the intensity at byte 8. Mode
  `0a` breathing (libratbag): color, period, waveform, intensity.
- Entries 0 and 1 are the lighting in use. Which is which was measured
  later that day, see "Measured later".
- Entries 2 and 3 (libratbag's `alt_leds`; they held intensity 50) are
  the alternate set: with 0 and 1 set to red and green and 2 and 3 to blue
  and white, the mouse on its cable showed blue and white when touched
  again after a while, then red and green (about 16:17 to 16:19,
  observed on the cable only). In normal use the mouse shows 0 and 1.
  Commander writes 2 and 3 equal to 0 and 1, as libratbag does, so the
  alternate set shows no other colors.
- A write shows only after the profile is selected again (function 3, the
  load Commander already sends after a save) and the mouse is then moved.
- Windows' Dynamic Lighting (Settings, Personalization, Dynamic Lighting;
  Logitech's `logi_lamparray_service`) overrides the profile's lighting
  while it is on. We switched it off.
- Feature `8071` reports 2 zones, locations `0001` and `0002`, with 4
  effects each: `0000` off, `0001` fixed, `0003` cycle, `000a` breathing.

Not measured: a write on the cable (only reads were made there); the
speed range the mouse accepts; the breathing waveform values; whether the
intensity byte is a percentage (the reads of 100 and 50 suggest it).

## Goals

- A Lighting tab on the G703 page, between Buttons and Sensitivity.
- Per zone, Logo and Scroll wheel: the effect (Off, One color, Color
  cycle, Breathing), the color (One color and Breathing), the speed in
  seconds per cycle (Color cycle and Breathing) and the brightness.
- Saved into the mouse's profile sector by the same Save, write, read back
  and select as the buttons. It works without Commander.
- Restore default settings brings the lighting back too: it already writes
  the whole sector. Only its question text changes.
- While G HUB is in charge the tab is disabled, as the other tabs.

## Option: different lighting while the cable is plugged in

The mouse itself does not do this: on the cable it also shows entries 0
and 1, and 2 and 3 only for a moment on waking. Commander can do it, because it sees the cable: the mouse on its
cable is its own USB device (`046d:c090`), and Commander already opens the
cable first.

How Commander would do it:

1. A checkbox on the Lighting tab. When ticked, the tab shows two sets,
   "Without the cable" and "With the cable plugged in", each with Logo and
   Scroll wheel. Both sets are kept in the configuration folder
   (`g703/lighting.toml`); the mouse holds only the one in use.
2. The Logitech module watches Windows' device list for `046d:c090`
   arriving and leaving. Nothing is sent to the mouse for this.
3. On a change, after a short wait for the mouse to answer: the usual save
   path with only the LED entries changed (G HUB check, read and compare,
   write, read back, select). The new lighting shows when the mouse moves.
4. At Commander's start it checks once which way the mouse is connected and
   writes only if the mouse holds the other set.

Without Commander: the mouse keeps the lighting of the last write. Pulled
out while Commander is not running, it keeps the cable lighting until
Commander runs again; on the laptop it shows whatever was last written.

Costs: every plug and unplug is one sector write to the mouse's memory. How
many writes that memory takes is not known. It is the G703 module's first
watcher (today it has no loop); it stops when the module is switched off.
It needs a write on the cable measured first.

## Dynamic Lighting

Commander never changes Windows settings for the user. The page says
when Dynamic Lighting may be in the way. Ways to tell, none measured yet:

1. The process `logi_lamparray_service`. Weak: it was running on
   2026-11-30 with G HUB closed, and it is not known whether it stops when
   Dynamic Lighting is switched off.
2. A read of the software control state on feature `8071`. libratbag's
   calls that Commander has looked up have no such read; Solaar has an LED
   control setting on `8071` whose function is to be looked up. Only if it
   is a read, added to the read list and the device test first.
3. Windows' own Dynamic Lighting setting, read only (where Windows keeps it
   is to be found).

Any of them is used only after a check with Dynamic Lighting on and off in
the same session (on is the positive control). Until then the tab shows a
short fixed note (text below).

## Non-goals

- Lighting through Windows' LampArray API (live control while Dynamic
  Lighting is on): a later research item.
- Effects per LED, effects the mouse does not list, and lighting per game
  profile (the G703 does not follow game profiles).
- Sending anything to `8071`. The live effect after a save, built on the
  evening of 2026-12-02, was taken out on 2026-12-04: in onboard mode it
  does nothing visible (see "The lighting right after a save").

## Approaches

1. **The LED entries of the profile sector, through `8100`**
   (recommended). Stored in the mouse, works without software, uses only
   the calls Commander already sends and the safety test already allows.
   Change: `internal/g703` parses and encodes the four entries; a mode it
   does not know is kept as read and shown as "Set outside Commander".
2. **`8071` effect calls (set an effect on a zone).** New write commands,
   not measured, and whether they last after a power cycle or fight the
   onboard profile is not known. Possibly useful for the cable option
   without memory writes; a later research item, not this design.
3. **Windows LampArray.** Needs Dynamic Lighting on and Commander running.
   Non-goal.

Recommendation: approach 1 for the Lighting tab. The cable option built
after the tab, only when wanted, off by default, and only after
a write on the cable is measured.

## Design

- `internal/g703`: `LED{Mode, R, G, B, PeriodMs, Intensity, Waveform}` for
  entries 0 and 1; encode writes entries 2 and 3 as copies. One color has
  no intensity field, so its brightness scales R, G and B. Bytes a mode
  does not use are written `00` (libratbag); the breathing waveform keeps
  what was read when the entry was already breathing.
- `mouse()` and `saveMouse(profile)` carry a `lighting` part; no new call.
  In the module design this rides on the profile save, so the KB7-shaped
  `Lighting` capability (with preview frames) is not needed.
- `mouse.js`: the Lighting tab, same controls as the KB7's simple lighting
  where they mean the same (color input, Slow and Fast slider, brightness
  slider). No preview stream; the chosen color shows next to the zone.
- Speed: Color cycle 1 to 20 s, Breathing 1 to 10 s (the KB7's breathing
  range), whole seconds; to be narrowed if the mouse refuses an end. A
  speed read outside the range is shown as read and kept until changed.
- Brightness 1 to 100 %; 0 is the effect Off.
- `docs/G703.md`: "Not written" and the LED entries table updated; "Do not
  send" unchanged.
- Tests: encode and parse against our sector, entries 2 and 3
  always equal, an unknown mode kept byte for byte, the CRC; the `hidpp`
  safety test unchanged.

Checklist on the mouse, one step at a time: Logo One color red, Save, move
the mouse; Scroll wheel Breathing; a Color cycle speed at both ends of the
slider; a brightness change; Restore default settings gives the 8 second
color cycle back; G HUB started and the tab disabled; Dynamic Lighting
switched on and off again, with the note on the page.

## Texts (approved)

| Place | Text |
|---|---|
| Tabs | Buttons, Lighting, Sensitivity, Advanced |
| Zone headings | Logo / Scroll wheel |
| Effect label | Effect |
| Effect choices | Off / One color / Color cycle / Breathing |
| Color label | Color |
| Speed label and slider ends | Speed / Slow / Fast |
| Speed value, Color cycle | One cycle every 8 seconds / One cycle every second |
| Speed value, Breathing | One breath every 4 seconds / One breath every second |
| Brightness label and value | Brightness / 80 % |
| A mode Commander does not know | Set outside Commander |
| After a save | Saved to the G703. It works without Commander, on any PC. |
| Note, Dynamic Lighting not detectable | While Windows Dynamic Lighting is on, it controls the lighting of the G703 instead. It is in the Windows settings under Personalization. |
| Note, Dynamic Lighting detected | Windows Dynamic Lighting controls the lighting of the G703. To use the lighting set here, switch off Dynamic Lighting in the Windows settings under Personalization. |
| Cable option checkbox | Different lighting while the cable is plugged in |
| Its explanation | Commander changes the lighting when you plug in or pull out the cable. While Commander is not running, the G703 keeps the lighting it had last. |
| Set headings with the option on | Without the cable / With the cable plugged in |
| Cable switch failed (tray notification) | Could not change the lighting of the G703. The reason is in the log. |
| Defaults question (changed) | Restore the default settings of the G703? The buttons, lighting and pointer settings go back to how they were before using Commander. / Restore default settings / Cancel |

"One color" in place of "Color" for the effect: the KB7 page already uses
it, and `docs/UI-TEXT.md` gives a new device no word of its own for a thing
that has one.

## Open questions

1. "One color" (the KB7's word) or "Color" for the effect?
2. Today's writes: was Breathing among them? If not, its fields
   (color, period, waveform) are libratbag's only, and the checklist
   measures them.
3. The cable option: wanted, and built after the tab? It costs a sector
   write on every plug and unplug.
4. Speed ranges of 1 to 20 s (cycle) and 1 to 10 s (breathing): fine, or
   should the mouse's ends be measured first?
5. Dynamic Lighting: the fixed note first and detection later (proposed),
   or measure a detection now, with it on and off in one session?
6. Should the page offer "Same as the logo" for the scroll wheel? Not in
   this draft.
7. Waking lighting (entries 2 and 3) as a choice of its own? Not in this
   draft: it shows for a moment only, and a separate color there would
   look like a flicker. Kept equal to the normal lighting.
8. The texts above.

## Decisions (2026-12-02)

1. The effect is called "One color", as on the KB7.
2. Different lighting on the cable: later, after a measured write on the
   cable.
3. Speed: Color cycle 1 to 20 seconds a cycle, Breathing 1 to 10 seconds
   a breath.
4. Windows Dynamic Lighting: a fixed note on the tab now; showing whether it
   is on comes later.
5. "Same as the logo" for the scroll wheel.
6. A lighting of its own while waking from idle: later; entries 2 and 3 are
   written equal to 0 and 1.
7. Breathing is offered only after one short write test of it on
   our mouse.

## Measured later

Later on 2026-12-02, on our mouse:

- Entry 0 is the scroll wheel, entry 1 the logo; of the alternate set
  shown while the mouse rests, entry 2 is the scroll wheel and entry 3
  the logo. The readings were repeated and the same each time, and match
  libratbag: a profile's `leds[i]` belongs to zone i of `8070` and
  `8071`, and our mouse reports zone 0 at location `0001` (primary) and
  zone 1 at location `0002` (logo). A single reading right after the
  select can look swapped; only readings after the mouse had been moved
  and after it woke from rest are to be relied on.
- A breathing written as `0a 00 00 ff 0f a0 00 64 00 00 00` (mode, R G B,
  the period of 4000 ms big endian, waveform `00`, intensity 100, then
  `00`) breathed blue on both lamps. Decision 7 is met.

## As built

Built on 2026-12-02, tested against fakes; the entries of the logo and
the scroll wheel and the bytes of a breathing are the ones measured above.

- `internal/g703` (`led.go`): `LED{Mode, R, G, B, PeriodMs, Intensity,
  Waveform}` with the entry as read kept beside it. `Profile.LED(i)` reads
  entries 0 to 3 and `Profile.Zone(z)` the entry of a zone, `ZoneLogo`
  (entry 1) or `ZoneWheel` (entry 0); `Profile.SetLighting(logo, wheel)`
  writes the scroll wheel to 0 and the logo to 1 and copies them into 2
  and 3, but only when either zone lights otherwise than the sector
  holds: a save that leaves
  the lighting as read keeps all four entries byte for byte, so entries 2
  and 3 keep their intensity of 50 until the lighting is first changed. An
  entry unchanged keeps its bytes, also bytes its mode does not use; a
  changed one has them `00`. A mode other than off, one color, color
  cycle and breathing is taken only as read for its own zone; anything
  else is `ErrLED`. Off is mode `00`. A color cycle and a breathing are
  written with the intensity chosen, 1 to 100: libratbag reads 0 as 100,
  and 0 is never written. A breathing is R G B at bytes 1 to 3, the period
  at 4 and 5, the waveform at 6 and the intensity at 7.
- `internal/mouse`: `Edit.Lighting`, nil to keep the lighting as read. The
  save path is the one of the buttons: read and compare, write, read back,
  select. Restore is unchanged; it writes the whole saved sector, the LED
  entries with it.
- `internal/control` (`mouselight.go`): the profile of `mouse()` and
  `saveMouse` carries `lighting`, two zones of `{effect, color, periodMs,
  brightness}`, the logo first, with the effects `off`, `color`, `cycle`,
  `breathing` and `other`. A zone the window leaves as it was is kept as
  read, a breathing's waveform included. One color has no brightness in
  the mouse: a color read is shown at full strength with the brightness
  that gives it (`cc 00 00` is `#FF0000` at 80 %), and the color chosen
  is scaled by the brightness when written. A breathing's color is
  written as chosen and its brightness as the intensity. A changed color
  cycle takes whole seconds from 1 to 20, a changed breathing 1 to 10, or
  the period the zone held in that effect; a changed breathing is written
  with waveform `00`. Anything else, and a zone of another effect, is the
  refusal "value". A saveMouse without `lighting` keeps it as read.
- `mouse.js`: the Lighting tab. The effect is a row of four buttons; the
  color a color input (One color and Breathing); the speed a slider
  from Slow to Fast, 20 to 1 s with "One cycle every 8 seconds" beside it
  for a color cycle and 10 to 1 s with "One breath every 4 seconds" for a
  breathing; the brightness a slider from 1 to 100 with "80 %". When the
  effect changes, a speed the new effect's slider does not offer moves to
  its nearest end, unless the zone held that effect at that speed. The
  sliders change the draft when they are let go, and say their value while
  they move. "Same as the logo" is
  ticked when the page opens with both zones lighting the same, and while
  it is ticked the scroll wheel shows no controls of its own and follows
  the logo; it cannot be ticked while the logo is set in other software.
  The note on Dynamic Lighting is the fixed one. The after-save line is
  the line of before: since the reload after a save (2026-12-04) the
  lighting shows at once, so the sentence about moving the mouse is gone.
- The speed of a cycle of 1 second reads "One cycle every second", and of
  a breath of 1 second "One breath every second", as the KB7's breathing
  slider says; other speeds read "One cycle every 8 seconds" and "One
  breath every 4 seconds".

## The lighting right after a save, and while lying still

Added on the evening of 2026-12-02, approved with the texts below.

### Measured

- After a select (`8100` function 3) the mouse shows entries 0 and 1 on
  the wrong lamps: entry 0 on the logo, entry 1 on the scroll wheel. It
  keeps doing so until it has rested and is touched again; from then on
  entry 0 is the scroll wheel and entry 1 the logo. Written as red (0),
  green (1), blue (2), white (3): right after the select the logo was red;
  after a rest and a touch the scroll wheel was red. This swap explains
  every reading of the afternoon that looked like the other order.
- A USB capture of G HUB (software mode, its own lighting) shows how it
  sets the lamps: feature `8071` function 1 with the zone, the effect's
  position in the zone's list of effects (0 off, 1 fixed, 2 cycle, 3
  breathing on our mouse), ten parameter bytes and `01`. The parameter
  bytes are those of the profile's LED entry after its mode byte (one
  color: R G B `02`, then zeros). G HUB sent the logo's color to zone 1
  and the scroll wheel's to zone 0, which settles the order. It wrote
  nothing to the onboard memory: the six sectors read before and after
  were equal.
- Saved and selected as Commander does, then both zones sent live this
  way: right after the save the scroll wheel showed entry 0 and the logo
  entry 1; after about a minute without moving the mouse showed entries 2
  and 3 (scroll wheel 2, logo 3); after moving, and after it had gone dark
  and was touched again, entries 0 and 1 on the right lamps.
- In G HUB, the lighting while idle (an effect after a set time, all
  lights off after some minutes) and the low battery warning work only in
  software mode: G HUB says they are not available in onboard mode. The
  mouse itself shows entries 2 and 3 after about a minute without moving,
  and goes dark after some minutes more.

### Decisions

1. Replaced on 2026-12-04. After every save and every Restore default
   settings, once the select is done, Commander makes the mouse load its
   profile again: the onboard mode set to host and straight back to
   onboard (`8100` function 1 with `02`, then with `01`). A reload that
   fails is logged; the save itself has succeeded. Before that date the
   decision was to send entries 0 and 1 live to their zones (`8071`
   function 1); see "The live send: tried, and it did not work".

   **Rule change, 2026-12-04.** Until then Commander never took the mouse
   out of the mode it is in, and `8100` function 1 was never sent. The
   rule is now: Commander sets the onboard mode only right after a save or
   a restore, to host mode and straight back, so the mouse loads its
   profile again; the mouse never stays in host mode. Nothing else sets
   the mode, and a mouse that is not in onboard mode to begin with is
   still left alone.
2. Entries 2 and 3 become a setting of their own, "While lying still",
   replacing decision 6 above: Dimmed (the lighting in use at a lower
   brightness, 50 % unless chosen otherwise, which is what the mouse came
   with), Separate lighting (Logo and Scroll wheel with the same
   controls as in use, "Same as the logo" included), or Off.
3. Dimmed: a color cycle and a breathing keep their effect and speed with
   the intensity scaled by the brightness (at least 1); one color is
   scaled in R, G and B; a zone that is off stays off. Read from the
   mouse, entries 2 and 3 that are both off show as Off; entries that are
   the lighting in use scaled by one brightness show as Dimmed with that
   brightness (copies show as Dimmed at 100 %); anything else shows as
   Separate lighting.
4. Later, with the live effects of Commander for all devices: the low
   battery warning, the effect when the mouse starts, and all lights off
   after a chosen time. They need Commander running, as in G HUB.

### Texts (approved)

| Place | Text |
|---|---|
| Heading, first part | Mouse in use (since 2026-12-25; before, In use) |
| Heading, second part | Mouse idle (since 2026-12-25; before, While lying still) |
| Explanation, second part (replaced on 2026-12-04, see Idle times) | After about a minute without moving, the G703 switches to this lighting. When you move it, the lighting in use comes back. |
| Choices, second part | Dimmed / Separate lighting / Off |
| With Dimmed | Brightness / 50 % |
| With Separate lighting | Logo / Scroll wheel, with the controls of the first part and "Same as the logo" |
| With Off | nothing more |

### As built

Built on 2026-12-02 from decisions 1 to 3 and the texts above, tested
against fakes only; decision 4 is not part of it. The live send of
decision 1 as it then was is no longer in the program; what replaced it
is in "As built: the reload" below.

- `internal/hidpp` (`rgb.go`): `ZoneEffects(zone)` reads `8071` function 0
  for the zone (`zone ff 00`) and for each of its effects
  (`zone effect 00`), as the device test does, and parses the answers as
  the device test parses them: the number of effects at byte 4 of the
  zone's answer, the effect id at bytes 2 and 3 of an effect's. An answer
  for another zone or effect than asked is an error. `SetZoneEffect(zone,
  position, params)` sends function 1 with 13 bytes: the zone, the
  position, the ten parameter bytes and `01`. The safety test allows
  `8071` functions 0 and 1 and nothing else of it and checks their
  parameters; the fake mouse answers both as our G703 did. Both calls are
  kept for the live effects of decision 4, which need host mode; since
  2026-12-04 nothing in the program calls them.
- `internal/mouse` (`live.go`, removed on 2026-12-04): after every select,
  entry 0 was sent to zone 0 and entry 1 to zone 1, the ten bytes after
  the mode byte as the entry holds them, the position looked up in the
  zone's list.
- `internal/g703` (`led.go`): `Profile.Still()` reads entries 2 and 3 as
  `Still{Kind, Brightness, Zones}`, with the kinds `StillDimmed`,
  `StillOwn` and `StillOff`, as decision 3 says. Several brightnesses can
  give the same bytes (a dim color, a low intensity): then 100 is taken
  when it fits, else 50, else the middle of those that fit; any of them
  writes the same bytes. `Dim(l, brightness)` is the scaling of decision 3.
  `Profile.SetLighting(logo, wheel, still)` replaces the copy of entries 0
  and 1 into 2 and 3: an entry that lights as the sector holds keeps its
  bytes, so a save that leaves both parts as read keeps all four byte for
  byte. Dimmed keeps a zone in use whose mode is not known as it is.
- `mouse.Edit.Still`: nil keeps the setting as read, so a changed
  lighting in use under Dimmed is dimmed at the brightness read.
- `internal/control` (`mouselight.go`): the profile of `mouse()` carries
  `still`, `{kind, brightness, zones}` with the kinds `dimmed`, `own` and
  `off`; the zones are the logo and the scroll wheel as the mouse holds
  them while still, whatever the kind, and the brightness is 50 unless the
  kind is Dimmed. `saveMouse` takes it; without it the setting is kept as
  read. A brightness outside 1 to 100, a kind not known, or Own without two
  zones is the refusal "value"; Own's zones follow the rules of the
  lighting in use. `testdata/golden.json` gained only the `still` of the
  mouse answer.
- `mouse.js`: the Lighting tab has the parts In use (the zones as before)
  and While lying still: the explanation, the three choices as a row of
  buttons, Dimmed with a Brightness slider from 1 to 100 that says
  "50 %", and Separate lighting with the Logo and the Scroll wheel and
  the controls of the first part, "Same as the logo" included. Off shows
  nothing more.
- Not changed, as it is not among the approved texts: the line after a
  save that changed the lighting still ends with "The lighting changes
  when you move the mouse.". On the mouse that is still true: the new
  lighting shows when the mouse is moved.
- Not solved: after a long sleep the mouse can wake with the lamps
  swapped, before any save; a minute lying still and a touch puts them
  right.

### The live send: tried, and it did not work

From 2026-12-02 to 2026-12-04 Commander sent entries 0 and 1 live to
their zones (`8071` function 1) after every select, from the evening of
2026-12-02 after a wait of 1.5 seconds. The readings of 2026-12-02 that
seemed to show it working did not hold. Measured on the mouse on
2026-12-04:

- After a profile write and a select the mouse shows entries 0 and 1 on
  each other's lamps until it has rested about a minute and is touched.
  The same happens when the save sequence of capture 73 is replayed with
  its timing. That sequence turned out to be Commander's own save, not
  G HUB's, so it says nothing about how G HUB saves.
- A zone effect sent while the mouse is in onboard mode does nothing
  visible: not 0.3 seconds after the select, not 1.5 seconds after it,
  not a minute later.
- Setting `8071` function 5 to `01 00 06` first, as G HUB does in onboard
  mode, changes nothing either.

So the live send and its wait were removed. `hidpp.ZoneEffects` and
`hidpp.SetZoneEffect` stay for live effects in host mode.

What works: after the write and the select, the onboard mode set to host
and straight back to onboard (`8100` function 1 with `02`, then with
`01`). The lamps are right at once. Seen three times: twice with a
scratch tool, with different colors and 300 ms between the two requests,
and once with a test build of Commander with no wait between them. For an
instant the lamps can show the other way round. G HUB sets the same
two modes, but apart: onboard when it hands the mouse back, host when it
takes the mouse again (captures 72 and 73).

### As built: the reload

Built on 2026-12-04, tested against fakes only; the sequence itself is the
one measured above.

- `internal/hidpp` (`onboard.go`): `ReloadProfile()` sends `8100`
  function 1 with `02` and then with `01`, with no wait between. When the
  first is refused nothing more is sent and the mode is unchanged. When
  the second fails it is sent once more, so the mouse is not left in host
  mode over one lost answer. An error that wraps `ErrHostMode` means the
  mouse may be in host mode: the way back failed twice, or the request
  for host mode got no answer at all (then the mouse is not asked again).
  The safety test allows function 1 only as these two requests, one after
  the other, and checks that the mode ends as onboard; the fake mouse
  takes function 1 and records the modes it was given.
- `internal/mouse` (`reload.go`): the reload follows every select: after
  a save that writes (also one that changes only a button), after the
  write back of a save whose read back differs, and after Restore default
  settings, also when it wrote nothing. A save that changes nothing
  selects nothing and sets no mode. Save and restore read the mode first
  and refuse a mouse that is not in onboard mode, so the reload never
  starts from host mode. A reload that fails is logged and the save
  stands; when the mouse may be left in host mode the log line says so
  ("the mouse may be left in host mode"). The reading of the outcome is
  taken after the reload, so a mouse left in host mode shows as such. The
  safety test of `internal/mouse` fails on a mode request that is not host mode right
  after a select followed at once by onboard mode, and no longer allows
  any request to `8071`.
- Not built: a way out for a mouse that is left in host mode. It reads as
  G HUB being in charge, and Commander writes nothing to it until it is
  back in onboard mode (switching it off and on, or G HUB handing it
  back).

## The Logitech LampArray Service (2026-12-04)

Approved on 2026-12-04, with the rules and texts below.

### Measured

On our mouse on 2026-12-04:

- The Windows service `logi_lamparray_service` (display name "Logitech
  LampArray Service") is installed with G HUB, has the start mode
  automatic and runs while G HUB is closed. While it runs it takes over
  switching the mouse's lamps on and off: feature `8071` function 5 then
  reads `00 02 06` and function 8, the lamp power mode, reads `00 03`
  (off), and the lamps stay off although the mouse is moved. Seen twice
  with the service running.
- With the service stopped, function 5 set to `01 00 06` (the mouse in
  control; a get then reads `00 00 06`) and function 8 set to `01 01` (the
  lamps on), the mouse ran a whole cycle by itself: power mode 1 (active),
  2 (idle) after 60 s, 3 (off) 240 s later, and 1 again on movement. Seen
  once, read every 15 s.
- Function 8: the get is `00`, and byte 1 of the answer is the mode (1
  active, 2 idle, 3 off). Function 5: the get is `00`, and byte 1 of the
  answer is who is in control: `00` the mouse, `02` what the service sets,
  `03` software for everything, with which the mouse neither dims nor goes
  off by itself.
- Function 7 (two timers) does not steer the mouse in onboard mode. It is
  not used.

### Rules

1. Commander never switches a service by itself: only when the user
   chooses the button.
2. Only the services of one fixed table can be read or switched. It has
   one entry: the name `logi_lamparray_service`, the display name
   "Logitech LampArray Service", the device the G703. A name that is not
   in it is refused before anything is asked of Windows.
3. Commander runs without administrator rights. For a switch it starts its
   own program file with administrator rights, which shows Windows'
   permission prompt. That run changes nothing but that service: it reads
   no settings, opens no device, writes no log and shows no window. A
   prompt that is refused counts as a failure, with nothing changed.
4. Switching off stops the service and sets its start to manual.
   Switching back on sets its start to automatic and starts it.
5. After switching off, and only when the mouse is found, in onboard mode
   and G HUB does not run, Commander reads `8071` functions 5 and 8. When
   function 5 does not read the mouse in control it sends `01 00 06`; when
   function 8 reads the lamps off it sends `01 01`. Values that are right
   already are left as they are. A failure here is logged and does not
   fail the switch.

### Texts (approved)

| Place | Text |
|---|---|
| Note while the service runs | The Logitech LampArray Service is running. It came with G HUB and can leave the lighting of the G703 off. |
| Button (a power symbol; this is its title and name) | Switch the service off |
| Under the button | Windows asks for permission. The service stops and no longer starts with Windows. You need it only to control Logitech devices from Windows Dynamic Lighting. |
| After switching off | The Logitech LampArray Service is off. The G703 controls its own lighting again. |
| Failed or refused | The service could not be switched off. Nothing was changed. |
| In the same place, while it is off | The Logitech LampArray Service is switched off. |
| Button beside it (a power symbol; this is its title and name) | Switch the service back on |
| After switching back on | The Logitech LampArray Service is on again and starts with Windows. |
| Switching back on failed or refused (added while building, in the style of the others) | The service could not be switched back on. Nothing was changed. |
| Tooltip and name of the "?" button, in both states (2026-12-08) | About this service |

The "?" button (2026-12-08): both states have a small square button "?"
(`bsmall bicon`) after the text and before the switch button, which is a square power button of the
same size (see `displaypad.md`). A click
makes the `serviceHelp` call with `{device: "g703"}`; Commander opens the
section `#logitech-lamparray-service` of `docs/vendor-services.md` on
GitHub in the user's browser through `Deps.Open`, as `openFolder` and
`openLog` open theirs. The address and the anchor are in the table of
`internal/winsvc`; the window never names one. A failure to open shows
nothing.

### As built

Built on 2026-12-04. The switch ran on a PC the same day, both ways, with
the permission prompt and the right lines after it. A first build read the
service's configuration into a buffer that was not aligned, which crashed
Commander as soon as the window opened; a test now reads a real service.

- `internal/winsvc`: the table (`Known`, `Lookup`, `ForDevice`) and
  `Control`, whose `State`, `Off` and `On` refuse a name outside the table
  with `ErrUnknown` before the backend is called. The backend on Windows
  uses the service control manager through `golang.org/x/sys/windows`,
  which the module already had; no dependency was added. `State` opens
  the service for its status and configuration only, which needs no
  administrator rights: installed or not, running (anything but stopped),
  and the start mode. `Off` stops the service, waits at most 20 s for it
  to report that, and only then sets the start to manual, so a stop that
  fails leaves the configuration as it was; when the start cannot be set,
  a service that ran is started again. `On` sets the start to automatic
  and starts the service; when it does not start, the start goes back to
  what it was. On other systems every service is not there and a switch
  is an error.
- `cmd/commander` (`service.go`, `service_windows.go`): the run with
  administrator rights is `commander.exe --service off <name>` or
  `--service on <name>`: exactly those three arguments, the name one of
  the table. It is the first thing `commander` tests, before the
  settings, the log, the lock and the tray. Its exit code is 0 when the
  change was made, 1 when it failed and 2 for arguments it does not take
  (nothing is asked of Windows then). (Since 2026-12-09 the code for
  arguments it does not take is 0x10FF0000, see below.) Commander starts it with
  `ShellExecuteEx` and the verb `runas`, hidden, waits at most 60 s for it
  after the prompt was answered and reads the exit code. A prompt that is
  refused (`ERROR_CANCELLED`) starts nothing.
- `internal/hidpp` (`rgb.go`): `LampControl` (function 5 with `00`),
  `GiveLampControlToMouse` (function 5 with `01 00 06`), `LampPower`
  (function 8 with `00`) and `SwitchLampsOn` (function 8 with `01 01`).
  None takes a value, so nothing else can be sent. The safety test allows
  functions 5 and 8 of `8071` with exactly these four parameter sets; the
  fake mouse answers the gets as measured and keeps what a set gives it.
- `internal/mouse` (`lamps.go`): `GiveLampsBack` is rule 5. While G HUB
  runs, or when that cannot be known, the mouse is not opened. The safety
  test of `internal/mouse` allows of `8071` only functions 5 and 8 with
  the same four parameter sets.
- `internal/control` (`service.go`): the call `service` with
  `{device: "g703"}` answers `{service, state}`, the state `running`
  (whatever the start mode), `off` (not running and the start manual) or
  `none` (not installed, disabled, stopped with an automatic start, or
  not readable). The call `switchService` with `{device: "g703", on}`
  starts the run with administrator rights, calls `GiveLampsBack` after a
  switch off, and answers with the state read anew; when the run did not
  report the change it answers `ok: false` with the sentence of the
  table. The window names the device, never a service: the table decides
  which service a device has. One switch runs at a time.
- `mouse.js`: all of it is on the Lighting tab, which shows while the
  mouse is connected and its profile can be read. While the service runs,
  a card on top of the tab holds the note, the button "Switch the service
  off" and the sentence under it. While the service is switched off (not
  running and the start manual), the same place holds one slim line, "The
  Logitech LampArray Service is switched off.", with a small button
  "Switch the service back on" beside it. A first build put the way back
  at the end of the tab behind a button "Advanced"; one function in two
  places was hard to find again. In any other state neither shows. The lines after a
  switch are the page's status line under the tabs, where the line after
  a save shows too. The state is read when the page is opened or
  refreshed (also when the window gets the focus back) and comes with the
  answer of every switch; nothing polls. While a switch runs, both
  buttons take no click.
- Only a run on a PC can show: the permission prompt and where it
  appears, the stop and the start of the real service, what Windows
  answers when G HUB itself runs, and the lamps after the two sets.

### The notice since 2026-12-09

The G703's notice is now the notice every device shares (`web/service.js`;
the form, the table per device, the settle time and the failure kinds are
described in `docs/design/displaypad.md`, "One notice for every device"
and "The switch no longer hangs the service"). It stays on top of the
Lighting tab. Since 2026-12-22 it shows there only while the service runs;
the Advanced tab has a card that also shows the service switched off
(`docs/UI-TEXT.md`, "A device page"). Some points of "As built" above no longer hold:

- The texts of 2026-12-04 above are replaced, and a switch that worked no
  longer writes a line into the page's status line: it shows as the next
  case. The texts (approved 2026-12-09), with `{service}` the name from the
  table of `internal/winsvc` ("Logitech LampArray Service"):
  - The service runs: Logitech's LampArray service ({service}) is running.
  - The service is switched off: Logitech's LampArray service ({service})
    is switched off.
  - The "?" while it runs: This service came with G HUB and can leave the
    G703's lighting off. Switching it off stops it and keeps it from
    starting with Windows. Windows asks for permission. You only need it
    to control Logitech devices from Windows Dynamic Lighting. Select the
    ? to read more.
  - The "?" while it is switched off: You only need this service to
    control Logitech devices from Windows Dynamic Lighting. Switching it
    back on makes it start with Windows again. Windows asks for
    permission. Select the ? to read more.
  - Buttons: Switch the service off, Switch the service back on. Name of
    the "?" button: About this service.
  - Switching off refused at Windows' prompt: You didn't allow the change
    at the Windows prompt, so the service is still running.
  - Switching on refused at Windows' prompt: You didn't allow the change
    at the Windows prompt, so the service is still off.
  - Switching off failed otherwise, also when the service does not
    respond: Logitech's LampArray service wasn't switched off and is still
    running.
  - Switching on failed otherwise, also when the service does not respond:
    Logitech's LampArray service wasn't switched on and is still off.
- "G703" in the texts is the device's name as Commander shows it, which
  the user can rename, as on the DisplayPad's page.
- The service has no case "taken": Commander does not measure whether the
  service has the mouse.
- The exit code of the run with administrator rights carries the failing
  step and Windows' error number (`cmd/commander/service.go`); 0 and 1
  keep their meaning. Arguments it does not take end with 0x10FF0000, a
  code no crash gives: 2 is also what a Go program that panicked ends
  with, so a plain 2 is now logged as an unknown code. `On` returns once
  the service reports that it runs, and neither switch is sent to a
  service that is starting or stopping.
- After a switch that may have sent the service a control, whether it
  worked or failed, the service is left alone for the settle time of
  10 s, and for 90 s plus that time when Commander stopped waiting for the
  run with administrator rights. These lengths are assumptions, measured
  only in part and only for Base Camp's service (see
  `docs/design/displaypad.md`).

## Idle times (2026-12-04)

Approved on 2026-12-04, with the rules and texts below.

### Measured

On our mouse on 2026-12-04:

- The profile sector (`0001` on our mouse) holds two timers. Bytes 28 and
  29 are the seconds of lying still until the lighting goes to its rest
  set (LED entries 2 and 3), little endian; the mouse came with 60. Bytes
  30 and 31 are the seconds after that moment until the lighting goes
  off, little endian; the mouse came with 240. libratbag (MIT license)
  names them `powersave_timeout` and `poweroff_timeout` in the profile
  struct of `src/hidpp20.h`.
- Written as 60 and 120 through the save path Commander already has
  (write the sector, read it back, select the profile, the onboard mode
  to host and straight back): the mouse went to rest about 60 s after it
  was let go and the lamps went off about 130 s after that, read every
  15 s, where it was 240 s before. Seen once.
- Not measured: times under 60 s, 0, and times above 600 s.
- The two timers of feature `8071` function 7 are others. They do not
  steer the mouse in onboard mode and are not used.

### Rules

1. A time is set only to 60, 120, 300 or 600 s, or left as the mouse
   holds it. Anything else is refused before any write.
2. A change of the times alters bytes 28 to 31 and the CRC of the profile
   sector and nothing else.
3. The times are saved by the tab's Save, in the write that carries the
   lighting: one write, its read back, the select and the reload. There is
   no request of their own.
4. A time the mouse holds that is not one of the four, such as the 240 s
   it came with, is offered as one more choice, so that opening and saving
   the page never changes a time by itself. Once another time is saved,
   that choice is gone.
5. Restore default settings brings the times back with the rest of the
   sector.

### Texts (approved)

| Place | Text |
|---|---|
| First choice | Dim the lighting after |
| Second choice | Switch the lighting off after another |
| Values for both | 1 minute, 2 minutes, 5 minutes, 10 minutes |
| Explanation (replaces the one of the second part) | When the G703 is idle, it switches to the lighting under Mouse idle. When you move it, the lighting under Mouse in use comes back. The G703 keeps the times itself, so they also work without Commander. (Since 2026-12-25; before, "When the G703 lies still, it switches to this lighting. When you move it, the lighting in use comes back.") |

Since 2026-12-07 the two choices stand in a card of their own, "Idle
times", with the explanation under them. The card shows with "Mouse in use"
and with "Mouse idle" (`window-redesign.md`, "Step 4, G703 Lighting and
Buttons").

Before that they had no heading of their own: they stood under "While lying
still", as "Mouse idle" was called then, between its explanation and the
choice of lighting. A first build gave them the heading "When the mouse lies
still" at the end of the tab; seen in the window that read as a second
subject, and the old explanation named a minute that is now a setting.

A time outside the four reads in whole minutes when it is that ("4
minutes"), else in seconds ("90 seconds").

### As built

Built on 2026-12-04, tested against fakes only; the one pair seen on the
mouse is 60 and 120.

- `internal/g703` (`idle.go`): `Profile.Idle()` reads the two times as
  `Idle{DimAfter, OffAfter}`, in seconds. `Profile.SetIdle` leaves a time
  that equals the one held untouched and takes any other only from
  `IdleTimes` (60, 120, 300, 600); else it changes nothing and gives
  `ErrIdle`. Tests on the exact bytes of each pair, on the CRC (`49 17`
  for our sector with 60 and 120, worked out apart from the package) and
  on which bytes change.
- `internal/mouse`: `Edit.Idle`, nil to keep the times as read. They are
  set with the buttons and the lighting before the sector is compared
  with what the mouse holds, so a refusal comes before the first write
  and times as read write nothing. The safety test fails when a change of
  the times alters a byte outside 28 to 31, 253 and 254, when it takes
  more than one sector write, when lighting and times of one save take
  more than one, and when a refused time writes anything.
- `internal/control`: the profile of `mouse()` and of `saveMouse` carries
  `idle`, `{dimAfter, offAfter}` in seconds. A saveMouse without it keeps
  the times as read. A time the mouse was not seen to take is the refusal
  "value". `testdata/golden.json` gained only the `idle` of the mouse
  answer.
- `mouse.js`: the two choices are dropdowns under the heading While lying
  still, after its explanation and before the choice of lighting, each
  with its text as its label. The times are part of the draft, so Save, the
  save bar and what follows a save or a restore treat them as
  the lighting. A dropdown lists the four and, in its place by length,
  the time the mouse holds when that is another: our mouse shows "4
  minutes" between "2 minutes" and "5 minutes" in the second dropdown
  until another time is saved.
- Only a mouse can show: that 300 and 600 behave as 60 and 120 did (they
  were never written), that the mouse takes the first time at 120 or
  more (only 60 was seen there), and a second reading of the one pair
  that was written.
