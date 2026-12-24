# Commander: your devices, your way

[![CI](https://github.com/Bananenbaas/commander/actions/workflows/ci.yml/badge.svg)](https://github.com/Bananenbaas/commander/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Bananenbaas/commander?include_prereleases&sort=semver)](https://github.com/Bananenbaas/commander/releases)
[![License: GPL v2+](https://img.shields.io/badge/license-GPL--2.0--or--later-blue.svg)](LICENSE)
[![Go 1.27+](https://img.shields.io/github/go-mod/go-version/Bananenbaas/commander?filename=screen%2Fgo.mod)](https://go.dev/dl/)
[![VirusTotal: scanned per release](https://img.shields.io/badge/VirusTotal-scanned%20per%20release-394EFF?logo=virustotal&logoColor=white)](https://github.com/Bananenbaas/commander/releases)

Commander is one open-source program for your gaming devices. It replaces
the software each maker ships with them. Buttons, pictures, lighting and game
profiles, in one window, on Windows.

> The hardware belongs to you, so the software should too. No accounts, no
> telemetry, no five programs in the system tray.

It started with the Turtle Beach KB7 keyboard, because its own software is
hard to live with. It grew from there: devices are added by measuring them,
on hardware we own or with the help of people who own it.

## What it supports

| Device | What Commander does | Replaces |
|---|---|---|
| **Turtle Beach Command Series KB7** (keyboard with a touchscreen) | Your own buttons, pictures and actions on all three screen pages; layered RGB lighting that reacts to keys; the volume mixer page; profile names; the screen timeout; default settings and a factory reset | Swarm II |
| **Logitech G703 LIGHTSPEED** (mouse, on its receiver or its cable) | What each button does (a mouse button, a key with modifiers, a DPI function), DPI levels, report rate, the lighting of the logo and scroll wheel, battery; stored in the mouse itself, so it works without Commander | G HUB |
| **Mountain DisplayPad** (twelve keys, each with a screen) | Twelve buttons per game profile with pictures and actions, brightness, a picture while the PC is locked | Base Camp |
| **Gigabyte X570 AORUS MASTER** (motherboard) | The lighting for the I/O cover (the cover over the ports at the back), the PCIe slots, and the fans and light strips on its RGB headers: one color, a color cycle, breathing, or off | RGB Fusion |

Windows only for the devices above. The command-line tool `kb7screen` also
builds for Linux, but has not been run on a keyboard there.

## What it does

- **Game profiles.** Each game gets a profile: when it starts, the KB7
  and the DisplayPad switch to what you set for it, and back to the default
  profile when it ends. You choose which profile is the default. A game
  profile without buttons of its own on the DisplayPad shows the default
  profile's.
- **Buttons with pictures.** On the KB7's screen and the DisplayPad's keys:
  a title you can place and size, your own fonts, colors, symbols or your
  own picture. Drag buttons around, or move and copy them to another game
  profile or the other device.
- **Actions.** Press a key combination, play a sequence with pauses (macros),
  start a program, open a website, or ask a plugin to act.
- **Lighting.** Per-key lighting on the KB7 in layers: waves, breathing,
  ripples from key presses, status lights that switch keys on and off. On the
  G703 and the motherboard, you choose an effect for each part.
- **Plugins.** Programs that give Commander game data and actions, so a game
  can be added without building it into Commander. See [Plugins](#plugins).
- **One window, one system tray icon.** Commander starts with Windows, updates
  itself from the releases after asking, and tells you in its icon when a
  device needs attention.

## Download

Ready-built programs are on the
[releases page](https://github.com/Bananenbaas/commander/releases), built by
GitHub Actions from this repository. Each release lists the SHA-256 of its
downloads and links to their VirusTotal scans, folded away under its notes.

- `Commander-Setup-<version>.exe`: Commander with an installer. Most
  users: the Setup.
- `Commander-Portable-<version>.zip`: Commander without an install. Unzip
  it anywhere and start `commander.exe`; it keeps everything in the
  `config` folder next to it.
- `commander-devicetest.exe`: the device test, to help add a device (see
  [The device test](#the-device-test)).
- `commander-windows-amd64.exe`: Commander as a bare exe, as before. Already
  running Commander: it updates itself.
- `kb7screen-cli.zip`: the command line for the KB7, for Windows
  (`kb7screen-windows-amd64.exe`) and Linux (`kb7screen-linux-amd64`).
- `LICENSES.zip`: the license of the programs and those of the fonts and
  libraries built into them. The Setup and the portable zip hold them too.
- `SHA256SUMS.txt`: the SHA-256 of each download above.

You don't need any drivers, and you don't need administrator rights to install
or run Commander. Commander only asks for administrator rights when you use it
to switch a device maker's background software off or back on. It can do both
for Logitech's LampArray service, which comes with Logitech G HUB, and for
Mountain's Base Camp service, which comes with the Base Camp program.
Commander can switch Gigabyte's RGB Fusion off, but not back on. To use RGB
Fusion again, just open it.

The programs are not code-signed yet, so Windows SmartScreen may warn before
the first start. How to set Commander up is in
[`screen/README.md`](screen/README.md).

## Switching off the maker's software

Commander and a maker's program should not drive the same device at the same
time. While the maker's program runs, Commander leaves that device alone and
the window says so; it takes the device back when the program has closed.
To set the motherboard's lighting in Commander, just close Gigabyte's RGB
Fusion window. RGB Fusion can keep running in the background.
How to close each maker's software and keep it from starting by itself is
in [`docs/VENDOR-SOFTWARE.md`](docs/VENDOR-SOFTWARE.md). Some of that
software installs a Windows service that talks to the device too; what
Commander says about it and what its buttons do is in
[`docs/vendor-services.md`](docs/vendor-services.md).

## Plugins

A plugin is a program that gives Commander values and actions: shields or
quantum fuel from a game, the time, CPU use. It can put values on
DisplayPad buttons, with a text, a color or a picture of its own; it is told
when such a button is pressed; it carries out the actions a button's step
"Plugin action" asks for, on the KB7 and the DisplayPad; and it switches
signals that lighting follows. A plugin never talks to a device: Commander
draws, lights and sends everything itself.

A plugin is a folder in `plugins\` of the configuration folder with a
`plugin.toml` that names its program. Commander starts it without a window
and talks to it over its standard input and output, one JSON object per
line. The protocol is in [`docs/PLUGINS.md`](docs/PLUGINS.md). Find plugins and
how to install them on the
[Commander plugins](https://github.com/Bananenbaas/commander-plugins) page.

Every plugin is off until you switch it on yourself in Settings; it is a
program that runs on your PC with your rights, so only switch on plugins you
trust. Commander ships no plugins of its own yet. The KB7 shows no plugin
values for now: on the KB7 every changed picture means writing to the
keyboard, and that is still being tested during play.

## The device test

Commander supports what could be measured. To help add your device, run
`commander-devicetest.exe`. It lists the connected devices, and you choose
which ones to test.

First it reads what each device says about itself:

- A Logitech mouse gets a fixed list of HID++ reads (name, features, DPI,
  report rate, battery, onboard memory, lighting).
- A Razer keyboard or mouse gets a fixed list of reads (firmware, device
  mode, layout, polling rate, DPI, battery, idle time, brightness), as far as
  its model is known to [OpenRazer](https://github.com/openrazer/openrazer).
- An Elgato Stream Deck XL gets five reads (its firmware versions, its key
  layout and its sleep time), as
  [Elgato's HID documentation](https://docs.elgato.com/streamdeck/hid/general)
  describes them.
- An NZXT Kraken with a screen (Elite V2, Elite 2023, Kraken 2023) gets
  three reads (firmware, temperature and speeds, screen brightness), as the
  [Linux nzxt-kraken3 driver](https://docs.kernel.org/hwmon/nzxt-kraken3.html)
  and [liquidctl](https://github.com/liquidctl/liquidctl)'s protocol notes
  describe them.
- From the Gigabyte and ASRock motherboards and the NZXT controllers listed
  below, it reads a few things, such as the version of the lighting controller or
  which lights are connected.
- It doesn't read anything from other devices. For those, the report only has what
  Windows already knows. The report for such a device is the first step toward
  supporting it.

Then it changes the colors of these devices, one part at a time, and asks what
you see:

- the Gigabyte X570 AORUS MASTER motherboard, and newer Gigabyte motherboards
  that the test lists as "Gigabyte lighting controller"
- ASRock motherboards that the test lists as "ASRock lighting controller"
- the NZXT RGB Controller and the NZXT RGB & Fan Controller
- the Lian Li UNI FAN SL controller
- the Razer Basilisk V3 and the Razer BlackWidow V4

The test for an Elgato Stream Deck XL starts by asking you to press a key on the
Stream Deck. Then it changes the brightness and puts pictures on two of the keys.
At the end, the Stream Deck shows the Elgato logo.

- **It never sends a command that saves colors on a device, or one that
  changes the speed of a fan or a pump.** After each device, it tells you how to
  get your old lighting back.
- **The X570 AORUS MASTER is the only device we've tried these commands on
  ourselves.** The commands for the Stream Deck XL come from Elgato's own
  documentation. The commands for all the other devices come from two open-source
  projects, [OpenRGB](https://gitlab.com/CalcProgrammer1/OpenRGB) and
  [OpenRazer](https://github.com/openrazer/openrazer). Your report shows whether
  they work.
- Stop the maker's software before the colors change. Closing its window isn't
  always enough. The test tells you which programs to stop. On the X570 AORUS
  MASTER, quit Commander too. To do that, right-click Commander's icon in the
  system tray, and then select **Quit**.
- To end the test at any time, type `stop` and press Enter. You still get a
  report.

The report is saved next to the program and has no serial numbers in it. At the
end, the test asks if you want to open a page on GitHub where you can send us the
report. You add the report to that page yourself. The test itself never sends
it.

Want to see the steps first? Open Command Prompt or PowerShell in the folder with
the test, and run `.\commander-devicetest.exe -dry`. It shows every step that
changes something, and what the test would send. Nothing is sent to your devices.

## Where it is going

- More devices, through the device test and people who own them: Razer
  keyboards and mice first, then devices with screens and lighting.
- Lighting for more motherboards. What we know about the chip that controls the
  lighting on the Gigabyte X570 AORUS MASTER is in
  [`docs/RGBFUSION.md`](docs/RGBFUSION.md).
- A Star Citizen plugin with live values on the DisplayPad.
- Buttons that change by themselves: the time, CPU, GPU and RAM use.

Fan speed and cooling control may come later, once more people are involved
to test it: a wrong command there can do real harm, so it needs more testers
and more hardware than one person has.

## Known issues

- **The KB7 can stop responding to commands during long gaming sessions** while
  its lighting is streamed. Typing and the screen buttons keep working; the
  icon's antenna blinks red and the KB7 needs to be unplugged and plugged back
  in. The cause is being measured; what is known is in
  [`docs/PROTOCOL.md`](docs/PROTOCOL.md).

## For developers

- [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md): layout, conventions, the
  invariants and known pitfalls.
- Protocol notes, each with its sources and what was measured:
  [`docs/PROTOCOL.md`](docs/PROTOCOL.md) (KB7),
  [`docs/G703.md`](docs/G703.md), [`docs/DISPLAYPAD.md`](docs/DISPLAYPAD.md),
  [`docs/RGBFUSION.md`](docs/RGBFUSION.md).
- Designs of every feature: [`docs/design/`](docs/design/).
- `kb7cap`, a Python toolkit (3.10+, no dependencies) that reads USB
  captures and hides keystrokes by default:
  `python -m kb7tools summary capture.pcapng`. See
  [`docs/CAPTURE-GUIDE.md`](docs/CAPTURE-GUIDE.md).

## Contributing

A good capture or a device test report is the most useful thing to
contribute. Read [`CONTRIBUTING.md`](CONTRIBUTING.md) and
[`docs/CAPTURE-GUIDE.md`](docs/CAPTURE-GUIDE.md) first: one action per
capture, no typing while recording, and **never publish raw captures**.
Privacy or hardware-safety problems go to [`SECURITY.md`](SECURITY.md) rather
than a public issue. Participation is covered by the
[Code of Conduct](CODE_OF_CONDUCT.md).

## Safety rules

- A device only gets commands that were measured on that device or taken from
  a named open-source project and checked on the device. No guessing and no
  fuzzing of write commands. [The device test](#the-device-test) is an
  exception: it also tries commands for devices we don't have. We haven't
  checked those commands on a device ourselves. They come from public sources,
  such as OpenRGB, OpenRazer, and Elgato's own documentation. People who own
  those devices can use the test to check whether the commands work.
- Firmware update and bootloader commands are never implemented. A factory
  reset is sent only when you ask for it and confirm it.
- Protocols come from observing USB traffic of hardware we own (EU Directive
  2009/24/EC art. 5(3)) and from open-source projects that are named where
  they are used. The makers' programs, firmware and assets are not
  analyzed, decompiled or included.
- Before Commander first changes a device that stores settings, it saves
  those settings, so you can restore them. The pictures and backgrounds on a
  KB7 can't be read, so they aren't saved.
- Nothing is written to a device while its maker's software runs. The
  motherboard is an exception: Commander can set its lighting while Gigabyte's
  RGB Fusion runs in the background, as long as RGB Fusion's window is closed.

Using this software is at your own risk. It may void your warranty.

## Privacy

Commander contacts one service by itself: GitHub, to check for a newer
version. The installer has the box "Check for updates automatically",
ticked. You can switch it off in Settings at any time. A Commander not
installed by the Setup (the portable zip or the bare program) has the check
off until you switch it on in Settings or the system tray menu. The request carries
only the name and version of Commander. Commander sends no usage data and no
crash reports. Every download of this release is built by GitHub Actions
from the public source code.

Commander sends nothing else anywhere unless you ask for it.

## Legal

Commander is an independent open-source project and is not affiliated with
other products or companies named Commander.
This project is not affiliated with or endorsed by Turtle Beach, Logitech,
Mountain, Razer, Gigabyte, Elgato, NZXT, Microsoft, Cloud Imperium or
Frontier Developments. "Turtle Beach", "Swarm II" and "KB7"; "Logitech",
"G703", "LIGHTSPEED" and "G HUB"; "Mountain", "DisplayPad" and "Base
Camp"; "Razer" and "Synapse"; "Gigabyte" and "RGB Fusion"; "Elgato" and
"Stream Deck"; "NZXT" and "Kraken"; "Microsoft" and "Windows"; "Star
Citizen"; "Elite Dangerous" are trademarks of their respective owners.
Games are named as examples of what Commander can be used with.
Protocol analysis is done for
interoperability, on hardware we own.

## License

[GPL-2.0-or-later](LICENSE).
