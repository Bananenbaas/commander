# Development notes

Working conventions for Commander (the `commander` repository, until 2026-11-22 `kb7-commander`). For how captures are
made, see [`CAPTURE-GUIDE.md`](CAPTURE-GUIDE.md); for what is known about the
protocol, [`PROTOCOL.md`](PROTOCOL.md) (the KB7) and [`G703.md`](G703.md)
(the Logitech G703). For how to contribute, see
[`../CONTRIBUTING.md`](../CONTRIBUTING.md).

## Repository layout

| Path | Purpose |
|---|---|
| `kb7tools/pcap.py` | pcap/pcapng reader → `RawPacket(ts, linktype, data)` |
| `kb7tools/usb.py` | USBPcap (249) and usbmon (189/220) → paired `Transfer`s |
| `kb7tools/descriptors.py` | Device/config/string descriptors, HID report descriptor summary |
| `kb7tools/analysis.py` | `Capture` (inventory, filtering), hexdump, summary, diff |
| `kb7tools/cli.py` | `kb7cap summary \| dump \| diff` |
| `tests/synth.py` | Builds synthetic captures (fake VID:PID 1234:5678) |
| `site/` | The project site, plain HTML and CSS: the front page, `devices/`, `add-your-device/` and `privacy/`. `theme.js` is the light/dark switch, `lights.js` the simulated keyboard, `shots.js` the carousel and its large view, `stats.js` the question before a visit is counted. `.github/workflows/pages.yml` publishes it; see [The project site](#the-project-site) |
| `screen/` | `kb7screen`, the Go program that puts own buttons on the touchscreen; usage in `screen/README.md` |
| `screen/cmd/kb7screen/` | Its command line: `check`, `read`, `preview`, `light-preview`, `apply`, `restore`, `defaults`, `factory-reset`, `run`, `keytest` |
| `screen/internal/` | `proto` (frames), `device` (HID on Windows and Linux; on Windows it also opens the HID++ collections of a Logitech receiver, or of the G703 on its cable, the command and data collections of the DisplayPad (`OpenPair`, overlapped I/O so a write never waits for the read), finds the collections of every device with one `Layout` each (a collection doesn't count when the device itself reports other ids than those of the layout; a connected device that lists others is a `LayoutError`, which still counts as not found, so nothing is written to it) and decides with one `Judge` when users are told (the same list for 10 s, in looks at most 5 s apart), and lists every HID collection with what Windows keeps of it, for the device test, which also opens one collection for feature reports with `OpenFeature`, for its Razer and Stream Deck reads, and one for output and input reports with `OpenInOut`, for its Kraken reads), `keyboard` (one frame at a time, no retries), `picture`, `layout`, `ledger`, `apply`, `action` (keystrokes, programs), `procs` (also the names of the G HUB and Base Camp processes, and of Elgato's Stream Deck software; `Shown` says which programs have a visible top-level window, `Here` which processes of a name run in this session, `HasWindow` whether one process has such a window), `run` (also `run.Steps`, the step runner the DisplayPad shares) |
| `screen/internal/hidpp/` | HID++ 2.0 over a transport: one request at a time, the answer matched on device index, feature, function and software id, the error reports, feature lookup, and only the calls listed in `docs/G703.md`; opening the mouse (cable first, then the receiver) on Windows only. `FakeMouse` answers as our G703 did, for tests |
| `screen/internal/g703/` | The G703's onboard memory as values, without device access: the profile sector (report rate, DPI steps, default step, the two idle times, the six bindings, the LED entries, the CRC), the directory, the battery level from a voltage, the DPI list and the report rates |
| `screen/internal/mouse/` | The owner of the G703 in Commander's process: opens it on demand and closes it after, one thing at a time, no loop; reads it, saves its default settings to `devices/g703/defaults/`, writes a profile sector with a read back, restores the default settings, and refuses while G HUB is in charge. `Battery` reads only the voltage, under the same lock, and opens nothing while G HUB runs. Every look at the mouse, a battery read too, goes past the owner's `device.Judge`; `OnVerdict` reports a changed verdict, and `control` then checks the mouse for the sidebar. While G HUB runs, a mouse whose firmware Commander doesn't support counts as found and in G HUB's hands. `GiveLampsBack` puts the mouse in control of its own lamps again after the user switched the Logitech LampArray Service off. Its errors that `control` words for the user: `ErrDefaultsNotSaved` (the files of the default settings could not be written, so a first save wrote nothing), `ErrDefaultsUnreadable` (saved default settings that cannot be read or are not whole) and `ErrNotLoaded` (what was written is in the mouse, which did not load its profile); a mouse whose receiver is pulled out counts as `ErrNotFound`, also while its default settings are read, and a mouse that stops answering counts as `ErrNotFound` only when it is not found again, so one answer that came too late keeps the changes on the page |
| `screen/internal/winsvc/` | The Windows services Commander knows: a fixed table (`logi_lamparray_service` for the G703, `BaseCampService` for the DisplayPad, each with the anchor of its section in `docs/vendor-services.md`) that is the allow-list, reading a service's state, whether it is starting or stopping (`State.Pending`), and start mode without administrator rights, and stopping it with its start set to manual, or setting its start to automatic and starting it, which need them; each returns once Windows reports the state reached (at most 20 s), sends nothing to a service that is starting or stopping, and fails with a `SwitchError` that names the step and Windows' error number. A name outside the table is refused before anything is asked of Windows. One entry is a program and not a service (`Program`): `RGBFusion.exe` for the motherboard, which is only switched off, never on; `program.go` has the steps of that switch, `program_windows.go` the calls to Windows (`docs/design/rgb-fusion.md`, "Switching RGB Fusion off"). On other systems every service is not there |
| `screen/internal/battery/` | Reads the battery of each wireless device every 5 minutes (`Reader`; `Poll` is given the time, so the tests set the clock), and the tooltip texts of the battery; it knows no device itself. Its devices are the batteries of the device modules that are on (`Registry.Batteries`), today the G703; `SetDevices` brings them up to date after a switch in Settings |
| `screen/internal/displaypad/` | The Mountain DisplayPad: the commands of `docs/DISPLAYPAD.md` and `Allowed`, the check every command passes before it is written; the key report; a key's picture (the KB7's drawing, or the chosen part of an own picture, inside the 13 px rim of the 102 x 102 key, on black) and the lock picture (800 x 240, the chosen part of it); the loop that Commander runs apart from the KB7's (start, brightness, pictures one key at a time after each answer, key presses through `run.Steps`, Base Camp, Windows' lock and unlock); opening it with `device.OpenPair` on Windows. The loop's `Status.Game` names the game profile that is active while the DisplayPad is in use, so the window knows it without the KB7 |
| `screen/internal/everest/` | The Mountain Everest Max: the output reports of [EVEREST.md](EVEREST.md), the check before each write, the parts, temporary lighting per game profile, and the media dock's settings, clock, and PC values. See [everest](code/everest.md) |
| `screen/internal/gigabyte/` | The lighting controller of a Gigabyte motherboard (`docs/RGBFUSION.md`): the packets and `allowed`, the check every packet passes before it is written; `models.go`, the table of motherboards with the zones of each (label and register); the loop (`Owner`), the only code in Commander that opens the controller, which sends the saved zones on a save, at start, after resume, when the controller comes back and when RGB Fusion has closed, and puts the full reset before them when a moving effect needs it; `Adjusts`, which settings of an effect reach the controller. `details.go` is for the device test only: what the answers of the controller, and of the newer `048d:5711`, say |
| `screen/internal/pcinfo/` | The motherboard's name as Windows gives it, read only; it decides whether the motherboard's module is in the registry (`module.For`). `Reader` gives how busy the CPU, GPU, disks, network, and memory are, in percent, and `LocalTime` the time as Windows shows it now |
| `screen/internal/module/` | What a device module is to the core (design in `docs/design/device-modules.md`): the `Module` interface (`Info`, `Identify`, `Start`; `Info.Places` is how many game profiles the device holds, each on a place of its own, 5 for the KB7 and 0 for a device that keeps none), the `Host` the core gives a module, the `Instance` it runs as, the optional capabilities `Values` and `Battery`, and the `Registry`: the modules built in, in their order, which are on, the names given to their devices, switching on and off (`OnSwitch` is told after each), a module for a device that is found while Commander runs (`Add`), whether a module runs, starts, stops, or still stops after its wait (`Phase`), the instance and the batteries of the modules that run, reloads and the stop on quit. `Host.Keyboard` (`Switcher`) is the switch of the KB7's loop, for the KB7's module. No device code |
| `screen/internal/modules/` | One folder per device module, each listed in `screen/cmd/commander/modules.go` (a test fails on a folder that is not). `displaypad/` wires the loop of `internal/displaypad` into Commander; the protocol, `Allowed` and the loop stay in that package. `logitech/` is the G703: it makes the one `mouse.Owner` while it is on, hands it to `control` and to the battery reads, and has it open nothing once it is switched off; it has no loop, and the requests stay in `internal/hidpp` and `internal/mouse`. `kb7/` is the KB7, first in the order: it opens nothing and only passes its switch on to the supervisor (`SwitchOn` at `Start`, `SwitchOff` at `Stop`); the loop stays in `run` and `supervisor`, the window calls in `control`. `everest/` connects the Everest Max loop to the game switch and the window. `gigabyte/` is the motherboard, with the id `motherboard` for every board: it runs the loop of `internal/gigabyte` and is left out of the registry on a board that isn't in the table |
| `screen/internal/unit/` | A device that comes as data instead of as a module in this repository: `Devices` turns a description (`layout.Unit`) and a `Link` into a device module, picks the lighting of the active game profile, and hands it to the link. No device code, and nothing in `cmd/commander` uses it yet. See [unit](code/unit.md) |
| `screen/internal/plugin/` | The plugins of the configuration folder (`plugins/<id>/plugin.toml`, protocol in `docs/PLUGINS.md`): finding them, `plugins/settings.toml` (which are on; it grants nothing), the consent check, starting each that is on and allowed hidden in its folder with `internal/child`, the line protocol (64 KiB a line, pictures inside the plugin's folder, colors `#rrggbb`), the restart rule (5 s, at most 3 in 5 minutes), the stop (input closed, killed after 2 s), `Fill` (a button that shows a plugin value as it is drawn now), `View` (what the devices show, sent to a plugin that asks for it), `Values` and `Icon` (the values of now and the icons, for the window), `Danger` and `Action` (whether an action is dangerous, and the last check before it goes out) and `Signals` (the status lights `<plugin>.<signal>` that are on). The tests start the test binary itself as a fake plugin. `fingerprint.go` (`Fingerprint`) hashes every regular file of a plugin folder including `plugin.toml` into `sha256-v1:<hex>`, leaves out a top-level `data` folder (any case; a file of that name is hashed) and `desktop.ini` and `Thumbs.db`, refuses links and any other special entry (`ErrPluginLink`), and fails over 256 MiB or 10000 files (`ErrPluginTooBig`). A plugin runs only while the `ConsentStore` (`Options.Consent`, `appdata.PluginConsentStore`; nil allows nothing) holds a record for it whose fingerprint equals that of its files now: switching on fingerprints the folder first (`SetOn`): files that cannot be fingerprinted are an error that saves and starts nothing, files without a yes save and start nothing and bring back the `Question` to ask, with the fingerprint it is about and whether the user allowed other files before; the yes carries that fingerprint back, counts only while the files still have it (else the question comes again), and its record is saved before the switch; before every start, restarts included, the files are held (`holdFiles`; on Windows shared for reading only, so they cannot be changed, renamed or removed), hashed, compared, and `plugin.toml` is read again, and they are let go once the program started. A plugin whose files differ is not started and is off until it is switched on again, which asks again (`Info.Asked` means "allowed for these files as last checked"); a fingerprint that fails just before a start goes through the restart rule like a plugin that ended, so it ends in `StatusFailed`. A `program` in the top-level `data` folder is refused in `readManifest` (`inData`). A store that cannot be read, a record that cannot be saved and a missing store all leave the plugin off, with a log line naming the plugin ids; a switch-on that fails after its record was saved takes the record back. The yes of an older Commander in `plugins/settings.toml` (`asked = true`) counts for nothing and is taken out of the file at the start (`scrub`): anyone who can write to the configuration folder can put it there, so an approval never comes from that folder. A plugin that never got to its hello ends in the `Status` constant of the cause of its last run where Commander knows it (`StatusNoProgram`, `StatusBadManifest`, `StatusRefused`, `StatusQuit`, `StatusProtocol`, `StatusUnreadable`, `StatusFiles`, `StatusFilesInUse`; `Manifest.NoProgram` says that `Manifest.Err` is a program the folder does not have, `Manifest.Unreadable` that `plugin.toml` could not be read or is not valid; a program path Commander refuses sets neither, and `StatusRefused` is set only on Windows and only when Windows refused to run the file), else in `StatusFailed` ("The reason is in the log.") |
| `screen/internal/gameswitch/` | The game profile switched to by hand, by the device the user follows (Settings, "Device to follow") or by a button's "Switch game profile" step (`game <name>`), which the KB7's loop and the DisplayPad's loop share for the life of Commander: it holds until a loop sees a game start or end, or another switch is made. Design in `docs/design/switching-game-profiles.md` |
| `screen/internal/session/` | Windows' notices that the session is locked or unlocked, on a hidden window of its own (`WTSRegisterSessionNotification`); nothing on other systems |
| `screen/cmd/g703/` | A console tool for the G703, not released: `measure` (prints the raw answers of a fixed list of reads) and `import-defaults` (makes a sector file kept from before a write the G703's default settings; only reads the mouse) |
| `screen/cmd/devicetest/` | The device test, `commander-devicetest.exe` (Windows; on other systems it only does the dry run): opens the devices, reads the running programs and saves the report for `internal/devicetest`. `-dry` shows every step and packet without opening a device, on every system |
| `screen/internal/deviceread/` | The reads of the device test. `Requests` does the reads of one device, `Access` is what opens the devices, and `Group` names the devices (`known.go` has the names for those Windows calls only "HID Device"). A receiver of Logitech, which Windows calls "USB Receiver", is a "Logitech receiver" until the one mouse or keyboard behind it gave its name (`Result.Name`). A Logitech device gets only the HID++ reads of `allow.go`, refused before sending when outside it; a Razer keyboard or mouse that OpenRazer lists gets only the reads of `razer.go` and its row of `razer_products.go` (written by hand from OpenRazer, GPL-2.0-or-later, at the commit named there; Razer publishes no USB protocol), the 90-byte feature report on the interface OpenRazer names; an Elgato Stream Deck XL gets only the five get feature reports of `streamdeck.go` (as Elgato's HID documentation describes them), each only when Windows lists its report id; an NZXT Kraken with a screen gets only the three requests of `kraken.go` (as the Linux nzxt-kraken3 driver, GPL-2.0-or-later, and liquidctl's protocol notes, GPL-3.0-or-later, describe them; of liquidctl the facts only, none of its code), and of its answers only the bytes the summary uses are shown; any other device, an unlisted Razer product included, gets nothing sent. Design in `docs/design/device-test.md` |
| `screen/internal/answer/` | The one way in which an answer of a device reaches the report of the device test: a `Rule` proves that it is the answer to our question and names the bytes that are known; everything else is only counted. `answer/answertest` has the text the tests look for |
| `screen/internal/streamdeck/` | What the device test knows about a Stream Deck XL: the get feature reports, the layout of their answers, the collection they go to, the commands of its six steps (as Elgato's HID documentation describes them), the key press report and the two pictures (`picture.go`). The reads (`internal/deviceread`) and the steps (`internal/devicetest`) each keep their own list of what they may send and their own check |
| `screen/internal/devicetest/` | The device test itself: the list of the connected HID devices, the reads of the chosen ones, then the steps that change colors, one report next to the program, and the new-issue page with the folder of the report. `device.go` is what the file of a device states: its reads with the bytes that are known, its parts with the packets per color (or, in a `Guide`, a step with its own questions), the packets that are never sent, the maker's programs and the way back to the old lighting. `gate.go` is the only way to write. `run.go` has the steps and the questions and knows no device, `pause.go` has the pauses, `connections.go` the questions about what is connected, `wayback.go` the way back to the old lighting, `names.go` and `makers.go` the names of the devices and of the makers' programs, `report.go` saves the report line by line, `text.go` holds every text, `devices.go` lists the devices, `windowslighting.go` pauses a device while Windows' own Dynamic Lighting controls it, `watch.go` looks after a cooler while its maker's program is closed, `fake.go` is the device of the tests and the dry run. `gigabyte.go` is the lighting controller of Gigabyte motherboards: `048d:8297` with the packets seen working on an X570 AORUS MASTER, on that board only (after its power was off, that board shows its own orange and has forgotten the colors, seen on 2026-12-24, so its way back names RGB Fusion and Commander only), and `048d:5711` as OpenRGB's GigabyteRGBFusion2USBController (GPL-2.0-or-later) describes it. The others come from public source and were not seen working by us: `nzxt.go` (`1e71:2012` and `1e71:201f`, OpenRGB's NZXTHue2Controller, GPL-2.0-or-later; facts from liquidctl), `kraken.go` (the pump read, Linux' nzxt-kraken3 driver, GPL-2.0-or-later), `razer.go` (`1532:0099` and `1532:0287`, OpenRGB's RazerController and OpenRazer, both GPL-2.0-or-later), `lianli.go` (`0cf2:a100` version 1.8, facts only: OpenRGB's file is GPL-2.0-only) and `asrock.go` (`26ce:01a2`, OpenRGB's ASRockPolychromeUSBController, GPL-2.0-or-later). `streamdeck.go` has the six steps for a Stream Deck XL. A device without steps of its own is listed as Windows describes it and gets the reads of `internal/deviceread`, if that knows it (`readonly.go`). Design in `docs/design/device-test.md` |
| `screen/internal/testtool/` | What the device test needs around its report: the new-issue page, keeping paths and serial numbers out of a report, and on Windows opening the browser and Explorer with the report selected |
| `screen/internal/audio/` | The computer's sound for the volume mixer: the system volume and the programs with sound sessions on every active output device (and which of them play), and a signal when they change (Windows audio session API through direct COM calls; other systems report an error); `run` shows it on the keyboard's mixer page |
| `screen/internal/light/` | Lighting: the LED table (names, groups, positions), the effects (`fx_*.go`, each declaring its settings, listed by `light.Specs()`), the layer stack and the engine that `run` streams from |
| `screen/internal/lightedit/` | The simple view's rules for the Lighting tab: which lighting fits it (the reason when not), and turning it to and from a `[light]` table |
| `screen/internal/keys/` | The KB7's key presses, for the ripple and the states: Raw Input on Windows, `/dev/input/event*` on Linux; what `kb7screen keytest` prints. `held.go` writes to the log when a Windows, Ctrl, Alt, or Shift key, or F13 to F24, stays down unusually long |
| `screen/internal/runlock/` | The lock file `.kb7screen-run.lock` that makes `apply`, `restore`, `defaults` and `factory-reset` refuse while `run` runs |
| `screen/internal/defaults/` | The defaults of a keyboard: the snapshot of its tables (names `0x16`, and per profile `0x29`, `0x25` and `0x11`) and of its screen settings (`0x0d`, `screen.bin`, absent from snapshots taken before Commander read it and from the factory tables), the factory tables in `factory/` as read on 2026-11-29 from our keyboard, the `kind` of a snapshot (`factory`, `found` or `builtin`), the files in `devices/kb7/defaults/` of the configuration folder and its three markers there: `rest` (Commander does not use the keyboard; one word, how that began: `defaults`, `asis` or `factory`), `changed` (one word, why the keyboard does not hold Commander's layout: `found` or `unfinished`) and `owed` (a save did not reach the keyboard and is written again once it answers). "Rest" is the code's word and is never shown: a user reads "KB7 on default settings", "KB7 on factory settings" or "Commander is not using the KB7". No keyboard code: reading and writing the tables is in `apply` |
| `screen/internal/supervisor/` | Starts, stops and restarts `run` inside Commander, and stops it for the time of an apply. `New` converts a configuration folder of an earlier version right after it took the locks and before it reads anything; `Convert` does the same for the commands of `kb7screen` and `g703`, under the folder's run lock, and gives `ErrFolderRuns` when that is held. While the rest marker is there it starts no loop, so nothing opens the keyboard; a rest marker that cannot be read counts as one that is there. It also carries the requests for the defaults (restore the default settings, restore the Commander settings, keep the KB7 as it is, save the KB7 as it is now as its default settings), the factory reset the user asked for, and the notice that the keyboard no longer holds Commander's layout, which it writes to `devices/kb7/defaults/changed` and reads back at start. A save (an Apply) that fails after the configuration loaded sets `State.Owed`, kept in `devices/kb7/defaults/owed`: `retryOwed` asks for the Apply again (`opRetry`) once the loop reports the keyboard in use, at once the first time and later only 1, 5 and then 15 minutes after the last try began, never while other work runs or waits and never at rest; an Apply that works, or the rest, ends it, and the user's own save starts the spacing anew. A request that no longer applies when the supervisor comes to it is dropped with a log line. `Off` is the phase of a KB7 that is switched off in Settings (`Options.Off` at start, `SwitchOff` and `SwitchOn` through the queue): no loop is started and every keyboard job is dropped, so nothing opens the keyboard, and what was known of it (the profile to resume, the comparison with the keyboard) is forgotten; switching on is a reload. A reload that stops a loop with the keyboard in use sets `State.Reloading` until the new loop reports the keyboard back, not responding or left to Swarm II, at most 15 s; the window holds its page with the work dialog meanwhile. A configuration that could not be loaded reloads by itself (`reloadWhenFixed`, checked at every 2 s poll), and only while the KB7 is Failed because the folder did not load (not because the loop ended with an error), no work or request runs or waits, the folder's TOML files changed since the last read and then stayed unchanged for 2 s (`settleTime`), and a trial read succeeds; it then makes the same reload as Reload configuration in the system tray, at most once per change, and calls `Options.Reloaded`, which `cmd/commander` wires to the registry's `ReloadAll` so the other devices read the folder too. The change is seen through `layout.FolderMark` (name, size and time of each TOML file in the folder, `profiles`, and `devices/kb7` and `devices/displaypad` with their `profiles`), which the window's watch of the folder uses as well. A fix in a file that is not TOML and a folder that fails while Commander does not use the KB7 still need Reload configuration, and a Commander that runs is never reloaded by a change to the folder |
| `screen/internal/panics/` | A panic on one of Commander's goroutines written to its log with the stack before the process ends (`SetLog`, `Go`, `Log` deferred at the top of a goroutine); every goroutine of Commander's own starts through it, and nothing else about a panic changes |
| `screen/internal/request/` | The `stop` and `reload` requests a running `run` answers (`kb7screen stop \| reload <folder>`) |
| `screen/internal/access/` | What the commands that use the keyboard share: the Swarm II check, opening the keyboard, the ledger of a folder |
| `screen/internal/tray/` | The notification-area icon, menu, tooltip and balloons, the second icon (`SetSecond`, id 2, the battery) and the device change messages (Windows) |
| `screen/internal/autostart/` | Start with Windows (the per-user Run key) |
| `screen/internal/deviceupdate/` | Reads the public driver list as text and compares releases. The source, USB release table, daily timer and notification are wired in `cmd/commander`. The KB7's USB release comes from the HID attributes read at open. The list's versions belong to the software component. |
| `screen/internal/child/` | Starts another program with pipes and no window, and ends it (`Start`, `End`, `Ended`, `Close`). On Windows the program is in a job that ends with Commander, with `Options.Alone` for one that may start no other, and `Options.Image` for the one file that may run. `Ended` is true only once the process is really gone. The plugins use it, and so does `guest` |
| `screen/internal/guest/` | The Go side of the second program, `commander-devices` in `crates/`: the messages, read as strictly as in Rust and tested with the same cases (`crates/wire/cases/`), the calls and events over its pipes, starting it only with the SHA-256 that Commander knows, pings, restarts and the end, letting go of every key when in doubt, and one device as a `module.Instance`. Commander doesn't start it yet |
| `screen/internal/ownfiles/` | Replaces `commander.exe` during an update so that it is never missing, notes how far the update is, and puts the old version back when the new one doesn't come up. Holds a file open from its check until it is moved, started or deleted, and has the lock file for two Windows sessions. Notes in `docs/code/ownfiles.md` |
| `screen/internal/secondfile/` | The file of that second program beside `commander.exe`: whether the one with the built-in SHA-256 is there, fetching it with an update or on request, and removing older ones that Commander noted. Nothing asks for the file yet. Notes in `docs/code/secondfile.md` |
| `screen/internal/pluginupdate/` | Checks and caches the plugin list, chooses compatible releases, verifies and unpacks downloads, exchanges folders for updates, installations, and removals, and recovers interrupted moves. Commander keeps removed plugins in `backup/removed-plugins/<id>/`. The plugin manager handles consent, stopping, the trial start and rollback. |
| `screen/internal/update/` | Commander updates: release versions, picking the update from GitHub's release list, `SHA256SUMS.txt`, the checked download (no Windows calls; the swap and restart are in `cmd/commander`) |
| `screen/internal/appdata/` | Settings (`%APPDATA%\Commander\settings.toml`: the folder, updates, theme, the battery icon, the device followed, the log detail and the log size limit, the width of the window's sidebar (`side_width`, held between `MinSideWidth` and `MaxSideWidth`), whether the sidebar shows devices that aren't connected (`show_disconnected_devices`; it does without the key), and in `[devices]` the device modules switched off, the names given to devices, and the order chosen for them; `profile_order` is that of the game profiles), the logs (`%LOCALAPPDATA%\Commander\commander.log`, `window.log`; `logs.go`: their rotation in parts under one size limit for all logs together, `SetLogLimit`, `LogsSize`), the log detail (`detail.go`: `Detailed`, `Detailf`, and `Notef` for a line at every level) and the WebView2 data; every line of every log passes `logFile.Write`, which replaces the user's profile folder by `%USERPROFILE%` (`~` elsewhere; `redact.go`), so a path in a new log line needs nothing extra and logs can be pasted into bug reports; `SetPortable` moves all of them to `config\commander` of a portable Commander, which never saves its folder. `plugins.go` keeps the plugins the user allowed to start in `[plugin_consent]`, by plugin id with the fingerprint of the plugin's files; on Windows each record is sealed for the current Windows user (DPAPI, `seal_windows.go`), so a copied settings file brings no consent to another user, and on other systems the record is stored unsealed (`seal_other.go`). Every save sets `plugin_consent_taken_over`, which this version never reads: v0.3.0-beta.1 to v0.3.0-beta.3 took over a yes from the configuration folder when it was missing, so it stays for a user who goes back to one of them. `PluginConsentStore` is the store `internal/plugin` uses; its `Load` names the ids of records whose seal does not open. One lock in the package covers every read and every read, change and save of the settings file. Every error of that file is a `*SettingsError` (`Read` says whether it could not be read or could not be saved), which `control` words for the user |
| `screen/internal/listorder/` | The order the user chose for a list: `Sorted` puts items in it, those without a place last, and `Placed` works out what to keep after a move, with the ids that are not shown now in their old places |
| `screen/internal/bridge/` | The line protocol between Commander and its window: one JSON object per line (calls, answers, events) over any byte stream |
| `screen/internal/pipe/` | The per-user named pipe between Commander and its window, `\\.\pipe\Commander-<SID>-<32 random hex digits>` (`NewName`, new at each start of the tray; the tray tries one more new name when listening fails): only the signed-in user can open it, remote clients are rejected, and the dialling side checks that the pipe's owner is the user. Which clients the tray serves is decided in `cmd/commander/window_windows.go`: the tray starts `commander.exe --window` itself (Open Commander, the click on the icon; a second start of the program finds the tray through the run lock and shows "already running", nothing else starts a window) and hands it the pipe's name in the environment variable `COMMANDER_WINDOW_PIPE`, which only that child gets and which the window takes out of its environment. The tray serves only a client whose process ID (`GetNamedPipeClientProcessId`) is a window process it started and that still runs (`windowKids`, which holds a handle of each, so the ID cannot go to another process meanwhile); any other client, also one of the same user, is closed at once, and a log line names its program file (the name only, never the folder), at most one line a minute. This holds through an update, when the tray runs on as `<exe>.old` and starts the new program, and for a portable copy, as it does not compare files. A window without the variable dials the fixed `\\.\pipe\Commander-<SID>` on which Commanders before this rule listen: an old tray, during an update, starts the new program as its window. It does not stop a program of the same user that injects into or debugs Commander or its window, and a `commander.exe --window` started by hand is no longer served |
| `screen/internal/control/` | Answers the window's calls (state, settings, updates, and for the G703 `mouse`, `saveMouse` and `restoreMouseDefaults`, on the `mouse.Owner` its module hands out while it is on; for the DisplayPad `deviceProfile` and `saveDeviceProfile` with the device `displaypad`, and `saveDisplayPad`; `placeButton` works out a move or copy of a button on the window's drafts and writes nothing, `saveDeviceProfiles` saves the game profiles it changed as one; `symbols` lists Commander's own symbols and `useSymbol` puts one in `media/symbols/`, and `fitTitle` cuts a title to what fits on a button in its font, size, and place, or, with `name`, makes the name of a plugin's action fit (`buttoncalls.go`); `plugins` and `setPlugin` for the plugins, which the state lists too, and `pluginSeen` once the line of a plugin that Commander turned off was in view; `setDevice` and `renameDevice` for the device modules; `saveOrder` for the order of the devices or of the game profiles in the sidebar (`order.go`), which the state's `devices`, `modules`, and `games` then have; `service` and `switchService` for the Windows service of a device, by the device's id, with `busy` while a switch runs, the service is starting or stopping or the settle time after a switch that may have sent it a control, worked or failed (`serviceSettle`, 10 s; `winsvc.LongestSwitch` more when the run with administrator rights did not end in time; RGB Fusion has only that last wait), runs, and a failure kind (`refused`, `notResponding`, `other`); `saveToKB7`, the window's Try again after a save that did not reach the KB7, which hands over the request of the tray's Save to the KB7) and turns what happens in Commander into events; `state` lists the devices of the sidebar (`refused` has the sentences for a device whose firmware Commander doesn't support, from `module.RefusalLines`, and `unanswered` says that the KB7's firmware is known and a part of it is missing, and `battery` is the last level the battery reader has, for a device that is connected; a new level sends the state again, and the window then changes only the sidebar's popover) and the device modules built in, and `activeGame`, the game profile that is active and the device that says so; `duplicateGameProfile` copies the game profile with the given id and answers the id of the copy; `deleteGameProfile` answers `moved`, the files that went to `backup/changed/`; `gameProfile` answers `places`, the devices that hold game profiles with their number of places and the places the other game profiles are on, for the rows of "What each device does", and the state's `kb7` has `places` and `inUse` for the count on the KB7's page, and `placesVersion`, which `saveProfilePlaces` (`places.go`) gets back with the game profiles that moved; `newProfile` takes the `place` for a new one (the order of the devices asked is `followOrder` in `kb7.go`, the one place for it). The KB7's part of the state and its calls are behind one gate, `kb7Listed` (`kb7.go`): its module is on, the supervisor is not `Off`, and the KB7 is known (reached in this process, or the folder has a layout, `devices/kb7/` or the ledger); while the gate is closed the window gets what it gets from a Commander that never had a KB7, which a test compares. No window code and no Windows code. `testdata/golden.json` is the state and the device call answers the window gets for the KB7, the G703 and the DisplayPad (`go test ./internal/control -run TestGolden -update-golden` writes it anew; a move of a device into a module must not change it, and `TestGoldenWithModules` compares the same calls with the G703 and the DisplayPad as modules that run). `work.go` keeps the list of work that runs (`workList`): every call of the window while it is answered, and the KB7's loop while it applies or reloads. While the list is not empty a `work` event goes to the window every `workEvery` (5 s; a variable so tests can shorten it) with each piece's device, call and run time in ms, and one more with no work when the last piece ends. The `alive` call reads nothing and answers at once: it is the window's check that Commander is there. `kb7facts.go` has the KB7's sentences that the system tray and the window share (`UnplugTextFor`, `SavedTitleFor`, `SavedTextFor`); the state's `kb7` carries `unplug`, `saved` and `savedCount` from them. `UpdatedText` and `LogFailedText` are the same for the update answer (`updated`, from `Deps.Updated`) and the settings answer (`logError`, from `Deps.LogErr`) |
| `screen/internal/folder/` | The one owner of every path in the configuration folder, without imports from the repository: the constants of the general folders, and `Device` with `Dir`, `Settings`, `Profiles` and `Defaults` for what a device keeps in `devices/<id>/`. A new device is one line there. `old.go` has the names of the layout before that: `NewMedia` maps an old media path to its new place, `Find` finds the file a TOML names (the new place first, then the old one), `IsOldPath` says whether a path is of the old layout. A test (`guard_test.go`) fails on an old path in any other code than `old.go` and `store/convert.go` |
| `screen/internal/layout/` | Loads the configuration folder: the KB7's settings per game profile in `devices/kb7/profiles/` (or, in a folder not yet rewritten, the layouts in its root; `Config.Legacy` tells the two apart), `profiles/` with the default profile that `settings.toml` names (`Config.Desktop`; `profiles/desktop.toml` without a choice), and `devices/kb7/settings.toml` (the KB7's settings that are not per profile, today the screen timeout); `LoadPad` loads `devices/displaypad/` (per game profile its buttons in `profiles/`, and `settings.toml`) |
| `screen/internal/run/screen.go` | The loop's read of the KB7's screen timeout once per connect, and the write of the saved one right after it |
| `screen/internal/gui/web/screen.js` | The KB7 page's Screen tab; it learns the KB7's value from the state, and saves through the `saveScreen` call |
| `screen/internal/store/` | The only code that writes the configuration folder: building files, `devices/kb7/settings.toml`, the files of `devices/displaypad/`, `devices/motherboard/settings.toml`, the `switch_when_running` migration, picture, symbol and font import (to the folders of `media/`; a font is refused with "Could not use this font file." unless `picture.ParseFont` takes them), backups and atomic writes. A save is validated with `layout.LoadWith` plus `apply.CheckPictures` before anything is written. `SaveSides` saves the buttons of several game profiles of the KB7 and the DisplayPad as one: when a file cannot be written, the ones written before it get their old bytes back. `DuplicateGame` (`duplicate.go`) copies a game profile with its file for every device, without its program, and leaves nothing behind when a file cannot be written; in a folder with layouts in its root it puts the copy's KB7 settings in `devices/kb7/copies/` while the KB7 is off, for the rewrite to pick up. A game profile saved with `GameEdit.KB7` nil is off the KB7 and keeps its KB7 file; put on again without one it gets a copy of the default profile's. `GameEdit.NoLayout` saves a game profile without making a KB7 file for the place it names, for a Commander whose KB7 is off or was never seen, and `GameEdit.NoPad` leaves the DisplayPad's files alone. `kept.go` keeps a deleted game profile's files in `backup/deleted/<name>/` (`DeleteOpts`; `Files` sends them to `backup/changed/` instead), lists them (`ListKept`) and puts one back (`LoadKept`). `view.go` is the folder as a save sees it: the older migration and the Desktop pin first, then the rewrite of a folder with layouts in its root into `devices/kb7/profiles/` (staged in `devices/kb7/.rewrite/`, finished by the next save when it stopped half way, by way of `resume.go`); `store.Load` gives that view without writing, for the window. `convert.go` converts a folder of an earlier version (see "Conversion" below); `IsOldFolder` says whether a folder is one, `WasConverted` whether it holds the copy a conversion makes |
| `screen/internal/gui/` | The window: `commander.exe --window` shows the embedded page (`web/`) in a WebView2 control and relays its calls to Commander over the pipe; nothing outside the embedded files is loaded, new windows, dropped files and permission requests are refused, only messages from the embedded page are relayed, DevTools only in `dev` builds. The page has no top bar: the sidebar (`.side` in `web/index.html`) carries the helmet and the name at its top, the pages in the middle (`#nav`, the part that scrolls) and at its foot the status (`#dot`, `#status`), which only a screen reader hears unless Commander doesn't respond, and under it `#foot`: GitHub's mark, which makes the `openProject` call (Commander opens `control.ProjectURL`), and Commander's version, with "update available" beside it while an update is on offer. `web/app.css` starts with the scale every rule takes its sizes from: `--t-title`, `--t-head`, `--t-name`, `--t-body` and `--t-note` for type, `--s1` to `--s5` for spacing, `--card-pad`, `--card-gap`, `--page`, `--r-card`, `--r-tile`, `--r-ctl`, and `--measure`, the widest a card of fields gets. A `.section` is the card, with its heading inside. The Settings page has tabs (General, Devices, Game profiles, Plugins, Logging and files) made with `tabBar`, the row the device pages use, and remembers the open one in the page only; a tab without a card is left out. The open tab's panel puts its cards in rows (`.sgrid`, up to 1100 px wide): two cards with the class `half` that follow each other stand side by side (`.spair`), every other card takes the full width. `web/settings/page.js` draws the page from the cards of the other scripts in `web/settings/`: `general.js` has General, Theme and System tray, `switching.js` the device to follow, `switch.js` the switch of a setting and its save, `folders.js` the fields of the two folders and how they are changed, `log.js` those of the log's detail and size, `plugins.js` the tiles of the plugins with the question before one is turned on, and `devices.js` the switches of the devices with the question before the KB7 is turned off. Buttons have two ranks: `.btn`, the cut-corner button, for an action that commits, and `.bsmall` for one that helps; `.bsmall.danger` is the red text of an action that destroys. The KB7's Lighting tab (`web/lighting.js`) is built as stage and dock: the tools (`.ltools`: the situation, the view), the stage (`.lstage`: the picture and the strip with the brightness) and the dock (`.ldock`) of cards (`.lsec`), in both views: the advanced view (`web/lightadv.js`) puts its three cards (`.llist`, `.leffect`, `.ldetail`) in the places of the simple view's. Which situation, part, status light and layer the tab shows, and whether a layer is being added, is kept in the page only and is never sent to Commander. The dock asks for the room beside the sidebar and never for the width of the window (the container `dock` in `web/dock.css`): its cards stand in a row from 55em, in two columns below that, and in one below 32em. The Buttons page does the same: `web/buttons/sizes.js` counts with the width of the page itself, and its rules in `web/buttons/page.css` ask for the page as their container. In a window of 950 px high or more with that row, the tab takes the rest of the page's height and the dock fills it; otherwise the page scrolls as a whole. In the advanced view the Effect card is as wide as the Layers card, so that the name of every effect fits on one line and the card doesn't scroll with a layer that lights every key. The Buttons tab of the KB7 and the DisplayPad is one page for every device, in `web/buttons/` (`page.js`, `.bpage`). It knows a device only by a description: its rows, columns, and pages, the places it doesn't have, and what its buttons can show. `web/kb7buttons.js` gives it the KB7's, `web/displaypad.js` the DisplayPad's. The page has the grid (`grid.js`) with the row of pages, the large preview with Copy to..., Move to..., and Delete, two cards (`cards.js`: what the button shows, and what it does), and the lines under them. While the page shows, the window can be seen, and no popup is open, `live.js` asks once a second for the values of the plugins that have a value on that page, and only a button whose value changed is drawn again; the old picture stays until the new one is there. The popup (`popup.js`, `.bpop`) edits a copy of one button (`work.js`) in steps, and its Save saves at once; each part of a step is a script of its own that registers in `CommanderButtonParts`. `store.js` and `saves.js` hold what is saved and what waits for the save bar, and make the calls that read and save the buttons. `words.js` has every text of the page and the popup, `crop.js` the arithmetic of the title's place and of the part of a picture that shows, which the DisplayPad's lock picture uses too. The G703's Buttons and Lighting tabs (`web/mouse.js`) are built as stage and dock around a picture of the mouse from `web/mousepic.js`, which `index.html` loads before `mouse.js`: a line drawing in SVG (`.mpic`) on the stage (`.mpstage`), a summary per button or lamp beside it with a line to it, the cards in `.mpdock`. `mousepic.js` holds the drawing and, in `MODELS`, a table per model of where its buttons and lamps are; to add a mouse, add its key (the page's device id) to `MODELS` with its `buttons` and `lamps` in the order of the page's `BUTTON_NAMES` and `ZONE_NAMES` (`area` for a main button, `wheel`, `top`, `side` for a button on the left edge, `dot` for a lamp, `on` for a lamp that lights a button), each with the side its summary stands on. The table holds no names: every text stays in `mouse.js`. Which zone, button and situation is selected is kept in the page only. `web/lightparts.js` makes the parts of a Lighting tab that the G703's page and the motherboard's share: a card, a field, a slider, a zone's summary with its color dot and an effect's tile; it holds no texts. The motherboard's page (`web/motherboard.js`) puts the part cards above the dock. The product and zones come with the state. `web/boardmodel.js` matches the module's product and the zone IDs to the ATX drawing. It holds the coordinates and the lines between connectors. `web/boardpic.js` draws the board, lights the parts from the drafts, and uses the stage in `web/mousepic.js` to place the cards and draw their lines. With little room or an unknown layout the same cards stand in the order of the zones in the state. A device that comes as data has the page `web/devicepage.js`, drawn by `web/devicepic.js` with the mouse's outline (`SHAPE` in `mousepic.js`) or the keys of `web/keyboardpic.js`, which the Everest Max's drawing uses too; `web/lightpage.js` has the cards of its effects, shared with the Everest Max's page. The page tells the window process whether it has unsaved changes (`__unsaved`). While it has, a click on the close button keeps the window open and gives the page the event `__close`: the save bar asks, and after Save or Discard the page answers with `__close`. The page answers `__close` with `__unsaved` at once. A click during a save closes the window after the save, when that went through. The window also closes at a click at least 5 s after an earlier one when the save still has no answer (`CLOSE_ANYWAY_MS`) or the page has not answered `__close` (`pageSilence`); what Commander has not saved by then is lost. A device name that is typed and not saved counts only when the window closes, not when another page is opened. A change in the popup of a button counts the same way, and the save bar then asks at the bottom of the popup (`web/closing.js`); Esc there is Keep editing. When the page under the popup goes away (its game profile, its device, or the folder can't be shown), the popup closes and its change waits on the save bar. Save in the popup waits for a save or a move that still runs. Until its own save is sent, Cancel drops it (`web/buttons/popupsave.js`). The window closes without asking when Commander's pipe ends, after Windows has ended the session, and when the page has crashed. The calls that answer with all the settings (`ALL_SETTINGS` in `web/calls.js`) go to Commander one at a time, so an older answer can't replace a newer one. `web/work.js` draws the work dialog and its progress, handles retries and watches for silence. `web/unsaved.js` is the save bar: which pages have unsaved changes, what the bar says of them, Save and Discard, and the question before a page or the window is left. Every page answers it in one form (`editors` in `web/app.js`; `docs/code/gui.md` has the form, and the other questions that `app.js` asks every page). `web/kb7saved.js` is the line after a save to the KB7. `web/kb7notices.js` draws the KB7 notices about changed profiles, pending saves and device problems. `web/pages.js` keeps which page is open and opens another one, and `web/drawing.js` puts it in the window and keeps the focus where it was. `web/modulepages.js` draws the page of each device module around what its own script makes, and `web/mousepage.js` that of the G703. `web/missingfile.js` is the notice about a missing file of Commander's, with the button that downloads it. `web/pagenotices.js` has the notices that the pages of the devices share, and the banner for a folder that can't be read. `web/common.js` holds what the pages share without drawing anything: `el` makes an element, `str` gives a text or nothing, `newest` tells the answer of the newest call from an older one, `linger` keeps a popover open for 0.3 seconds so the pointer can move onto it, and `replaceKeeping` puts nodes in the page without moving the ones that are there already, so a dialog in them stays open and the focus stays. A game profile's page is `web/games.js`, opened and followed by `web/gamepage.js`, with Duplicate and its line in `web/duplicate.js` and the kept game profiles of New in `web/kept.js`; game profiles are managed there and nowhere else. `web/mixer.js` is the KB7's Mixer tab. `web/rename.js` makes Rename on every device's page, with `web/rename.css`: the button and the field with the name. `web/rowtips.js` is the one popover of the sidebar's rows: a row tells it its lines and its state without the name, and it decides when they show, whether the first one has the name (only while the name in the row is cut), and what a screen reader hears of them. `web/roworder.js` lets the user move the rows of the sidebar and keeps their order, with `web/roworder.css`; its `moves` is the dragging, the menu and the keys alone, for another row of things. `web/places.js` is the row of places on the page of a device that keeps game profiles, with the card of a free place and the moves that wait for Save, with `web/places.css`; `web/sidewidth.js` is the sidebar's edge that can be dragged. `web/sidebardevices.js` decides which devices have a row there and has the section Sidebar of Settings. `web/attention.js` draws the dots of Settings and Updates in the sidebar and of the Plugins tab, times the pulses, and tells Commander which plugin that is off was seen. `web/calls.js` keeps the calls that wait for their answer. While the work dialog is up or a call waits, any message of Commander's (an event, the answer to a call) restarts a wait of 20 s (`WORK_SILENT_MS`); when it ends the page makes the `alive` call, and when that is not answered within 5 s (`WORK_ALIVE_MS`) the dialog lets go of the window, and the line at the top of every page and the sidebar's status say that Commander isn't responding, naming the device of the work from the last `work` event. Every call that waits then ends with that sentence as its reason, so its button works again; an answer that still comes only counts as a sign of Commander. The exception is a save (`save` in `web/calls.js`): with its late answer the page shows what was saved and keeps what was changed since. Another save from the same page waits for the answer first and then sends what is still unsaved, unless the answer says that something was changed outside Commander: then the page asks first. `web/pagesave.js` holds what every page does around a save: the failure's sentence, and saving once more after a late answer. `web/wording.js` makes the sentences and the names of the devices in every text: the name a device has now, with or without its article (`NAMES`), a lead with the reason of an error (`plainError`), and the capital at the start of a line (`capital`). `web/state.js` holds the last state from Commander and answers what it says: which devices the sidebar has, the game profiles and the active one, the plugins, and whether Commander works on the KB7. It is also the only script that changes that state, when the answer to a save comes before the next one. `web/settingsstate.js` holds the settings in the same way, with the error of the last read, and `web/updatestate.js` what is known of an update to Commander. `web/frame.js` sets the theme, asks the window process for the height the page needs, shows the whole text of a list that is cut on hover, and refuses files dropped on the page. `web/marks.js` draws the sidebar icons and the warning triangle that tabs and notices also use. `web/devicemarks.js` decides from the state which mark a device has in the sidebar, and what its popover says. `web/sidebar.js` draws the rows of the sidebar, `web/status.js` the status under them, and `web/sidefoot.js` the foot. `web/tabs.js` makes the row of tabs of a page (`tabBar`) and the Advanced tab that devices share (`advancedTab`); `web/kb7page.js` is the KB7's page, with the profile it shows, and `web/kb7tabs.js` its own row of tabs with what each of them shows. `web/requests.js` holds what every control does around its call (`run`): it is busy until the answer, and the line under it says what went wrong. A call that takes long while Commander is there keeps waiting. Both waits go by the clock, not by the timer, so a window that was hidden or throttled asks again rather than decides from a late timer. See `docs/design/window-redesign.md` |
| `screen/internal/gui/browsertest/` | Tests only, so nothing of it is in a program: the window's real page in the installed Microsoft Edge, unseen and with an empty profile, on Windows only. No address on the web resolves for its pages and services (`--host-resolver-rules`), and its search for devices in the local network is off (`--disable-features=MediaRouter`); on Windows the run fails when Edge reaches for one all the same (`network_test.go`). One connection is left: where Windows is signed in with a Microsoft account, Edge's account library (`oneauth.dll`) signs in with it at the start and fetches its name and picture from Microsoft, outside those rules; no switch is known that stops it. The tests talk to Edge over two pipes (no port) and stop it when they end, also after a panic (`process_windows_test.go`: a job that ends with the test). `testdata/standin.js` stands in for Commander: it notes every call with its arguments, answers from `testdata/answers/`, and can refuse a call, hold its answer or give it late, also one worked out when the call came (`standIn.next` with `early`, `standIn.release`); a call it does not know is an error. `testdata/clock.js` replaces the page's timers and date, so a test moves the time (`forward`); it waits for the `close` event of a dialog, which Edge sends only with its next frame. Every error in the console fails the test. The tests run side by side: at most four windows in one Edge, more Edges when the computer has more than six processors (`browserWithRoom`), and three windows for every four processors in all. A test takes part in that by itself with its first window or with `each`; one that opens its windows only in its own subtests starts with `alongside(t)`, and one that measures time says `alone`. The stand-in takes the state of Commander from `testdata/states.json` (`standIn.become`; for each state once with the products' names and once with long names), which `TestBrowserStates` in `internal/control` makes with Commander's own code (`-update-answers` writes it anew), and other answers from `testdata/changes.json`, which `TestBrowserChanges` checks. `special_test.go` lists the special cases (notices, dialogs, failed saves, devices that are away or switched off, a folder that does not load); what each shows is on record in `testdata/special.json`, and `go test ./internal/gui/browsertest -run '^TestSpecialCases$' -args -record` writes it anew after a change that was meant. `buttoncases_test.go` does the same for every state of the Buttons page, its popup, and the dialog of Copy to and Move to, with long names and with words twice as long, and also measures the contrast of every text, sign, and border (`testdata/contrast.js`, `testLayout.contrast()`: 4.5:1 and 3:1) and the distances between cards, rows, and tiles (`testdata/spacing.js`, `testLayout.spacing()`: 20, 16, 12, and 8). `buttonroom_test.go` looks at the page, its popup, and that dialog beside a sidebar of 180, 232, and 480 px, and wants the same page for the same room, whatever the width of the window. `layout_test.go` checks every page, tab and special case at three widths, in both themes and with long names: nothing sticks out, overlaps, scrolls sideways or is cut without "…" and its whole text on hover (`testdata/layout.js`); `-args -pictures=<folder>` writes a picture of each. `compare_test.go` compares the window of two versions (see "Comparing two versions of the window"). The other files are scripts of what the window does: the work dialog, the notices, saving, the sidebar, Settings and drawing. They record the window as it is: a fault it has today stands in `known_test.go` with its reason, and a layout fault that is repaired has to come off that list. Without Edge the tests skip, and fail where `CI` is set. `TestBrowserAnswers` in `internal/control` compares every answer file with what Commander answers; `go test ./internal/control -run TestBrowserAnswers -update-answers` writes the parts Go makes (the KB7's lamps, the effects, the preview frames, the motherboard's zones) anew |
| `screen/internal/startenv/` | Records the five `WEBVIEW2_*` environment variables before the WebView2 binding's package init sets them, so the tray can put them back and the programs it starts from a KB7 button do not inherit them |
| `screen/internal/symbols/` | Commander's own symbols for buttons: 14 white PNGs on a transparent ground, with their ids and names. `Data` gives the file, `Of` says which symbol a file is |
| `screen/internal/icon/` | The helmet icon: the generator (`gen/`, `-version <tag>` in the release build), the ICO and the Windows resources: the DPI manifest and the version information (`version.go`) of `commander.exe`, `commander-devicetest.exe` and `kb7screen`. The committed `.syso` files carry the version `dev` (0.0.0.0); a test checks them. `helmet-256.png` is the reference render. `DrawBattery` draws the battery icon, pixel by pixel, at 16 to 32 px |
| `screen/cmd/commander/` | Commander, the windowless tray program; design in `docs/design/commander-tray.md`. `commander` in `main_windows.go` has the order of the start and the stop, with every `defer`; its parts are methods of `commanderRun`: `start_windows.go` (whether Commander may start, the supervisor, the plugins, the record of the start), `devices_windows.go` (the device modules and the window's calls), `trayicon_windows.go` (the icon, its state and its notifications) and `stop_windows.go` (the loop, the end of the Windows session, a panic and the stop). `order_test.go` keeps that order, on every early return too. `portable.go` finds `config\` next to the exe; `setup.go` is the switch `--setup` the installer runs; `installed_windows.go` tells an installed Commander from a portable one and writes the new version to the apps list after an installed Commander updated itself; `service.go` is the run with administrator rights that switches one Windows service, or RGB Fusion off (`--service off\|on <name>`), and `service_windows.go` starts it |
| `screen/internal/standards/` | The checks of the standards (see "Standards" below), as a test; no program uses it. `standards.toml` is the list of exceptions and of the files that hold only data, `layers.md` says which package and which script may use which, `rules.go` lists the rules that have a check. `source.go` and `script.go` read the Go files, the scripts and the styles without their comments, `exceptions.go` compares what is found with the list, `flags.go` rewrites the list, `changes.go` says what became wider since a release, and each rule has a file of its own (`sizes.go`, `layers.go` with `devices.go`, `colors.go` with `contrast.go` and `scriptstyles.go`, `forbidden.go`) |
| `crates/` | Device code in Rust. It has two programs. `commander-devices`, in `devices`, opens no device yet, and Commander doesn't start it. `commander-tester`, in `tester`, is for somebody who tries a model, and nobody has run it on a real device yet. `wire` holds the messages between Commander and `commander-devices`, with the cases that both sides test, `model` holds what is known of a device model and its rights, `hid` the way to a device and the three checks before a write, `family-razer` the packets, the gate, the models and the conversation of Razer, `sim` pretend devices for tests, `standards` the checks on this code itself. A model is a TOML file; `docs/code/rust/adding-a-model.md` says how to add one. Notes in `docs/code/rust/` |
| `.githooks/` | The commit hook that runs those checks, for who switches it on |
| `installer/` | The installer: `commander.iss` (Inno Setup 6, compiled by the release workflow), `before-install.txt` (its first page) and `portable-README.txt` (the `README.txt` of the portable zip). `screen/cmd/commander/installer_test.go` keeps their texts and the arguments of `--setup`; design in `docs/design/installer-portable.md` |
| `docs/PROTOCOL.md` | Protocol knowledge base, with status tags |
| `docs/PLUGINS.md` | The plugin protocol, for plugin authors |
| `docs/G703.md` | The G703's protocol notes: what Commander sends, the onboard memory, the do-not-send list, with status tags and their sources |
| `docs/design/screen-app.md` | Design of `kb7screen` and what it still needs measured |
| `docs/code/` | What a package of `screen/` needs you to know and its code can't say, one file per package: why something is done in that way, what a caller must do, what Windows and Linux do |
| `docs/devices/` | What was seen on a device model and on which firmware, one file per model. The models in `crates/` point to it |
| `docs/CAPTURE-GUIDE.md` | How captures are made and named |
| `docs/test-images/` | PNGs with known pixel values, for upload captures |
| `captures/` | Local raw captures, git-ignored (they contain keystrokes) |

## The project site

`.github/workflows/pages.yml` publishes `site/` to GitHub Pages, on a push to
`main` that touches it and after every successful Release run. The site is at
commander.work; getcommander.app and its www address are forwarded there by a Cloudflare
redirect rule. The header and
footer are repeated in each page: change them in all four.

### Pictures of the window: do this when a release changes the window

The carousel on the front page and the pictures on `devices/` come from one
list, `site/shots.json`. No HTML has to be edited.

1. Render the window's page with example data, 2800 px wide, in the dark and
   the light theme. Give all pictures the same height (1920 px now), so the
   carousel doesn't jump. Nothing personal in it: no real names, paths or
   serial numbers.
2. Save them as `site/img/<picture>.png` (dark) and
   `site/img/<picture>-light.png` (light). Replacing a picture under the same
   name is enough when its text still fits.
3. For a new screen, add an entry to `site/shots.json`. The order of the
   entries is the order of the carousel; `.github/scripts/shots.py` explains
   the fields. Check `title`, `text` and `alt` of a changed screen too.
4. Run `python3 .github/scripts/shots.py site`. It fills in the pages, reads
   the sizes from the files, and names what is wrong.
5. Run `python3 -m unittest tests.test_shots`. It fails when a picture is
   missing or a page does not match the list.

To use a picture on another page, put
`<!-- shot:ID:begin --><!-- shot:ID:end -->` there and run the script. An
entry with `"carousel": false` is used only that way.

The line drawings of the devices are separate files: `site/img/kb7.svg`,
`g703.svg`, `displaypad.svg`, `everest.svg` and `x570.svg`. `x570.svg` is a general ATX board,
with the lit parts and the headers for fans and strips in color, where they are
on the X570 AORUS MASTER. Only the front page shows it: change its `width` and
`height` there when the file gets another size.

### What the workflow fills in

- `shots.py`, as above, so a published page always follows `shots.json`
  (`tests/test_shots.py`).
- `release_links.py` points the links with `data-asset` at the files of the
  newest release, pre-releases included, and fills in the version between
  `<!-- release:begin -->` and `<!-- release:end -->`. When that fails, the
  links keep pointing at the releases page (`tests/test_release_links.py`).
- `umami_tag.py` adds `stats.js` with the counter's address, only when the
  repository variables `UMAMI_SCRIPT_URL` and `UMAMI_WEBSITE_ID` are set
  (`UMAMI_HOST_URL` is optional). It also adds the counter's origin to the
  Content-Security-Policy and a "Visit statistics" button to the footer. A
  value that is not valid leaves the page as it is, with a warning
  (`tests/test_umami_tag.py`).

`stats.js` loads the Umami script only after a yes that was really stored.
With Do Not Track or Global Privacy Control it doesn't ask and doesn't count.
`site/privacy/index.html` describes what is stored: change it, and its date,
together with anything that changes what the site or Commander sends or keeps.

## Conventions

- **Language**: everything in the repository is English: code, comments,
  documentation, commit messages. The spelling is American ("color",
  "center", "license"), in the window's texts as well. A name from elsewhere
  keeps its own spelling.
- **License**: GPL-2.0-or-later, for compatibility with OpenRGB. Every source
  file starts with `# SPDX-License-Identifier: GPL-2.0-or-later`; in Go files
  it is `// SPDX-License-Identifier: GPL-2.0-or-later`, followed by a blank
  line so it does not become the package comment.
- **Comments** (rule 8 of the standards): Go code in `screen/` has none, except
  license lines, instructions to Go, and the source of a borrowed fact as
  `// Source: name, file (license)`. A rule becomes a test or a name; other
  knowledge goes to `docs/code/<package>.md`, and what is known of a device to
  its own document, such as `docs/G703.md`. `internal/gui` still has comments
  until it is cleaned up.
- **Dependencies**: the Python toolkit `kb7tools` is **stdlib only**. No
  pyshark or tshark dependency; Python 3.10 is the minimum. `kb7screen` (Go
  1.27) uses `golang.org/x/sys`, `golang.org/x/image`,
  `github.com/BurntSushi/toml` and `github.com/wailsapp/go-webview2` (for the
  window; never with its `native_webview2loader` tag, which needs cgo or a
  bundled DLL), and nothing that needs cgo: it must build with
  `CGO_ENABLED=0`. It bundles four title fonts in
  `screen/internal/picture/fonts/`, each under the SIL Open Font License
  with its text next to it: Barlow Condensed SemiBold (`OFL.txt`, the
  default), Orbitron (`OFL-Orbitron.txt`, a variable font of which its
  default instance is drawn), Rajdhani SemiBold (`OFL-Rajdhani.txt`) and
  Share Tech Mono (`OFL-ShareTechMono.txt`); a published executable must
  come with those four texts (the release workflow copies them), and with
  `screen/THIRD-PARTY-NOTICES.txt` (the licenses of the libraries built in;
  update it when a dependency changes).
- **No deployment pipeline**: CI runs the tests and nothing else.
- **A failure says its cause where it is known**: a low-level package returns
  a typed error or a sentinel for each cause (`appdata.SettingsError`, the
  mouse's `ErrDefaultsNotSaved`, `ErrDefaultsUnreadable` and `ErrNotLoaded`,
  the plugin `Status` constants, `Manifest.NoProgram` and
  `Manifest.Unreadable`), the layer above
  classifies it with `errors.Is` or `errors.As`, never by the text of an
  error, and every cause has one sentence from one place (`control` for the
  settings file and the G703, `internal/plugin` for plugins, the DisplayPad's
  page for its pictures). An error that no cause covers keeps "The reason is
  in the log." The raw error goes to the log in every case. The sentences are
  in `docs/UI-TEXT.md`, Errors.

## Standards

`screen/internal/standards` holds the code in `screen/` to these rules. The
numbers are those of the standards; the ones that are missing have no check
yet.

| Rule | What is checked |
|---|---|
| 1 | Every exception stands in `standards.toml` once, with its place, number, reason and date |
| 3 | A file has at most 600 lines, a test file 1000; a Go function at most 100, also one held by a variable of the package; a function or method in a script 300, the functions inside it included. Comments and blank lines do not count. Not counted: the length of functions in tests, the function that wraps a whole script, and the files listed as `[[data]]`: Go files and scripts that hold no functions |
| 4 | A package or script uses only what `layers.md` allows it, and only a device's own code names that device: its id as a whole text, in a text that lists only ids, joined from pieces, or through a constant that holds it; in a script also as a word, such as the key in `state.kb7` |
| 12 | Colors come from the variables of `app.css`; the pairs of text and background in `contrast.go` reach their contrast in both themes, and a new text color needs a pair there; no `width` or grid column over 44 px, unless it follows the window as `min(100%, 420px)` does (smaller ones are marks and icons). All styles and scripts under `gui/web` are read, also in its folders |
| 15 | None of these: a fifth library, cgo, a goroutine that does not begin with `defer panics.Log()` (also one started with `WaitGroup.Go` or `AfterFunc`), a picture decoded outside `picture/load.go`, `innerHTML` and the other ways to set HTML from a text, an em dash, a source file without its license line |

What the checks cannot see is up to a review:

- a width or color that a script calculates or takes from a variable
- a width fixed with `flex`, with equal `min-width` and `max-width`, or in
  `rem`, and an excepted width that gets another size
- a text on a background that has no pair, and a text made fainter with
  `opacity`
- a device named in a longer text such as `devices/kb7`, through a Go variable
  or field, or through an object or list in a script
- a change of the checks themselves, such as a pair in `contrast.go`
- whether a split follows a subject

In `screen/`:

```sh
go test ./internal/standards                  # the check, in a second or two
go test ./internal/standards -tighten         # after an improvement: lowers the entries, never raises or adds one
go test ./internal/standards -moved           # after a move or a new name: lets the entries follow
go test ./internal/standards -v -run TestStandards -take="reason"   # takes all numbers again and prints what it raised or added
go test ./internal/standards -v -run Release -since-release   # what is new, higher or wider since the last release
```

The test fails only on what is worse than its entry, so an improvement needs no
change to the list. The entry of a size is rounded up to the next 50 lines, and
one step further when fewer than 10 lines would be left, so a small fix fits.
For the same reason `-take` also writes an entry for a file or function that is
less than 10 lines under its limit.

`-moved` is for a file, function or CSS class that got another name or place,
and for device names and colors that went from one file to another. It takes
from the old entry what it gives to the new one, with the same reason, so the
total never rises. When it is unclear which entry belongs to what, it leaves the
list as it is, and the entry is changed by hand.

`-take` is for after a merge: a new entry gets the reason given and the date of
that day, and a raised one keeps its own reason with the new one behind it. It
adds and raises nothing for rule 15; such an exception is written by hand.
A mistake in `layers.md`, a package without a layer and a wrong data file can
have no exception, and while there is one, no flag writes the list. Read the
difference before it is committed. An exception that is raised or added, a
changed rule, a new command to a device and a new dependency are agreed first
and get a commit of their own, with the old text, the new text and the reason.

A new package gets its place in `layers.md`. A new rule is a function that
returns findings and one line in `rules.go`.

To run the check before every commit, switch the hook on once, for all
worktrees of the clone:

```sh
git config core.hooksPath .githooks
git config commander.go <full path of go>     # only when go is not on the path
```

The hook checks the files as they are on the disk, also what is not staged.
`git config --unset core.hooksPath` switches it off. On Linux, copy the file to
`.git/hooks/` and make it executable there instead; Git runs no other.

CI runs the same check first, on Windows and Linux, on every branch that is
pushed, and prints what is new or higher in the list since the last release, new
data files and what `layers.md` allows more. A
failure on one of the two systems does not stop the other. A change goes to
`main`, and a release is made, only when both are green on that commit.

## Invariants

- **Hardware safety**: only commands that have been observed in a capture are
  ever replayed. Firmware-update and bootloader commands and Swarm II's
  "recover" function are never implemented; they belong on the do-not-send
  list in `PROTOCOL.md`. No fuzzing of write commands. The keyboard's own
  factory reset (feature report `a5 f2 00 00`) is sent only on the user's
  explicit request: the "Factory reset" section of the Advanced tab after
  its question (the window's `factoryReset` call carries `confirmed`, which
  only the question's button sets, and `control` refuses the call without
  it), or `kb7screen factory-reset <config> --yes`. Nothing sends
  it on its own or as a step of other work, and no other code path may call
  `keyboard.FactoryReset`: "Restore default settings" writes the defaults
  table by table, with the commands `apply` already sends, and a test pins
  that it never sends the reset. The rule changed on 2026-11-29; before
  that the reset was never sent (see `docs/design/defaults.md`).
  The G703 gets only the requests listed in `docs/G703.md` (a test in
  `internal/hidpp` fails on any other); nothing is written to it without
  the user saving or restoring its default settings, every write is read
  back, its two idle times are written only as 60, 120, 300 or 600 s, its directory sector is never written, and no firmware feature is
  ever sent. Its onboard mode is set only right after a save or a
  restore, to host mode and straight back, so the mouse loads its profile
  again (`hidpp.ReloadProfile`); it never stays in host mode. That rule
  changed on 2026-12-04; before that the mode was never set (see
  `docs/design/g703-lighting.md`). Of the RGB effects (`8071`) Commander
  sends the mouse only the gets of functions 5 and 8 and the two sets
  `01 00 06` and `01 01`, right after the user switched the Logitech
  LampArray Service off, and only while the mouse is in onboard mode and
  G HUB does not run; they give the lamps back to the mouse and write
  nothing to its memory. The reads of the device test send any
  Logitech device only the reads of their own list (`screen/internal/deviceread/allow.go`,
  the table of `docs/design/device-test.md`), a Razer keyboard or mouse
  only the reads of `razerAllowlist` (`screen/internal/deviceread/razer.go`)
  that its row of `razer_products.go` lists, with OpenRazer's interface,
  transaction id and wait, a Stream Deck XL only the get feature reports
  of `streamDeckAllowlist` (`streamdeck.go`) that Windows lists for it, a
  Kraken with a screen only the requests of `krakenAllowlist` (`kraken.go`)
  followed by zeros, and nothing to any other device; never the serial
  number (HID++ `0003`, Razer `00 82`, Stream Deck feature report `06`,
  `HidD_GetSerialNumberString`), never a Razer command whose id has bit 7
  clear, never Stream Deck report `03` or a set feature report to one,
  never the Kraken's start messages (`70`), duty writes (`72`), lighting
  read `20 03`, lighting or screen writes, or a feature report to one, and
  no device path goes into the report. A change to `razer_products.go` comes from OpenRazer's
  source, never from a guess; update the commit named at its top.
  The steps of the device test (`screen/internal/devicetest`) are the one
  place that sends commands from a named public source to a device they were
  not checked on: the owner of the device checks them, and the test, the
  README and the site say so. They write only
  through its gate: every report it may send is worked out from the device's file before
  anything opens, filled with zeros to the length Windows lists, and compared
  byte for byte before it is sent. Nothing is sent to a device whose report
  ids Windows does not list or lists shorter (a device whose file says its
  reports have no number may have none listed at all: a BlackWidow V4 with
  firmware below 1.5 has a feature report of 91 bytes and no id), and the
  gate looks for the maker's programs and for general lighting programs before
  every write.
  On the X570 AORUS MASTER it looks for Commander too, which sends the saved
  lighting to the same controller by itself, over the test color. A
  device that offers a lamp array to Windows (usage page `0059`) also waits
  until Dynamic Lighting is off for it: `AmbientLightingEnabled` under
  `HKCU\Software\Microsoft\Lighting\Devices\<device path>`, or under
  `HKCU\Software\Microsoft\Lighting` when the device has no value of its own.
  Microsoft doesn't document these values, and Dynamic Lighting is reported
  to be on by default, so with neither of them set the tester is asked once
  to look in Windows Settings. A write that fails while Windows still lists
  the device gets one more try with the device opened again, reads first;
  only a second failure counts as refused. Only the answers after the device
  was opened again count. It is found again at the path it was chosen with and
  nowhere else, so another device of the same kind never takes its place; one
  that comes back on another port has to be chosen in a new test. Nothing but
  the way back is sent once the report can't be saved. The
  bytes of a serial or chip number are cleared in the gate, so nothing after
  it sees them. A device's file names the packets that are never sent, and a
  test offers them to the gate. No answer is read after a color of the
  BlackWidow V4, because OpenRazer says that keyboard doesn't like it. The old setting of a part of an ASRock board
  is sent back field by field, from the first answer the board gave before
  any color was sent; the gate takes that one packet and no other.
  The Stream Deck XL gets its five get feature reports, the set feature
  reports `03 08 1e` (brightness 30), `03 08 64` (brightness 100) and `03 02`
  (show logo), and output report `02 07` with the two pictures the test draws
  itself, to key 0 and key 31, and nothing else: never the serial number
  (`06`), the sleep duration (`03 0d`), a fill (`03 05`, `03 06`), a
  full-screen picture (`02 08`), a background (`02 0d`, `03 13`), another key
  or another picture. Each step waits for Enter, and a test that ends
  before the logo is back puts the brightness at 100 when it was left at 30
  and then shows the logo. The report has only the header of a picture's
  reports. A command it doesn't take does not end the test: the rule for
  every device holds, so it gets one more try, then the next step, and after
  two steps in a row the logo. A command for the Stream Deck is added only
  from a named public source, and only when the device does not keep its
  effect.
  All reads come before the first color, for every chosen device, so a test
  that stops halfway still has them in its report (`readFirst`). A device that
  `internal/deviceread` knows gets those reads, through its own lists and
  checks (`deviceread.Requests`), so the rules above hold. These reads
  don't wait for the maker's program to be closed, also not for a device with
  a color test, and none starts once the report can't be saved. Another
  device with a color test gets the reads of its own file then, through the
  gate, unless something blocks it; the color test reads them again. The NZXT
  controllers don't, because nothing opens them before the pump of a Kraken
  was read. An unknown device gets nothing.
  NZXT's CAM must be closed for the two NZXT controllers and may look after
  the pump of a Kraken (`1e71:300c`, `1e71:3012`) on the same computer. From
  the moment CAM is closed until the tester is asked to start it again, that
  Kraken gets the pump read `74 01` every 5 seconds and nothing else. Before
  every packet to an NZXT controller the gate lists the connected devices
  again: the packet only goes out when every Kraken that is there now was read
  less than 5 seconds ago, and a new one, or a reading that got older, is read
  first. The look for running programs and Dynamic Lighting comes after that,
  right before the packet; a reading that got older than 5 seconds during that
  look is made again. A Kraken that is plugged in during the few milliseconds
  between the list and the packet isn't seen. A Kraken that is gone, or one of two that can't be read,
  counts as no reading, also when it went while CAM ran and isn't back once CAM
  is closed; a Kraken counts from the list the tester chooses from, opened or
  not. While CAM runs, a Kraken that is gone only pauses the test. A
  Kraken the tester chose gets the reads of `internal/deviceread` before that, so
  none follows an alarm. The devices with the fewest steps go first, and
  those that share a maker's program to look after stay together. Only CAM
  itself pauses that read: next to a general lighting program no color is
  sent, but the pump is still read, because a pump nobody looks after is the
  bigger risk. A list of running programs that fails twice counts as no
  reading, and so does any other NZXT cooler (`krakensNotRead`, the ids from
  liquidctl), because the test doesn't know its reads. An NZXT cooler Windows
  lists but can't describe (`HIDCollection.Unread`) counts as no reading too;
  it isn't in the list the tester chooses from. No reading twice in a row, a pump at 0 rpm, liquid at 59 degrees Celsius (the
  Linux driver's critical temperature) or 5 degrees above the first reading
  ends the NZXT part at once. The 5 degrees are our own choice; no source
  gives a limit. L-Connect may control the speed of the fans on the Lian Li
  controller, which can't be read, so the tester is asked to start it again
  right after that device, also when nothing was sent. When a program that
  was closed for the test still doesn't run after two requests, the last
  screen asks once more.
  The DisplayPad gets only the commands of `docs/DISPLAYPAD.md`: the start
  `11 80 00 00 01`, the brightness `12 03 00 00 <0 to 100>`, the announce of
  a key image (key 0 to 11) or of the whole panel, and the image data after
  an announce was answered. `displaypad.Allowed` checks every command
  before it is written, and a test fails on any other (the version read
  `11 00 00 00 00` is observed, never sent). One command or image at a
  time: the next only after the answer to the one before, every answer
  waited for at most 2 s. If the DisplayPad misses its first start, Commander
  closes it and tries the same start again after 1 s. Later tries are 5 s
  apart. If the pad stops answering after it worked, Commander closes it
  and waits 5 s before trying again. Nothing is sent while any of Base
  Camp runs (`procs.BaseCamp`). The DisplayPad's command collection keeps
  a read outstanding all the time, so its handles use overlapped I/O: a
  write never waits for that read.
  In Commander, a Gigabyte motherboard gets only the packets of
  `docs/RGBFUSION.md`, "What Commander sends" (the device test has its own list,
  for more boards, and its own gate, see above): `allowed` in
  `internal/gigabyte` checks every packet byte for byte, and a test fails on
  any other, among them the save to flash (`5e`), the calibration (`33`), and any reset but the full one. That one (`20` to `27`
  with only zeros, then `28 ff`) passes only whole and in order, and goes out right
  before a moving effect, once after a start, a resume, or the return of the
  controller. Only a board in the table of
  `models.go` is opened, and the table never widens the check. Nothing is
  sent before the first save, a zone that was never set is never given a look
  (the reset does turn it dark, see `docs/design/rgb-fusion.md`), and
  nothing is sent while RGB Fusion is in use: `RGBFusion.exe` with a visible
  window (`procs.Shown`), or one of its logon programs (`procs.RGBFusion`).
- **Windows services**: Commander never switches a Windows service by
  itself, only when the user chooses the button for it in the window (the
  `switchService` call, and nothing else, reaches the switch). Only the
  services in the table of `internal/winsvc` can be read or switched, and
  a name outside it is refused before anything is asked of Windows; a
  test keeps the table at its entries. Commander itself runs without
  administrator rights: for a switch it starts its own program file with
  them (`commander.exe --service off|on <name>`, the shell's `runas`
  verb, which shows Windows' permission prompt). That run is the first
  thing `commander` tests and changes nothing but that service: no
  settings, no log, no device, no window. A prompt that is refused
  changes nothing. No test switches a real service or RGB Fusion: the tests
  use fakes, a program they start themselves and a registry key of their own
  under HKCU. Every device added to Commander names its vendor's background
  service in the table of `internal/winsvc` (one per device, found with
  `ForDevice`) and shows the notice about it on its page: the one notice
  every device shares (`web/service.js`), made with the device's entry in
  its table `DEVICES` (how the texts name the service, the words that differ
  for a program, the "?" texts,
  the case "taken" where Commander measures it); a test keeps one entry
  per device of the table. A maker without a Windows service but
  with a program that keeps running has that program in the table (`Program`),
  as the motherboard has RGB Fusion: it can only be switched off, and nothing
  but `RGBFusion.exe` and its one startup value is touched. The run with administrator rights still shows
  and writes nothing, but its exit code carries the failing step and
  Windows' error number (`cmd/commander/service.go`), which Commander's
  log names. The table has
  the G703's Logitech LampArray Service, the DisplayPad's Base Camp
  service and the motherboard's RGB Fusion. Each entry of the table gets a section in
  `docs/vendor-services.md`, the page for users, and its anchor in the
  table (`Help`); a test keeps every anchor a heading of that page. The
  notice's "?" button makes the `serviceHelp` call with the device, and
  Commander opens that section through `Deps.Open`, as `openFolder` and
  `openLog` open theirs: the window never names an address.
  A device that comes as data has no entry in that table, so its page doesn't have
  this notice. The program that holds it is named by its description.
- **Device modules**: a device module (`internal/modules/<folder>`) is
  Go in this repository, built in through the one list in
  `screen/cmd/commander/modules.go`; no device code is loaded at run time
  and no plugin reaches a device through a module. The core (`control`,
  `cmd/commander`, `app.js`) calls a module only through
  `internal/module`: `Start` only while the module is on, `Stop` when it
  is switched off and on quit, `Reload`, `Values` and `BatteryDevice` only
  while it runs.
  A module that is off opens nothing and sends nothing, and the window
  gets what it gets from a Commander without that device: no sidebar
  entry, no game profile row, no button target, its calls refused (the
  previews `renderButton` and `renderLockPicture` excepted, which only
  draw). Its
  files are kept as they are and never written, with two exceptions: a
  duplicate of a game profile adds the copy's own files, and a rename of a game
  profile changes the "Switch game profile" steps that name it. Both change
  only files on the PC, and nothing is sent to the device. A module's id never
  changes: it is the key in `[devices]`, the page id and the folder. The
  protocol package's own check stays in front of every write (for the
  DisplayPad `displaypad.Allowed`); a model table never widens it. A
  device's name is the product's type name (`Info.Name`) until the user
  renames it (at most 32 characters, kept per PC); only modules get the
  Rename control and a Settings switch. The G703 and the DisplayPad are
  modules; the KB7 is not yet (`docs/design/device-modules.md` says why).
  The DisplayPad's window calls stay in `control` until the button format
  they share with the KB7 moves, and the G703's stay there too, working
  only on the `mouse.Owner` its module hands out: while that module is off they
  answer "not available", the mouse is not opened, its battery is not read
  and its Windows service is neither read nor switched. What "Battery in
  the notification area" and "Device to follow" offer comes from
  Commander (`batteryDevices`, `followDevices` in the settings answer),
  never from a list in the window, and holds only devices that are
  switched on; a saved choice of a device that is off is kept and counts
  as Off or None.
  A device can also come as data (`internal/unit`). It gets its module from
  `Registry.Add` when it's found or remembered, with no line in the built-in
  list and no id in this repository. Everything above goes for it too.
- **Privacy**: raw captures are never committed. `PROTOCOL.md` contains only
  short, reviewed hex excerpts. Keystroke reports stay hidden by default in the
  tooling.
- **Clean room**: the KB7's protocol is derived solely from observing USB
  traffic of hardware we own (EU Directive 2009/24/EC art. 5(3)). Swarm II
  binaries, firmware images and assets are not analyzed, decompiled or
  included. The G703's protocol and memory layout come from the public
  sources named in `docs/G703.md` (libratbag, Solaar), each checked on the
  our mouse or marked as not checked; no Logitech software, firmware or
  file is analyzed.
- **Knowledge discipline**: every claim in `PROTOCOL.md` carries a status tag
  (`confirmed` / `observed` / `hypothesis` / `unknown`) and names the capture(s)
  it rests on.
- **One owner of the paths**: a path in the configuration folder comes from
  `screen/internal/folder`, never from a literal elsewhere. A new device is
  one line there, and its files follow the same form as those of the others
  (`settings.toml`, `profiles/` and `defaults/` in `devices/<id>/`). A device that
  comes as data needs no line: `folder.Units` finds its folder by the form of its id and
  the `[device]` table in its `settings.toml`, and `layout.FolderMark` watches it too. The files
  in `docs/design/` name the layout of the time they were written.
- **Conversion**: `store.Convert` turns a folder of an earlier version into
  the present layout, only under the folder's run lock and before anything
  reads it. Only files that Commander itself wrote make a folder an old one
  (`IsOldFolder`), so a `games/` of the user's own does not. It works in four
  steps: read every file to move; copy each to
  `backup/changed/before-conversion/`, flushed and read back; put each in its
  new place; and only then remove the old ones, the files that make it an old
  folder last. So every crash leaves a folder that the next start finds and
  finishes, a put that fails in the first run is undone, and at every moment
  one complete set of the default settings is on the disk. Any error ends the start: Commander
  never runs on a folder converted in part. Nothing is removed that is not in
  the copy, a file Commander does not know stays and is named in the log, and
  Commander never removes a copy. Two files that differ are never merged: the
  new place wins, pictures get `-2`, and a set of default settings is taken
  whole or not at all. A set is whole when `defaults.Complete` or
  `mouse.Complete` says so; any other set stays in its old place, named in the
  log, until a later start finds it whole. `screen.bin` is not in every set, so
  a set without it counts as whole.
- **A conversion that stopped** is never decided again. `plan` makes every
  decision once, and `backup/changed/conversion-started.toml`
  (`convertstarted.go`) holds them from before the first file is put until the
  last old file is gone: what goes where, with a checksum of the old file, of
  what is put and of what was there, the rewritten TOML itself, what is refused
  (no new place), the order of removing and the folders it makes. It is written
  a second time, with `placed = true`, when every new file is in place and
  before the first old one is removed. A record with `placed` of which no old
  file is left belongs to a finished conversion (`isFinished`), for example
  when another program kept the record from being removed: nothing is put, and
  only the record goes, with the temporary files and empty folders of the
  conversion. So what the user deleted since stays deleted, and on another
  computer that shares the folder the new files that are still missing arrive by
  themselves. In every other case `examine` compares the folder with the
  record. An old file that is gone was removed by the
  conversion: always, after an error and after a crash, on this computer and on
  another one that shares the folder. So a file the user deleted in between
  comes back. When no old file was changed or added, `carryOn` does what is
  left, and a new file that is missing too comes from the copy. When one was,
  `takeBack` puts the old files that are gone back from the copy, takes back
  what was put, and the folder is planned again. Nothing leaves the new place
  while its old file is neither in the old place nor just put back there with
  the recorded bytes, a put file with other bytes is never touched, and a set of
  default settings is taken back whole or not at all. The undo of a first run
  that fails while putting is the same `takeBack`; a later run that fails leaves
  everything as it is, because another computer may have finished the
  conversion.
  A record that is missing or damaged (it has a checksum of its own) means a new
  plan for what is left: what is in the new place wins, a picture that is gone
  gets its name from the copy, and a set of default settings of which the new
  place has another part stays where it is, named in the log. A change to the
  steps needs the tests that stop it at every step (`TestConvertCrash`,
  `TestConvertFails`, `TestAnOldFolderChangedAfterAStop`,
  `TestAFolderChangedWhileOldFilesAreRemoved`,
  `TestARefusedGameProfileStaysRefusedAfterAStop`,
  `TestARecordThatStayedBringsNothingBack`) and the ones with a second
  computer and with files that arrive late (`convertrules_test.go`,
  `TestDeletionsArriveBeforeTheNewFiles`).
- **One writer**: only `screen/internal/store` writes the layouts, game
  files, `settings.toml` (the default profile), `devices/kb7/settings.toml`,
  the files of `devices/displaypad/`, `devices/everest/`, `devices/motherboard/settings.toml`,
  the settings and lighting of a device that comes as data,
  the files of `backup/`, and the pictures, symbols and fonts of `media/` in
  the configuration folder (the window process never writes there). Five things in the folder have a writer of their own,
  and nothing else writes them: the ledger (`internal/ledger`), the request
  file (`internal/request`), `devices/kb7/defaults/` (`internal/defaults`),
  `devices/g703/defaults/` (`internal/mouse`, which never replaces them once
  `defaults.toml` is there) and `plugins/settings.toml` (`internal/plugin`).
  The conversion moves the files of these too, before any of them runs.
  A plugin update exchanges the whole plugin folder and moves its `data` folder with it.
  Every layout and game file `store` writes starts with
  `layout.Header` (imported pictures, symbols and fonts do not). Writes go to `.<name>.tmp-*` and are renamed over the
  target; a file whose bytes Commander's encoding would change is copied to
  `backup/changed/` first. The migration writes `profiles/desktop.toml` first, then for
  each layout the layout without `switch_when_running`, then its game file,
  so an interruption leaves every file loadable, but a program's link can be
  missing until the layout is restored from `backup/changed/`.
  Game saves, deletes and duplicates pin Desktop in
  `profiles/desktop.toml` first when the folder has no default profile's file. A
  deleted game profile's files (its game file, KB7 file and DisplayPad file)
  move into `backup/deleted/<name>/`, which loading never reads, unless the user ticks
  the box to delete them as well; then they go to `backup/changed/`, never removed
  outright. The game file moves there in one rename after the other files
  are copied, so a delete that stops half way leaves a folder that loads. A
  device that is switched off keeps its file in place. Loading a kept game
  profile writes its KB7 and DisplayPad files first, then its game file,
  then removes its kept folder (`docs/design/one-profile.md`, "As built").
  Making a
  game profile the default profile writes `settings.toml` first and
  then the game file without its program; loading never writes it, and a
  choice that names no game file on the KB7 counts as none (Desktop).
  The first save from the window in a folder with layouts in its root
  rewrites it into `devices/kb7/profiles/<game file>.toml`, one file per game
  profile (`docs/design/one-profile.md`, "As built"): every file is staged in
  `devices/kb7/.rewrite/` with a `ready` mark, the game files are written, the staged
  folder is renamed to `devices/kb7/profiles/` (the point after which the new form
  counts), and the old layouts go to `backup/changed/`. Of the game profiles that
  share a KB7 profile, the first keeps it and every later one goes off the KB7
  with its copy kept. The rewrite never moves one to another KB7 profile, not
  even to a free one: the keyboard may hold something of the user's own there.
  A save that finds a `ready`
  mark finishes that rewrite first. Loading never rewrites or repairs a
  folder, and the rewrite writes nothing to a device.
- **One preview path**: the Lighting tab's preview and `kb7screen light-preview`
  both draw frames with `light.Frames`; the window never reimplements an
  effect. The advanced view draws its fields from `light.Spec`, so a new effect or
  setting needs no code there; it only maps names to the simple view's words
  (the effects, Color, Colors and Key, the ends of a slider) and the order of
  the tiles, and shows any other name with a capital.
- **Section versions**: a profile's buttons and its lighting (`[light]` plus
  `[stored_light]`) have separate versions in `store`; a save checks only its
  own section, so saving one never makes a draft of the other "changed".
  `store.Decide` turns a changed `[light]` into an apply when the profile has
  no `[stored_light]` color, else a reload; a changed `[stored_light]` is an apply.
- **Installed or portable**: the user chooses the program folder in the
  Setup, so nothing may assume `%LOCALAPPDATA%\Programs\Commander`. In Go, ask
  `portableStart`, never `portableConfig` alone: an installed Commander can
  have its settings in `config\` next to it, and only the apps list entry
  (`InstallLocation`) tells it from the portable version. In
  `installer/commander.iss`, `{app}` is the chosen folder and `KnownDir` the
  one Commander is installed in now, or the default. An install in another
  folder never runs the old uninstaller, as the two share the apps list entry
  and the shortcut. It removes the old program by name once the new one is set
  up, so a file added to `[Files]` is also added to `RemovePrevious`
  (`docs/design/installer-portable.md`, "Program folder"). An installed
  Commander up to v0.3.0-beta.3 with such a `config\` ran as portable;
  `takeOverSettings` takes over its preferences into `%APPDATA%` once, and must
  run before `--setup` writes there, or it would undo the Setup's choices.
  The Setup makes a program folder outside the user's profile with rights of its
  own and asks once about one that other accounts can change
  (`installer-portable.md`, "Who can change the program"). It looks at the folder
  once more at Install. What can stop an install belongs there or in `ssInstall`:
  after that step `Abort` only shows an error, and a silent install ignores a
  cancel. In
  `commander.iss`, pointers are 32 bits wide, as the Setup is a 32-bit program:
  the calls to Windows for those rights need a change when that ends.
  The portable settings can stand in a folder other accounts can write to, so that
  file never
  makes anything less safe: `portablePreferences`
  (`appdata/takeover.go`) lists the keys that come over, each checked, and a
  new setting stays out unless it is added there. The dangerous actions of
  plugins (`plugin_confirm`) come over because that list only adds protection;
  it is added to the own one and never replaces it. Plugin consents never come
  over, not even with a seal that opens: DPAPI also opens a seal any account
  on the PC made for the whole machine.
- **Screen timeout**: report `0x0d` is written only right after it was read
  (`keyboard.ReadScreen`, which selects the names table first), never
  without that read in between: by `run` at most once per connect, when
  `devices/kb7/settings.toml` sets another value than the KB7 has, and by Restore
  default settings when the snapshot has `screen.bin` and the KB7 holds
  other bytes. `run` writes it whole, with every byte but the minutes as
  just read; Restore default settings writes the bytes of `screen.bin`.
- **Pictures are size-checked before they are decoded**: every picture read
  from a file or from bytes of a file, a profile or a plugin goes through
  picture.LoadPNG (LoadImage, DecodePNG), which reads the header
  first and refuses a file over picture.MaxFileSize (20 MB) or a width or
  height over picture.MaxSide (4096 px) before any pixel is allocated. A
  refused picture is an error like one that cannot be decoded. Never call
  png.Decode or image.Decode on such input directly.
- **Tests** use the fake VID:PID 1234:5678 and must not encode guesses about
  the real protocol.

## Commands

```sh
python -m unittest discover -s tests -t .   # tests
python -m compileall -q kb7tools tests      # syntax check
python -m kb7tools summary <capture>        # run without installing
pip install -e .                            # then: kb7cap summary <capture>
```

For `kb7screen`, in `screen/`:

```sh
go vet ./...
go test ./...                               # no test opens the keyboard
go test -race ./...                         # needs cgo and a C compiler
go build ./cmd/kb7screen                    # kb7screen, or kb7screen.exe
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build ./cmd/kb7screen   # Linux build
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/kb7screen # Windows build
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -ldflags=-H=windowsgui ./cmd/commander # Commander, no console
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build ./cmd/g703              # the G703 tool (not released)
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o commander-devicetest.exe ./cmd/devicetest # the device test
go run ./cmd/devicetest -dry                # every step and packet of the device test, opens no device
go run internal/icon/gen/main.go            # regenerate the icon and the resources: commander.ico and the rsrc_windows_amd64.syso files
go run internal/icon/gen/main.go -version v0.2.0  # the same with a version, as the release build does (do not commit)
```

The installer is compiled on Windows with Inno Setup 6, from the top of the
repository, after the release files are in `dist\`:

```sh
ISCC /DAppVersion=0.2.0 /DAppNumVersion=0.2.0.0 /DSourceDir=<full path of dist> installer\commander.iss
```

CI doesn't compile it, so do this before a release. Without exactly one
`commander-devices-<version>.exe` in `dist\` the Setup isn't right: with none it isn't
compiled, and two would both be installed.

### Comparing two versions of the window

For a commit that moves or splits code of the window and should change nothing
the user sees. In `screen/internal/gui/browsertest`, because with a package
path Go shows the result only after a failure:

```sh
go test -count=1 -timeout 60m -run '^TestCompare$' -args -against=HEAD    # the working copy with a commit, in about half an hour
go test -count=1 -timeout 60m -run '^TestCompare$' -args -against=HEAD -pictures=<folder>    # also writes the window before and after of every difference
go test -count=1 -run '^TestCompare$/^cases$/^TestOwedSave$' -args -against=HEAD    # one test, while looking for a cause
```

It runs every case of the browser check twice in the same Edge: with
`screen/internal/gui/web` of the commit, then with that of the working copy.
Everything else, such as the stand-in and the cases, comes from the working
copy both times. After every step of a case it compares:

- the picture, every pixel; the layout cases also draw the page at its full
  height
- the elements with all their attributes and texts, and what fields hold
- which element has the focus, also between elements that look alike
- when nothing of the above differs: the place and size of every element, for
  what the picture does not show

At the end of each case it compares the calls to Commander: name, content and
order. Of `__height` only the last one counts, because the number of them
depends on when the browser measures.

The result has to be "No differences."; anything else fails. A difference that
shows in many states is one line, with how often it was seen and where first.
In a picture the line names the outermost element that moved, so two changes
within one element can be one line: repair it and compare again. A change in
the order of the calls that is agreed beforehand stands in `knownCallOrder`,
with its reason. The number of windows and states goes into the commit message.

Not compared are animations, spelling marks, the text cursor, the `script`
elements, and the picture of what is scrolled out of sight in a list or question
of its own. A contrast theme draws the text cursor anyway; it does not blink, so
both versions show it.

Three things can differ between two runs of the same version: the open list of a
`select`, an edge that falls on half a pixel, and the text and shadow of a small
label that opens over the page. They show as a picture alone, without a
difference in the elements, the focus, or the calls. Compare the commit with
itself for that one test (`-against=HEAD` with nothing changed) to see whether it
is one of them. A test goes through a map with `byName`, so its cases go in the
same order in both runs, as the pictures are compared one by one;
`TestBrowserTestsGoThroughMapsByName` in `internal/standards` fails otherwise.

The last lines are the functions of the working copy that no case reached, per
script with their line. What stands inside such a function is not listed. A
function is moved only after a case has reached it.

A new test of the window goes on the list in `compare_test.go`;
`TestEveryCaseIsCompared` fails until it does.

### Releases

A release is made by pushing a tag `vX.Y.Z` (or `vX.Y.Z-beta.N` for a
pre-release) on a commit of `main` whose `CHANGELOG.md` has a section
`## [X.Y.Z…] - date`. That section starts with `### Highlights`: at most
five bullets of one line each, in plain words for users. The release notes
are built from them; the rest of the section is the detail the notes link
to. `.github/workflows/release.yml` then runs four jobs, so that code
signing can slot in between them later:

1. **rust** (Windows): reads the highlights, runs the Rust tests, and makes or
   fetches the second program, `commander-devices-<version>.exe`. It then looks
   at its size, manifest and libraries, starts it, and runs Go's test of hello,
   ping and stop with it.
2. **build** (Ubuntu): tests, writes the tag into the version information,
   builds the executables with the version stamped in
   (`-X main.version=<tag>`), the device test included. `commander.exe` also
   gets the version and SHA-256 of the second program
   (`-X main.devices=<version>:<SHA-256>`).
3. **package** (Windows): checks once more that `commander.exe` names this
   second program, installs Inno Setup 6.7.4 from a pinned URL,
   checked against the SHA-256 in the workflow (never the runner image's
   copy), compiles `Commander-Setup-<version>.exe` and builds
   `Commander-Portable-<version>.zip` with `System.IO.Compression.ZipFile`,
   which keeps the empty `config\` folder.
4. **publish** (Ubuntu): packs the license texts into `LICENSES.zip` and
   the two `kb7screen` executables with `LICENSE.txt` into
   `kb7screen-cli.zip` (both flat, the Linux file with its executable
   bit), writes `SHA256SUMS.txt`, submits the files it lists to VirusTotal
   when the repository secret `VIRUSTOTAL` (a VirusTotal API key) is set,
   writes the notes and publishes the GitHub release.

A release has exactly eight files: `Commander-Setup-<version>.exe`,
`Commander-Portable-<version>.zip`, `commander-windows-amd64.exe`,
`commander-devices-<version>.exe`, `commander-devicetest.exe`,
`kb7screen-cli.zip`, `LICENSES.zip` and `SHA256SUMS.txt`. `SHA256SUMS.txt`
lists the first six. The Setup and the portable zip carry the second program
and the license texts themselves, loose, next to the program.

Only the last job may write to the repository. `tests/test_workflows.py` keeps
that, the pinned actions, the number of files and the order of the jobs.

#### The second program in a release

`.github/scripts/devices_file.py` does all of it (`tests/test_devices_file.py`).
Its version is that of the release in which it last changed, so its name can have
an older version than the release. An unchanged file ships again as it is, and its
SHA-256 stays the same. Building it again would give other bytes.

- **Which file is the old one**: that of the highest published release below the
  tag that has exactly one.
- **What counts as a change**: a difference with the tag in the file's name in
  `crates/`, `Cargo.toml`, `Cargo.lock`, `rust-toolchain.toml`,
  `.cargo/config.toml` or the script itself. `LEFT_OUT_CRATES` and
  `LEFT_OUT_FOLDERS` name what isn't in the program, such as tests. When that tag
  isn't there, a new file is built.
- **To force a new file**, for example after a fault in Microsoft's linker: raise
  `BUILD_NUMBER` in the script.
- **An old file is taken only** when `github-actions[bot]` uploaded it and its
  `SHA256SUMS.txt`, and when its SHA-256 is right. Otherwise the job stops. Find
  out why before you raise `BUILD_NUMBER`.
- **When GitHub doesn't answer**, the job stops too. It never builds a new file as
  a way out. Run it again.
- **Windows may take no library from the program's own folder**, because a web page can
  put a file in a Downloads folder under any name. That needs two things, and `check`
  refuses a file without them:
  - A manifest inside the program (`/MANIFEST:EMBED` in `.cargo/config.toml`). Without
    one, a file `<name>.exe.manifest` or a folder `<name>.exe.local` beside the program
    makes Windows load even `kernel32.dll` from there. The one inside may name no library.
  - Only libraries on the list `LIBRARIES`. Each name is there in full: Windows looks in
    the program's folder first for an `api-ms-win-` name it doesn't know. The C library
    is linked in (`crt-static`).

  A `RUSTFLAGS` in the environment would switch both off, so the script leaves it out. A
  program built with the `gnu` tools has no manifest, so `check` refuses it.
- `devices_file.py crates` compares the crates in the program with
  `screen/THIRD-PARTY-NOTICES.txt`. A new crate, another version or another Rust
  needs its text there.

CI builds and tries the file at every push. On `main` it also says whether a release
would ship a new file now.

**When a release breaks off.** Nothing is published before the last step of the last
job. "Re-run failed jobs" uses the same files for 7 days. "Re-run all jobs" can build
other bytes, which is fine as long as nothing was published. When uploading breaks
off, delete the draft by hand and run the job again.

The notes come from `.github/scripts/release_notes.py` (tested in
`tests/test_release_notes.py`): the bullets under `### Highlights`, a link
to `CHANGELOG.md` at the tag, which download is for whom, and, folded
away, the checksums and the VirusTotal links. The script fails, and with
it the release, when the version's section has no `### Highlights` with
bullets.

`<version>` is the tag without its `v`. The executables are not
code-signed.

Where an update may come from: the asset addresses in GitHub's answer are used
only when they are `https` and start with the project's release download address
(built from `ReleasesURL` in `screen/internal/update/client.go`). Redirects must
stay on `https`, lead to `github.com` or a subdomain of `githubusercontent.com`
(the release list: only `api.github.com`) and number at most three. A refused
address makes `Download` return `ErrAssetAddress`, whose text is shown to the user
as it is; only tests replace the rules (`useTestRules`). A failed install has one
text: the body of the notification shown for it is also the error that
`Deps.Install` returns, and `installUpdate` passes it on, so the Updates card shows the
same words after "Could not install the update".

Commander and the Setup delete only files Commander made. An update notes the
paths of its download and of the old program, and the SHA-256 of that program, in the
settings (`update_new`, `update_old`, `update_old_sum`; `updateFiles` in
`cmd/commander/swap.go`) before it makes them, and
puts a random number in both names (`commander.exe.old-41822`), so a user's own
`commander.exe.old` stays. The next start and the uninstaller remove what is
noted, and only when it is next to the program and has such a name. A failed
update clears its note only when its download is gone. A file someone else made
under that name after the note was written is left alone, and so not noted. Versions up
to v0.3.0-beta.3 noted nothing and always wrote `<exe>.old`: after a start with
`--updated-from` such a version and no note, that file is the old program.

A new version is on trial until it is up: its icon has been there for 10 s, or it
ended normally after the icon came. Until then the old program stays beside it, and a
second note, `commander.exe.update`, says how far the update is
([`code/ownfiles.md`](code/ownfiles.md)). The old Commander waits for at most 60 s. When the
new one ends before it is up, the old one puts itself back and starts. When nobody
waited, the next start of the new version does that, for the account that did the update:
only a program whose SHA-256 is in the settings is put back, because anybody
who can add files to the folder can add a note too. So a version that crashes
at every start is gone after its second start at the latest. A power cut or a kill during
the first start also brings the old version back.

What stays out of reach:

- a new version that ends before its `main` runs, when the old one isn't waiting
- a stop between the two renames on FAT32 and exFAT, which have no hard links, and in the
  updater of v0.4.0-beta.2 and older. Then `commander.exe` is missing, and the user can
  rename `commander.exe.old` or `commander.exe.old-<n>` by hand
- a crash later than 10 s after the icon
- files in the user's own folder that the new version converted. Each conversion keeps its
  own backup
- another account that can write to the program folder and replaces `commander.exe` at any
  other moment

The files of the second program (`commander-devices-<version>.exe`) are noted in
`devices_files`, each finished one with its SHA-256; see
[`code/secondfile.md`](code/secondfile.md). Commander and the Setup delete a noted one only
when it still has that SHA-256. An update flushes each download to the disk before it is
renamed.

Compatibility contract: from v0.1.0-beta.2 on, released Commanders rely on
every later release keeping the `--updated-from <version>` argument, the asset
names `commander-windows-amd64.exe` and `SHA256SUMS.txt`, the `sha256sum` line
format with plain file names, the `vMAJOR.MINOR.PATCH[-pre]` tag scheme, and
deleting `<exe>.old` after a start with `--updated-from`. Changing any of them
breaks updates for installed Commanders. The installer adds two more: its
`AppId=Bananenbaas.Commander` (Windows keys the apps list entry
`Bananenbaas.Commander_is1` on it, and `installed_windows.go` looks for that
key) and the run lock's mutex name `Commander-KB7`, which its `AppMutex`
checks before it installs or uninstalls.

The note of an update adds, from the first release that writes it: the name
`<exe>.update`, its start `{"state":`, by which Commander and the Setup know it, and its
fields. A new version reads what an older one wrote, and an old version that was put back
reads what the newer one wrote.

The second program adds, from the first release that has it:

- at most one file `commander-devices-<version>.exe` in a release, of at most 16 MB,
  with its line in `SHA256SUMS.txt`
- the form of that name, in `screen/internal/update/testdata/second-file-names.json`
- releases stay online, because each Commander gets the file from its own release
- no version is published twice: the first one's Commander would refuse the
  second one's file

The repository was renamed from `kb7-commander` to `commander` on 2026-11-22.
Commanders up to v0.1.0-beta.5 ask the old name for releases and reach the
new one through GitHub's redirect. That redirect ends if a repository named
`kb7-commander` is ever created again under the same account, so that name
must stay unused.

## Diagnostics

Commander keeps a trace of the calls made to the keyboard in memory
(`device.Trace`, a ring of 512 entries, wrapped around every keyboard the
supervisor opens). Each entry holds the time, the kind of call (set feature,
get feature, stream write, stream read, input read), the report ID or the
first two bytes of a stream frame, the length, how long the call took and
its error. It never holds a payload or a key press: of input reports only the
report ID is kept, plus the first three bytes of a notification (`0x03`),
which only say what kind of notification it is. A touch report (`0x33`)
keeps its ID only, as its page and position would tell which key was tapped.
Stream and input calls that go alike are collapsed into one entry with their
count, their shortest and longest duration, the time of the first, the last
and the slowest, so the ring covers minutes of a lighting stream; a call much
slower than the ones before gets an entry of its own. Markers note who
opened the keyboard (`run` or `apply`), a failed open, its closing and a
game's program seen ending, with the time until the switch
that follows; the last eight markers are also kept outside the ring.

The trace is written to Commander's log, one line per entry with times in ms
before the moment it is written (`trace -1234ms set 0x06 4B 3ms ok`), after a
header line with the failures per kind and how long ago the last successful
set and get feature and the opening were, and a line with the last markers.
The whole trace is written at the first set or get feature that fails after
one that succeeded, or when `run` first reports that the keyboard does not
answer (three connects or switches in a row that failed, or two reads in a
row that timed out of the button table `run` reads once a minute to see
whether the keyboard still answers commands): once per episode, which ends when the keyboard confirms a profile
switch, and at most once per five minutes. When the replug advice comes after
the trace was written, only the entries since then are written, once per
episode.

The first lighting set of a connection that is not acknowledged in full
writes the last 40 entries (`Trace.Recent`), at most once per connection. It
sends nothing to the keyboard and does not count as the writing of the whole
trace, so a failure after it still writes that.

The same trace keeps 10,240 entries in a second ring. At 30 lighting sets
and 30 other calls per second, it covers more than two minutes and 30 seconds.
It keeps command names, times and errors, including both attempts when a
feature read is retried. Each lighting set has a number. When all six banks
answer with their own numbers on time, one entry holds the set number, start,
duration and slowest answer. On time is within `device.LightingDeadline`
(100 ms), the time the stream waits for each answer. The log combines consecutive healthy sets on
one line. Other sets keep each write and each answer with its time (bank,
`32 ff`, other or none), including late answers read away afterward.
Times are relative to the dump. A duration after a call gives the time from
its start to its end. Profile changes and redraws keep only the event name.
The history never includes key values, touch positions, or packet or picture
contents.

At both Normal and Detailed, the first missed lighting answer and the first
miss after a minute without a miss write this history, at most once every
10 minutes across connections. When `Held` logs a long hold or a Windows key
down when Windows locked, the supervisor also writes the history from
15 seconds before the press through the report, as far back as the ring goes.
Each history takes at most 300 lines, including the header and end. Longer
histories show the lines around the press or miss and count the omitted lines.
The limit on misses applies only to misses.

**Detailed lines.** The setting Log detail (Normal or Detailed) is read
through `appdata`: `appdata.Detailed()` says whether it is Detailed, and
`appdata.Detailf(format, args...)` writes one line to Commander's log only
then. Both are safe from any goroutine and do nothing at Normal, so a call
costs one atomic load there; wrap work that is needed only for the line,
such as a description or a diff, in `if appdata.Detailed()`. Commander
registers its log with `appdata.SetDetailLog` when it starts; a tool or test
that registers nothing writes nothing. A detailed line:

- starts with what it is about, as the Normal lines do: `KB7: `,
  `DisplayPad: `, `mouse: `, `motherboard: `, `window: ` or
  `configuration folder: `;
- names the kind of write and the place (a profile, a position, a sector, a
  path in the configuration folder), how long it took in ms, and whether
  the device acknowledged or answered it;
- holds no raw USB bytes, no key presses, no picture data and no names,
  programs, pictures or full paths that a user typed; a save from the window
  is told by its field names (`window: saveDeviceProfile asked: ...`), with
  values only for numbers, switches and the short texts that say which
  device or game profile (`control/detail.go`);
- is never written for calls that run many times a second (the lighting
  stream), and never replaces a Normal line: the log at Normal must stay as
  it is, line for line (`TestNormalLogUnchanged` in `internal/displaypad`).

At Detailed every call of the window through `control`'s `Handle` writes
its name, how long it took and its result (`window: alive took 0 ms:
ok`); a call that fails writes its whole error at every level
(`window: <call> failed after 3 ms: <error>`). The `plugins` call for a
plugin's values, which the Buttons page makes once a second, writes a line
only when it fails or takes 100 ms or longer (`quickValues`).

Tests that set the level set it back to Normal and register `nil` in a
`t.Cleanup`, as the level is one for the whole process.
## Known gaps and pitfalls

- **USBPcap control-transfer layout: checked, and it bit us once.** USBPcap
  1.5.4 emits no DATA-stage packet for a control transfer: the payload is
  attached to the **COMPLETE** stage. The parser originally closed the transfer
  on COMPLETE without reading that payload, so every control transfer in a real
  capture came out empty and no device descriptor was ever found. Fixed, with
  `tests/synth.py` now able to build both layouts
  (`control_in(..., data_on_complete=True)`). When adding a stage, keep the
  "only if no earlier stage supplied data" guard, or a capture containing both
  layouts will count the same bytes twice.
- **Transfers are timestamped when they complete.** Interrupt IN requests are
  queued long before the device has data (Windows keeps several outstanding per
  endpoint and resubmits one the moment another completes), so a request's
  submission time says nothing about when its data arrived. An earlier version
  timestamped and ordered by submission, which put each report next to the
  previous one: two screen taps three seconds apart came out as an adjacent
  duplicate pair, and the order of the dial's three reports was reversed.
  `Transfer.submitted` keeps the queueing time. Requests still outstanding when
  a capture stops never complete and are emitted last, without data.
- `--inject-descriptors` gives device and configuration descriptors only. HID
  report descriptors and string descriptors appear solely in a real enumeration,
  so `01-plug-in` cannot be skipped.
- **Keystroke hiding fails closed.** A report counts as typing when its
  descriptor draws on the keyboard usage page (`0x07`) anywhere; the summarizer
  records every page a report's main items use, including pages carried in the
  high half of four-byte Usage / Usage Minimum / Usage Maximum items. Recording
  only the page in effect at a report's first item, as an earlier version did,
  let a report that starts on a vendor page and switches to the keyboard page
  through unfiltered.
- When a HID interface's report descriptor is **missing** from the capture, or
  **truncated** mid-item, `is_keystroke` returns `True` for every report on it.
  Report descriptors are only fetched during enumeration, so this hides all
  device-to-host HID traffic in captures started with the device already
  connected; `--show-keystrokes` reveals it, and `dump` labels the reason. A
  device with no configuration descriptor in the capture is not recognized as
  HID and is not filtered. Treat the filter as a safety net, not a guarantee:
  review output before sharing it.
- **Injected descriptors can carry the wrong device address.** After a reboot
  of the PC, `--inject-descriptors` labeled the KB7 as device `3.5` while all
  of its traffic came from `3.4`. `summary` then shows `3.5` with descriptors
  and no traffic, and `3.4` with traffic but "(no device descriptor)", and,
  per the previous point, `3.4` is then not filtered for keystrokes at all.
  Check which address actually carries the `0x8c` reports before trusting a
  `dump` of such a capture.
- **Writing to the keyboard: respect its busy times.** After a `0x0e` write it
  redraws for about 2 s and does not answer on interface 1. An image upload must
  never be abandoned once opened: a sender that gave up after a 1 s timeout left
  the keyboard waiting inside the upload, and it stopped working as a keyboard
  until it was unplugged. Use timeouts of several seconds, and wait 200 ms
  between `0x29` and `0x25` as Swarm II does. See "Application buttons" in
  `PROTOCOL.md`.
- **The lighting stream: nothing for 2.5 s after `0x0e`, and never let a
  write stall.** The keyboard does not answer on interface 1 for about 2 s
  after `0x0e`, so `run` sends no stream frame within 2.5 s of enabling the
  notifications. A stream write that times out returns `ErrStreamStalled`;
  `run` then closes the keyboard and opens it again at the next poll, as it
  does on any stream error other than a missed acknowledgement. `apply` and
  `restore` must never run alongside a stream (the run lock). A lighting frame
  set must never be left half-written: one missing acknowledgement must not
  stop the remaining banks (`StreamLights` writes all six), or the keyboard
  apparently waits for the rest and the LEDs freeze until it is unplugged.
- **Nothing on the stream for 600 ms after the mixer list.** The keyboard
  ignores the volume frames sent right after the list (`0x28`), so they wait
  `mixSettle` (600 ms; Swarm II waits about 580 ms). The lighting waits the
  same time: `frameDue` gives no set before `mixer.settled`, and the last set
  before a stop, or before a profile without lighting, waits for it too (see
  "The last lighting set" in [`code/run.md`](code/run.md)). The time counts
  from the end of the list write, also of one that failed, as the keyboard
  may have taken it. The 2.5 s after `0x0e` do not cover it: the two
  profile switches of a start can take longer than that, and then the list and
  the first set went out back to back. In Commander's log the first set after
  a start then missed the answer to bank 1. That the list is the cause is not
  proven on a keyboard; the recent trace (see Diagnostics) is there to show it.
- **Unplug and replug after an interrupted upload.** When `kb7screen` reports
  `keyboard.ErrUploadLeftOpen` (with a banner on the command line), the upload
  stopped after its opening frame may have been accepted. The keyboard may be
  waiting for the rest of the picture and does not work as a keyboard until it
  is unplugged and plugged back in; nothing sent from the PC fixes that, and
  the same session sends no further upload. The ledger has stopped trusting
  that slot, so the next `apply` sends the picture again.
- **Ctrl+C during `apply` stops between pictures.** `apply` and `restore`
  catch Ctrl+C and the terminate request (on Windows also sent when the
  console is closed). An upload is never cut short: `apply` stops before the
  next picture or profile, after writing the tables for the pictures already
  sent, and the ledger is saved; `restore` stops only before it touches the
  keyboard. Windows ends a program a few seconds after its console is closed,
  which can still be too soon for an upload. New keyboard work in `apply`
  must check its context only at such points. `background` catches the same
  signals and lets its upload run to the end before it reports the stop.
- **No plugin values on the KB7.** The KB7 takes a picture only in an
  upload that must never be interleaved with the lighting stream or
  abandoned, so `run` never uploads, and every changed value would cost an
  apply with the lighting and touches paused. As decided on
  2026-12-02, the KB7 shows no plugin values for now: `layout.Load` and
  `layout.CheckButton` refuse a KB7 button with `plugin`, `plugin_value`
  or `plugin_text` (field `plugin`), the KB7's Buttons page does not
  offer Plugin beside Text and Picture, and nothing redraws or applies KB7 pictures because of a
  plugin. Plugin action steps and signals stay on the KB7. The
  DisplayPad's loop draws its keys itself, at most 4 times a second per
  key (`displaypad.KeyGap`); `layout.LoadPad` and `layout.CheckPadButton`
  take the three fields.
- **Button appearance on both devices.** The window sends `frame` (default
  `true`), `hideTitle` (default `false`), `symbolSize` (an integer from 10 to
  100 or `null` for automatic), and `titleColor` (default `"#FFFFFF"`).
  The corresponding optional TOML keys are `frame`, `hide_title`,
  `symbol_size`, and `title_color`. The two file formats omit defaults.
  `titleOnKey` (`title_on_key`) is for the DisplayPad only: the text was moved on
  the key as it is drawn now. `layout.CheckButton` refuses it on the KB7, and a
  button that moves there loses it. The window's icon sizes for both devices
  (`buttons/iconsize.js`) are checked by `TestIconSizesInTheWindow`. How large
  an icon may be depends on the text and the frame. A chosen size at that limit
  or above it goes along with the limit when a choice in the dialog changes it
  (`goAlong`), for several buttons each with its own limit. A size below the
  limit stays, and opening the dialog changes nothing. Beside an
  icon at its limit, the text is measured for an icon of 100 (`isLargest`),
  which the drawing limits. With the limit itself, every answer that puts the
  text on another number of lines would ask for a new measurement.
  `layout.Button.Style` carries these choices into the drawing and the
  DisplayPad's comparison of keys. The KB7 compares the rendered pictures.
  See [picture](code/picture.md) for sizing and title placement.
- **An own picture without a crop goes through `picture.FitInto`.**
  `picture.CropInto` returns FitInto's result unchanged at a zoom of 1 or
  less, so pictures saved before `picture_zoom` existed keep their pixels
  (pinned by hashes in `apply` and `displaypad`) and are not sent again.
  Zoomed in, it scales only the part of the picture that shows: scaling
  the whole of a large photo at a high zoom would take hundreds of MB.
- **A drag on a preview must not be redrawn away.** The window's redraws
  move the page's nodes, and the browser ends a pointer drag whose element
  leaves the page. A drag on a preview or a slider sends
  `previewdragstart` and `previewdragend` (`buttons/crop.js` `dragSignal`,
  `holdRedraws`), and `app.js` holds its redraws in between, as it does
  for a dragged button. The DisplayPad's Screen tab draws only the lock
  picture's part while one runs.
- **A status light named `<id>.<id>` is a plugin signal.** `light.IsSignal`
  decides it; such a state takes its value from `Engine.SetSignals` only,
  whatever its start value or toggle, and is off without the plugin.
- **Tests of the per-user lock skip when a Commander or run is live.** The
  lock is per user and machine (a named mutex on Windows, a `flock` file on
  Linux), so those tests skip with a message when a real Commander or `run`
  holds it. Quit it before running `go test ./...` if you want them to run.
- **The defaults are compared per profile, and the names by their names.** The
  factory `0x11` tables differ per profile in bytes 4 and 7, not only in the
  profile number (`0a` and `09` in profile 0; `01` with `02`, `06`, `08` and
  `03` in profiles 1 to 4), so one template with the number set cannot stand
  for all five: `defaults.Kind` compares `0x29`, `0x25` and `0x11` byte for
  byte with the factory table of the same profile. Whether profile 0's
  values are factory or a trace of profile 0 being the active one when it
  was read is not measured. The names table is compared by its five names:
  the bytes after a name's NUL are leftovers of earlier names and differ
  between keyboards that show the same names. A snapshot still stores and
  writes the bytes exactly as read.
- **A ledger without positions is not an untouched keyboard.** After
  `restore` on every profile, or once every button was removed, the ledger
  holds no position while the names and stored lighting Commander wrote are
  still on the keyboard. Whether the defaults may be saved is asked with
  `ledger.Untouched` (no position, no known picture, no original, no name or
  lighting it manages), and
  `defaults.Resolve` is fed `!Untouched()`. `Positions` is only for the
  comparison at the first connect: no positions, no buttons to compare.
- **The factory files are table reads, not captures.** The sixteen files in
  `screen/internal/defaults/factory/` are answers of the keyboard to the
  table reads `0x16`, `0x29`, `0x25` and `0x11`. They hold no key presses
  and no touch positions. Whether other units or firmware versions have the
  same factory tables is unknown; a keyboard that differs gets the kind
  `found`, which only changes a label.
- **A test that shows nothing needs a control in the same capture.** "No
  report on tap" means nothing unless the same capture also shows a known
  event getting through (for example a dial turn with `0x0e` written).
- **The G703: other software's answers arrive on the same collections.**
  G HUB, or any other software, may use the receiver's HID++ collections
  at the same time. An answer is taken only when its
  device index, feature index, function and software id (`a`) match the
  request; everything else that arrives is skipped, and what is queued
  before a request is read away first.
- **The G703: little endian in the sector, big endian in a request.** The
  five DPI steps in the profile sector (bytes 3 to 12) are little endian;
  the CRC at its end, and every sector, offset, length and value in a HID++
  request or answer, are big endian.
- **The G703: the last read of a sector starts at 239, and the last data
  call is padded.** A sector is 255 bytes and a read gives 16: the reads go
  0, 16, ..., 224 and then 239, so none reaches past the sector. A write
  sends 16 data calls of 16 bytes; the last carries 15 bytes of the sector
  and one byte of padding.
- **The G703's test sectors are reads of our mouse.** The files in
  `screen/internal/g703/testdata/` hold the directory, the profile sector
  as it was before the first write (DPI steps, bindings and the LED entries)
  and sector `0101`: nothing personal.
- **Recording keys: Windows lifts Shift for a numpad key.** With Num Lock on,
  Windows sends an up of Shift just before a numpad digit or the decimal key
  goes down, sends the key as its other function (Num 4 as the left arrow),
  and presses Shift again afterward. The recorder in `web/keys.js` therefore
  waits 50 ms before it takes an up of Shift, and drops it when such a key
  follows. The tests imitate this order; it has not been tried on a real
  numpad yet.
- The `license = "GPL-2.0-or-later"` SPDX string in `pyproject.toml` requires
  setuptools ≥ 77.
- Captures come from a Windows machine running Swarm II, with the KB7 attached
  there. The keyboard sits behind its own integrated hub (`10f5:503d`), so a
  USBPcap selection has to include that hub as well as the keyboard, or the
  enumeration is missed.
