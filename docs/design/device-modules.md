# Device modules: devices that can be put in and taken out

Status: approved on 2026-12-02, with the decisions
and the added texts at the end. Phase 1 (the golden test, the interface,
the registry, the switches, renaming and the DisplayPad's move) and phase 2
(the G703's module) are built, and so are steps 1 to 5 of phase 3 (the KB7's
module, designed in "Phase 3: design" below); see "As built". The
checklist of phase 3 was run on a real KB7 on 2026-12-05.

## Intent

Decided on 2026-12-02: the device library must be modular, so that devices
can be put in and taken out, because otherwise Commander becomes a program
that supports a thousand devices and grows huge. Agreed meaning:

1. In code, every device is a module behind one interface. The core
   (supervisor, control, window, tray) knows only a registry of modules,
   never a device by name.
2. In Settings the user switches support per device module on or off.
   Off means no scanning, no loop, and the device appears nowhere else in
   the window.

Not meant: downloadable device code. Device modules write to hardware, so
they stay inside Commander with its safety rules and its tests. Plugins
never talk to a device, and that stays.

## Goals

- One Go interface per device module, plus optional capabilities.
- A registry compiled in from the modules present: one list in one file.
- Modules per protocol family, with a model table where a family has more
  than one model (the device test already handles 244 Razer models in one
  code path, `screen/internal/deviceread/razer_products.go`). Model tables,
  pictures and fonts are data, never code.
- A "Devices" section in Settings with one switch per module.
- The existing devices move in the decided order: DisplayPad, G703, then
  the KB7 on a branch of its own. Each move keeps behavior identical,
  pinned by the existing tests plus a golden state test added first.
- New devices after that, as modules: Razer, Gigabyte RGB Fusion 2
  lighting, G703 lighting.

## Non-goals

- Loading device code at run time (Go plugins, DLLs, scripts) or a
  separate program per device.
- A shared HID scan in the moves: they keep today's opening.
- Changing a protocol, timing or allowed command during a move.
- A slimmer build per device set (build tags); the size below shows no
  need now.

## Anti-goals

- A switch that changes files: a module that is off keeps its files
  untouched, and game profile saves keep their device parts.
- A model table that widens what Commander sends: a row only picks from
  what the module's code allows, and the code's check (`displaypad.Allowed`,
  the `hidpp` safety test, `razerAllowlist`) stays in front of every write.
- A plugin that reaches a device through a module.
- Weaker tests: a source-shape test a move has to change keeps every text
  and rule it pins.

## How the three devices are wired today

| Part | KB7 | G703 | DisplayPad |
|---|---|---|---|
| Protocol | `proto`, `keyboard`, `device` | `hidpp`, `g703` | `displaypad` (proto, `Allowed`), `device.OpenPair` |
| Who runs it | `supervisor` runs `run` (loop, 2 s poll), stops it for `apply` | `mouse.Owner`, on demand, no loop | `displaypad.Run`, started by `cmd/commander/pad_windows.go` |
| Vendor software | Swarm II (`procs.Swarm`, `access`) | G HUB (`procs.GHub`) | Base Camp (`procs.BaseCamp`) |
| Default settings | `defaults`, `apply`, rest and changed markers, factory reset | `g703/defaults/` by `mouse` | none (the pad keeps nothing) |
| Game profiles | `layout.Game.KB7`, `run` follows `switch_when_running` | not followed ("(don't switch)") | own following in the loop (`layout.StartOrder`) |
| Files | layouts, `games/`, `kb7/settings.toml` (`store`) | `g703/defaults/` (`mouse`) | `displaypad/` (`layout/displaypad.go`, `store/displaypad.go`) |
| Control | most of `control`: state, profiles, lighting, defaults, mixer, screen | `control/mouse.go`: `mouse`, `saveMouse`, `restoreMouseDefaults`, `checkMouse` | `control/displaypad.go`: `deviceProfile`/`saveDeviceProfile` with `device: "displaypad"`, `saveDisplayPad`, `renderLockPicture`, `SetPad`; branches in `buttons.go`, `move.go`, `games.go` |
| Window | `kb7Page`, notices, progress in `app.js` | `mouse.js` | `displaypad.js`; both use the Buttons page in `buttons/` |
| Tray | tooltip, balloons, "Save to the KB7", "Restore Commander settings" | battery in the tooltip and its own icon (`internal/battery`, built in `c479d83` while this draft was written) | none |

The core names each device in many places: `control.Deps` has `Mouse` and
`PadReload`, `Service` has `mouse*` and `pad*` fields, `state()` builds the
device list by hand, `Handle` has one `case` per device call, `app.js` has
`mouseListed`, `padListed`, one `navItem` block per device and a fixed
`renderMain` chain, and `cmd/commander` wires the pad's loop, its reload
and its plugin values by hand. The KB7 is the deepest: `supervisor.New`
also takes the per-user lock that stops a second Commander, and the tray's
tooltip and balloons are built from the supervisor's state.

## Design

### Packages

```
internal/module/              interfaces, registry, the on/off settings glue; no device code
internal/modules/displaypad/  the DisplayPad module: wiring of internal/displaypad
internal/modules/logitech/    the G703 module (HID++ family): wiring of mouse, hidpp, g703
internal/modules/kb7/         the KB7 module: wiring of supervisor, run, apply, defaults, light
cmd/commander/modules.go      the list of modules built in
```

The protocol packages stay where they are, so their safety tests do not
move: `displaypad`, `hidpp`, `g703`, `keyboard`, `proto`, `device`.

### The interface

```go
package module

type ID string // stable: settings.toml, page id, calls, folder ("kb7", "g703", "displaypad")

// Info describes a module without touching a device; there while it is off.
type Info struct {
	ID     ID
	Name   string  // switch label and sidebar name: "KB7"
	Lead   string  // the page's lead line, shown under the switch
	Order  int     // place in the sidebar and in Settings
	Vendor Vendor  // the software that has the device while it runs
	Models []Model // the model table, from data
}

type Vendor struct {
	Name      string   // "Swarm II", "G HUB", "Base Camp"
	Processes []string // procs.Swarm, procs.GHub, procs.BaseCamp
}

type Model struct {
	VID, PID uint16
	Name     string   // "Mountain DisplayPad"
	Kind     string   // "keyboard", "mouse", "keypad", "lighting"
	Usage    uint16   // the HID collection to open; 0: the module's choice
	Allowed  []string // names from the module's code list of reads and writes
}

// Module is one protocol family.
type Module interface {
	Info() Info
	// Identify: this module's devices in the list Windows keeps
	// (device.ListHID); nothing is sent. For a later shared scan.
	Identify(list []device.HIDCollection) []Model
	// Start begins the work and returns at once: a loop (KB7, DisplayPad)
	// or nothing until a call (G703). Never called while off.
	Start(ctx context.Context, h Host) (Instance, error)
}

// Host is what the core gives a module; never another module.
type Host struct {
	Dir, Version string
	Logf         func(format string, args ...any)
	Running      func(names []string) (map[string]bool, error) // procs.Running
	NewSteps     func() *run.Steps        // a step runner of its own
	Plugins      Plugins                  // Fill, Press, Action, Signals
	WatchLocks   func(func(locked bool))  // Windows' lock and unlock
	Changed      func()                   // queue a state event
	ReloadAll    func()                   // game profiles changed: all reload
	Notify       func(title, text string) // a tray balloon
}

// Instance is a module that is on and started.
type Instance interface {
	Stop(wait time.Duration) bool // as on quit today: keys let go, device closed
	Reload()                      // read the folder again; never blocks
	Entry() Entry                 // sidebar entry; never opens the device
	State() any                   // its part of the state event, under its ID
	Calls() map[string]Call       // window calls it answers; unique over all modules
}

type Entry struct {
	Known, Connected bool
	Status, Tone     string // "connected" / "ok", "not connected" / "warm", ...
}

type Call func(ctx context.Context, args json.RawMessage) (any, error)
```

Per point of the brief: **discover and identify** is `Identify`, which
reads only what Windows keeps; in the moves each module keeps its own open
(`run` polls, `displaypad.Open`, `hidpp.Open` on demand). **Open and
close** stay inside the module; the core only calls `Start` and `Stop`, so
a module that is off never opens anything. **Vendor software** is
declared in `Info.Vendor` and checked by the module as today (`access`,
`mouse.ghubRunning`, the pad loop); the core uses the name only in texts.
**State** is `Entry` for the sidebar and `State` for the page (today
`keyboardInfo`, `mouseOut`, `padInfo`). **Page and calls**: the page id
is the module ID; `control.Handle` looks in `Calls` before its own
`switch`.

Optional capabilities, found with a type assertion on the Instance:

```go
type Buttons interface { // the shared Buttons page, web/buttons
	Places() [][2]int                            // today kb7Places, padPlaces
	Render(b layout.Button) (image.Image, error) // at the device's size
	Profile(args json.RawMessage) (any, error)   // deviceProfile
	SaveProfile(args json.RawMessage) (any, error)
	Accepts(from ID, b layout.Button) (layout.Button, error) // move and copy rules
}
type Lighting interface { // KB7 today; RGB Fusion 2 and G703 later
	LightingInfo() any
	Light(args json.RawMessage) (any, error)
	SaveLight(args json.RawMessage) (any, error)
	Frames(args json.RawMessage) (any, error)
}
type Battery interface { // the core's internal/battery reads it every 5 minutes
	BatteryDevice() battery.Device // ID, Name, a read-only Read; already device-agnostic
}
type Defaults interface { // default settings snapshot and restore
	DefaultsInfo() (any, bool, error)
	RestoreDefaults()   // a request; the outcome comes with the state
	SaveDefaultsAgain()
}
type FactoryReset interface{ FactoryReset() } // only the confirmed call reaches it
type Games interface {
	GameRow(g *layout.Game) string // "DisplayPad · own buttons"
	Active(g *layout.Game)         // the core's active game profile, once it has one
}
type Leader interface{ ProfileChanged() <-chan int } // "Follow the profile of"
type Tray interface { Tip() string; MenuItems() []tray.Item }
```

Game profile following: today the KB7's `run` and the pad's loop each
follow the running programs, and the moves keep that. When the approved
"Switching game profiles" design is built, the core owns the active game
profile and calls `Games.Active` on every module that is on: a step of its
own, after the KB7 move.

### Registration

`cmd/commander/modules.go` is the only place that names modules:

```go
var modules = []module.Module{kb7.Module{}, logitech.Module{}, displaypad.Module{}}
```

`module.NewRegistry(modules, off)` checks that IDs and call names are
unique and sorts by `Order`. Taking a module out is deleting its line, its
import and its folder under `internal/modules/`; a test fails when a
folder there is missing from the list. No `init()` registration: the list
is plain to read.

### Settings: on and off, and where it is stored

In `%APPDATA%\Commander\settings.toml`, next to the theme, written by
`appdata` only:

```toml
[devices]
off = ["g703"]
```

The list holds the modules that are off. A missing table means every
module is on, which is today's behavior, so an update changes nothing.
Unknown ids are kept (a module taken out and put back stays off). Why not
the configuration folder: which devices are on this PC is a fact of the
PC, as Start with Windows is; the folder holds what the user made and
can be copied. The folder's one-writer rule is not touched.

A new call `setDevice {id, on}`. Off: save, `Stop` the instance as quit
does for that device, queue a state event. The KB7 is refused while
Commander saves to it or restores its default settings; an upload is never
cut short. On: save, `Start`, queue a state event. No question before
either, as the same switch undoes it (to be confirmed).

What off means everywhere:

| Place | While the module is off |
|---|---|
| Scanning and loops | never started; nothing is opened or sent |
| Sidebar | no entry |
| Game profile pages | no row for the device |
| Button move and copy | not a target |
| Calls of the module | refused with "not available", as today without a device |
| Battery setting, "Follow the profile of" | not offered; a saved choice of it counts as Off or None and is kept |
| Tray | its tooltip part and menu items are gone |
| Plugins | still run; values are not drawn on that device |
| Its files | kept, never written; game profile saves and deletes treat them as today |

### How the window learns which pages to show

The state event's `devices` gets one entry per module that is on, in
`Order`, with today's fields (`id`, `name`, `known`, `connected`) plus
`status` and `tone`; a new `modules` list has every module built in, for
Settings (`id`, `name`, `lead`, `on`). Each page script registers itself
by id (`window.CommanderPages.displaypad = { create: ... }`); `app.js`
keeps one `listed(id)` in place of `mouseListed` and `padListed`, draws
the sidebar by walking `devices`, and `renderMain` opens
`CommanderPages[page]` when it is listed. With the KB7 off, the window
opens on the first listed device, else Settings. The page scripts stay in
`internal/gui/web/` and all load; one that is off is never created.

### Changes in supervisor, control and app.js

**supervisor**: no change for the DisplayPad and G703 moves. In the KB7
move it becomes the KB7 module's engine, unchanged inside; the per-user
lock moves out of `supervisor.New` into `cmd/commander`, because a second
Commander must be stopped also when the KB7 is off. The folder's run lock
stays with the KB7 module.

**control**: `Deps.Mouse` and `Deps.PadReload` become `Deps.Modules`. The
`mouse*` and `pad*` fields of `Service` move into the modules.
`state()` fills `devices` and `modules` from the registry and adds each
`State()` under its id (`displaypad` stays the key it is today). `Handle`
tries the registry's calls first; the shared calls with a `device`
argument (`deviceProfile`, `saveDeviceProfile`, `renderButton`,
`placeButton`, `saveDeviceProfiles`) dispatch to the `Buttons` capability
of that device. `Reload` and `Apply` become `ReloadAll`, so a KB7 save
still reloads the pad. `games.go`'s `padShows` becomes `GameRow`.

**app.js**: generic sidebar, `listed`, page registry, `buttonTargets`
built from the devices that have `Buttons`, a "Devices" section in
`settingsPage`. `games.js` already asks `listed(id)`; it keeps doing so.

**cmd/commander**: `pad_windows.go` moves into the DisplayPad module; the
tray's tooltip, balloons and KB7 menu items come from `Tray` in the KB7
move.

## Migration plan

Before the first move, on `main`: add `internal/module` (unused), the
`[devices]` table in `appdata`, and a golden test in `control` that
records the state JSON and the answers of every device call for fixed
fixtures (KB7, G703 fake, pad status). Each move must pass it with no
change except the added `status`, `tone` and `modules` fields.

### 1. DisplayPad (first)

**Moves**: `cmd/commander/pad_windows.go`, `control/displaypad.go`, the
pad branches of `buttons.go`, `move.go` and `games.go`, and `padListed`,
its `navItem`s and `padPage` in `app.js`. `displaypad.Run`, `Allowed` and
the proto stay. **Risk**: low to medium; only wiring moves. What can break:
the reload fan-out (a KB7 save must still reload the pad), the plugin
values signal to the pad, the stop order on quit (window, pad, plugins),
the lock notices. **Guarded by**: `internal/displaypad` (`loop_test`,
`fake_test`, `draw_test`, `crop_test`, `title_test`, `plugin_test`),
`control` (`displaypad_test`, `move_test`, `games_test`, `crop_test`),
`store/displaypad_test`, the layout tests, the golden test,
`gui/displaypad_test` and `gui/move_test`. Those two `gui` tests check the
source of `app.js` (`navItem("displaypad", ...)`); they are rewritten to
the new shape in the same commit, keeping every text they pin. New tests:
while off, `Open` is never called (a fake that fails the test), there is
no entry, calls are refused, and a game profile save leaves the pad's
files as they are.

### 2. G703

**Moves**: `control/mouse.go` (the three calls, `checkMouse`, `noteMouse`,
`mouseEntry`, `mouseOut`) into the Logitech module; `mouse.Owner` stays.
`Defaults` over `g703/defaults/`; `Battery` hands the `battery.Device`
that `cmd/commander/battery.go` builds by hand today. **Risk**: low; no
loop. The battery's device list must keep its order and its read on a
device change. Also guarded by `internal/battery`, `control/battery_test`,
`cmd/commander/battery_test` and `gui/battery_test`. **Guarded by**: `hidpp` (`safety_test`, `hidpp_test`,
`features_test`, `onboard_test`), the `g703` tests, `mouse` (`safety_test`,
`save_test`, `restore_test`, `files_test`, `import_test`),
`control/mouse_test`, the golden test, the `gui` tests of `mouse.js`.

### 3. KB7 (last, own branch)

**Moves**: the supervisor behind the KB7 module; the KB7 parts of
`control` (state `keyboard`, `profiles`, `kb7`, the profile, screen,
mixer, lighting, defaults and factory reset calls, progress); the tray's
tooltip, balloons and two menu items; `kb7Page`, the KB7 notices and the
progress parts of `app.js`. `kb7screen` keeps calling `run` and `apply`
directly. **Risk**: high. The per-user lock moves (with `newWithRetry`
after an update); the factory reset must stay reachable only from the
confirmed call; the KB7 status strings move from `app.js` to Go and must
stay byte for byte; the rest and changed notices, apply progress, the
mixer. **Guarded by**: `supervisor_test`, `factoryreset_test`,
`progress_test`, `run_test` and its siblings, `control_test`,
`lighting_test`, `defaults_test`, `profile_test`, `screen_test`,
`texts_test`, `cmd/commander/commander_test` (tooltip and balloons), the
golden test, the `gui` source tests. Merged only after going
through a checklist on the keyboard, one step at a time.

### 4. New devices, as modules

Razer (a family module with the 244-model table as data, reads first as
in the device test), Gigabyte RGB Fusion 2 (lighting only), G703 lighting
(the Logitech module's `Lighting`). Each with its own design.

## Model tables as data

One file per family in the module's package, for example
`internal/modules/razer/models.toml`, built in with `go:embed` and read at
start; its header names its source (OpenRazer and the commit), as
`razer_products.go` does now. A row names only reads or writes that the
module's code lists; an unknown name or field, or a product id twice,
refuses the whole table, at start and in a test. The code's check before
every send stays. Pictures and fonts are data the same way, as the four
title fonts are today. Later, only if wanted, the same file
could be read from `%LOCALAPPDATA%\Commander\data\<family>\` when its
checksum is in a release's `SHA256SUMS.txt`; a table from outside could
still not widen what the code allows. Not part of this design.

## Binary size

Measured on 2026-12-02 from the working tree (`main` at `6c412cf` plus the
picture crop work, since committed as `29f25c1`; before the battery commit
`c479d83`), Go 1.27.4:

| Build | Size |
|---|---|
| `GOOS=windows GOARCH=amd64 go build -trimpath -ldflags=-s ./cmd/commander` | 11,636,736 bytes (11.1 MiB) |
| the same without `-s`, as the release workflow builds | 16,394,752 bytes (15.6 MiB) |

Where it goes (`go tool nm -size` on the build without `-s`, code of the
repository's own packages only; about 0.95 MB of the 11.6):

| Part | Bytes |
|---|---|
| `control` | 132,208 |
| `store`, `layout` | 85,032 + 55,356 |
| KB7 packages: `light`, `run`, `apply`, `supervisor`, `audio`, `defaults`, `lightedit`, `keyboard`, `ledger`, `proto`, `keys`, `access` | 337,826 |
| G703: `mouse`, `hidpp`, `g703` | 40,432 + 10,368 + 5,664 |
| DisplayPad: `displaypad` | 25,288 |
| Embedded window files (`gui/web`) | 615,339 |
| Embedded title fonts | 599,314 |
| Embedded KB7 factory tables | 5,597 |

The rest is the Go runtime, the standard library, WebView2 and `x/image`.
A device costs little next to that: the DisplayPad about 25 KB of code
plus its share of `control` and a 27 KB page script; the G703 about 56 KB
plus a 33 KB page script.

What grows with modules. Measured: in the device test the 244 Razer rows,
written as a Go map, are 64,448 bytes of start-up code
(`main.map.init.2`); the source is 79 KB. Estimated, not measured: a
family module adds 30 to 150 KB of code and 20 to 40 KB of page script; a
thousand models in tables 100 to 300 KB; twenty families with a thousand
models roughly 2 to 4 MB. The switches in Settings are about what runs,
not about size; build tags per module are the answer if size ever
matters, and need nothing else from this design.

## Approaches considered

1. **Compiled-in registry, one interface plus optional capabilities**
   (recommended). Every module is Go in this repository, listed in one
   file, switched in Settings. Safety rules and tests stay in one build;
   it costs a move per device; the core stops naming devices.
2. **The same with build tags per module.** Adds build combinations to
   test and release for a small size gain (above). A later option on 1.
3. **A helper program per device** over a line protocol, as plugins.
   Splits the device rules and tests over programs, needs a second owner
   of each HID handle, and comes close to downloadable device code.
   Rejected.
4. **Go's `plugin` package or DLLs.** Not on Windows without cgo, and
   Commander must build with `CGO_ENABLED=0`. Rejected.
5. **Only add the switches.** Cheapest now, but each device adds another
   `case`, `Deps` field and `navItem` block: the growth this is meant to
   avoid. Rejected.

Recommendation: approach 1, in the decided order, with the golden test
first.

## Texts (approved, with the additions below)

| Place | Text |
|---|---|
| Settings heading | Devices |
| Explanation under the heading | Commander only looks for the devices switched on here. A device switched off is not used and does not appear anywhere else in the window. |
| Switch label (one per module) | KB7 / G703 / DisplayPad (the device's name; a family module its family: "Razer keyboards and mice") |
| Switch state words | On / Off (as the plugins' switches) |
| Line under each switch | The page's lead line, reused: "Turtle Beach Command Series · touchscreen, per-key lighting, volume mixer", "Logitech G703 LIGHTSPEED · wireless mouse", "Mountain DisplayPad · 12 buttons with a screen each" |
| Line under a switch that is off | Switched off. Commander does not look for the G703. |
| Refusal while the KB7 is busy | Could not switch off the KB7. Commander is saving to it. Nothing has been changed. |
| Switch could not be saved | Could not switch off the G703. The reason is in the log. / Could not switch on the G703. The reason is in the log. |
| Sidebar, every device off | No devices switched on. Switch one on in Settings. |
| What the window shows for a device that is off | Nothing: no sidebar entry, no game profile row, no button target, not in the battery choice or "Follow the profile of". Only its switch in Settings. |
| Tray tooltip, KB7 off | Commander (followed only by what other devices add) |
| Tray menu, KB7 off | "Save to the KB7" and "Restore Commander settings" are not shown |

No other new words: "connected", "not connected", "default settings" and
the device names stay as `docs/UI-TEXT.md` has them.

## Open questions

1. A module that arrives with an update: on (as the three today) or off
   until the user switches it on? With many families, off may be better.
2. Switching off the KB7 stops its loop as quitting does, which sends its
   stored lighting. No question first (it is undone by the same switch),
   or a question?
3. The switches per PC in `%APPDATA%` (proposed), or in the configuration
   folder so they travel with it?
4. While the KB7 is off, keep the folder's run lock (so `kb7screen apply`
   still refuses while Commander runs) or give it back?
5. Settings shows a switch only for modules that have moved. Is that
   fine while the KB7 waits for its move, or should the section wait
   until all three have moved?
6. Model tables only built in, or later also downloadable as data with the
   checksum rule above?
7. The texts above.

## Decisions (2026-12-02)

1. A module that arrives with an update is on; it only shows once its
   device is connected.
2. Switching off the KB7 asks first (text below).
3. The switches are kept per PC, in `%APPDATA%\Commander\settings.toml`.
4. Settings shows a module's switch as soon as that module is moved, one
   at a time.
5. Model tables ship inside the program for now; downloading them as data
   is looked at again later.
6. Every device can be renamed by the user; the name shows in the sidebar
   and on the device's page. Devices are named by their product's type name
   until then.

Added texts, approved:

| Place | Text |
|---|---|
| Question when switching off the KB7 | Switch off the KB7? Commander stops using it, and it shows its stored lighting. |
| Its buttons | Switch off, Cancel |
| Rename, on a device page | Rename |
| Rename field | Name |
| Back to the product's name | Use the product name |

## As built

### Phase 1 (2026-12-02): the DisplayPad

- **Golden test first.** `control/golden_test.go` and
  `control/testdata/golden.json` were committed before anything moved:
  the state for the KB7, the G703 (the measured fake) and the DisplayPad,
  and the answers of the device calls (profiles, game profiles, previews
  as SHA-256, a move to the DisplayPad, its saves), plus the same folder
  without a DisplayPad. The comparison leaves out `status`, `tone` and
  `modules`. The file did not change in the move. It holds the G703's
  `lighting` and the setting `portable` too, which were built alongside.
- **`internal/module`** has the interface as above, cut to what phase 1
  uses: `Instance` is `Stop` and `Reload`; plugin values are the optional
  `Values` capability. `Entry`, `State`, `Calls` and the capabilities
  `Buttons`, `Lighting`, `Battery`, `Defaults`, `FactoryReset`, `Games`,
  `Leader` and `Tray` come with the moves that use them. `Host` has the
  fields of the design plus `Switch` (the game profile switched to by
  hand, built since) and `Report`, which hands the core the module's state
  (the DisplayPad's `displaypad.Status`, the G703's `mouse.Verdict`) in place
  of `Changed`. `Host` has
  no `Notify` or `ReloadAll` yet. `module.StopWait` (5 s) is the wait on a
  stop, since 2026-12-30 for all modules together.
- **The registry** (`module.NewRegistry`) checks ids and names, sorts by
  `Order`, starts the modules that are on, and makes sure that a module never
  runs twice. A switch is saved before
  anything stops or starts; a switch that cannot be saved changes nothing.
  Since 2026-12-30 a module that didn't stop in time isn't started again
  before it has, and all modules stop at once instead of one after the other.
  After the stop on quit nothing starts. A module whose `Start` fails is
  logged and stays on.
- **Settings.** `[devices]` in `settings.toml` has `off`, `names`, and,
  since 2026-12-29, `order`, the order the user chose for the sidebar
  (written by `appdata.SaveDevices` only); a table with none of them is taken
  out. Unknown ids are kept in all three. A portable Commander keeps the table
  in its own settings, in `config\commander`, as it keeps the others.
- **The DisplayPad's module** (`internal/modules/displaypad`, `Order` 30)
  is `cmd/commander/pad_windows.go` moved: the same loop, step runner, lock
  notices, plugin values and stop. The step runner and the lock notices
  come from the host (`cmd/commander/modules_windows.go`). Its `Stop`
  reports the DisplayPad as not in use, so the window drops "connected" at
  once. Commander reloads every module after a KB7 save or reload as it
  reloaded the pad, draws plugin values through `Registry.Values`, and
  stops the modules after the window and before the plugins, as before.
- **What stayed in `control`.** The DisplayPad's window calls
  (`deviceProfile` and `saveDeviceProfile` with `device: "displaypad"`,
  `saveDisplayPad`, `renderLockPicture`, its branches of `placeButton`,
  `saveDeviceProfiles`, `renderButton` and `gameProfile`) use the button
  format the KB7 shares (`buttonJSON`), so they move with the KB7, when
  that format can leave `control`. They are gated by `padOn()`: the loop
  is built in and its module is on. Off, the window gets exactly what it
  gets without a DisplayPad (a test compares the two). The previews,
  which only draw, are not refused. The existing DisplayPad tests of
  `control` pass unchanged.
- **State.** A module's sidebar entry carries `status` and `tone`
  ("connected"/"ok", "not connected"/"warm", now made in Go); the entries
  of the KB7 and the G703 are unchanged. `modules` lists every module
  built in with `id`, `name` (the name given, else the product's),
  `product`, `lead`, `on`, `renamed` and `buttons` (it has buttons per
  game profile, so it is a target for moving and copying).
- **Window.** `app.js` has one `listed(id)` (`mouseListed` stays as a
  shorthand until the G703 moves), draws the module entries of the
  sidebar after the G703's from the state, builds the button targets from
  the listed modules with `buttons`, and opens a module's page from
  `window.CommanderPages[id]`, made the first time it is shown, so a
  module that is off never gets one. `app.js` names no module. The two
  source tests of `gui` were rewritten to that shape; the sidebar's words
  are pinned in `control` now.
- **Settings, Devices** is the one card of the tab Devices, between the
  tabs General and Game profiles; card and tab are left out while
  Commander has no module. The switch's
  label and the line "Switched off. Commander does not look for the ..."
  use the product's name, also for a renamed device, so the switch always
  says which support it is. No question before a switch: the KB7's
  question comes with the KB7. (Since 2026-12-13 the label and that line
  take the name the user gave, as the sidebar does; the line under a
  switch that is on still names the product. See docs/UI-TEXT.md.)
- **Rename** is under the heading of a module's page: Rename opens the
  field Name (at most 32 characters, Enter saves, Escape closes) with
  Save, Cancel and Use the product name (shown only for a device with a
  name of its own). An empty name, or the product's, goes back to the
  product's name. The name shows as the page's heading, in the sidebar,
  in the button targets, in the save bar and in the game
  profiles' device rows ("My pad · Uses this profile's buttons"). The
  switches of Settings, Devices and the choice of the battery icon showed
  the product's name until 2026-12-13; since then they show the name too.
- **Texts.** Only the approved ones, plus "Save", "Cancel" and "Could
  not save" as the window uses them elsewhere. Two answers can reach the
  line under Rename that have no approved words: a save of the name that
  failed shows "Could not save. The reason is in the log.", and a name the
  field cannot produce (over 32 characters, a control character) would
  show "Could not save. Not a name for a device: ...".
- **Left for phase 2 and later.** The G703's move (its calls, `Battery`
  and `Defaults` capabilities, Rename and the switch for it), `Entry`,
  `State` and `Calls` on `Instance`, moving the DisplayPad's window calls
  and `buttonJSON` out of `control` (with the KB7), "No devices switched
  on" in the sidebar (unreachable while the KB7 is not a module), the
  KB7's question and refusal, the tray texts, and the per-user lock move.

### Phase 2 (2026-12-04): the G703

- **The module** (`internal/modules/logitech`, id `g703`, `Order` 20, so
  between the KB7 and the DisplayPad as before) makes the one
  `mouse.Owner` at `Start`, from the host's folder, version, log and
  process check. `Start` opens nothing and sends nothing: the G703 has no
  loop, so the mouse is still opened only for a window call or a read of
  its battery. `Stop` marks the instance: from then on its owner opens
  nothing, also for work that still holds it; a write that runs is not cut
  short. Since 2026-12-30 `Stop` waits for that write. Its
  switch's line is the approved "Logitech G703 LIGHTSPEED ·
  wireless mouse". No text was added in this phase.
- **`internal/module`** gained the `Battery` capability
  (`BatteryDevice() battery.Device`), `Registry.Instance`,
  `Registry.Batteries` (the batteries of the modules that run, in their
  order) and `Registry.OnSwitch` (told after every switch). `Entry`,
  `State` and `Calls` on `Instance` and the `Defaults` capability are still
  not there: see the next point.
- **What stayed in `control`.** The G703's window calls (`mouse`,
  `saveMouse`, `restoreMouseDefaults`, `checkMouse`, the lighting and idle
  code of `mouselight.go`, and `GiveLampsBack` after a service switch) did
  not move into the module. They changed on `main` on the day of this
  phase (idle times, the Logitech service), and moving 27 KB of code and
  its 36 KB of tests under them would have mixed a move with fresh work.
  As with the DisplayPad's calls in phase 1 they work through one gate:
  `Service.mouseOwner()` is the `mouse.Owner` of the module's running instance,
  and nil while the module is off. `control` names no module package; it
  asks the instance for `Mouse() *mouse.Owner`. `Deps.Mouse` stays for a
  Commander without the module (the tests); Commander itself no longer
  sets it. The existing G703 tests of `control`, `mouse`, `hidpp` and
  `g703` pass unchanged.
- **Off.** With the module off the window gets what it gets from a
  Commander without a G703 (a test compares the two, and counts that the
  mouse is never opened): no sidebar entry, `mouse`, `saveMouse` and
  `restoreMouseDefaults` answer "not available", the state call starts no
  check, `service` and `switchService` for the G703 answer "not available"
  and neither read nor switch the Windows service, and the battery choice
  does not offer it. A saved choice of it for the battery icon is kept and
  counts as Off: the settings answer says Off and the icon is gone.
- **Battery.** `cmd/commander` no longer builds the G703's
  `battery.Device` by hand: the reader's devices are `Registry.Batteries()`
  after the modules started, and `battery.Reader.SetDevices` brings them
  up to date after a switch (a device that went is no longer read and
  leaves the tooltip; one that came is read at once). With everything on
  the reader has the same one device and makes the same first read, after
  the tray is up. The battery choice and the tooltip kept the product's
  name "G703", also for a renamed mouse; both take the name the user gave
  since then (the tooltip with the device names, the choice on
  2026-12-13). The `battery.Device` keeps the product's name for the log.
- **The choices in Settings.** "Battery in the notification area" already
  offered what Commander handed it; that list now holds only devices
  whose module is on. "Follow the profile of" is no longer a fixed list in
  the window: the settings answer carries `followDevices`, and the window
  draws None and those. Today that is the KB7 alone, which `control`
  offers itself because the KB7 is built in; the `Leader` capability comes
  with the KB7's module. With every switch on, both look as before. After
  a switch the Settings page reads the settings again.
- **State.** The G703's entry carries `status` and `tone` when it is a
  module, and the name given to it. `modules` lists it first, with
  `buttons` false.
- **Window.** The sidebar no longer makes the G703's item by hand: it is
  drawn with the other modules, from the state. The G703's page shows the
  name given as its heading and has Rename under it; the unsaved changes
  bar uses that name too. The page itself is still made by `app.js` from
  `window.CommanderMouse` at start (`mouseListed`, `mousePage`): `mouse.js`
  changed on `main` on the same day and was left as it is, so `app.js`
  still names the G703's page. Registering it in `window.CommanderPages`
  is a later, small step.
- **Golden test.** `TestGoldenWithModules` runs the same calls with the
  G703 and the DisplayPad as modules in a running registry, both on, and
  compares with the same file, which did not change. The settings' new
  `followDevices` is left out of the comparison like `status`, `tone` and
  `modules`, and has a test of its own.

### Phase 3 (2026-12-05): the KB7, as built

Steps 1 to 5 of "Phase 3: design" below are built, with tests against
fakes: no keyboard was opened while building. Step 6, the checklist on the
keyboard, was run on a real KB7 on 2026-12-05 with a DisplayPad and a G703
connected:

- With everything on, Commander behaves as before.
- Switching off asks first; after it the keyboard shows its stored
  lighting and the KB7 is in neither the window nor the tray menu.
- While off, a profile change on the keyboard and a save of a game profile
  reach nothing: the log has "reload: not carried out, the KB7 is switched
  off", and no file of the KB7 is written.
- Switching on starts the loop as a start of Commander does: with no game
  running the keyboard goes to Desktop's profile, whatever profile it was
  put on by hand while off.
- A save right after switching on lands in full.
- Switching off while a save runs could not be tried from the window: the
  work dialog keeps the user on the page until the save has ended. The
  refusal itself is tested against fakes only.
- A start with the KB7 off opens no keyboard; the DisplayPad and the G703
  work and the active game profile follows the DisplayPad.
- At rest, switching off and on keeps the rest and sends nothing.

The tray's tooltip, and a folder without files of the KB7, were not part
of that run.

- **Supervisor** (`internal/supervisor`). A phase `Off`, `Options.Off` to
  start in it, and `SwitchOff` and `SwitchOn`, which go through the queue
  and give a channel that closes when the supervisor came to the request,
  or when `Serve` ended or `Close` ran. Switch off stops the loop as a
  reload does, forgets the profile it would resume, its name and what it
  compared with the keyboard, drops the last status, and reports `Off`.
  Switch on does nothing unless off, and is a reload otherwise. While off,
  one check each stands in front of starting the loop, in front of a
  reload, and in front of every keyboard job (save, restore the default
  settings, restore the Commander settings, keep as it is, save the
  default settings again, factory reset); a job that was queued before the
  switch is dropped with a log line. The rest marker is neither read nor
  cleared by the switch. The locks, `Serve`, the request file, Quit and
  `newWithRetry` did not change.
- **The module** (`internal/modules/kb7`, id `kb7`, `Order` 10, first in
  the list) opens nothing itself. `Start` asks the supervisor to switch on
  and `Stop` asks it to switch off, through a new `Host.Keyboard`
  (`module.Switcher`). Commander makes the supervisor with
  `Options.Off` when the module is off at start, so a KB7 that is switched
  off is not opened from the first moment.
- **Control: the gate.** `kb7Listed` is true while the module is on, the
  supervisor is not `Off`, and the KB7 is known. While it is false the
  state has no KB7 entry in `devices`, an empty keyboard, no phase, status,
  error or progress, no profiles and no KB7 screen timeout; the KB7's
  calls (profiles, lighting, mixer, screen, default settings, factory
  reset, a button move to or from the KB7) are refused; a save of a shared
  file that would ask for an upload asks for a reload instead; and
  "Follow the profile of" offers no device. A test runs the same calls
  against a Commander whose KB7 is off, in seven states of the supervisor,
  and against one that never had a KB7, and compares the answers.
- **Known.** A brand-new configuration folder is empty: the installer's
  setup only makes the folder, and Commander writes nothing into it at
  start (read in the code, not measured on a fresh install). So the rule
  is: the KB7 is known once Commander reached it in this process (the loop
  reported one of its profiles), or once the folder has a file of the KB7: a
  layout (a `.toml` file directly in the folder), `kb7/`, `defaults/`, or
  the ledger of what was sent. `games/` and `displaypad/` do not count.
- **Refusal.** `setDevice` refuses to switch the KB7 off while the
  supervisor's phase is `Applying` (a save, or a job for the default
  settings), with the approved sentence, before the switch is saved.
- **The active game profile.** `displaypad.Status` gained `Game`, the name
  of the active game profile while the DisplayPad is in use ("" for
  Desktop), reported at start, after every switch and after a reload. The
  state has a new field `activeGame`: the device that follows now and the
  game profile's name, or null while none follows. `control` works it out
  from one list, `followOrder` (the KB7, then the DisplayPad), which is the
  one place that order lives. The window reads only that field.
- **Window.** The KB7's sidebar item (the four hand-made lines, unchanged,
  inside one condition), its page, its button target and its row on a game
  profile's page are drawn only while the state lists it. The window opens
  on the KB7's page when listed, else on the first listed device module,
  else on Settings, and falls back the same way when the page it is on can
  no longer show. Switching the KB7 off in Settings asks first. The
  sidebar's Devices shows one of the two approved lines while it lists
  nothing. The status at the top is the game profile alone while the KB7
  is not listed. "Follow the profile of" stays, with its new explanation,
  or the line that no device has profiles of its own.
- **Tray.** While the KB7 is not listed the tooltip is "Commander" and the
  batteries' part, the error icon and the blinking antenna are off, no
  balloon shows (also none for the switch itself, in either direction),
  and "Save to the KB7" and "Restore Commander settings" are not in the
  menu.

What differs from the design, and why:

- **The module does not wait at `Start`.** The modules start before
  `Serve` runs, so a `Start` that waited for the supervisor's answer would
  never return at boot. `Stop` waits, up to the registry's wait, so a
  switch off answers after the loop has stopped.
- **The gate also asks the supervisor's phase.** The design names the
  module's switch and "known". With the phase in it, the window and the
  tray show nothing of the KB7 either while the supervisor is off for any
  other reason than the switch.
- **A save that would upload reloads instead of doing nothing.** The
  reload in Commander is the supervisor's and the device modules'
  together, so dropping it would leave the DisplayPad on the old files.
  The supervisor does nothing with it while off.
- **A game profile's page.** While the gate is closed `gameProfile` lists
  no KB7 profiles, and a save makes no empty KB7 layout for the slot the
  game profile names (`store.GameEdit.NoLayout`): no KB7 file is written
  while the KB7 is off, and a user without one does not get one by saving
  a game profile. The KB7 profile a game profile names is sent back as it
  came.
- **The active game profile is a field of the state**, not of the
  DisplayPad's own state, so that the order of the devices is in Go and in
  one place.
- **The refusal of a KB7 call** while the gate is closed is an error with
  the words "the KB7 is not available", as the DisplayPad's calls answer
  for a DisplayPad that is off. The window makes no such call while the
  KB7 is not listed, so a user does not read it.
- **"None of the devices that are switched on has profiles of its own."**
  stands in the place of the explanation, not under it: the explanation
  speaks of "that device", and there is none to choose.

Known limits:

- "Reached in this process" is not kept between runs. A user with a KB7
  whose folder has no KB7 file yet sees it in each run only once it is
  connected.
- A save of a game profile in a folder that still has layouts with
  `switch_when_running` runs the migration, which rewrites those layouts,
  also while the KB7 is off. Nothing is sent to the keyboard.
- The golden file did not change. `activeGame` is left out of the
  comparison, like `modules`, and has tests of its own.

### Names in texts (2026-12-12)

Decision 6 holds for the KB7 too, and the name shows in the texts:

- **Rename on the KB7's page.** The KB7's page has Rename beside its
  heading, as the G703's and the DisplayPad's pages have, from the same
  `renameRow`: the field Name, at most 32 characters, Save, Cancel and Use
  the product name. Its heading and its row in the sidebar show the name;
  the product's line under the heading stays.
- **The state.** The KB7's entry of `devices`, its offer in "Follow the
  profile of" and its row of places take the name from the registry
  (`Service.deviceName`), no longer a fixed "KB7". Every entry of `devices`
  carries `renamed` when the name is one the user gave.
- **How a text names a device** (`docs/UI-TEXT.md`, "A device's name in a
  text"): the product's name keeps "the", a name the user gave stands
  bare, as typed. `module.DeviceName` (`Registry.DeviceName`) gives the
  four places a text puts a name: `Bare`, `InSentence`, `AtStart` and
  `Possessive` (and `PossessiveAtStart`). The window has the same in
  `app.js`, by device id, handed to the pages as `api.names`. Every text
  of the window, the Go texts the window shows and the texts of the
  notification area use them.
- **Where Go reads the name.** `control` reads it through
  `Service.deviceNaming` for the refusals and the status it gives the
  window (`StatusTextFor`, `ProgressTextFor`). The supervisor reads the
  KB7's name through `supervisor.Options.Naming`, which `main` wires to
  `kb7Naming(reg)`, for its notes and errors. The tray reads it from
  `Registry.DeviceName` each time it makes a text, and
  `Registry.OnRename` has the tooltips made again at a rename. The store
  never learns a name: `store.ErrProfilesFull` and `*store.PicturesError`
  are worded with the name by `control`.

## Phase 3: design (2026-12-05)

Status: approved on 2026-12-05 with the texts below. Steps 1 to 5 of the
order of building are built, and step 6, the checklist on the keyboard, was
run on 2026-12-05 (see "Phase 3 (2026-12-05): the KB7, as built" above).
It replaces the plan of
"3. KB7 (last, own branch)" above where the two differ. The branch of its
own and the checklist on the keyboard stay.

### Intent

Commander started with the KB7, and its aim is one program for any device.
So the KB7 must be a device like the others, for two users: one who has a
KB7 and wants Commander to leave it alone for a while, and one who has no
KB7 at all and uses Commander for a G703 or a DisplayPad. The second must
never see a keyboard that is not there.

### Goals

- A switch for the KB7 under Settings, Devices, first in the list.
- Off: its loop is stopped, nothing is opened or sent, and the KB7 shows
  nowhere in the window or the tray. Its files are kept and not written.
- On but never seen: Commander looks for it, and shows nothing of it until
  it is there once.
- With the KB7 off or never seen, the rest works in full: the game
  profiles, the DisplayPad, the G703, the status at the top.

### Non-goals

- Moving the KB7's code out of `control`, or its status strings out of
  `app.js`. As for the DisplayPad and the G703, the code stays behind a
  gate. The move is a later step that users do not see.
- Letting `kb7screen` use the keyboard while Commander runs with the KB7
  off. It stays refused, as today.
- A change to the protocol, a timing or what is sent.

### Anti-goals

- A KB7 that is off but still opened, or a window that still shows it.
- A switch that cuts a save short: the keyboard is never left with half a
  layout.
- A save of a shared file that reaches the keyboard while it is off.
- Commander believing, after switching on, what it knew before switching
  off.

### Approaches

1. **Off as a state of the one supervisor** (chosen). Rest already is a
   supervisor that serves without a loop and with nothing opened. Off is a
   second state of that kind: the loop is stopped through the queue, and
   every keyboard job is dropped while off. The per-user lock, `Serve`,
   quitting and the restart after an update do not change.
2. **A supervisor made and ended with the switch**, as the first plan had
   it. It needs the per-user lock out of `supervisor.New`, a new way to end
   Commander, and a rebinding of every use of the supervisor. A stop that
   takes too long leaves the lock held, and the next switch on then fails
   until Commander restarts. Rejected: more risk for the same switch.
3. **Moving all KB7 code into the module first.** Rejected for now: a
   large move with no change a user sees, and the gate gives the switch
   without it.

### How it works

- **Supervisor.** A new phase `Off`, an option to start in it, and two
  queued requests, switch off and switch on. Switch off stops the loop as
  a reload does, forgets the profile it would resume and what it compared
  with the keyboard, and reports `Off`. Switch on is a reload. While off,
  starting the loop and every keyboard job (save, the default settings
  jobs, the factory reset) do nothing; one check in front of all of them.
- **The module** (`internal/modules/kb7`, first in the order) only passes
  the switch on to the supervisor and waits for its answer. Stopping on
  quit does not wait for a supervisor that has ended already.
- **Refusal.** While Commander saves to the KB7 or restores its default
  settings, switching off is refused before anything is saved.
- **Control.** One gate: the KB7 counts as there when its module is on and
  the keyboard is known. Without it the state has no KB7 entry, no status,
  no progress and no profiles, its calls answer "not available", a save
  that would ask for an upload asks for none, and "Follow the profile of"
  does not offer it. A test compares the answers with those of a Commander
  that never had a KB7.
- **Known.** As for the other two devices: the KB7 is known once Commander
  reached it in this process, or once the folder has its files. The build
  checks first what a new folder holds before any KB7 was seen, so a user
  without a KB7 starts with none.
- **The active game profile without the KB7.** Today the window learns the
  active game profile from the KB7's loop only, so it is lost with the
  keyboard unplugged too. The DisplayPad's loop already works it out for
  itself; it now reports it, and the window takes it from the first device
  that has it, the KB7 first. With no device that follows, there is none.
  That fixed order (the KB7, then the DisplayPad) is for now only: with
  more devices the user must be able to choose the device that is asked,
  as "Follow the profile of" lets the user choose the one that leads. It
  is built so that the order comes from one place.
- **Window.** The KB7's sidebar item, its target for moving buttons, and
  its row on the game profile pages are drawn only when it is listed. The
  window opens on the KB7 when listed, else on the first listed device,
  else on Settings.
- **"Follow the profile of"** is the place where the leading device is
  chosen, so it stays on the Settings page also while the KB7, today the
  only device that can lead, is off or not seen. It then offers None
  alone, keeps what was saved, and says why. Its explanation no longer
  names the KB7, so a later device that can lead needs no new words.
- **Tray.** The tooltip is "Commander" and what the other devices add.
  "Save to the KB7" and "Restore Commander settings" are not shown. No
  balloons about the KB7, no error icon, no blinking.

### Risks and how each is held

| Risk | What could happen on a real keyboard | Held by |
|---|---|---|
| Old knowledge after switching on | The wrong profile's buttons and lighting, and a save that skips pictures | Everything remembered is forgotten at off; a test per item; a checklist step |
| A way around the gate | A keyboard at its default settings gets every picture uploaded while off | One check in front of all jobs, a test per job, and a fake keyboard that fails the test when opened |
| Switching off during a save | Half a layout, or a keyboard that needs replugging | Off goes through the queue; refused while saving |

### Texts

Approved on 2026-12-02 and used as they are:

| Place | Text |
|---|---|
| Switch label | KB7 |
| Line under the switch | Turtle Beach Command Series · touchscreen, per-key lighting, volume mixer |
| Line under the switch, off | Switched off. Commander does not look for the KB7. |
| Question when switching off | Switch off the KB7? Commander stops using it, and it shows its stored lighting. |
| Its buttons | Switch off, Cancel |
| Refusal while saving | Could not switch off the KB7. Commander is saving to it. Nothing has been changed. |
| Switch could not be saved | Could not switch off the KB7. The reason is in the log. / Could not switch on the KB7. The reason is in the log. |
| Sidebar, every device off | No devices switched on. Switch one on in Settings. |
| Tray tooltip, KB7 off | Commander (and what other devices add) |

New, approved on 2026-12-05:

| Place | Text |
|---|---|
| Sidebar, devices on but none seen yet | No devices connected yet. A device shows here once it is connected. |
| Status at the top, KB7 off or not seen | The game profile alone, as "Desktop"; nothing while no device follows |
| Tray tooltip, KB7 on but never seen | Commander (and what other devices add), as when off |
| "Follow the profile of", explanation (replaces the one naming the KB7) | When you change the profile on that device itself, Commander switches to the game profile that uses it, and the other devices follow. |
| "Follow the profile of", no device to offer | None of the devices that are switched on has profiles of its own. |

### Order of building

On a branch of its own, each step with its tests green before the next:

1. The supervisor's `Off`, with tests for every job.
2. The gate in `control`, with the comparison test.
3. The module, the start option, the refusal.
4. The DisplayPad's report of the active game profile.
5. The window and the tray.
6. A test build, and the checklist below on the keyboard, one step at a
   time. Merged only after it.

### Checklist on the keyboard

1. Everything on: Commander behaves as before (profiles, a save, the
   screen, the mixer).
2. Switch off: the question, then the stored lighting, no KB7 in the
   window or the tray.
3. While off: change the profile on the keyboard, save a game profile in
   Commander; nothing reaches the keyboard.
4. Switch on: Commander shows the profile the keyboard is on now.
5. A save right after: it lands in full.
6. Switch off while a save runs: refused, the save ends well.
7. Quit and start with the KB7 off: nothing is opened; the DisplayPad and
   the G703 work, the active game profile shows.
8. At default settings (rest), switch off and on: still at rest.
