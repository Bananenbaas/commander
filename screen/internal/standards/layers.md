# The layers

Part of rule 4 of the standards: a package or a script uses only what its line
names, and only a device's own code knows that device. `layers.go` reads the
lines below. Tests are not counted. A package is named without `internal/`.
What breaks this today is listed in `standards.toml`.

## Packages

A package may use the packages of its own line, and those of the layers after
"uses".

- **Base** (uses nothing): action, appdata, audio, autostart, battery, bridge, child, device, deviceupdate, folder, gui, icon, icon/gen, listorder, ownfiles, panics, pcinfo, picture, pipe, procs, runlock, sentence, session, startenv, symbols, tray, update, winsvc
- **Shared** (uses Base): gameswitch, guest, guestdevices, layout, light, lightedit, module, plugin, pluginupdate, secondfile, unit
- **Device** (uses Base, Shared):
  - **KB7**: access, apply, defaults, keyboard, keys, ledger, proto, request, run, supervisor, modules/kb7
  - **G703**: g703, hidpp, mouse, mouse/mousetest, modules/logitech
  - **DisplayPad**: displaypad, modules/displaypad
  - **Everest**: everest, modules/everest
  - **Motherboard**: gigabyte, modules/gigabyte
  - **Test programs**: answer, answer/answertest, deviceread, devicetest, streamdeck, testtool
- **Core** (uses Base, Shared): control, store
- **Commander** (uses Base, Shared, Core): cmd/commander
- **List of modules** (uses Base, Shared, modules/...): cmd/commander/modules.go
- **Other programs** (uses everything): cmd/devicetest, cmd/g703, cmd/kb7screen
- **Checks** (uses nothing): standards

Core and device never use each other. They meet in `cmd/commander`, through
`module`.

## Scripts

The scripts of the window, in `gui/web`. A page is one or more scripts; it uses
no other page. A script in a folder is named with it: `components/card.js`.

- **Script base** (uses nothing): calls.js, common.js, keys.js, pagesave.js, requests.js, state.js, settingsstate.js, updatestate.js, wording.js
- **Components** (uses Script base): buttons/words.js, buttons/draft.js, buttons/crop.js, buttons/work.js, buttons/saves.js, buttons/landing.js, buttons/history.js, buttons/edits.js, buttons/sending.js, buttons/store.js, buttons/drawn.js, buttons/signs.js, buttons/fields.js, buttons/sizes.js, buttons/selection.js, buttons/drag.js, buttons/grid.js, buttons/together.js, buttons/cardlines.js, buttons/cards.js, buttons/offers.js, buttons/search.js, buttons/menuparts.js, buttons/menulines.js, buttons/menulist.js, buttons/menu.js, buttons/danger.js, buttons/live.js, buttons/fill.js, buttons/value.js, buttons/valuewords.js, buttons/shows.js, buttons/picture.js, buttons/flips.js, buttons/stage.js, buttons/icons.js, buttons/iconmenu.js, buttons/mixed.js, buttons/colors.js, buttons/iconsize.js, buttons/look.js, buttons/severallook.js, buttons/loupe.js, buttons/record.js, buttons/steps.js, buttons/does.js, buttons/goals.js, buttons/place.js, buttons/popupframe.js, buttons/popupsave.js, buttons/popupone.js, buttons/popupseveral.js, buttons/popup.js, buttons/spotmenu.js, buttons/commands.js, buttons/page.js, attention.js, closing.js, boardpic.js, keyboardpic.js, devicepic.js, controllerpic.js, frame.js, lightparts.js, lightpage.js, mousepic.js, notices.js, places.js, missingfile.js, pagenotices.js, modulepages.js, pages.js, drawing.js, rename.js, roworder.js, rowtips.js, savebar.js, service.js, sidebardevices.js, marks.js, devicemarks.js, sidebar.js, sidefoot.js, status.js, work.js, unsaved.js, sidewidth.js, tabs.js, tips.js
- **Pages** (uses Script base, Components):
  - **Plugins**: pluginupdates.js
  - **Settings**: settings/folders.js, settings/log.js, settings/plugins.js, settings/devices.js, settings/switch.js, settings/general.js, settings/switching.js, settings/page.js
  - **KB7**: deviceupdates.js, defaults.js, kb7buttons.js, kb7notices.js, kb7saved.js, kb7page.js, kb7tabs.js, lightadv.js, lighting.js, mixer.js, screen.js
  - **G703**: mouse.js, mousepage.js
  - **DisplayPad**: displaypad.js
  - **Everest**: everestpic.js, everestdockpic.js, everestdock.js, everest.js
  - **Motherboard**: boardmodel.js, motherboard.js
  - **Devices that come as data**: devicedraft.js, devicestage.js, devicepage.js
  - **Game profiles**: duplicate.js, games.js, kept.js, gamepage.js
- **Shell** (uses everything): updates.js, app.js

## Devices

A group above with the name of a device is that device's own code. A new device
is one id here, one group of packages and one page, and the group has the id as
its name.

- **Device ids**: kb7, g703, displaypad, everest, motherboard
- **May name every device**: folder, winsvc, cmd/commander/modules.go, cmd/devicetest, cmd/g703, cmd/kb7screen
