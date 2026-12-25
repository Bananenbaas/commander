# Commander's window

Design for the window in which a user sets up Commander without editing
files. Status: approved 2026-11-22; part 2 (the window
shell and its pages without editing) is implemented, its desktop check is still
to do; part 3 (saving and the Buttons tab) is implemented, its desktop check is
still to do; part 4 (the Lighting tab) is implemented, its desktop check is
still to do; part 5 (game profile pages, the Mixer and Profile tabs) is
implemented, so all five parts are done and the desktop checks of parts 3 to 5
are still to do. Builds on
[`commander-tray.md`](commander-tray.md),
[`commander-update.md`](commander-update.md), [`lighting.md`](lighting.md),
[`pages-lighting-mixer-names.md`](pages-lighting-mixer-names.md) and
[`screen-app.md`](screen-app.md).

## Intent

Commander does a lot for the KB7 today, but all of it is set up in TOML files
by hand: buttons on three pages with actions and pictures, layered lighting,
stored lighting, the profile names and switching to a profile while a program
runs. The tray menu only reloads, applies, and holds a few settings. Earlier
designs kept deferring "the GUI" to later; this is that design.

Two things shape it:

- **It is for an average gamer.** Someone who has never seen a TOML file must
  be able to set up everything that works today, in words a gamer uses
  ("When Star Citizen starts, switch to this"), not in protocol or file terms.
- **Commander is meant to grow into one program for gaming devices from
  different makers.** The Mountain Everest Max and DisplayPad are the next
  devices wanted. Each maker ships its own software today, and those programs
  know nothing about each other. Commander should let devices of different
  makers work together, switching together per game. Only the KB7 exists
  today, but the window must be built as "a system with devices" from the
  start, so a new device adds a page and changes nothing else.

## Goals

- **Everything that works today can be set up in the window**, plus game
  profiles (below). Nothing needs a file editor any more.
- **Game profiles.** A game profile names the program that starts it and, per
  device, which of that device's profiles to use, or "don't switch". When the
  program starts, every device switches together; when it ends, everything
  goes back to the default game profile, "Desktop". A user with one device
  never has to make a game profile.
- **Device profiles** are the building blocks: per device, reusable, not tied
  to a game. For the KB7 they are its five profile slots.
- **Saving puts it on the device.** The user presses Save; Commander writes
  the configuration and does the reload or the apply that the change needs.
  The user never chooses between "reload" and "apply".
- **Previews from the real code.** The button grid is drawn by the same code
  as `kb7screen preview`, the keyboard picture by the same code as
  `light-preview`, so what the window shows is what the device will show.
- **Looks like commander.work.** The site's colors, Barlow Condensed for
  headings, the cut-corner buttons, a light and a dark theme.

## Non-goals for now

- Devices other than the KB7. The structure is ready for them; their pages
  come with their own designs and measurements.
- Linux. There is no tray program there today and none comes with this.
- Sharing or importing profiles from other people, a profile store, cloud
  anything.
- New features for the KB7 itself. The window sets up what works today.
- Game functions by name ("landing gear") that follow a game's key bindings;
  actions remain keys, waits, programs and links.

## Anti-goals

These would make it a failure even if it works:

- **Showing protocol or file terms to the user**: report IDs, slot numbers
  of pictures, `switch_when_running`, layer stacks on the first screen of the
  lighting tab, TOML errors without saying which field in the window is wrong.
- **The maker as structure.** A Mountain device must work in the window
  exactly like a Turtle Beach device; the maker appears at most as a detail on
  the device page.
- **A browser.** The window is a normal Windows window: own icon, own title
  bar, no address bar, no tab. No web server, no open port, no page from the
  internet.
- **Touching the keyboard from the window.** All keyboard work stays with the
  supervisor and its run loop; the window only writes configuration and asks
  for a reload or apply. The hardware safety rules in `DEVELOPMENT.md` are not
  reopened by this design.
- **Breaking hand-edited configurations or the command line.** `kb7screen`
  keeps reading the same files and keeps working without Commander.
- **Templated styling** such as a thick colored stripe along one side of the
  selected item.

## Constraints

- Go, built with `CGO_ENABLED=0`; dependencies kept to the minimum
  (`DEVELOPMENT.md`). Commander is a windowless Windows program with a tray
  icon and a supervisor that owns the keyboard
  (`commander-tray.md`).
- The KB7 has five profile slots, three pages of twelve positions in a grid of
  three columns and four rows (page 3 position 11 excluded), and 15 picture
  slots shared by all pages and profiles (`pages-lighting-mixer-names.md`).
  The window refuses a sixth KB7 profile or a sixteenth picture with a plain
  sentence.
- The active profile cannot be read from the keyboard, only followed
  (`screen-app.md`).
- Today at least one KB7 profile must remain without a program, for the
  desktop (`layout.Load` refuses otherwise); game profiles replace that rule
  (see Switching rules).
- Every lighting effect already declares its settings (`light.Spec`, with a
  `Kind` per setting: color, color list, number, choice, duration, chord,
  name). The advanced lighting editor draws its fields from those
  declarations, so a new effect needs no window code.
- The mixer page follows Windows by itself while Commander runs; it has no
  settings today.

## Approaches considered

How the window is built:

| Approach | For | Against |
|---|---|---|
| **A Windows window hosting WebView2** (chosen) | The site's CSS carries over almost as is, light and dark included; lists, drag and drop, text fields and color pickers exist; previews are the PNGs the preview code already makes; new device pages are cheap | One new dependency (a Go binding to WebView2 without cgo); needs the WebView2 runtime, which ships with Windows 11 and an updated Windows 10; Linux would need another route later |
| Gio, a GUI toolkit in pure Go | No outside rendering engine; full control of every pixel | Many controls built by hand (sortable lists, text fields with selection, color picker, key recording); several times the work; every new device page costs more; the site's style redone in code |
| Native Windows controls | No new dependency at all | Cannot carry this style; looks like stock Windows |
| Fyne | A full toolkit | Needs cgo |

Chosen binding: `github.com/wailsapp/go-webview2` (MIT): it builds without
cgo and, without the `native_webview2loader` build tag, uses the WebView2
runtime installed in Windows instead of loading an embedded Microsoft DLL
from memory. A probe on our machine (2026-11-22, runtime 157) opened
a window, passed a message from the page to Go and closed cleanly.

Chosen: WebView2. The door to Gio is kept
open: the window talks to Go through a narrow, fixed set of calls (below), so
switching later means rebuilding the screens, not Commander.

How the main window is organized (sketches compared):

| Option | Chosen |
|---|---|
| **Sidebar** with game profiles, devices and Commander's settings; the selection on the right | yes |
| A home screen with a tile per device, each opening full-window | no: back-and-forth for every change |
| Game first: pick the game profile, a tab per device inside it | no: odd for a user with one device and no game profiles |

How a button is edited: **an edit panel to the right of the grid** (chosen),
not a pop-up, because a user usually fills a whole page in one go and
should keep seeing the other buttons.

How lighting is edited: **simple first, the layers behind "Advanced"**
(chosen), not the layer stack on the first screen, because most users want
"a wave in my colors with WASD white" and should not have to think in layers.

## Design

### The window and the tray

- The tray icon stays, with its menu. A new first item, **Open Commander**,
  opens the window; so does a left click on the icon (the right click keeps
  the menu). Closing the window leaves Commander running in the tray. With
  unsaved changes the window stays open and the save bar asks first. A second
  Open Commander brings the open window to the front.
- **The window is a process of its own** (chosen on
  2026-11-22): Open Commander starts `commander.exe` again in window mode,
  and that process talks to the running Commander over a named pipe that
  only the signed-in user can open. The Go binding to WebView2 ends the
  process with `os.Exit` on most WebView2 errors, so in the Commander
  process itself a failing window would drop the keyboard without the clean
  stop (held keys, stored lighting). In a process of its own, a failing or
  closed window never touches the keyboard. The window process ends when
  its window is closed or when Commander quits.
- Tray items that are settings (Start with Windows, Check for updates automatically) also
  appear on the window's Settings page; both stay in step.
- When the WebView2 runtime is missing, Open Commander shows a message box
  that says so and links Microsoft's download page; the tray keeps working.

### Layout of the window

```
+----------------------------------------------------------------+
| [helmet] COMMANDER        ● Running · Star Citizen     - [] x  |
+----------------+-----------------------------------------------+
| GAME PROFILES  |  KB7                                          |
|  Desktop  def. |  Turtle Beach Command Series                  |
|  Star Citizen  |  [DESKTOP 1] [SC FLIGHT 2] [SC MINING 3] [+]  |
|  + New         |  BUTTONS  LIGHTING  MIXER  PROFILE  DEFAULTS  |
| DEVICES        |  ---------------------------------------------|
|  KB7 connected |  (tab content)                                |
|  DisplayPad    |                                               |
|   not conn.    |                                               |
| COMMANDER      |                                               |
|  Settings      |                                               |
|  Updates       |                                               |
+----------------+-----------------------------------------------+
```

- **Title bar**: the helmet, the name, and what runs now ("Running · Star
  Citizen", or what is wrong, with the red state the tray icon shows today).
- **Sidebar**: game profiles (Desktop first, marked default; the active one
  marked), devices (a mark before each name, no words beside it: see
  `window-redesign.md`, "The sidebar, step 1"), Commander's Settings and
  Updates.
- **Device page**: name and a one-line description of what it can do, the
  device's profiles as cut-corner chips (the KB7 shows its slot number), and a
  tab per capability the device has. The KB7 has Buttons, Lighting, Mixer,
  Profile, Screen and Advanced. The Logitech G703, the second device (built
  2026-12-01, design in `g703.md`), has Buttons, Sensitivity and Advanced and no
  chips: Commander shows the one onboard profile in use. Its line under the
  heading reads "Logitech G703 LIGHTSPEED · wireless mouse · battery 100%".
  The G703 is in the sidebar once it answered in this run or the
  configuration folder holds `g703/`.
- **Capabilities, not devices, own the tabs.** A device declares what it has
  (a touchscreen with buttons, per-key lighting, a mixer, a profile name), and
  the page is built from those parts. The DisplayPad's buttons with own
  pictures are expected to reuse the button editor.

### Game profile page

- Name.
- **Linked program**: a program, picked from the programs running now or
  by browsing to an `.exe`.
- **What each device does**: per known device, one of its profiles or
  "(don't switch)", with an Edit link to that device profile. A device that is
  not connected keeps its choice.
- When the program ends: back to Desktop.
- Desktop is the default game profile: it has no program and cannot be
  deleted. Its page has the Name as every game profile's, so it can be
  renamed (its id stays `desktop`); a file without a name shows "Desktop".
  It names a profile for every device (it has no "don't switch") and
  decides what each device shows when no game runs. Desktop and a game may
  use the same device profile.
- Save, Delete.

Switching rules (settled in the implementation, approved with this document):

- **The game started last wins**, per device. When it ends, the most
  recently started game that still runs takes over again, else Desktop. A
  game with "don't switch" for a device leaves that device to the game below
  it in this order, or to Desktop.
- The rule "at least one KB7 profile without a program" goes: programs now
  belong to game profiles, and Desktop always names a KB7 profile.
  `layout.Load` and `DesktopProfile` change with it, and `kb7screen run`
  follows the same rules.

### KB7, Buttons tab

- Page chips 1, 2, 3, and the grid of the selected page drawn as the keyboard
  will show it (three columns, four rows). Clicking a button selects it;
  clicking an empty spot starts a new one there. Dragging a button to another spot
  moves it (to an empty spot) or swaps the two.
- Since 2026-12-25 the page shows what is set and a popup changes it. Beside or
  under the grid stand the large preview, with Copy to..., Move to..., and
  Delete, and two cards: what the button shows, and what it does. Each has
  Change.
- The popup takes a new button through three steps, and Change opens the part it
  belongs to:
  - What this button shows: a text, a plugin's value (DisplayPad only), or a
    picture (a PNG).
  - How this button looks: an icon, a color from a palette or any color, a size and a
    font, with the text dragged on the preview; for a picture, which part of it
    shows.
  - What this button does: a list of steps: press keys, wait, start a program,
    open a website, file, or folder, a plugin's action, another game profile, a
    status light. **Record keys** records a key combination or a sequence with
    its pauses; **Add step** adds one by hand. Steps can be reordered and
    removed. Keys are shown as key caps, never as codes. Under the steps stands
    When to run: when you press it, after you hold it (the `confirm`
    duration), or while you hold it (the `hold` mode).
- Save in the popup saves the button at once. What is moved, copied, or deleted
  on the page waits for the save bar.

### KB7, Lighting tab

- A live preview of the keyboard on top, animated, drawn by the lighting
  engine.
- **Simple view** (default):
  - Base effect as cards: One color, Wave, Breathing, Off; with its colors
    and speed.
  - Extras with a tick: Ripple when a key is pressed; Highlight keys (pick
    keys on the picture, one color); Status lights (each a name, the key that
    flips it, the keys it lights, a color).
- **Advanced** opens the full layer stack: a list of layers, top first, with
  on/off and drag to reorder; the selected layer's settings drawn from its
  effect's `Spec`; where a layer shows is picked by clicking keys on the
  picture. A stack that the simple view cannot show (more than one base
  effect, layers in an order the simple view does not produce, settings it
  does not have) opens in Advanced directly, with a note why.
- **When Commander is not running** the keyboard shows: a still of this
  lighting (the default), or one color with a brightness (`[stored_light]`).

### KB7, Mixer tab

Shows what the keyboard's mixer page follows: the system volume and the
programs with sound, with their levels, live. Nothing to set today; the tab
says that the keyboard follows Windows by itself while Commander runs, and
that this applies to all game profiles.

### KB7, Profile tab

The profile's name on the keyboard, its slot (1 to 5), which game profiles
use it, Duplicate (into a free slot) and Delete (refused while a game profile
uses it, naming which). The tab is gone since 2026-12-25: a game profile is
managed on its own page (`one-profile.md`, "Duplicate").

### KB7, Advanced tab

The keyboard defaults, the keyboard as it was before using Commander: when
they were saved and their kind, Restore keyboard defaults (behind a
question), Put Commander profiles back while Commander is not using the KB7,
and saving the keyboard as it is now as the defaults (behind a question).
The tab edits nothing and has no draft, so it also shows when the folder
does not load. The notice that the KB7 no longer has the Commander profiles
is a bar at the top of the KB7 page, on every tab, with its two choices.
Design and texts: [`defaults.md`](defaults.md).

Since 2026-12-01 the texts of the window and the tray follow
[`docs/UI-TEXT.md`](../UI-TEXT.md); the texts quoted in this document are
as they were designed. The tab now speaks of the "default settings" and of
"your Commander settings": its buttons are "Restore default settings" and
"Restore Commander settings", the notice's are "Restore Commander settings"
and "Keep the KB7 as it is", and the tray item "Apply buttons" is "Save to
the KB7". Beside Desktop the sidebar says "active" when it is active, and
nothing otherwise.

### Settings and Updates

- **Settings**: Start with Windows; the configuration folder (with "Open
  folder"); Open log; theme: follow Windows (default), light, dark.
- **Updates**: the running version, Check for updates automatically, Check
  now, and when one is found, Update to v… with the same confirmation as the
  tray. All behavior as in `commander-update.md`, except that Check now
  here says its result under the button and shows no balloon.

### Look

The site's tokens, in `site/style.css`, carried over: dark `--bg #080c18`,
raised `#10172a`, lines `#222c47`, text `#e8edf7` and muted `#9ba8c2`, accent
`#00aaff` with ink `#00121c`, warm `#ff9a3d`; and the light set. Barlow
Condensed SemiBold (already bundled, with its license) in capitals for
headings, tabs, chips and buttons; the system font for body text. Buttons and
chips have the cut corner of the site's buttons and of the KB7 button style.
The selected sidebar item has a soft accent background, no side stripe. The
theme follows Windows unless the user chooses.

A reference mock-up was approved during the design; it used
`site/img/panel.png` as the button grid.

### Files: what the window reads and writes

- **KB7 device profiles stay the layout files they are today**, one per slot,
  in the configuration folder, so `kb7screen` keeps working on the same
  folder. (Changed since: the KB7's settings are kept per game profile in
  `kb7/profiles/`, and the first save rewrites an older folder; see
  `one-profile.md`, "As built". `kb7screen` reads both forms.)
- **Game profiles** go in a subfolder `games/` of the configuration folder,
  one TOML file per game profile: its name, its program, and per device the
  device profile (for the KB7 by slot number) or nothing for "don't switch".
  Desktop is `games/desktop.toml`. A subfolder, not a `games.toml` next to the
  layouts, because released `kb7screen` and Commander versions read every
  `*.toml` directly in the folder and refuse a file without `profile`; they
  never look into subfolders. `kb7screen run` reads `games/` too, so the
  command line switches profiles as Commander does.
- **Existing `switch_when_running`** is migrated all at once, the first time
  the window saves anything: every layout's program becomes a game profile
  with only the KB7 in it, Desktop is created from today's desktop profile
  (`DesktopProfile`), and `switch_when_running` is removed from the layouts.
  Until then the window shows those programs as game profiles read from the
  layouts. After the migration, a program found both in a layout (added by
  hand) and in `games/` is a load error that names both files.
- **Hand-written files lose their comments on save** (chosen).
  The TOML library cannot keep comments, key order or formatting. Before the
  window overwrites a file for the first time, it copies the original to
  `backup/` in the configuration folder (with the date in its name), and says
  so once. Every setting is carried across, including fields the window has
  no control for, such as a button's firmware `label`.
- **Writing**: the window never writes a file that does not load. A save
  builds the new file, loads the folder with it through the same code `run`
  uses, and only then replaces the file (write to a temporary file, then
  rename). A load error is shown at the field it concerns.
- **After a save** Commander decides: a change to actions, lighting layers or
  game profiles is a reload; a change to titles, looks, positions, pages,
  stored lighting or profile names needs an apply, which the supervisor
  already does (pause the run, apply, start again). The status in the title
  bar shows it ("Putting buttons on the KB7…"), and once the work says how
  far it is, the progress line. Meanwhile a dialog holds the window (see
  "Progress of work on the keyboard").
- **Files edited by hand** while the window is open: the window notices the
  change and reloads its view; unsaved edits in the window are kept and the
  user is told the file changed.

### Progress of work on the keyboard

An apply of 13 pictures takes about 50 s and restoring the keyboard defaults
about 17 s, so both say how far they are. The approved lines, word
for word:

| Stage | Line |
|---|---|
| `pictures` | `Sending pictures to the KB7: 7 of 13` |
| `buttons` | `Writing buttons: profile 2 of 3` |
| `stored` | `Writing lighting and names` |
| `defaults` | `Restoring keyboard defaults: profile 2 of 5` |
| `finishing` | `Finishing` |

Since 2026-12-01 the lines follow [`docs/UI-TEXT.md`](../UI-TEXT.md)
(decision 6): `Saving buttons: profile 2 of 3`, `Saving lighting and names`
and `Restoring default settings: profile 2 of 5`; the other two stay. The
line after a save on the Buttons, Lighting and Profile tabs is `Saving to
the KB7`.

- **Where it comes from.** `apply` reports before each picture upload (the
  count is over the pictures this run sends; those already on the keyboard
  are left out), before the tables of each profile it writes, once for the
  stored lighting and the names, and before its last switch. Restoring the
  defaults reports each of the five profiles, also one that holds its
  defaults already, so the bar moves evenly. The factory reset takes a few
  seconds and reports nothing. The keyboard is written profile by profile,
  so an apply over several profiles goes from pictures to buttons and back
  to pictures; the counts go on where they were.
- **Reporting only.** The reporter travels in the context of the work
  (`apply.WithProgress`). A report is made between two keyboard calls and
  sends nothing: no call to the keyboard is added, left out or moved.
- **One line, made once.** `control.ProgressText` makes the line. The window
  gets it with the state, and the title bar, the status under the KB7 item
  of the sidebar and the tray tooltip show the same line. The count in a
  line names the picture or profile being worked on, one more than those
  done. `kb7screen apply` and `kb7screen defaults` print the lines.
- **The dialog.** While Commander works on the keyboard the page could
  still be clicked, and a click made then was carried out afterward, when
  the user no longer expected it. So the window is held for as long as
  the work lasts (decided on 2026-11-30): the page is dimmed and
  blurred, and a small dialog comes over it. Its approved texts,
  word for word: the heading `Working on the KB7`, the line with the bar,
  which is the progress line unchanged or `One moment` while the work has
  not said how far it is, and under them `Keep the keyboard plugged in.
  This closes by itself when it is done.` It has no button while it shows
  the work. It closes by
  itself when the work is done, also when the work failed: the error shows
  where it showed before. Nothing behind it can be clicked or reached with
  the keyboard, Escape does not close it, and Ctrl+S saves nothing
  meanwhile.
- **A save that did not reach the KB7** (approved on 2026-12-08) is the
  one end the dialog says itself. When a save to the KB7 that was asked
  for (a save in the window, the tray's Save to the KB7 or Try again)
  fails after the configuration loaded, the state's `keyboard.saveFails`
  grows and `keyboard.owed` is set, and the dialog turns into
  `Could not save to the KB7. The KB7 isn't responding. Your changes are
  kept in Commander and go to the KB7 when it responds again.` with
  **Try again** and **Close**, the focus on Try again. The middle sentence
  is for a keyboard that timed out or was disconnected
  (`keyboard.noAnswer`); for any other error it is the reason Commander
  gives (`keyboard.saveError` without the call names): `The KB7 isn't
  connected.` for no KB7, `More than one KB7 is connected. Unplug all but
  one.` for more than one (both `keyboard.notConnected`, which shows no
  advice line under the text), else the error in plain words. For firmware
  Commander doesn't support (`keyboard.unsupported`) the dialog says only
  `Could not save. Commander doesn't support the KB7's firmware yet.` The device's name
  in these texts is the KB7's entry among the state's devices. Try again
  makes the `saveToKB7` call, the request of the tray's Save to the KB7,
  and the dialog waits again; Close, or Escape, lets go of the window,
  also while the KB7 is still away after the save. A try Commander makes
  by itself shows the dialog as any work and does not turn it into this
  end. Until the save is on the KB7, its page shows the notice
  `Not sent to the KB7 yet. It goes there when the KB7 responds again.`
  with **Try again**, in the bar of the notice of a changed keyboard,
  which wins when both apply. How Commander tries again is in
  `internal/supervisor` (`retryOwed`).
- **It follows the state.** The dialog is up while the phase of the state
  is `applying`, whoever started the work: a save, the Advanced tab, the
  notice, or the tray menu while the window is open. A window opened during
  the work shows it too.
- **And the reload.** A save that the KB7 takes without an upload has
  Commander reload the configuration, and the keyboard is away for 2 to 3
  seconds while the new loop opens it (decided on 2026-12-06). The dialog
  is up then too, with `One moment` for its line, because the state says
  `reloading`: the supervisor sets `State.Reloading` when a reload stops a
  loop that had the keyboard in use on a profile, and ends it with the
  loop's first status that says more than that it looks for the keyboard
  (in use, not responding, or left to Swarm II), with any other phase, or
  after 15 s, when the keyboard was unplugged or switched off meanwhile.
  It does not come at the start, after switching the KB7 on, for a reload
  while the keyboard is not connected, at rest or while the KB7 is not
  listed. It comes for every reload of a keyboard in use, also one from the
  tray menu or a request file: the page cannot be used meanwhile either
  way. A reload whose configuration does not load keeps the old loop and
  shows its error as before.
- **It does not blink.** It comes once the work has lasted 150 ms, so work
  that is over at once shows nothing, and once up it stays at least 400 ms.
- **It does not hold the window for ever.** When a call fails because the
  connection to Commander is gone, the dialog closes and that call's error
  shows as before. When no state at all arrives for 180 s while it is up,
  it closes and the page says `Commander did not report back. Check the
  tray icon.` until the next state arrives.
- **The focus.** The dialog is a modal `dialog` element, named by its
  heading and described by its line, which is a polite live region. The
  focus goes to the dialog itself, and when it closes back to the control
  that had it, or the one drawn in its place, else to the selected tab.
- **The bar.** One piece of the window draws the line and the bar under
  it, in the dialog only: filled as far as `done` of `total` when the stage
  counts (a `progressbar` with its value, labeled by the line), and a bar
  that only moves for `stored` and `finishing` and before the first report.
  The bar has the accent color on a track in the line color and the cut
  corner of the buttons; the dialog has the cut corner too. The fade of the
  dialog and the movement of the bar are left out for a user who asked
  Windows for less motion.
- **What the tabs still say.** The Advanced tab has no line "Working on the
  KB7" any more: it would repeat the heading of the dialog. The Buttons,
  Lighting and Profile tabs keep their line after a save that goes on the
  keyboard ("Putting the buttons on the KB7"), which shows before the
  dialog comes, and have no bar of their own.
- **Not more than needed.** The supervisor passes on at most about ten
  reports a second, and always a change of stage. A state that differs from
  the one before only in the progress redraws the title bar, the sidebar's
  status and the dialog; no tab reads its data again for it. The tray shows
  no balloon for progress.

### The narrow set of calls

The window's pages talk to Commander only through these calls (names
indicative), carried over the named pipe, so a later move to another toolkit
replaces the window process and keeps these:

- `state()`: devices with their capabilities and connection, game profiles,
  the run state; plus a push when any of these change. While Commander works
  on the keyboard and the work has said how far it is, it carries
  `progress`: `stage` (`pictures`, `buttons`, `stored`, `defaults` or
  `finishing`), `done` and `total` (`total` is 0 for a stage without a
  count) and `text`, the line to show. Without progress the field is left
  out. `status` is that same line then. `devices` lists the devices of the
  sidebar, the KB7 first, each with `id` (`kb7`, `g703`), `name`, `known`
  (it has a place in the sidebar) and `connected`. Making the list never
  opens a device; the state call starts one ping of the G703 on a goroutine
  of its own, and a change it finds comes as an event.
- `mouse(device)`: the G703 as read now: found, who is in charge (`mouse`
  or `ghub`), the profile sector as plain data (the bytes read, report
  rate, DPI steps, default step, the six buttons), whether its default
  settings exist and when they were saved, the battery, and the DPI values
  and report rates the mouse offers. It opens the mouse, reads, and closes
  it.
- `saveMouse(profile)`: writes the profile into the mouse, with the bytes
  it was read from: refused, with a code, when the mouse holds something
  else by now, G HUB is in charge, or a value cannot be stored. The first
  save saves the default settings first. The answer carries the mouse as
  read after the write.
- `restoreMouseDefaults(device)`: writes the G703's default settings back,
  and answers with the mouse as read after it.
- `deviceProfile(device, id)` and `saveDeviceProfile(...)`: a device profile
  as plain data, and saving it with the result (ok, or errors per field).
- `gameProfiles()` and `saveGameProfile(...)`, `deleteGameProfile(...)`.
- `renderButtons(device, profile, page, draft)`: the grid as an image from a
  draft not yet saved; `renderButton(...)` for one.
- `lightFrames(draft)`: frames of the lighting preview for a draft.
- `effects()`: the effect `Spec`s, for the advanced lighting editor.
- `runningPrograms()`, `pickProgram()`, `pickPicture()`: the program list and
  the file dialogs.
- `recordKeys(start|stop)`: key recording for an action.
- `settings()` and `saveSettings(...)`; `checkUpdate()`, `installUpdate()`.
  `checkUpdate()` answers in the window only: its outcome is the answer of
  the call (the update on offer, none, or the error), and no balloon is
  shown for it.
- `mixer()`: live levels for the Mixer tab.
- `defaults(device)`: whether the keyboard defaults exist, the date they
  were saved, their kind, `rest` (Commander does not use the keyboard) with
  `restKind`, changed, and busy while Commander works on the keyboard.
- `restoreDefaults(device)`, `putProfilesBack(device)`, `keepAsIs(device)`,
  `saveDefaultsAgain(device)`: hand the request to Commander and answer at
  once; the outcome comes with the state. `device` is optional and, when
  given, must be `kb7`. `state()` carries `rest`, `restKind` and `changed`
  for the keyboard.
- `factoryReset(device)`: hands the factory reset the user confirmed to
  Commander, in the same way (see `defaults.md`).

No call writes to the KB7 directly: that is Commander's supervisor's work.
The G703 has no loop, so `saveMouse` and `restoreMouseDefaults` write to it
themselves, one at a time, while the window shows its work dialog.

## Testing

- The Go side of every call has unit tests without a keyboard, as today:
  loading and saving profiles and game profiles, refusing what does not load,
  the migration of `switch_when_running`, the reload-or-apply decision.
- `games/` gets tests in `layout` like the layout files, including the
  switching order with two games running and "don't switch".
- A folder touched by the window still loads in the released `kb7screen`
  (the `games/` subfolder is ignored there).
- Saving a hand-written file keeps every setting, makes the backup once, and
  drops only comments and formatting.
- The pages get a desktop checklist, run on Windows 11 with the KB7, as the
  tray had: every tab, every save path, a game starting and ending, the
  window closed and opened, missing WebView2, light and dark.

## Open for the implementation

- Which Go binding to WebView2 (it must build with `CGO_ENABLED=0`), and how
  the window's message loop sits next to the tray's.
- The exact names and data shapes of the calls.
- How the pages are written (plain HTML, CSS and JavaScript without a build
  step, like the site, is the default; anything else needs a reason).
- How key recording reads keys (the Raw Input code in `internal/keys` reads
  the KB7 only; recording on any keyboard may need more).
- The symbol set shown in the look picker.
