# guestdevices

What Commander does with `commander-devices`: when the program runs, which device is which unit,
and what the window hears. [`guest`](guest.md) runs the program and knows its messages,
[`unit`](unit.md) makes a device module of a description. This package joins the two. It knows no
device by name. `makers.go` has the USB vendors and the names of the families.

- `core.go`, `there.go`: the core. It has all the state and all the rules, and no goroutine, lock, clock,
  or pipe. `step` takes one thing that happened, with the time, and gives back what to do,
  in order. `happened.go` lists both.
- `blame.go`: a part of that core, for a device that ends the program, see [below](#a-device-that-ends-the-program).
- `hear.go`: one status of the program to one `unit.Status`. `take.go`: a found device to a
  `layout.Unit`, and lighting to settings.

- `devices.go`, `shell.go`: what `cmd/commander` calls, and the one goroutine that owns the core.
  `link.go`: a `unit.Link` on a device of the program.
- `together.go`: `StopTogether` stops the device modules and the program at the same moment.

`New` starts nothing. Without a file (`Options.Program` says no) every function does nothing, and
there is no look, process, or request.

## Who owns what

- **One goroutine owns the core**, and it alone calls `unit.Devices` and starts the program. What happens
  comes in through a list, and adding to it never waits. It can be called from anywhere, also from
  `Registry.OnSwitch`, which runs on that goroutine during `Registry.Add`. What is on is read at the moment of that call, or a
  device that is turned off and on while the goroutine is busy would pass for one that nobody touched.
- None of what it does waits for the program. It can take the time of one small file, in `Remember`.
- **A look at USB and an end run on goroutines of their own.** They only report back.
- **`Stop` and `Pause` don't wait for that goroutine**, which can be busy with a slow disk. They bar the start first
  (`gate`), and then ask `guest` themselves. So nothing starts behind them. After a `Pause` it ends the
  program too, and starts it after `Resume` only once that end is there.
- `Sleep` and `Wake` go straight to `guest`, because Windows waits about 2 s. `Sleep` takes at most 1.5 s.
- A status goes straight from `guest` to the unit, and settings straight from the unit's loop. So no
  device waits for another one.

## When the program runs

It is needed only while a USB device of a known vendor is plugged in, as the last look at USB says, and then when
one of these is true:

- a device of that maker is on, remembered or found. Which of the maker's devices is plugged in doesn't matter: a
  headset keeps the program running for a keyboard that is on and away, because only the program can tell them apart;
- the program didn't have that USB device on a list yet. So a headset alone, or a device that is turned off, starts it
  once and doesn't keep it running.

So a remembered device that is away starts nothing, and its page says "not connected" without the program. The file
isn't missed either: `Missing` is empty and `NeedsFile` says no until something of its maker is plugged in,
and again from the look that sees it gone.

| What | How |
|---|---|
| What is plugged in | read at the start, 500 ms after the last change that Windows reports, and once more 3 s after that. When the changes don't end, every 5 s. `device.PluggedIn` opens nothing. The tray window hears of the changes, so it counts as one change when it is there: a device that came before it is seen too |
| A list by the program | when it starts to run, and after each look. One at a time, and one more after it when something changed meanwhile. After an error again after 5 s |
| A look that fails, or has no answer after 10 s | what was plugged in stays, and one unknown device comes with it that can be of any maker. It starts the program once, and while looks fail it keeps the program running for every device that is on. A needless process is better than a device that is plugged in and stays dark. It looks again every minute, and the first look that works takes the unknown device away. Only one look runs at a time, and an answer that comes late counts as any other |
| Not needed anymore, such as after the last one is unplugged | it stops after a whole minute, because a cable can move. The log says so only then, as it says that the program is needed only at a start: so its last line is true |
| Needed again during a stop | it starts when the old one has ended |
| Off, because it ended too often or can't be started | only something from outside makes it try again: a USB device that wasn't there before, a device that is turned on in Settings, or the file that was fetched. Nothing does while it isn't needed |

## Which device is which

- A `guest.Place` is a device of one run of the program. One key has one link. A second device with the same
  key waits, and gets the link when the first one goes.
- After a crash the links stay, because `guest` says `silent` for each. A device that is found again gets a new
  link. One that isn't on the next good list is taken.
- `found` counts only while the program runs. Its events come in order, so what comes before the next
  `running` is old.
- When the program is off, every device that is plugged in is `Lost` with `Failed`. When the file is missing
  they aren't: the window then names the file.
- **Plugged in** goes by the USB numbers under which the program found the device in this run of Commander. A
  remembered device has none yet. It counts as plugged in while there is a USB device of its maker that wasn't
  on a list of the program, because that can be the one. When USB can't be listed, a device keeps what it had.
- While the program doesn't run, it can't say that a device goes. So each look at USB takes the ones that aren't
  plugged in anymore, and their pages say "not connected".

## A device that ends the program

All devices of other makers are in one program, so one that ends it takes the others down. [`guest`](guest.md#who-ended-the-program)
says which one it was, by its USB number.

- **A device that was named at two ends isn't used anymore**, and the others go on. It doesn't matter how far apart those are.
  So a bad device costs two ends, and two bad ones cost four. The log has one line, such as
  `1532:ff02 razer-keyboard is left out: the program ended twice while it worked on it`. The page says what it says for every
  device that can't be used.
- `Skip` tells the program the numbers, so it doesn't list those devices either: a device can end it there too. So all devices
  with that number are left out. The same device under another number, such as a mouse with its cable and with its receiver, is
  still used there. When the news of the second end waits for a slow disk, the next program can make its first list before it is
  told. Then the device is used until the next list, and can end the program once more.
- **It is tried again** when a look at USB doesn't see it anymore or sees it as new, when it is turned on in Settings, when the
  file of the program was fetched, and when Commander starts. Then it needs two ends again. Nothing is saved.
- **A look tries the same number again only once in 10 minutes.** A device can drop off USB by itself when it ends the program.
  That looks as if it was unplugged, and without this it would take all the others down without end. So it costs four ends, and
  then it stays left out. A device that is left out again and unplugged within those 10 minutes stays left out too, until it is
  turned off and on or plugged in again later.
- When one is left out, `Again` starts the count of the ends anew for the others. An end without a name, and the first one of a
  device, count in `guest` as always. So four devices that each end it once in 10 minutes still put it off.
- An end that comes in during a pause counts for nobody.

**What it can't do.** A device that is remembered and ends the program at the first list, before it was ever found in this run of
Commander, isn't known by its number. Then only the log says so, and its page says "not connected". When it is turned off and
on in Settings, every device of its maker that was left out is tried again, because it can be each of them.
And when a healthy device is named, because something else wrote over its memory, that one is left out after two times.

## What a state is for the window

`hear_test.go` has the table, and fails when `crates/wire/cases/kinds.json` gets a word without a row.

- `opening` and `paused` keep the last trouble, or its notice would blink at every wake.
- `held` without a reason isn't given as held: the window would name the maker's program without knowing it.
- `firmware` is remembered per device until the next `ready` without it.
- `lighting` in a `ready` names the zones with lights connected. It becomes `Read.Lights`, and [`unit`](unit.md#the-link)
  remembers it.

## The search

`TestNoOrderOfWhatHappensBreaksARule` lets a pretend program, a pretend USB, and a user do things in a random
order, a million steps, against the rules in `judge_test.go` and `judge_blame_test.go`. Devices break and heal in it, and then
end the program when they are used or listed. The judge takes nothing from the core. Change
both when a rule changes. The test names the seed when it fails:

```sh
COMMANDER_SEARCH_SEED=<seed> go test -count=1 -run NoOrder ./internal/guestdevices
COMMANDER_SEARCH_TIME=1m go test -count=1 -v -run NoOrder ./internal/guestdevices
```

`TestAWholeLifeInAnyOrder` does the same for all of it together: that goroutine, the links, the real `unit` and
`module.Registry`, and a pretend program that dies, hangs, and refuses to end. Its rules:

- a device never gets the color of another device, and at rest it has the one of the active game profile;
- a device that only reads gets nothing;
- a page never shows ready for a device that isn't;
- at rest the program doesn't run when nothing is plugged in, also with remembered devices that are on;
- a stop ends within its time, and nothing starts after it;
- no call from Commander waits, except the ones that say how long.

## A test version with pretend devices

A `commander.exe` that is built with the tag `pretend` has a Toy Keyboard, a Toy Mouse, a mouse that only reads and a Toy Large
Controller. It is for looking at the window without one of the real devices. In PowerShell, from the root of the repository:

```powershell
New-Item -ItemType Directory -Force dist\try\config
cargo build --release --locked -p devices --example pretend
Copy-Item target\release\examples\pretend.exe dist\try\commander-devices-pretend.exe
$sum = (Get-FileHash dist\try\commander-devices-pretend.exe).Hash.ToLower()
$env:CGO_ENABLED = "0"
cd screen
go build -trimpath -tags pretend "-ldflags=-X main.version=v0.4.0-beta.0.1 -X main.pretendSum=$sum -H=windowsgui" -o ..\dist\try\commander.exe ./cmd/commander
```

Start `dist\try\commander.exe`. The Commander that runs can stay on. To make something happen, add a line to
`dist\try\pretend.txt`, such as `maker_software_starts`, `unplugged keyboard`, `plugged_in keyboard` or `hangs keyboard`;
[`rust/devices.md`](rust/devices.md) has them all. It counts within about 3 s. The lines that are there at a start happen
again, so remove the file for a fresh one. Remove `commander-devices-pretend.exe` to see the notice about the missing file.

The controller starts with lights on channels 1 to 3. These lines are for it:

- `lights_connected 4` puts lights on channel 4, and `lights_disconnected 1 2 3` takes them away. The controller goes
  away for a moment then, as only a new connection tells it.
- `maker_software_starts controller` starts NZXT CAM, and `maker_software_ends controller` ends it.

Channels 4 to 6 can't be set, as on the real one.

- It works only in a portable start, with a folder `config` beside it. A device that was found gets a row that stays, and
  that must not happen in the settings of somebody.
- It knows one file name and one SHA-256, so it never starts the real `commander-devices`.
- **It is never a normal Commander.** Without the folder `config` it ends at once with code 1, and shows nothing. It does the
  same with another configuration folder in the arguments, without its SHA-256, in the folder of an installed Commander, and
  for `--setup` and `--service`. That is before the settings are read and the log is opened. A zip file can leave an empty
  folder out, so when nothing happens at a start, look for `config` first.
- `internal/standards/pretend_test.go` keeps it out of a release: only `pretend_on.go` and its tests have the tag, and
  nothing in `.github/`, `installer/` or `DEVELOPMENT.md` builds with tags.

### It leaves the PC alone

`outside_windows.go` in `cmd/commander` has everything a Commander reaches outside its own folder, in one struct:
`outside`. `outsideFor` chooses once, at the start. The tag decides: a build with it gets `onlyPretend` or doesn't start, and a
build without it gets the real one. The rest of the program gets that struct and doesn't know which one it is.

| What | With pretend devices |
|---|---|
| The built-in device modules, the motherboard, a look at USB | there are none, and USB is the pretend list |
| The KB7's loop, saves and resets, and the volume mixer | the supervisor is off, and gets functions that refuse |
| The maker's services and programs | the window hears that they aren't available |
| Start with Windows | reads as off. A click changes nothing, and the reason is in the log |
| The internet: updates of Commander, the KB7 and plugins, and the second file | refused before a connection. "Check now" says that this is a development build |
| Files of an update beside `commander.exe`, and the version in the apps list | not looked at, not changed |
| The names that two copies share: the lock for one Commander at a time, "changing its folder" and "ready" | `Local\Commander-Pretend-...`, with a part made from the folder |

What it still does with the PC: at the start it reads whether Commander is installed in its own folder, and it reads which
programs run, for the game profiles. Its icon is a normal one in the system tray, so there are two when Commander runs too.
The version at the bottom of the window tells the two apart.

Two copies needn't share more. The window's pipe has a new name at each start, a window class and an icon belong to one
process, and the settings, the log and the browser data are in `config`. `commander-devices-pretend.exe` never takes
`Local\Commander-Devices`.

- `TestAPretendCommanderReachesNothingReal` starts all of `commander` in a process of its own, with a stand-in for each part
  of `outside`. It uses every setting, device call and menu item, and fails when a stand-in is reached, when `hid.dll`,
  `setupapi.dll` or `mmdevapi.dll` is loaded, or when something is written outside the folder. With
  `COMMANDER_PRETEND_EXE` it has the pretend devices too.
- `TestATestVersionStartsOnlyOnItsOwn` starts it in each way that isn't allowed. It must end with code 1, reach no stand-in,
  show no message, and write nothing. Add a case for a new argument.
- `TestANormalCommanderReachesWhatItIsGiven` does the same in a normal build, where each stand-in must be reached.
- `TestOnlyTheIconIsRealWithPretendDevices` fails when a new part of `outside` has no pretend side, and
  `TestOnlyOneFileReachesOut` when another file reaches out by itself. Add a call there when a new package can change the PC.

## The other devices notice nothing

`five_test.go` tells one story to five pretend modules: a start, a reload, a USB change, a sleep, a device off and on, a
new name, a pause, a stop. First without the program, then with it, once for each of thirteen cases, and all of that again
with a mouse that doesn't let go at the stop. Every call to a module and its time must be the same. The pause and the
stop go through `StopTogether`, and how long the stop takes is checked too: a second longer only when a device hangs and the
program ran. In two of the cases nothing is plugged in, from the start or from the middle on, and the program must not run
at the end. `faults_windows_test.go` repeats five cases with a real process, which
is the test program itself. The clock is real there, so the order of the calls must be the same and the times only about the
same, and the story waits until the log names the fault. Add a case for every new way in which the program can fail.

## The tests with the program from Rust

`COMMANDER_PRETEND_EXE` with the path of the example `pretend` runs `real_test.go`, and in `cmd/commander` `TestAWholeLifeWithTheCallsOfTheWindow`: the file is fetched,
colors are saved, a game starts, Synapse takes the devices, one is unplugged, the program is killed, the PC sleeps, and
all of it stops. That one needs a release build, because a fetched file is at most 16 MB. Both refuse a file whose name
doesn't start with `pretend`. **Never give it the real `commander-devices`**, which would open the devices of this PC.