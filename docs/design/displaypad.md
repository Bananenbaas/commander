# The Mountain DisplayPad in Commander

Status: approved on 2026-12-02, texts included. Built on 2026-12-02.

## Intent

We have a Mountain DisplayPad: twelve keys, each with a small screen.
It comes into Commander for more buttons in Star Citizen, buttons that change
with the game later, starting desktop programs, DayZ macros, and later the
time and CPU, GPU and RAM use. Mountain's own software, Base Camp, starts with
Windows, sends pictures to the pad every second and starts a row of `netstat`
processes; Commander is to do the job instead (decided on
2026-12-02: keep Base Camp installed, set its service to manual start and
switch off its start with Windows).

## What is known

`docs/DISPLAYPAD.md`: start, key reports, key images (102 x 102, 15 ms per
key) and brightness, measured on our pad. The pad keeps no image and no
action: Commander has to run for the buttons to show and to work.

## Goals (step 1, this design)

- The DisplayPad is a device in the window, under KB7 and G703: connected,
  not connected, or used by Base Camp.
- A DisplayPad page with, per game profile (Desktop, StarCitizen, DayZ, and
  any new one), twelve buttons in two rows of six, as on the pad.
- A button is made and edited as a KB7 screen button is: title, label,
  color, symbol or picture, and its steps (press keys, wait, start a
  program, open a website, with While you hold it where it applies). The
  Buttons page of the KB7 is used for it.
- When the game profile changes (a game starts or ends), Commander sends
  the twelve pictures of that game profile (about 0.2 s).
- A Screen tab with the brightness, 0 to 100 %, sent when the pad is
  connected and when it is saved.
- A picture while the PC is locked, as Base Camp has (wanted
  too): chosen on the Screen tab, drawn over the whole panel (800 x 240)
  when Windows locks; the buttons come back when it unlocks. Without a
  chosen picture the pad goes black while the PC is locked.
- While Base Camp runs (any of its processes or its service), Commander
  leaves the pad alone, as it does with the KB7 and Swarm II, and takes it
  back when Base Camp has closed.

## Step 2, not in this design

Buttons that change by themselves: the time, CPU, GPU and RAM use, values
from Star Citizen. The pad takes a picture in 15 ms, so once a second for a
few buttons is no load; it gets its own design.

## Non-goals

- Base Camp's sleep timer and its keyboard layout setting.
- Anything stored in the pad: it stores nothing that Commander needs.
- The Everest Max: a design of its own after the DisplayPad.

## Approaches

1. **One button system for both devices** (proposed): the DisplayPad's
   buttons are stored and edited like the KB7's screen buttons, with the
   same steps and the same pictures, drawn at 102 x 102. The Buttons page, the
   steps, the symbols and the tests are shared. Costs: the KB7's button
   code has to learn a device with one page of twelve.
2. A separate, simpler editor for the DisplayPad. Faster at first, but a
   second set of words and screens for the same thing, which the text guide
   rules out ("A new device gets no words of its own").

## Design

### Configuration folder

`displaypad/<game profile>.toml`, one file per game profile, named after the
game profile's file in `games/` (`desktop.toml`, `sc.toml`, ...), with
`[[button]]` entries as in a KB7 layout but with `position` 0 to 11 only
(0 at the top left, 6 the first of the bottom row) and no `page`.
`displaypad/settings.toml` holds `brightness` (0 to 100) and `lock_picture`
(a path relative to the folder, the picture copied into `displaypad/` as
the KB7's own pictures are). A game profile without a file shows twelve
empty buttons.

### Runtime

A second loop, apart from the KB7's, owns the pad: it starts it (`11 80 00
00 01`), sends the pictures of the active game profile one key at a time
after each answer, reads the key reports and runs a button's steps on press
(and release, for While you hold it) through the same step runner as the
KB7. Base Camp's processes (`Base Camp.exe`, `BaseCamp.UI.exe`,
`BaseCamp.Service.exe`, `MountainDisplayPadWorker.exe`, `Makalu Monitor.exe`)
make it let go. On Windows' lock notice the loop sends the panel black,
then the lock picture fitted to 800 x 240 (as Base Camp did, capture 63);
on the unlock notice the panel black and the key images again. Commander
waits up to 2 s for the start reply. If the first start gets no answer,
Commander closes the pad and sends the same start 1 s later. If that try
also gets no answer, the window shows "Not responding". Further tries
are 5 s apart. Commander sends only the start until the pad answers.

### Window and texts (approved)

| Place | Text |
|---|---|
| Sidebar | DisplayPad · connected / not connected |
| Page lead | Mountain DisplayPad · 12 buttons with a screen each |
| Tabs | Buttons, Screen |
| Base Camp runs | Base Camp is running and controls the DisplayPad. Close Base Camp to use the DisplayPad here. |
| Not connected | DisplayPad not connected. |
| Screen tab heading | Brightness |
| Screen tab explanation | The brightness of the 12 screens. This applies to all game profiles. |
| Screen tab heading | Lock screen picture |
| Screen tab explanation | Shown over all 12 screens while Windows is locked. Without a picture they are black. This applies to all game profiles. |
| Buttons | Choose picture, Remove picture |
| No picture | No picture chosen yet. |
| Saved, pad connected | the pad shows it at once; no text |
| Saved, pad not connected | Saved. It goes to the DisplayPad when it is connected. |
| Pictures failed | Could not send the pictures to the DisplayPad. The reason is in the log. |

Since 2026-12-25 the game profiles stand above the tabs on every tab, with a dot
at the active one while the DisplayPad is connected, as on the KB7's page. The
KB7 alone has numbered places and the count of them (`one-profile.md`). A button can
be dragged onto a game profile in the row, as before.

Everything else (the Buttons page, its steps and errors, Save, Cancel) uses
the texts the KB7's Buttons tab has.

## Open for the implementation

The names, how the KB7's button code is shared, the tests (a fake pad that
records every report), and the picture size handling (102 x 102 in place of
the KB7's size).

## As built

- Code: `internal/displaypad` (the protocol, the loop, the pictures),
  `device.OpenPair` (the two collections with overlapped I/O),
  `layout.LoadPad` and `store.SavePadButtons` / `SavePadSettings`,
  `internal/session` (Windows' lock notices), `run.Steps` (the KB7's step
  runner, shared), `control` (the calls) and `gui/web/displaypad.js`, which
  gives the Buttons page every device shares (`web/buttons/`) one page of
  twelve places in two rows of six.
- A key's picture is the KB7's drawing (built-in style or own picture)
  fitted into 102 x 102 on black; the lock picture is fitted into 800 x 240
  on black.
- `lock_picture` is relative to the configuration folder, like a button's
  picture; Choose picture copies it into `displaypad/`.
- Without a saved brightness nothing is sent for it; the Screen tab shows
  100 % until one is saved.
- A game profile's file is named after its file in `games/` in lower case;
  a game still built from a layout uses the layout's file name. Should a
  game's file be called `settings.toml`, its buttons are in the settings
  file too.
- After a save only the keys whose picture changed are sent; a new game
  profile sends all twelve. A key whose picture cannot be drawn goes black
  and the others are sent.
- An image the DisplayPad does not take within 2 s shows "Pictures failed"
  and closes the pad. Commander tries again after 5 s. When Commander
  stops, the keys keep their last pictures.
- Base Camp counts as running when one of its five programs runs;
  `BaseCamp.Service.exe` is the program of its service.

### Desktop's buttons for a game profile without its own (approved 2026-12-02)

- A game profile without DisplayPad buttons of its own (no
  `displaypad/<game>.toml`, or one without buttons) shows Desktop's buttons
  while it is active. Once it has at least one button of its own it shows
  only its own twelve places; empty places stay empty. Removing all its
  buttons makes it show Desktop's again. Desktop always shows its own.
- The loop follows this for the pictures it sends and the steps a key
  press runs (`layout.Pad.ShownFile`). Two game profiles that both show
  Desktop's buttons show the same file, so a switch between them sends
  nothing; a switch that changes the file sends all twelve, and a save
  that changes it (a first button, or the last one removed) too.
- The game profile page, under "What each device does", has plain rows
  below the KB7's, in its style: the DisplayPad's for every game profile
  while the sidebar lists the DisplayPad, and the G703's for every game
  profile while the sidebar lists the G703. For a game profile other than
  Desktop the `gameProfile` call says which DisplayPad row (`displaypad`:
  `own` or `desktop`); Desktop's row is always "Uses this profile's buttons", as Desktop
  always shows its own.
  The Everest Max has the same row for its lighting. It comes with the answer's
  `lighting`, a list with a device's id and `uses` (`own`, `desktop` or
  `desktop-none`), so the window names no device there.
- The DisplayPad page keeps the grid of such a game profile empty and
  editable (adding a button gives it its own) and shows a note under it.

| Place | Text |
|---|---|
| Game profile page, DisplayPad row | DisplayPad · Uses Desktop's buttons |
| Game profile page, DisplayPad row | DisplayPad · Uses this profile's buttons |
| Game profile page, G703 row | G703 · Not affected |
| DisplayPad page, game profile without buttons of its own | This profile has no buttons yet. The DisplayPad shows Desktop's buttons while it's active. |

## The Base Camp service (2026-12-08)

Mountain Base Camp installs one Windows service, `BaseCampService` (display
name the same, program `BaseCamp.Service.exe`). It starts with Windows and
also talks to the DisplayPad, so buttons and pictures can fail while it
runs. Its program is one of the five that count as Base Camp running
(`procs.BaseCamp`), so while it runs Commander leaves the DisplayPad to it
and the page shows "Base Camp is running".

### Rules

The rules of the G703's Logitech LampArray Service hold unchanged
(`docs/design/g703-lighting.md`, "The Logitech LampArray Service"):

1. Commander never switches the service by itself: only when the user
   chooses the button.
2. The service is an entry of the one table in `internal/winsvc`: the name
   `BaseCampService`, the device `displaypad`. The window names the device,
   never a service; the table decides which service it has.
3. A switch goes through the same run with administrator rights
   (`commander.exe --service off BaseCampService` or `--service on
   BaseCampService`), which shows Windows' permission prompt and changes
   nothing but that service. A prompt that is refused changes nothing.
4. Before switching off, Commander saves the startup type for this service
   in its settings and keeps it through retries. It asks Windows to stop
   the service first. After a stop, Windows error 1061 or 1053 on the stop,
   or a wait that runs out, it sets the startup type to Manual. If that
   fails after a completed stop, Commander tries to start the service again
   if it was running. The exit code carries both failures if two steps fail.
   Switching back on starts the service and restores Automatic, Automatic
   (Delayed Start), or Manual. Only On accepts an extra argument, `delayed`
   or `manual`. Commander uses Automatic without a saved value and clears
   the saved value after a successful On. It leaves Disabled services alone.
5. A switch of this service sends no device anything. Once no program of
   Base Camp runs, the DisplayPad's loop takes the DisplayPad back by
   itself, as after Base Camp was closed.

### Window

- Since 2026-12-22 the notice shows only while the service runs, and the
  page's Advanced tab has a card with the same line and buttons that also
  shows the service switched off. The rule for every device is in
  `docs/UI-TEXT.md`, "A device page". Where the points below say otherwise,
  that rule holds. The card also shows while the DisplayPad is not connected.
- The notice shows on top of every tab of the DisplayPad's page (Buttons,
  Screen), above the tab's own content. It is the notice every device
  shares (`web/service.js`, see "One notice for every device" below): one
  card, one line of text in one size, then the "?" and the switch. While the service runs,
  an orange border shows when it has taken the DisplayPad. The card also
  shows a stopped service set to Manual or one that still starts with Windows.
  If Commander can't read the service, the card shows that and leaves out
  the switch.
- The page says nothing else about the service. What the case means and
  what the switch does is on the "?", on hover. A switch that worked shows
  as the next case and leaves no line. A switch that failed shows as one
  red sentence in place of the line, for as long as the case stays.
- The banner "Base Camp is running and controls the DisplayPad. Close Base
  Camp to use the DisplayPad here." never shows while the notice shows, in
  any case, with a failed switch, and while a switch runs: one message
  about one thing. It shows only when no notice shows at all. Its other
  uses (the pictures failed, not connected) are as they were.
- As on the G703's page, nothing about the service shows while the
  DisplayPad is not connected, unless Base Camp has it. While the
  DisplayPad is switched off in Settings it has no page, and the service is
  neither read nor switched.
- The state is read when the page is made or refreshed (when Commander's
  state changes and when the window gets the focus back) and comes with
  the answer of every switch. While a switch runs, the switch button takes
  no click.
- "DisplayPad" in the texts is the device's name as Commander shows it,
  which the user can rename.

### Texts (approved, 2026-12-09)

`{service}` is the service's name from the table of `internal/winsvc`
(`BaseCampService`); without it the parentheses are left out.

- The service runs: Mountain's Base Camp service ({service}) is running.
- The service has taken the DisplayPad: the same sentence, then
  Commander can't use the DisplayPad. (This second sentence stays together
  and goes to a line of its own when the notice is too narrow.)
- The service is switched off: Mountain's Base Camp service ({service}) is
  switched off.
- The "?" while it runs: This service also talks to the DisplayPad, so
  the DisplayPad's buttons and pictures may not work. Turning it off stops
  it and keeps it from starting with Windows. Windows asks for permission. You only need
  it for Base Camp. Select the ? to read more.
- The "?" while it has taken the DisplayPad: Turning this service off
  stops it and keeps it from starting with Windows. Windows asks for
  permission. You only need it for Base Camp. Select the ? to read more.
- The "?" while it is switched off: You only need this service for Base
  Camp. When you turn it back on, it starts with Windows again if it
  did before. Windows asks for permission. Select the ? to read more.
- Buttons: Switch the service off, Switch the service back on. They are the
  title and the accessible name of the power button (see below).
- Name of the "?" button: About this service.
- Switching off refused at Windows' prompt: You didn't allow the change at
  the Windows prompt, so the service is still running.
- Switching on refused at Windows' prompt: You didn't allow the change at
  the Windows prompt, so the service is still off.
- After a failed Off with Manual confirmed: Mountain's Base Camp service
  is still running. It won't start with Windows anymore. Restart the PC to stop it.
- When the service won't stop and Manual fails, the usual failure sentence
  continues with "It still starts with Windows."
- Stopped with Automatic: Mountain's Base Camp service has stopped, but it
  still starts with Windows.
- If the read fails: Commander couldn't check whether Mountain's Base Camp
  service is running.
- Switching off failed otherwise: Mountain's Base Camp service wasn't
  switched off and is still running.
- Switching on failed otherwise: Mountain's Base Camp service wasn't
  switched on and is still off.

The texts of 2026-12-08 for a failed switch ("The service wasn't switched
off and is still running." and "The service wasn't switched on and is
still off.") are replaced by these.
### The service's name and the "?" button (2026-12-08)

- The three standing texts name the service as `services.msc` shows it, so
  users find it there. The name comes from the table of `internal/winsvc`
  (its `Display`, `BaseCampService`), which the `service` call's answer
  carries as `service`; the page puts it in place of `{service}` and does
  not hold the name itself. Without a name in the answer the parentheses
  are left out.
- Every case has a small square button "?" (`bsmall bicon`, the look of
  the step buttons Up, Down and Remove) after the text and before the
  switch button. Its accessible name is "About this service" and its
  tooltip is the case's own text from the table above. A click makes the `serviceHelp` call with the device; Commander opens the
  section `#base-camp-service` of `docs/vendor-services.md` on GitHub in
  the user's browser through `Deps.Open`, as `openFolder` and `openLog`
  open theirs. The address and the anchor are in the table; the window
  never names one. The G703's notice has the same button.

### One notice for every device (2026-12-09)

The DisplayPad and the G703 had a copy each of the notice, with different
structure and texts. There is one now, `web/service.js`
(`window.CommanderService`), which both pages make with their device's id.
Its table `DEVICES` has one entry per device: the device's product name
(which the name the user gave it replaces), how the texts name the
service, the second sentence of the case "taken" (only for a device where
Commander measures that its vendor's software has it; today the DisplayPad,
from `pad().baseCamp`), the "?" texts per case, and any wording specific
to a program. The sentence forms are
shared: "{phrase} ({service}) is running.", "{phrase} ({service}) is
switched off.", the two sentences of a refused prompt and the two of any
other failure. A device added to Commander adds its entry and gets the
same notice; a test keeps one entry per device of the table of
`internal/winsvc`.

The form: one card (`card mpservice`, with `mpservicewarn` in the case
"taken"), one `<p>` line, then a row with the "?" (`bsmall bicon`, named
"About this service", its tooltip the case's text, a click makes the
`serviceHelp` call) and the switch, a square icon button of the same size
(`bsmall bicon bpower`) that holds the power symbol (IEC 5009) as inline
SVG built with `createElementNS`, stroke `currentColor`. Its title and
accessible name are the case's button text ("Switch the service off" or
"Switch the service back on"). The symbol is lit with `--link` while the
service runs (cases running and taken, class `lit`), has the color of the
"?" while it is switched off, and shows the usual dimmed look while a
switch runs or the service settles (`aria-disabled`, `aria-busy`). Every sentence is a span of
its own (`mpservicesent`) that keeps its width in the line, so the text
breaks between two sentences, and inside one only when it is wider than a
whole text column. The buttons always stand to the right of the text, in
the same card row, at every window width, and keep their natural width;
only the text wraps, in a column that takes the remaining width. Measured
on 2026-12-09 with the window from 800 to 1600 px wide: the buttons sit
beside the text in every case, their top 4 px above the first line's
glyphs as at one line, and at 800 and 900 px a sentence wider than the
column breaks inside.
### What happened on 2026-12-09

On a PC the service was switched on from the window, and about one second
later "Switch the service off" was clicked. Windows' event log recorded
that the service failed to stop, with a `NullReferenceException` in
`BaseCamp.Service.BaseCampService.OnStop()`, three seconds after its
start. From then on the service stayed running and refused every control
(Windows error 1061, `ERROR_SERVICE_CANNOT_ACCEPT_CTRL`, also from
`services.msc`) until its process was ended. Commander's log said only that
the run with administrator rights ended with code 1, and the window showed
the same red sentence after every try. After the switch off, the banner
about Base Camp also showed above the notice for some seconds.

### The switch no longer hangs the service (2026-12-09)

- Commander never sends a stop or a start to a service that is not ready
  for it. `winsvc` reads whether the service is starting or stopping
  (`State.Pending`: Windows' START_PENDING, STOP_PENDING, PAUSE_PENDING
  and CONTINUE_PENDING) and sends such a service nothing. Switching off
  waits up to 20 s for the service to stop after Windows accepts the request.
  A stop that fails with 1061 or 1053 or runs out of time still allows a
  change to Manual in the same run with administrator rights. The exit
  code records whether that worked. Commander's window checks the startup
  type again before it suggests a restart. It clears that advice as soon
  as the service stops or starts with Windows again.
  Switching on returns once it reports that it runs (at most 20 s). A
  start that does not reach running is a failure of its own step.
- After a switch that may have sent the service a control, whether it
  worked or failed, Commander leaves the service alone for a settle time
  (`serviceSettle` in `internal/control`, 10 s): a switch asked in that
  time does not reach the run with administrator rights, whatever the
  window does (a second window, a window opened anew, a fast double
  click), and neither does one while a switch of the service runs or while
  it is starting or stopping. A failure counts too because the stop may
  have worked before setting the start failed, or the service may still be
  starting when the wait for it ran out. Only a switch known to have sent
  nothing lets the next follow at once: the prompt was refused, the
  service was starting or stopping, or it could not be opened or read.
  When Commander stopped waiting for the run with administrator rights
  (after 60 s), that run may still be going: the service is then left
  alone for the longest time the run can take (`winsvc.LongestSwitch`,
  90 s) plus the settle time. The length of the settle time is an
  assumption: what was measured is only that a stop one to three seconds
  after the start crashed the service, not that a service is as fragile
  after a switch that failed. `LongestSwitch` assumes that Windows answers
  each control within its default 30 s. Both can be measured and changed
  later.
- The `service` call's answer has `busy` while Commander does not switch
  the service, with `busyMs`, the time until the settle time is over when
  that is known. The notice shows its switch button blocked then (the busy
  look, no text), also in a window opened or refreshed in that time, and
  reads the service again when the time is over, or after 2 s while it
  has no time (a switch in another window, a service starting or
  stopping).
- A switch that failed says why. The run with administrator rights still
  writes no log and shows nothing; its exit code carries the failing step
  (open, status, stop, wait for stop, set start, start, wait for start),
  Windows' error number, and whether the service did not report in time or
  was starting or stopping (the encoding is documented in
  `cmd/commander/service.go`). Commander's log names the step and the
  error with its symbolic name, for example `service BaseCampService not
  switched off: stop: Windows error 1061
  (ERROR_SERVICE_CANNOT_ACCEPT_CTRL)`. The `switchService` answer has
  `failure`: `refused` (the user did not allow the prompt),
  `notResponding` (Windows error 1061 or 1053, or the service did not
  report in time), `manualFailed` (the stop and the change to Manual both
  failed) or `other`, and the notice shows the sentence for it.

### Not tried

The real service, the permission prompt and the DisplayPad after a switch
were not tried on a PC when the notice was first built; the tests use
fakes. The changes of 2026-12-09 were not tried on a PC either.
