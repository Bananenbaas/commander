# Commander: your devices, your way

[![CI](https://github.com/Bananenbaas/commander/actions/workflows/ci.yml/badge.svg)](https://github.com/Bananenbaas/commander/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/Bananenbaas/commander?include_prereleases&sort=semver)](https://github.com/Bananenbaas/commander/releases)
[![License: GPL v2+](https://img.shields.io/badge/license-GPL--2.0--or--later-blue.svg)](LICENSE)
[![Go 1.27+](https://img.shields.io/github/go-mod/go-version/Bananenbaas/commander?filename=screen%2Fgo.mod)](https://go.dev/dl/)
[![VirusTotal: scanned per release](https://img.shields.io/badge/VirusTotal-scanned%20per%20release-394EFF?logo=virustotal&logoColor=white)](https://github.com/Bananenbaas/commander/releases)

Commander is one open-source program for your gaming devices. It replaces
the software each maker ships with them. Buttons, pictures, lighting, and game
profiles, in one window, on Windows.

Website: [commander.work](https://commander.work). getcommander.app takes you there too.

> The hardware belongs to you, so the software should too. No accounts, no
> telemetry, and no row of programs in the system tray.

It started with the Turtle Beach KB7 keyboard, because its own software is
hard to live with. More devices followed. Each one is added by testing the real
hardware, often with the help of people who own it.

## What it supports

| Device | What Commander does | Replaces |
|---|---|---|
| **Turtle Beach Command Series KB7** (keyboard with a touchscreen) | Your own buttons, pictures, and actions on all three screen pages; layered RGB lighting that reacts to keys; the volume mixer page; profile names; the screen timeout; default settings and a factory reset | Swarm II |
| **Logitech G703 LIGHTSPEED** (mouse, on its receiver or its cable) | What each button does (a mouse button, a key with modifiers, a DPI function), DPI levels, report rate, the lighting of the logo and scroll wheel, battery; stored in the mouse itself, so it works without Commander | G HUB |
| **Mountain DisplayPad** (twelve keys, each with a screen) | Twelve buttons per game profile with pictures and actions, brightness, a picture while the PC is locked | Base Camp |
| **Mountain Everest Max** (keyboard) | Lighting effects per game profile, and the media dock's menus, clock, and screensaver. No per-key colors or display keys yet. | Base Camp |
| **Gigabyte X570 AORUS MASTER** (motherboard) | The lighting for the I/O cover (the cover over the ports at the back), the lights beside the PCIe slots, and the fans and light strips on its RGB headers: one color, a color cycle, breathing, or off | RGB Fusion |

Windows only for the devices above. The command-line tool `kb7screen` also
builds for Linux, but it hasn't been tested with a keyboard there.

The KB7 has been tested with firmware 1.39 and 1.41.

## What it does

- **Game profiles.** Each game gets a profile: when it starts, the KB7
  and the DisplayPad switch to what you set for it, and back to the default
  profile when it ends. You choose which profile is the default. If a game
  profile has no DisplayPad buttons, the DisplayPad shows the default
  profile's buttons.
- **Buttons with pictures.** On the KB7's screen and the DisplayPad's keys:
  a title you can place and size, your own fonts, colors, symbols, or your
  own picture. Drag buttons around, or move and copy them to another game
  profile or the other device.
- **Actions.** Press a key combination, play a sequence with pauses (macros),
  start a program, open a website, or ask a plugin to act.
- **Lighting.** Per-key lighting on the KB7 in layers: waves, breathing,
  ripples from key presses, status lights that light up keys while something is
  on. On the G703 and the motherboard, you choose an effect for each part.
- **Plugins.** Programs that give Commander game data and actions, so a game
  can be added without building it into Commander. See [Plugins](#plugins).
- **One window, one system tray icon.** Commander can start with Windows, asks
  you before it installs an update, and shows a warning on its icon when a
  device needs your attention.

## Download

Ready-built programs are on the
[releases page](https://github.com/Bananenbaas/commander/releases), built by
GitHub Actions from this repository. Each release lists the SHA-256 of its
downloads and links to their VirusTotal scans, in a section you can open under
the release notes.

- `Commander-Setup-<version>.exe`: the Setup, which installs Commander. This is
  the one most people need.
- `Commander-Portable-<version>.zip`: the portable version, which you don't have
  to install. Unzip it anywhere and start `commander.exe`. It keeps everything
  in the `config` folder next to it.
- `commander-devicetest.exe`: the device test, to help add a device (see
  [The device test](#the-device-test)).
- `commander-windows-amd64.exe`: Commander as a single .exe file, without an
  installer. If you already have Commander, you don't need this file: Commander
  can update itself.
- `kb7screen-cli.zip`: the command line for the KB7, for Windows
  (`kb7screen-windows-amd64.exe`) and Linux (`kb7screen-linux-amd64`).
- `LICENSES.zip`: the license of the programs and those of the fonts and
  libraries built into them. The Setup and the portable zip include them too.
- `SHA256SUMS.txt`: the SHA-256 of each download above.

You don't need any drivers, and you don't need administrator rights to install
or run Commander. Commander only asks for administrator rights when you use it
to turn a device maker's background software off or back on.

The programs aren't code-signed yet, so Windows SmartScreen may show a warning
when you first run them. How to set Commander up is in
[`screen/README.md`](screen/README.md).

## Turning off the maker's software

Commander and the maker's software shouldn't control the same device at the same
time. While that software is running, Commander doesn't use the device and tells
you so in its window. When you close the software, Commander starts using the
device again.
To set the motherboard's lighting in Commander, just close Gigabyte's RGB
Fusion window. RGB Fusion can keep running in the background.
How to close each maker's software and keep it from starting by itself is
in [`docs/VENDOR-SOFTWARE.md`](docs/VENDOR-SOFTWARE.md). Some of that
software installs a Windows service that talks to the device too; what
Commander says about it and what its buttons do is in
[`docs/vendor-services.md`](docs/vendor-services.md).

## Plugins

A plugin is a program that gives Commander live values and actions. A value can
be your shields or quantum fuel in a game, the time, or CPU use. DisplayPad
buttons can show those values, each with its own text, color, or picture. The
plugin knows when you press such a button. On the KB7 and the DisplayPad, a
button can also run one of the plugin's actions, with the step "Plugin action".
A plugin can turn status lights on and off too. It never talks to a device
itself: Commander draws the pictures, sets the lighting, and sends everything.

A plugin is a folder in `plugins\` of the configuration folder with a
`plugin.toml` that names its program. Commander starts it without a window
and talks to it over its standard input and output, one JSON object per
line. The protocol is in [`docs/PLUGINS.md`](docs/PLUGINS.md). In Settings, open Plugins and
select Check now under Get plugins. Select Install on a plugin from the
[Commander plugins](https://github.com/Bananenbaas/commander-plugins) page.
You can also put a plugin's folder in `plugins\` yourself.

Every plugin is off until you turn it on yourself in Settings. A plugin has the
same access to your PC that you have, so only turn on plugins you trust.
Commander doesn't come with any plugins yet. The KB7 can't show plugin values for
now. Every new picture has to be written to the keyboard, and that's still being
tested while gaming.

In Settings, under General, you can turn on **Update plugins automatically**.
Commander then updates approved plugins from the Commander plugins page
while you're between games. On Updates, you can go back to the previous
version and choose whether to use new icons on your buttons.

## The device test

Commander only supports devices it has been tested with. To help add your device,
run `commander-devicetest.exe`. It lists the connected devices, and you choose
which ones to test.

First, it reads information from each device:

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
  documentation. The commands for the others come from open-source projects, mostly
  [OpenRGB](https://gitlab.com/CalcProgrammer1/OpenRGB) and
  [OpenRazer](https://github.com/openrazer/openrazer). Your report shows whether
  they work.
- Stop the maker's software before the colors change. Closing its window isn't
  always enough. The test tells you which programs to stop. On the X570 AORUS
  MASTER, quit Commander too. To do that, right-click Commander's icon in the
  system tray, and then select **Quit**.
- To end the test at any time, type `stop` and press Enter. You still get a
  report.

The report is saved in the same folder as the program and has no serial numbers in it. At the
end, the test asks if you want to open a page on GitHub where you can send us the
report. You attach the report there yourself. The test itself never sends
it.

Want to see the steps first? Open Command Prompt or PowerShell in the folder with
the test, and run `.\commander-devicetest.exe -dry`. It shows every step that
changes something, and what the test would send. Nothing is sent to your devices.

## What's next

- More devices, through the device test and people who own them: Razer
  keyboards and mice first, then devices with screens and lighting.
- Lighting for more motherboards. What we know about the chip that controls the
  lighting on the Gigabyte X570 AORUS MASTER is in
  [`docs/RGBFUSION.md`](docs/RGBFUSION.md).
- A Star Citizen plugin with live values on the DisplayPad.
- Buttons that change by themselves: the time, CPU, GPU, and RAM use.

Fan speed and cooling control may come later, once more people are involved
to test it: a wrong command there can do real harm, so it needs more testers
and more hardware than one person has.

## Known issues

- **The KB7 can stop responding to commands during long gaming sessions** while
  its lighting is streamed. Typing and the screen buttons keep working, but the
  antenna on Commander's icon blinks red, and you have to unplug the KB7 and plug
  it back in. The cause isn't known yet. What is known so far is in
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

- Commander only sends commands to a device if they were tested on that device.
  Some of them come from an open-source project, which is always named. Commander
  never guesses, and it never tries out random commands that write to a device.
  [The device test](#the-device-test) is an
  exception: it also tries commands for devices we don't have. We haven't
  checked those commands on a device ourselves. They come from public sources,
  such as OpenRGB, OpenRazer, and Elgato's own documentation. People who own
  those devices can use the test to check whether the commands work.
- Commander has no firmware update or bootloader commands. It only sends a factory
  reset when you ask for one and confirm it.
- Protocols come from observing USB traffic of hardware we own (EU Directive
  2009/24/EC art. 5(3)) and from open-source projects that are named where
  they are used. The makers' programs, firmware, and assets are not
  analyzed, decompiled or included.
- Before Commander first changes a device that stores settings, it saves
  those settings, so you can restore them. The pictures and backgrounds on a
  KB7 can't be read, so they aren't saved.
- Commander doesn't change anything on a device while its maker's software
  runs. The motherboard is an exception: Commander can set its lighting while
  Gigabyte's RGB Fusion runs in the background, as long as RGB Fusion's window
  is closed.

Using this software is at your own risk. It may void your warranty.

## Privacy

Commander contacts two services on its own: GitHub, to check for a new version
of Commander, and, if you use a KB7, Turtle Beach's public list of KB7 updates.
In the Setup, "Check for updates automatically" is selected the first time you
install Commander. You can turn it off in Settings at any time. With the
portable zip or the single .exe file, the check is off until you turn it on in
Settings or the system tray menu. "Check for device updates automatically" in
Settings turns the KB7 check on or off; until you choose, it follows the other
one. Each check runs once a day; the KB7 check tries again after an hour when it
fails. The requests contain only Commander's name,
and for GitHub its version. Commander doesn't send usage data or crash reports.
Commander fetches the plugin list when you select Check now for plugins
in Settings or on Updates, or select Install or Update for a plugin.
If you turn on automatic plugin updates, Commander also checks the list
daily and again before each download. The setting is off at first.
GitHub Actions builds every download of this release from the public source code.

Commander doesn't send anything else unless you ask it to.

The [privacy statement](https://commander.work/privacy/) covers Commander and
the project site.

## Legal

Commander is an independent open-source project and is not affiliated with
other products or companies named Commander.
This project is not affiliated with or endorsed by Turtle Beach, Logitech,
Mountain, Razer, Gigabyte, Elgato, NZXT, Microsoft, Cloud Imperium or
Frontier Developments. "Turtle Beach", "Swarm II" and "KB7"; "Logitech",
"G703", "LIGHTSPEED" and "G HUB"; "Mountain", "DisplayPad", "Everest" and "Base
Camp"; "Razer" and "Synapse"; "Gigabyte" and "RGB Fusion"; "Elgato" and
"Stream Deck"; "NZXT" and "Kraken"; "Microsoft" and "Windows"; "Star
Citizen"; "Elite Dangerous" are trademarks of their respective owners.
Games are named as examples of what Commander can be used with.
Protocol analysis is done for
interoperability, on hardware we own.

## License

[GPL-2.0-or-later](LICENSE).

The recordings of devices in [`recordings/`](recordings/README.md) come from
[PeriHub](https://github.com/hex-dump/perihub), under the
[MIT license](recordings/LICENSE-PERIHUB.txt). Only our tests use them.
