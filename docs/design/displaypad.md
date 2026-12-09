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
  program, open a website, with Hold while touched where it applies). The
  editor of the KB7's Buttons tab is used for it.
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
   same steps and the same pictures, drawn at 102 x 102. The editor, the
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
(and release, for Hold while touched) through the same step runner as the
KB7. Base Camp's processes (`Base Camp.exe`, `BaseCamp.UI.exe`,
`BaseCamp.Service.exe`, `MountainDisplayPadWorker.exe`, `Makalu Monitor.exe`)
make it let go. On Windows' lock notice the loop sends the panel black,
then the lock picture fitted to 800 x 240 (as Base Camp did, capture 63);
on the unlock notice the panel black and the key images again. A pad that
does not answer the start within 2 s is started
again after 5 s; nothing else is sent to it meanwhile.

### Window and texts (approved)

| Place | Text |
|---|---|
| Sidebar | DisplayPad · connected / not connected |
| Page lead | Mountain DisplayPad · 12 buttons with a screen each |
| Tabs | Buttons, Screen |
| Base Camp runs | Base Camp is running and controls the DisplayPad. Close Base Camp to use the DisplayPad here. |
| Not connected | DisplayPad not connected. |
| Screen tab heading | Brightness |
| Screen tab explanation | The brightness of the twelve screens. This applies to all game profiles. |
| Screen tab heading | Lock screen picture |
| Screen tab explanation | Shown over all twelve screens while Windows is locked. Without a picture they are black. |
| Buttons | Choose picture, Remove picture |
| No picture | No picture chosen yet. |
| Saved, pad connected | the pad shows it at once; no text |
| Saved, pad not connected | Saved. It goes to the DisplayPad when it is connected. |
| Pictures failed | Could not send the pictures to the DisplayPad. The reason is in the log. |

Everything else (the button editor, its steps and errors, Save, Cancel) uses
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
  makes the KB7's button editor (`buttons.js`) with one page of twelve
  places in two rows of six.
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
  and closes it; it is started again after 5 s, as after a start without an
  answer. Nothing is sent when Commander stops: the keys keep their last
  pictures.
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
4. Switching off stops the service and sets its start to manual, so it no
   longer starts with Windows. Switching back on sets its start to
   automatic and starts it.
5. A switch of this service sends no device anything. Once no program of
   Base Camp runs, the DisplayPad's loop takes the DisplayPad back by
   itself, as after Base Camp was closed.

### Window

- The notice shows on top of every tab of the DisplayPad's page (Buttons,
  Screen), above the tab's own content. It is always one line of one
  sentence, in one text size, with the "?" and the switch beside it, and
  it has three cases: the service runs, the service has taken the
  DisplayPad (an orange border), or the service is switched off (not
  running and the start manual). In any other state nothing shows. It has
  the G703's classes (`mpservice`, `mpserviceoff`).
- The page says nothing else about the service. What the case means and
  what the switch does is on the "?", on hover. A switch that worked shows
  as the next case and leaves no line. A switch that failed shows as its
  line, in red, in place of the sentence.
- While a switch runs the notice stays as it was before the click, and the
  banner about Base Camp does not come up.
- As on the G703's page, nothing about the service shows while the
  DisplayPad is not connected, unless Base Camp has it (the page then
  shows "Base Camp is running", and the service is often why). While the
  DisplayPad is switched off in Settings it has no page, and the service is
  neither read nor switched.
- The state is read when the page is made or refreshed (when Commander's
  state changes and when the window gets the focus back) and comes with
  the answer of every switch; nothing polls. While a switch runs, both
  buttons take no click.
- "DisplayPad" in the texts is the device's name as Commander shows it,
  which the user can rename.

### Texts (approved)

| Place | Text |
|---|---|
| The service runs | Mountain's Base Camp service (BaseCampService) is running. |
| Its "?" | This service also talks to the DisplayPad, so buttons and pictures can fail. Switching it off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Click to read more. |
| The service has taken the DisplayPad | Mountain's Base Camp service (BaseCampService) is running. Commander can't use the DisplayPad. (The second sentence stays together and goes to a line of its own when the notice is too narrow.) |
| Its "?" | Switching this service off stops it and keeps it from starting with Windows. Windows asks for permission. You only need it for Base Camp. Click to read more. |
| Button in both | Switch the service off |
| Switching off failed or refused | The service wasn't switched off and is still running. |
| The service is switched off | Mountain's Base Camp service (BaseCampService) is switched off. |
| Its "?" | You only need this service for Base Camp. Switching it back on makes it start with Windows again. Windows asks for permission. Click to read more. |
| Button | Switch the service back on |
| Switching back on failed or refused | The service wasn't switched on and is still off. |
| Name of the "?" button | About this service |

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

### Not tried

The real service, the permission prompt and the DisplayPad after a switch
were not tried on a PC when this was built; the tests use fakes.
