# Changelog

All notable changes to this project are documented here.
The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and the project uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Changed
- If a new version of Commander doesn't start, the version you had before comes back. If that happens with the update to this version, start Commander once more yourself.

### Fixed
- An update that is interrupted no longer leaves you without Commander, except on a USB stick with FAT32 or exFAT. This works for updates from this version on.

## [0.4.0-beta.2] - 2026-12-30

### Highlights
- Mountain Everest Max: lighting effects per game profile, and a Media dock tab for the dock's clock, screensaver, menus, and PC values. No per-key colors or display keys yet.
- Install, update, and remove plugins in Settings, without unpacking files yourself. Plugins can also update automatically if you turn that on.
- Drag your devices and game profiles into your own order, and choose which place each game profile gets on the KB7.
- A button you hold, for example for push to talk, now lets go of its key right away, even while another button's steps are still running.
- KB7: the lighting comes back sooner after you switch profiles, and the volume mixer on its screen shows the right volumes.

### Added
- Mountain Everest Max: lighting effects per game profile. No per-key colors or display keys yet.
- Mountain Everest Max: a Media dock tab for the dock's menus, their color, the clock, the screensaver, and turning the screen off. Once you save it, Commander also keeps the dock's clock right and sends it the PC's CPU, GPU, disk, internet, memory, and volume values.
- You can choose the order of your devices and game profiles in the sidebar: drag a row, right-click it, or press Alt with the up or down arrow. The rest of Commander lists them in the same order, except the KB7's page, which shows the order on the KB7 itself.
- KB7: its page shows all five profiles in the KB7's own order, with their numbers. Drag a profile to another place, right-click it, or press Alt with the left or right arrow. Nothing changes on the KB7 until you select Save.
- In Settings, under Devices, you can choose that the sidebar shows only connected devices. A device comes back there as soon as you connect it, in the place it had. A device that needs your attention always shows.
- Mountain Everest Max: a game profile's page now shows whether the profile has its own lighting on the keyboard.
- KB7: select a free profile to put a game profile on it, a new one or one you already have.
- KB7: when the sidebar has another order, Use the sidebar's order puts the profiles on the KB7 in that order.
- In Settings, under General, you can turn on automatic plugin updates. Commander waits until your game ends and tells you when it updates a plugin. Automatic updates skip plugins you added or changed. Commander tries again if it couldn't read or save the files.
- In Settings, under Plugins, you can install and remove plugins. Commander keeps their data. When you remove a plugin, Commander keeps earlier copies you added or changed.
- On Updates, you can check Commander, devices and plugins separately, update listed plugins and go back to the previous version. Commander keeps a backup of plugin files you added or changed.
- Updates can show what's new for the KB7 and tell you when Turtle Beach has an update. You install it yourself with Swarm II.

### Changed
- On a game profile's page, What each device does lists the devices in the order of the sidebar.
- The device test starts the report with a short summary for each device.
  It reads the firmware name and lighting table on supported ASUS motherboards.
  It reads the lighting settings on supported MSI motherboards.
  The test leaves the lights on these boards as they are.
  It checks the Stream Deck key twice and keeps the full key reports.
  It records the colors you see on each Gigabyte IT5711 zone.
  It asks which channels or lighting headers you use and skips empty ones.
  The Razer BlackWidow V4 gets only the key lighting test.
  It can now try the colors of the Razer Basilisk V3.
- The log: when one of the keys F13 to F24, often used for push to talk, stays down for
  more than a minute, or Windows still sees it down after it was released, the log says so.
  Apart from these, it only notes a Windows, Ctrl, Alt, or Shift key that stays down.
- KB7: Commander has now been tested with firmware 1.41 too, after an update from 1.39.
  The buttons and pictures stayed on the keyboard.
- KB7: a game profile without lighting gets the default lighting on the KB7 at the next save. This also replaces lighting you set there with Swarm II.

### Removed
- In Settings, under General, Show device status as text in the sidebar. Point at a device in the sidebar to see how it is doing.

### Fixed
- Returning to Settings or Updates could show old settings or an old update offer. The log path could also switch back after you changed the log folder.
- KB7 and DisplayPad: a button you hold, for example for push to talk, now lets go of its key right away. It could stay down until the steps of another button were done.
- KB7: the profile now switches right away while the steps of a button are still running.
- A key you hold with a button now stays down when another button or device presses the same key and lets go of it. It goes up when you let go of the last one.
- When a key combination of a button you hold can't be pressed in full, no key of it stays down.
- When you quit Commander or turn a device off, a button that is waiting between two steps now stops there. It could still press keys afterward.
- When you turned a device off and on again while Commander was still busy with it, Commander could use it twice at the same time. It now waits for the first to stop.
- When you change the configuration folder and a device doesn't stop in time, Commander now keeps using the old folder and tells you. Before, two Commanders could use the device at the same time.
- When you change the configuration folder, that fails, and another Commander is using your devices by then, this Commander now leaves them alone. Quit it and start it again to use them.
- Quitting and restarting take less long when a device doesn't respond, and Commander no longer keeps running when the KB7 doesn't stop. A save to the KB7 gets up to 3 minutes to finish. After that it stops between two pictures, and Commander saves the rest at the next start.
- A save to the KB7 that is broken off, for example because Windows shuts down, is done again at the next start.
- A button that starts a program or opens a website no longer keeps the KB7 or DisplayPad off when Windows doesn't answer.
- A key that a button pressed no longer stays down when Windows refuses its release, for example while an administrator prompt is open. Commander tries again until the key is up.
- A device that is slow to start no longer holds up the others, or quitting Commander.
- KB7: the lighting comes back sooner after you switch profiles. Commander no longer sends the list of programs for the volume mixer again at every switch.
- In a Windows contrast theme, you can now see whether a switch is on or off.
- KB7: Commander responds sooner to key presses when the keyboard is slow to answer a lighting command. It now waits up to 0.1 seconds for an answer instead of 0.3. The lighting no longer pauses for 2.5 seconds when answers keep coming late.
- DisplayPad, G703, Mountain Everest Max, and motherboard: when the device is there but Commander can't use it, the sidebar now shows a warning sign with "Error" or "Not responding". This includes an Everest Max with lighting controls that Windows can't read. It also includes a G703 that stops answering on its cable.
- G703: after you turn the mouse off and on in Settings, the sidebar now checks the connection again. It could get stuck on "Connected" or "Not connected".
- KB7: the volume mixer on its screen shows the right system volume and the right volume of every program. The system volume could stay at 0, and the third and fourth program at 50.
- Turning a plugin on or off after Commander couldn't read its settings could erase other plugins' switches.
- On Windows, programs started by a plugin now end with it, so they can release its files before an update or removal.

## [0.4.0-beta.1] - 2026-12-28

### Highlights
- The Buttons tab of the KB7 and the DisplayPad has a new design: select an empty spot, and a dialog with a preview helps you set up the button step by step.
- You can select several buttons to change, move, copy, or delete them together, also to another game profile or device, and Undo takes it back until you save.
- Buttons can look the way you want: 14 icons to choose from, with or without text or a frame, your own text color, and text on your own picture. Letters on the DisplayPad are much larger.
- The motherboard page has a drawing of the X570 AORUS MASTER that shows where each light is. Color cycle and Breathing now also work after the PC has been without power.
- Point at a device in the sidebar to see how it is doing, with the battery of the G703. The marks there now also show in a Windows contrast theme.

### Added
- Motherboard: select a light on the drawing of the X570 AORUS MASTER or its card to change its effect.
- Buttons: put text or a plugin value on your own picture and drag the text into place.
- DisplayPad: when a button can't do what you set, for example because a program isn't
  found or a plugin is off, it now shows an orange warning sign until 2 seconds after
  you let go. The log has the reason.
- A DisplayPad button's icon can now change with a plugin value, for example to show the landing gear going up or down.
- DisplayPad: a plugin's icon on a button is now dimmed while the plugin has nothing to
  report, for example when the game isn't running or the plugin is off.
- Buttons: you can now turn the text and the frame of a button on or off, choose the
  size of its icon, and give the text a color of its own. What you leave out gives the
  icon more room.
- Buttons: you can now select several buttons (Ctrl or Shift with a click, or Ctrl+A)
  to change, move, copy, or delete them together. You can also drag them onto a game
  profile. Right-click a spot to copy, paste, or delete. Undo takes back one change at a
  time before you save.
- KB7 and DisplayPad: the Buttons tab has a new design. It shows your buttons, and
  what the selected button shows and does. To set up a button, select an empty
  spot or Change. A dialog with a preview then takes you through the settings
  one step at a time, and Save there saves the button right away. When you move,
  copy, or delete a button on the page, the change still waits until you select
  Save at the bottom.
- The Setup lets you choose the folder Commander is installed in. Updates and
  a newer Setup keep that folder. If you choose another one later, the Setup
  removes the program from the old folder and keeps your settings. If the Setup
  makes a new folder outside your user folder, other accounts on the PC can't
  change files in it. If they can change files in the folder you choose, the
  Setup tells you. If the folder changes before you select Install, the Setup asks
  you to choose it again.
- Every game profile's page, including the default profile's, now has Duplicate.
  The copy has the settings of every device in it: the buttons, pictures, and
  lighting of the KB7 and the buttons of the DisplayPad. Before,
  Duplicate copied only the KB7's part. The copy has no program, so you choose
  one yourself. If the KB7 already has 5 profiles, you still get the copy, with
  its KB7 settings kept until you put it on the KB7.
- When you close the window with unsaved changes, Commander now asks whether to
  save or discard them. Before, the window closed and the changes were lost.
- Buttons: Commander now has 14 icons you can put on a button. You can still use
  an icon from a file. More icons has a search field and shows the icons in groups. If you
  have more than one plugin, select a plugin's name to show or hide its groups, also in
  the list of what your plugins offer.
- Buttons: Copy to... and Move to... now let you choose the page and the spot in
  a picture of the device. Before, the button always went to the first empty
  spot.
- Buttons: to copy a button to an empty spot on the same page, hold Ctrl while
  you drag it.
- Buttons: when a text is too long for a button, Commander says so while you
  type, and the preview shows how much of it fits. When you copy or move a button
  and its text has to be shortened to fit, a line under the cards shows the
  shortened text. You can select Discard to undo the change.
- Plugins: a button's dialog now has one list of everything a plugin offers, with a
  search field and the plugin's own groups. Each line says what you'd see on the
  button now, or an example while the plugin isn't running, and what a press does. One
  choice fills in the icon, the text, and the action together. Actions that belong
  together, such as the operator modes of a ship, share one line. The KB7 can't show
  plugin values, so its list has only what does something.
- Buttons: a new button now gets its text from what it does, until you type your
  own. It also gets the icon of its first plugin action, unless you chose one yourself. For a plugin action with choices, the text shows both on two lines, such as
  "Landing gear" with "Deploy" under it, so you can tell those buttons apart. A long
  name gets smaller letters or two lines.
- Plugins: a plugin can mark an action as dangerous, such as ejecting from a
  ship. A button with that action runs only after you hold it for 1.5 seconds,
  so a single tap does nothing. You can set another time for that button, from 1
  to 5 seconds. You can also turn off holding for it. Commander then tells you
  what one press does, and asks if you're sure.
- Plugins: when a plugin's files change, Commander turns the plugin off until you
  turn it on again. An orange dot at Settings in the sidebar, and at the Plugins tab
  there, now tells you. It goes when you leave that tab after you've seen the
  plugin there, or when you turn the plugin on. The settings of a button that uses
  the plugin now also say why it's off.
- For people who write plugins: a plugin can now group its values and actions,
  give examples, bring its own icons, send the number behind a value, and ask
  which of its values are in view. Commander doesn't show the numbers yet. The
  [plugin guide](docs/PLUGINS.md) describes the new messages. A plugin that
  lists all its actions keeps working without a change.
- A privacy statement on the project site, for the site and for Commander.

### Changed
- Once a button uses some of the new settings, such as turning off its text or holding,
  v0.3.0-beta.3 can't read the settings of that device. Before you go back to that
  version, read
  [Going back to an earlier version of Commander](screen/README.md#going-back-to-an-earlier-version-of-commander).
- Buttons: Hold while pressed and Hold to confirm are now under When to run, as While
  you hold it and After you hold it.
- Sidebar: point anywhere on a device to see its state, also when it works. You also see
  the battery of the G703, or the active game profile for the KB7 and the DisplayPad.
  Settings, Updates, and Help show a line there when they have something to say.
- Sidebar: the line at the bottom with the active game profile, such as "Running ·
  Desktop", is gone. The blue bar in the list of game profiles already shows it, now
  also in a contrast theme. When Commander doesn't respond, the sidebar still says so
  there.
- The explanation of a "?" now stays open while you point at it. Before, it closed as
  soon as the pointer left the "?".
- DisplayPad: the text on buttons is much larger, and the frame fills the button with
  the icon and text inside it. Your existing buttons change too, except buttons
  whose text you moved. Those change when you move the text again or select Reset
  position.
- Many texts in the window, the system tray, the Setup, and the device test are
  clearer. The same thing now has the same name everywhere: you turn a device, a
  service, or a plugin on and off, for example. Some names in the window changed, such as "Restore a
  deleted game profile" (was "Load a kept game profile") and, in Settings, "Device
  to follow" (was "Follow the profile of").
- KB7 and DisplayPad: "Hide button settings" and "Show button settings" are gone.
  The settings of a button now open in a dialog, so they no longer take up room on
  the page.
- Light theme: the selected tab, switches that are on, Save, and the bar for unsaved
  changes have a darker blue edge, so they stand out better.
- KB7: on the Buttons tab, the page numbers are now under the buttons. The number
  of pictures in use is now in the line under the KB7's name.
- Plugins: a button now stops at its Plugin action step when the action can't
  go to the plugin, for example because the plugin no longer has that action.
  Before, the steps after it could still run.
- The log: when the KB7 doesn't answer a lighting command in time, the log now
  also shows the last 40 things Commander did with the keyboard before that, at
  most once each time the keyboard connects.
- The log: when a Windows, Ctrl, Alt, or Shift key stays down unusually long, the
  log now says whether the last press came from the KB7, another keyboard, or
  a program, and what Commander did with the KB7 just before. It also says when
  Commander may have missed keys while a program run as administrator was in front.
  It never mentions any other key.
- After an update from v0.2.0-beta.3 or older, your plugins are off. Turn
  each one on again in Settings: Commander asks once whether you trust it.
  The earlier approval was in the configuration folder, where other programs
  and people could have changed it.
- KB7: on the Lighting tab, "Keep the KB7's brightness" is now "Use the
  brightness set on the KB7", with a "?" that explains it. It does the same as
  before.
- KB7: in the list of layers in the Advanced view of Lighting, small arrows on
  the selected layer take the place of Up and Down. The names of the layers no
  longer break into letters when the list is narrow.
- KB7: the choice at the top of Lighting now reads "Commander running" and
  "Commander closed" instead of "In use" and "When Commander is not running".
- DisplayPad: the game profiles are now above the tabs and stay there on every
  tab, with a dot on the active one, as on the KB7's page.
- The bar for unsaved changes now names the tabs with changes on every device's
  page, such as "Buttons". On a game profile's page, it names the game profile.
- DisplayPad: on the Screen tab, Zoom of the lock screen picture now shows its
  percentage, and Reset picture only shows when there's something to reset.
- Every device's page now says in the same way that the device isn't connected or
  that another program controls it: in a card under the tabs, with the same icon that
  the sidebar shows. The KB7's page didn't say before that the KB7 isn't connected.
- KB7 and DisplayPad: the Mixer tab, the screen timeout, and the lock screen
  picture now say that they apply to all game profiles.
- When you delete a game profile with "Also delete its files" selected, all
  its files now go to `backup/changed`, and Commander says so.
- KB7: the Profile tab is gone. Duplicate and Delete are on the game profile's
  own page. After you add a profile with +, the tab you were on stays open.
- G703: the choice at the top of Lighting now reads "Mouse in use" and "Mouse
  idle" instead of "In use" and "While lying still". The text under Idle times
  uses the same names.
- When you copy or move a button to another game profile and its icon, picture, or
  font is outside the configuration folder, Commander now says right away that it
  can't. Before, only Save did.
- Motherboard: a part that Commander hasn't set now has a "?" that says why it can go
  dark and what to do.
- The project site has a new design and a shorter front page. What works on each device,
  and how to help add one, now have their own pages. The front page has a keyboard you
  can type on, with lighting layers to turn on and off.
- The pictures on the project site show the window as it is now. New are the pictures of
  setting up a button and of the motherboard's lighting, and a drawing that shows where
  the lights of the X570 AORUS MASTER are.
- The project site counts a visit only after you say yes. It doesn't ask when your browser
  asks sites not to track you.

### Fixed
- Motherboard: when RGB Fusion takes control while you use the keyboard, focus now
  moves to the Lighting tab if the control you were using becomes unavailable.
- Sidebar: in a Windows contrast theme, the dots that show whether a device works are now
  visible.
- When you rename a game profile while the KB7 or the DisplayPad is turned off, the
  buttons on that device that switch to the game profile now keep working. Before, they
  kept the old name and did nothing once you turned the device on again.
- When a check for updates fails, Commander now tells you to check your internet
  connection or to try again later. Before, it could show a technical message.
- Turning off Mountain's Base Camp service or Logitech's LampArray service now keeps
  it from starting with Windows even when it doesn't stop right away. Before, it ran
  again after a restart.
- Commander could send one last lighting update while a lock key was held, which could make the KB7 stop responding.
- Motherboard: the part called PCIe slots is now called PCIe lights, because the
  slots themselves don't light up. The colors you set for it stay.
- You can now restore a deleted former default game profile that had no name.
- KB7, G703, and motherboard: the cards on the Lighting tab now fit the space
  beside the sidebar. Before, with a wide sidebar, a heading could run over the
  text under it, and a card could scroll sideways.
- KB7 and motherboard: in the list on the Lighting tab, a line that is too long,
  such as the names of your status lights, now shows in full when you point to
  it.
- KB7: in the list of layers in the Advanced view of Lighting, the keyboard
  focus stays on the same arrow when a layer reaches the top or the bottom.
  Before, it went to the other arrow, so pressing Enter once more moved the
  layer back. The same goes for the steps of a button.
- Motherboard: when RGB Fusion keeps Commander from saving and then closes, you
  can use the page again right away. Before, its controls could stay off.
- The window no longer closes when plugins offer very long lists of values and
  actions. If all lists together are too long for the window, it leaves out the
  longest ones. The log says which, and the buttons keep working.
- What you change while Commander saves is now kept, also while it moves or
  copies a button, or makes or restores a game profile. Deleting a game profile
  that's on the KB7 no longer drops your other unsaved changes.
- When you select another page or game profile while Commander finishes a save, it
  now goes to the one you selected last. Before, it could go to an earlier one, or
  duplicate the wrong game profile.
- Buttons: when you drag a button while an earlier one is still on its way to
  another game profile, the button you drag is now the one that moves.
- Buttons: when you and a change outside Commander both moved the same button, it no
  longer shows up twice. Commander now says that the profile was changed.
- DisplayPad: a change of the brightness no longer undoes a new lock screen
  picture, and the other way around. When Commander can't show the lock screen
  picture, the Screen tab now says why.
- When Commander can't restore a deleted game profile, the page now says why.
- When a new game profile can't be saved because another one just took its place on
  the KB7, you can now select Save again, and it gets a free place.
- When Commander stops responding while it saves, duplicates, restores, or deletes
  something, the window now says so and the button works again. Before, the button
  could keep saying "Saving" or "Duplicating".
- Updating from v0.2.0-beta.3 or older: your default profile, DisplayPad buttons, new
  names, and deleted game profiles now stay as they are. Commander doesn't change files
  outside the configuration folder while it does this.
- A new or duplicated game profile no longer becomes the default profile by itself,
  which could happen if your settings named a default profile that was gone.
- KB7: when another game profile takes the place of the one you're changing,
  Commander now asks before it saves, and names the two game profiles. Before, your
  changes could end up in the other one without a word, or Commander said that the
  profile was changed outside Commander.
- Buttons: when Commander can't read a game profile, it now says which one.
- Buttons: when the icon or picture of a button can't be used, Commander now says why
  in plain words. Before, it showed a technical message.
- Buttons: the frame of the selected button now goes around the button. Before, it
  covered the edge of the button's picture.
- When Commander can't save because another program keeps the file open, Windows
  protects the file, or the drive is full, it now says so in plain words. Before, it
  showed a technical message.
- Motherboard: Color cycle and Breathing now work after the PC has been without power,
  without starting RGB Fusion first. Commander may clear the board's lighting first, so
  parts you never set go dark until you set them.
- Motherboard: when a save fails, the page now says why. Before, it could say that the
  reason is unknown.
- When an update can't be installed, Commander now says why in plain words. Before, it
  showed a technical message.
- KB7: when Commander is interrupted while sending a picture, the message now says so
  in plain words. Before, it showed technical terms.
- G703: the page now shows right away that the mouse isn't connected anymore. When
  you go to another tab, recording a key stops.
- G703: when the mouse disconnects while you have unsaved changes, the page now says
  so and keeps your changes. Before, Save said it first, and your changes were lost.
- Settings: when you change two settings right after each other, both now stay
  as you set them.
- Commander now says so when it can't open the help page or its page on GitHub,
  can't check for new plugins, or can't send saved changes to your devices yet.
- Buttons, Record keys: when a question or a message opens while you record
  keys, the keys you press now go to it instead of into the recording.
- With the keyboard: while you have unsaved changes, a control you go to with Tab
  no longer hides behind the bar with Save and Discard. The page scrolls it into
  view.
- With the keyboard: you can now go to every "?" with Tab, and it then shows its
  explanation. That includes the ones on a game profile's page, beside "Use the
  brightness set on the KB7", and in the notice about a device maker's service. Esc
  closes the explanation.
- With the keyboard and a screen reader: after you delete or restore a game profile,
  make one the default, or rename a device, the focus stays on the page. The Mixer tab
  no longer makes its rows anew every second, so a screen reader keeps its place.
- With the keyboard: after Save, Discard, or Keep editing, the focus goes back
  to where it was. After you add a profile with +, it goes to that profile.
- Plugins: a plugin that you turn off and right back on no longer loses its
  values and actions.
- Plugins: when Commander can't read the files of a plugin you turn on, it now says
  so. Before, it showed a technical message.
- Plugins: when a plugin that was on is off because Commander needs your permission
  again, Settings now says so. Before, only the log did.
- KB7: when Commander quits right after you chose another profile on the
  keyboard, the lighting that stays is now that profile's.
- KB7: Commander now waits 0.6 seconds after sending the list of programs with
  sound before it sends the lighting. Before, the lighting could follow right
  away, and at a start the keyboard didn't answer the first lighting command in
  time.
- An installed Commander no longer runs as the portable version when your
  settings are in a folder named `config` next to the program. It copies your
  settings for the theme, the sidebar, and the battery icon, your Device to follow
  setting, and the names of your devices and which ones are turned on from
  `config\commander`. For your safety it doesn't copy the rest: check your update and
  log settings, and turn on your plugins again.
- Device test: when a device disconnects, the test now says to plug it back into
  the same USB port. It doesn't find the device on another one.
- The Setup now tells you when it couldn't save your configuration folder, Start
  with Windows, or the update check. Until now, only a log said so.
- A very long name at the top of a page now stays on one line and shows in full when
  you point to it.
- With the keyboard: when the line under the KB7's name is cut, you can now go to it
  with Tab to read all of it.
- Beside the narrowest sidebar, the name Commander no longer runs into the margin.
- In a low window, the bar with Save and Discard no longer covers the button or slider
  you just used. The page moves up a little so you can still see it.
- On the light theme, the empty part of a slider is now light. Before, it was almost
  black, so it looked filled.
- KB7, Lighting: the Length of a wave with three colors is no longer cut off, also
  while the bar with Save and Discard shows.
- KB7, Lighting: the Effect card of a Highlight keys or Status light layer, or of a
  Wave layer on keys you selected, no longer scrolls at the usual size of the window. A "?" now explains that the effect only
  lights the keys you select.
- KB7: when you delete the game profile the keyboard is on, or take it off the KB7,
  the keyboard now switches to the game profile Commander shows. Before, it stayed
  on the profile that was left empty, such as DEFAULT 04.
- KB7: when you delete a game profile or take it off the KB7, its place now gets its
  default lighting back too. Before, it got back only its buttons and name, and kept
  the old lighting. This works for game profiles that were on the KB7 when you last
  saved to it with this version.
- KB7: when a game ends while Commander saves to the KB7, the keyboard now goes back to
  your default profile. Before, it stayed on the game's profile.
- KB7: a profile you choose on the keyboard now stays when you save, also when you
  choose it during the save. Before, the keyboard could go back to another profile.
- When you delete a game profile that you renamed or gave another program, Commander no
  longer switches to another game profile that has its old name or program.
- KB7: when two games run and you save, the keyboard now stays on the game you started
  last. Before, it could switch to the other one.

## [0.3.0-beta.3] - 2026-12-25

### Highlights
- Commander can now also set the lighting of a motherboard, the Gigabyte X570 AORUS MASTER, so you no longer need RGB Fusion for it. Other motherboards don't work with Commander yet.
- Commander now tells you when it doesn't support your device's firmware yet, and suggests checking for a Commander update. Before, it said the device wasn't connected.
- When you record keys for a button and hold a key such as Ctrl, each key you press while holding it is now recorded as its own step. Until now, all those keys were recorded as a single step.
- The buttons on the DisplayPad no longer respond slowly while a plugin keeps updating what they show.
- The device test, a separate program that helps add new devices to Commander, can now show colors on some devices and ask you what you see.

### Added
- Support for the Gigabyte X570 AORUS MASTER motherboard, so you can use
  Commander instead of RGB Fusion for its lighting. Its page has the Lighting
  tab: the fans and strips on its headers, the I/O cover and the PCIe slots
  can each have One color, Color cycle, Breathing or Off. You can set the
  brightness, and the speed of Color cycle and Breathing. Commander sends
  nothing until you save. The motherboard forgets its colors when the power
  goes off, so Commander sends your settings again at every start, after sleep
  and when RGB Fusion closes.
  While RGB Fusion's window is open, Commander leaves the lighting to it.
  Other motherboards don't show in Commander yet.
- Motherboard: while RGB Fusion keeps running after you closed its window, the
  page says so, with a button to stop it and keep it from starting with Windows.
- A device that is connected but has firmware Commander doesn't support yet no
  longer shows as not connected: a warning triangle in the sidebar and a notice
  on the device's page say what is the case and what to do, for the KB7 also a
  Windows notification. Nothing is written to such a device.

### Changed
- Device test: after reading your devices, it can now change the colors of
  some of them, one part at a time, and ask what you see. It does this for
  lighting controllers of Gigabyte and ASRock motherboards, NZXT and Lian Li
  controllers, the Razer Basilisk V3 and the Razer BlackWidow V4. It never
  sends a command that saves colors on a device, or one that changes a fan or
  a pump. Most of the color commands come from OpenRGB and OpenRazer, and we
  haven't tried them on a real device ourselves yet.
- Device test: a wireless Logitech mouse is shown by its own name once the
  test has read it. Before, it was called "USB Receiver".

### Fixed
- G703: another Logitech mouse on the same receiver no longer shows as a
  connected G703 in the sidebar.
- Sidebar: a long device name without spaces stays inside the explanation
  beside it.
- Changing the configuration folder: a folder with only the settings of a
  device, such as the brightness of the DisplayPad, now counts as a folder
  with Commander settings, so you can go back to it.
- DisplayPad: the line that your changes go to the DisplayPad when it is
  connected goes away once it is.
- DisplayPad: the buttons no longer react late while a plugin often changes
  the values they show.
- Settings, Plugins: when you switch a plugin on after its files were
  replaced, Commander asks right away whether to switch it on, and says that
  the files changed. Before, it asked only when you switched the plugin on a
  second time.
- Buttons, Record keys: every key you press while you hold another key, such as
  Ctrl, is now recorded. Ctrl held down for D, D and W gives three steps:
  Ctrl+D, Ctrl+D and Ctrl+W. Before, they became one step, Ctrl+D+W.
- Buttons, Record keys: Shift with a numpad key is now recorded as one step.
  A pause is now recorded too when you still hold a key of the step before it.
- KB7, Lighting: the picture of the keyboard shows the lights of the top bar in
  their real places. Before, Previous Track and Next Track stood above the
  arrow keys. Wave and Ripple follow the real places too.

### Removed
- The write test, `commander-writetest.exe`. Its steps for the Elgato Stream
  Deck XL are now part of the device test, `commander-devicetest.exe`.

## [0.3.0-beta.2] - 2026-12-24

### Highlights
- Commander now finds a KB7 with newer firmware. Before, it kept waiting for the keyboard.
- On the Buttons tab, the name of a step no longer runs under its Up button.

### Fixed
- Buttons: the name of a selected step no longer runs under its Up button. It
  continues on a second line where there is no room for it.
- KB7: Commander finds a KB7 with newer firmware (release 0141) too. It kept
  waiting for the keyboard, because the newer firmware describes the keyboard
  to Windows slightly differently.

## [0.3.0-beta.1] - 2026-12-24

### Highlights
- The whole window has a new look, and the Buttons and Lighting tabs are redesigned.
- Each game profile has the same name on every device, and you choose which one is active when no game runs.
- You can take a game profile off the KB7 and put it back later. Its settings are kept.
- The configuration folder now has subfolders, such as profiles, devices, and media. The first time this version starts, Commander copies your files to the backup subfolder and then sorts them.
- If two game profiles shared a KB7 profile, only the first one stays on the KB7 after your first save. To bring the other one back, select "Put on the KB7" on its page.

### Added
- Settings, Logging and files: the configuration folder and the log each
  have a Change button. A new configuration folder gets a copy of the
  current settings, or Commander uses the settings already in it; Commander
  then restarts, opens its window again and leaves the old folder as it is.
  The old Commander ends only once the new one runs; when the new one does
  not start, the old one puts the old folder back and goes on with it.
  A portable Commander keeps its folder, and Settings says "Portable:
  Commander keeps its settings in this folder." The logs move to the new folder
  without a restart; the old logs stay where they are. A log folder that is
  gone at the start is replaced by the usual one until it is back.
- When Restore Commander settings or Keep the KB7 as it is fails, the error
  opens in the same dialog as a failed save, with Try again and Close,
  instead of a red line in the bar.
- The KB7's page says on every tab what the warning triangle in the
  sidebar says: that the KB7 isn't responding, its error, or the program
  Commander waits for, with what to do written out.
- The dialog "Could not save to the KB7" says what to try: close the menu
  on the KB7's screen, and if that does not help, unplug the KB7 and plug
  it back in.
- Buttons: the name of a step, and its choice in the menu of Add step,
  says on hover what the step does.
- Settings, Devices: the KB7 has a switch, first in the list. Switched off,
  Commander stops using the keyboard and does not look for it, and the KB7
  is not in the sidebar, on the game profile pages, among the places a
  button can be moved to, in "Follow the profile of" or in the system tray.
  Switching off asks first, and is refused while Commander saves to the
  KB7. Its files are kept. Switched on again, Commander reads the keyboard
  anew and keeps nothing of what it knew before.
- Commander without a KB7: a KB7 that was never connected and has no files
  in the configuration folder shows nowhere in the window or the system tray. It
  appears once it is connected.
- The sidebar says so when no device is switched on, or when none has been
  found yet.
- Settings, General: "Show device status as text in the sidebar", off by
  default. Switched on, a device's row shows a short muted word after its
  name for a ring or a triangle, from one list for every device: not
  responding, error, waiting, not connected, not in use, starting, stopped.
  A green dot has no word. The word follows the state as the mark does,
  gives way to the name when the sidebar is narrow, and is not read out a
  second time by a screen reader.
- Desktop can be renamed: its page has the Name card of every game
  profile, and shows the DisplayPad's row ("own buttons"). Renamed, Desktop
  is still what shows when no game runs, and the texts on the other pages
  that speak of Desktop use its new name.
- A game profile has a short name, under its name on its page, for devices
  with a small screen. The KB7 shows the short name, or else the name made
  to fit. A short name the keyboard cannot keep is refused at the field.
- The default profile: any game profile on the KB7 can be made the default
  profile with "Make this the default profile" on its page, after a question.
  The default profile is what shows when no game runs and when a game's
  program ends, and its DisplayPad buttons show for a game profile without
  its own. It cannot be deleted, and it has no program: making a game
  profile the default profile removes its program. The default profile of before,
  Desktop at first, becomes an ordinary game profile that can be deleted or
  given a program. The choice is kept in `profiles/settings.toml`; a folder
  without it keeps Desktop as the default profile.
- Settings, Files: Log detail, Normal or Detailed. Detailed also writes to
  the log what was saved and what was sent to each device: the fields a
  save from the window changed, each file written to the configuration
  folder, each write to the KB7, the DisplayPad and the mouse with how long
  it took and whether it was answered, why the active game profile changed,
  and retries and timeouts. It writes no raw USB data and no names,
  pictures or programs. Normal writes what it always wrote.
- Settings, Files: Maximum log size, 2 to 128 MB for all logs together
  (4 MB by default). When the logs reach it, Commander deletes the oldest
  part; lowering it cleans up at once. "No limit" deletes nothing. Under
  them the window says how much the logs use.
- New has "Load a kept game profile": the game profiles deleted with their
  files kept, by name. Choosing one puts it back with its KB7 and
  DisplayPad settings and opens its page; on the KB7 it gets its old
  profile when that is free, else another free one, else it is not on the
  KB7.
- A game profile's page says for the KB7 whether the game profile is on it
  ("KB7 · own profile") or not ("KB7 · Desktop's profile", with the default
  profile's name), and how many of its places are in use ("3 of 5 profiles
  in use"). "Take off the KB7" asks first and keeps the game profile's KB7
  settings; "Put on the KB7" brings them back on a free place that
  Commander picks. With all five places in use the row says so and what to
  do: take another game profile off the KB7 first. Both are saved with
  Save, as any change of the page. The default profile is always on the
  KB7. The KB7's page shows the same count under its profiles.
- Buttons, KB7 and DisplayPad: the step "Start a program" has Browse beside
  its Program field, and the step "Open" has Browse file and Browse folder
  beside its field. Each opens a Windows dialog and puts the full path of
  the program, file or folder chosen in the field, as typing it would;
  Cancel changes nothing. While the dialog is open the button reads
  Choosing, and no other dialog opens.
- The DisplayPad: every tab of its page says when the Base Camp service
  runs, a Windows service of Mountain Base Camp that also talks to the
  DisplayPad, and offers to switch it off after Windows' permission prompt:
  it stops and no longer starts with Windows. In the same place it can be
  switched back on. Commander never switches a service by itself. The
  notice names the service as `services.msc` shows it, `BaseCampService`.
- The notices about a Windows service, on the G703's Lighting tab and on
  the DisplayPad's page, have a "?" button that opens the service's section
  of the new page [`docs/vendor-services.md`](docs/vendor-services.md) in
  the browser: what the service is, what the buttons do, how to do the
  same by hand, and questions and answers.
- Help, in the sidebar after Updates and in the system tray menu after Open log:
  opens the page on GitHub for a new issue in the browser.
- The project site can count visits with a self-hosted Umami, switched on
  by the repository variables `UMAMI_SCRIPT_URL` and `UMAMI_WEBSITE_ID`
  (and `UMAMI_HOST_URL` when visits go elsewhere). It counts only on
  commander.work, without the query string or the part after `#`, and not
  when the browser asks not to be tracked. The footer then says so. Without
  the variables the site is as before.
- The KB7 can be given its own name, as the G703 and the DisplayPad can:
  Rename beside the heading of its page, with the same field, buttons and
  limit of 32 characters. The name shows as the page's heading and in the
  sidebar, and "Use the product name" goes back to "KB7".
- After you fix a configuration file that Commander could not read, the KB7's
  error goes away by itself within a few seconds. Reload configuration stays in
  the system tray menu for the other cases, such as a missing picture put back.

### Changed
- The configuration folder has clear subfolders: `profiles/` for the game
  profiles, `devices/` with one folder per device, `media/` for pictures,
  symbols, backgrounds and fonts, and `backup/changed/` and `backup/deleted/`
  for earlier versions of files and deleted game profiles. `settings.toml` in
  the folder itself names the default profile. Commander converts an existing
  folder the first time it starts on it, and so do `kb7screen run` and the
  other `kb7screen` commands that use the folder. Before that it copies every
  file it moves to `backup/changed/before-conversion/`. Files it does not know
  stay where they are, and paths in the old form (`symbols/power.png`) keep
  working. The README says how to go back to an earlier version
  (`screen/README.md`, "A folder of an earlier version").
- The Defaults tab is now called Advanced. The DisplayPad has an Advanced tab
  too, and on the G703 and the DisplayPad it shows the vendor's Windows
  service with the button to switch it. On the other tabs the notice about
  that service shows only while the service runs.
- The G703's Pointer tab is now called Sensitivity.
- The red text of buttons such as "Delete" is slightly darker in the light
  theme, so it is easier to read.
- The box that says Commander is already running for another configuration
  folder reads "Commander is already running for another configuration folder.
  Only one Commander can run at a time." as one paragraph.
- Where the window shows an error and Commander gave no reason, it says
  "Commander did not say why." after the lead, as it does for a save, in
  place of the loose words "no answer".
- Every text names the KB7, the G703 and the DisplayPad by the name they
  have now, by one rule: the product's name keeps "the" ("The KB7 isn't
  responding.", "the KB7's screen"), and a name the user gave stands as it
  was typed, without "the" and without a capital added ("My board isn't
  responding.", "keys not connected"). This holds in every text of the
  window, including the status, the progress of a save, errors and the
  names read by a screen reader, in the notifications, the tooltip of
  Commander's icon, the system tray menu's "Save to ..." and the battery
  tooltips. A rename shows in the next text without a restart, and in the
  tooltips at once. A game profile's rows name each device by its name.
  The switches in Settings, Devices, the line under a switched-off device
  and the battery choice show the name too, as the sidebar does: a long
  name is cut with "…" and shown in full on hover. The line under a
  switch that is on still names the product.
- Defaults tab: the link "Save the KB7 as it is now as its default
  settings" is now "Save as default settings". The question it asks still
  names the KB7.
- The notices about a device's Windows service end their hover text with
  "Select the ? to read more." in place of "Click to read more."
- The question before an update ("Update Commander from ... to ...?") asks
  with the buttons Update and Cancel, and Cancel is the default.
- Texts: "A wave needs at least 2 colors." in place of "A wave needs two
  colors or more.", and the G703's note after a save ends "on any PC" in
  place of "also on another PC".
- A save that does not reach the KB7 because it isn't responding says
  "Saved. It goes to the KB7 when you unplug the KB7 and plug it back in." on the screen
  page, and "Your changes are kept in Commander and go to the KB7 when it
  responds again." in the dialog.
- The system tray message "Check for updates was not changed" and the Setup's
  checkbox read "Check for updates automatically", as the system tray menu and
  Settings do.
- The system tray menu item that switches the daily update check reads "Check for
  updates automatically", as in Settings. The notifications read "Could not
  check for updates" and "Could not install the update" in place of "Update
  check failed" and "Update not installed".
- Texts, one name for one thing: the sidebar says "No devices connected
  yet" in place of "No devices found yet"; the KB7's profile chips say "on
  the KB7" in place of "on the keyboard"; the G703's "Set in other
  software" is "Set outside Commander", "Lighting of its own" is "Separate
  lighting", and with G HUB running it says "Close G HUB to use the G703
  here".
- Texts: the notes "The KB7 is on factory settings", "The KB7 stays as it
  is", "Commander uses the new steps now" and "Commander shows the new
  lighting now" end with a full stop. The Settings tab "Logging & Files" is
  "Logging and files". The DisplayPad's Screen tab says "12 screens" in
  place of "twelve screens", and the G703's note after a save says "another
  PC" in place of "another computer".
- A failed save to the KB7 says the KB7 "isn't responding" where it said
  "did not answer".
- The status line and the system tray tooltip read "KB7 not responding" and "KB7 error";
  the sidebar's popover keeps the advice for a KB7 that does not respond and
  the message for a failed KB7. The notification of a failed KB7 is titled
  "KB7 error" and reads the message, then "Fix the configuration, then choose
  Reload configuration." The window says
  "Commander not responding", and a factory reset that the KB7 does not
  answer to says "The factory reset was sent, but the KB7 isn't responding."
- Errors read as two sentences, the lead and then the reason, in the window,
  the system tray and Settings: "Could not save. The reason is in the log." and
  "Could not start. The reason is in the log." in place of the same words
  after a colon.
- Where Commander knows why something failed, it says so after the lead in
  place of "The reason is in the log."; any other cause keeps that sentence,
  and the raw error still goes to the log. Switching a device on or off in
  Settings and renaming a device say "Commander can't save its settings." or
  "Commander can't read its settings."
- The G703 says why a save or a restore of the default settings failed:
  "Commander can't store the G703's default settings. Nothing has been
  changed.", "The G703 did not accept the changes. Nothing has been
  changed.", "Commander can't read the G703's saved default settings.", or,
  when the changes did reach it, "The changes are saved on the G703, but the
  G703 isn't using them." A G703 whose receiver is pulled out while Commander
  reads or writes it counts as not connected.
- When the pictures cannot be sent to the DisplayPad, Commander says "The
  DisplayPad isn't responding." after "Could not send the pictures to the
  DisplayPad."
- A plugin that could not start says why in Settings: "Could not start. The
  plugin's program file is missing.", "Could not start. Commander can't read
  the plugin's plugin.toml file.", "Could not start. Windows won't let
  Commander run the plugin's program.", "Could not start. The plugin's
  program quit before it finished starting.", "Could not start. The plugin
  is made for another version of Commander." or "Could not start. The
  plugin's program sent a message Commander can't read."
- Texts in plainer English: "can't" in place of "cannot", "Select keys on the
  picture", "Commander doesn't keep comments, so it copied your original file to
  [path] first.", "G703 battery: unknown", "Delete [name]? It's removed from
  Commander and from every device.", "Commander is already running for this
  configuration folder.", "update available" in the sidebar's foot, "When
  pressed" and "Hold while pressed" in place of tapped and touched, and the
  factory reset's confirm button reads "Factory reset the KB7", as the button
  that opens it.
- The named on/off color on keys is called "status light" everywhere: "Status
  lights" and "Add status light" on the Lighting tab, the effect "Status light",
  "Flips status light" in the button editor, and the lighting messages,
  README and docs. The configuration keeps its `state` keys.
- The text guide says that "default profile" is the name of the role, the game
  profile that shows when no game runs, and that "Desktop" is the name that
  profile has at first.
- Texts: "Not sent to the KB7 yet. It goes there when the KB7 responds again."
  beside a setting that is not on the device, "If you leave this off, its files
  stay on the disk, and you can load the game profile again from New." under the
  box of the delete question, "Recording. A pause between keys becomes a Wait step.
  It stops when you select Stop or don't press a key for 10 seconds.", and
  "Could not keep the KB7 as it is." with the reason when keeping it fails.
- Settings, Plugins: the question before a plugin is switched on opens as
  a dialog over the window, so the plugin tiles keep their size and place.
- Settings, Devices; KB7 and G703, Defaults; game profile pages: the
  questions before the KB7 is switched off, before default settings are
  restored, before the KB7 is saved as its default settings, before a
  factory reset of the KB7 and before a game profile is made the default
  profile open as a dialog over the window, so nothing on the page moves.
  The factory reset's button in it stays red.
- The sidebar: a device's row shows a mark before its name and no words
  beside it. A green dot: the device works. A ring: it is not in use or not
  connected. A warning triangle, which pulses three times when it appears:
  something needs you, such as a KB7 that is not responding, an error, or
  another program holding the KB7. Point at a ring or a triangle, or move to
  its row with the keyboard, to see what it means. Every name in the sidebar starts at the
  same edge, "+ New" has its plus in front, and no text makes the sidebar
  wider: a name or status that does not fit is cut, and shows whole on
  hover. A KB7 that does not respond is now worded "KB7 not responding" in
  the window, the system tray tooltip and the notification, which also says to
  close the menu on the KB7's screen first.
- The sidebar has a foot under the status: GitHub's mark, which opens
  Commander's page on GitHub in the browser, and Commander's version, with
  "update ready" beside it while an update is on offer. The version is no
  longer beside Updates, where it was cut off. A version that does not fit
  is cut, and shows whole on hover.
- The foot and the Updates row show an update as soon as Commander finds
  it, also when the check ran by itself, without a visit to Updates. Once
  the update is installed they no longer offer it.
- The sidebar: Settings, Updates and Help have an icon before their name,
  in the same column as the marks of the devices: a gear, a download arrow
  and a question mark. While an update is on offer, the arrow has an
  orange dot.
- The sidebar: the game profile that is active has a short bar before its
  name, in place of the word "active" beside it. The word is still there
  for screen readers, and shows when you point at the bar.
- The sidebar's width can be changed: drag its right edge, or move to the
  edge with Tab and use the arrow keys, Home and End. A double click on the
  edge puts the usual width back. The width is kept for the next start. A
  name that does not fit is cut, and shows whole on hover.
- The sidebar: while Base Camp has the DisplayPad, its row shows the warning
  triangle in place of the ring, and its popover says what the DisplayPad's
  page says.
- Settings shows one group at a time, in tabs as on the device pages:
  General, Devices, Game profiles, Plugins, and Logging and files. General
  holds the cards General and Theme and, under them, the card
  "System tray" with the battery setting, now labeled "Battery".
  The window remembers the open tab while it stays open; with every
  device switched off it opens Settings on the Devices tab.
- The notice about a device's vendor service has a small square power
  button in place of the text button, the same size as the "?" beside it.
  The symbol is lit while the service runs. The button's tooltip and name
  are still "Switch the service off" and "Switch the service back on".
- The G703 and the DisplayPad show the same notice about their vendor's
  Windows service: one sentence that names the vendor and the service,
  then the "?" and the switch, in the same place on every page. The G703's
  notice now says "Logitech's LampArray service (Logitech LampArray
  Service) is running." or "... is switched off.", and a switch that worked
  no longer writes a line under the page. Both texts use the name the
  device was given. The buttons always stay beside the text, on
  the right, and only the text wraps, between sentences where it can.
- A switch of a service that failed says why: that the Windows prompt was
  refused, that Base Camp's service isn't responding (with what to do), or
  that the service wasn't switched. Commander's log names the step that
  failed and Windows' error.
- The DisplayPad's page says one thing about the Base Camp service, in one
  place: one short sentence with the "?" and the switch beside it. It says
  that the service runs, that Commander can't use the DisplayPad (in orange), or
  that it is switched off. What that means and what the switch does is on
  the "?", on hover. The separate banner about Base Camp, the line at the
  bottom of the page and the line after a switch that worked are gone; a
  switch that failed says so in the sentence's place. On the G703, what
  the switch does is on the "?" of its notice as well.
- Take off the KB7 saves as soon as its question is answered, as Delete
  does. Before, the question only prepared the change and Save had to
  follow it.
- Headings and notes follow one rule (docs/UI-TEXT.md, Explaining things):
  a heading names what is in the card, a note under a field says what it
  does, and a "?" explains a word on hover. "Switch to this when" is now
  "Linked program" with a note under it, "Turn off screen after" is
  "Screen timeout", "Picture while the PC is locked" is "Lock screen
  picture", "Own picture" is "Custom picture" and the battery's "Its own
  icon" is "Separate icon". The notes under Short name and under a
  DisplayPad game profile without buttons read more plainly.
- A game profile's page says what each device does in plain words: "Uses
  this profile's settings" or "Uses Desktop's settings" for the KB7 (with
  the default profile's name), "Uses this profile's buttons" or "Uses
  Desktop's buttons" for the DisplayPad, and "Not affected" for the G703.
  Before, the rows said "own profile", "own buttons" and "(don't
  switch)". A small "?" behind each row explains it on hover.
- The log says at once when the KB7 stops answering the lighting stream
  (two sets in a row without an answer) and writes the trace of the
  minutes before it; before, only a count followed a minute later. It
  also says when the keyboard answers again. Every pause of the lighting
  for a held lock key is in the trace, and in the detailed log with how
  long the key was held.
- A game profile that is not on the KB7 (before: "(don't switch)") makes
  the KB7 show the default profile while it is active: when its game runs,
  also over a game started before it, and when it is switched to by a
  button. Before, the keyboard stayed where it was. Folders of an earlier
  version keep what they say: a game profile without a KB7 profile is a
  game profile that is not on the KB7.
- A game profile no longer chooses a KB7 slot: the choice with "(don't
  switch)", "Elite (slot 3)" and "New profile (slot 4)" is gone, and a new
  game profile goes on the KB7 by itself when a place is free. A game
  profile put on the KB7 without settings of its own, also one loaded under
  New, starts as a copy of the default profile's instead of an empty
  profile.
- The KB7's page no longer shows the slot number on its profiles, and its
  Profile tab no longer says "Slot 3 of 5" and which game profiles use the
  profile: each profile on the KB7 is one game profile's.
- Deleting a game profile asks in a dialog over the page: "Delete Elite? It
  leaves Commander and every device.", with the box "Also delete its files
  from the disk", never ticked when it opens. Without the box its files are
  kept in `kept/` in the configuration folder, which Commander does not
  load; with it they go to `backup/` as before, now with its DisplayPad
  buttons too. Delete on the KB7's page asks the same and does the same.
- A new game profile on the KB7, and New on the KB7's page, start as a copy
  of the default profile's KB7 settings instead of an empty profile.
- The default profile's page says "This is the default profile. It shows when no
  game runs, and a new game profile starts as a copy of it." in place of
  "Shown when no game runs.", and the texts that spoke of Desktop as the
  fallback name the default profile.
- The logs no longer rotate at a fixed 1 MB each: they share the Maximum
  log size. At the default of 4 MB they keep what they kept before, a file
  of 1 MB and one older file each.
- One name for a profile: the KB7 shows the game profile's name, so a
  rename on its page is a rename on the keyboard (saved to the KB7 with
  Apply). The KB7's Profile tab no longer has "Name on the KB7", and the
  KB7's page shows the game profiles' names.
- The KB7's settings are kept per game profile, in `devices/kb7/profiles/`.
  The first save from the window rewrites a folder of an earlier version: the
  old layouts go to `backup/changed/`, and a layout that no game profile used
  becomes a game profile of its own. When the name in a layout file differs
  from the game profile's name, it becomes the short name of the game profile
  that keeps the KB7 profile. When a layout file has no name, its KB7 profile
  gets the game profile's name. KB7 profiles that Commander doesn't use keep
  theirs.
- When game profiles shared a KB7 profile, that first save lets the first one
  in the sidebar keep it. The others leave the KB7, even when a KB7 profile is
  free, and the KB7 shows the default profile while one of them is active.
  Each keeps its own copy of the buttons and lighting, and "Put on the KB7" on
  its page brings them back. That uses the lowest KB7 profile that no game
  profile is on, and replaces what the keyboard holds there.
- Two game profiles can no longer be on the same KB7 profile.
- Duplicate and New on the KB7's page make a game profile without a
  program, switched to by hand; Delete there deletes it.
- A "Switch game profile" step follows a rename of the game profile it
  names.
- The dialog "Working on the KB7" stays until the keyboard is back after a
  save to it. Before, it closed when the save ended and the KB7 showed as
  not connected for a moment.
- With the window open, Windows no longer shows a notification for every
  save to the KB7 or reload that worked. The window shows the work itself,
  as it does for the G703 and the DisplayPad. Notifications about something
  that went wrong stay.
- The texts of the window are in American spelling: "Color" where it said
  "Colour".
- The window has a new look, the first step of its redesign. The bar at
  the top is gone: the helmet and the name are at the top of the sidebar
  and the status is at its foot. Headings are in ordinary letters, every
  group of options is one card, and wide windows no longer stretch the
  cards or the picture of the keyboard. The cut-corner button is for the
  actions that commit, such as Save and Discard; helpers such as Rename,
  Browse and Record keys are small buttons, and Delete, Remove and Remove
  lighting are small red texts at the edge. No text and no option changed
  or moved.
- KB7, Lighting: the tab is rebuilt, the second step of the redesign. The
  picture of the keyboard stays in view with the brightness under it, and
  the options stand beside each other below it: the four parts of the
  lighting with a summary and a switch each, the choices for the part that
  is selected, and only the settings of that choice. A switch above the
  picture chooses between the lighting in use and what the keyboard shows
  when Commander is not running, and Simple view and Advanced are a switch
  in the same row. A long list of key states scrolls inside its card. Every
  option is still there; what is saved did not change.
- KB7, Lighting, Advanced: the third step of the redesign. Advanced is now
  the same page as Simple view, with the same three cards: the layers, top
  first, each with its colors, where it shows and a switch, and Up and
  Down on the selected one; the kinds of layer as tiles, which is also
  where you choose the kind of a layer you add; and the settings of the
  selected layer, with Remove in its head. Colors, Speed, Direction and
  "Where it shows" are the same controls as in Simple view, and the words
  are the same: Color, Colors, Key and Highlight keys. The marks
  Required and Default and the button Use default are gone: empty a number
  to use its default, and Remove and No key leave out an optional color
  or key. A layer that misses a value says "Needs a fix" on its row. What
  is saved did not change.
- KB7 and DisplayPad, Buttons: the tab is rebuilt, the fifth step of the
  redesign. The grid of buttons stays in view with the page choice and the
  count of pictures above it, and under it the selected button's preview
  with Copy to..., Move to... and Delete. The settings stand in cards
  beside the grid on the KB7 and under it on the DisplayPad: the selected
  button, When tapped and Options. Up, Down and Remove show on the step you
  select, and a long list of steps scrolls inside its card. On the
  DisplayPad, Shows now comes before Title. The line about the keys
  Windows keeps for itself shows while Record keys is on. Every option is
  still there; what is saved did not change.
- G703, Lighting and Buttons: the tabs are rebuilt, the fourth step of the
  redesign. A drawing of the mouse stays in view with a summary beside
  each lamp or button; click a lamp, a button or its summary to choose it.
  On Lighting, "In use" and "While lying still" are a switch above the
  drawing, and the cards under it show the effect as tiles, the settings
  of that effect, and the two idle times under the new heading "Idle
  times". On Buttons, the selected button's choices stand in one card
  under the drawing; Left click and Right click show that they keep their
  function. Rename now stands at the right of the page's head on the G703
  and the DisplayPad. Every option is still there; what is saved did not
  change.
- Settings: the cards use the width of the window, a step of the redesign.
  General and Theme stand beside each other, and so do "Battery in the
  system tray" and "Switching game profiles"; Devices and Plugins
  have their devices and plugins side by side, each in a tile of its own,
  and Files shows the paths
  over the full width. In a narrow window the cards stand under each other
  as before. No text and no option changed or moved.
- KB7 Mixer, Profile, Screen and Defaults, G703 Pointer and Defaults, and
  the DisplayPad's Screen tab: the cards of the redesign, its seventh
  step. Each card holds its own buttons, lines and questions, where they
  stood under it; the Mixer shows System volume and Programs as two cards,
  and the G703's Pointer has a card for each setting. Removing a DPI level
  is a small red text. No text and no option changed or moved.
- The game profile pages and New: the cards of the redesign, the end of
  its seventh step. In "What each device does" each device's name stands
  in a column of its own and the count of the places in use with Put on,
  Take off and Edit at the row's right end; the rows keep one height. The
  KB7's Profile card is as wide as the other cards. Tick boxes line up
  with the labels of their column, and "Show it as" in Settings looks like
  every other label. No text and no option changed or moved.
- The active game profile also shows without the KB7: the DisplayPad
  reports it too, so the sidebar and the status in the sidebar follow the game
  that runs while the KB7 is unplugged, switched off or not there.
- The window opens on the KB7's page when the KB7 is listed, else on the
  first device in the sidebar, else on Settings.
- Settings, "Follow the profile of": its explanation no longer names the
  KB7, and it says so when none of the devices that are switched on has
  profiles of its own.
- The system tray: while the KB7 is switched off or was never seen, the tooltip is
  "Commander" with the batteries, and "Save to the KB7" and "Restore
  Commander settings" are not in the menu.
- KB7: after a save that the keyboard takes in a few seconds without
  sending it anything, such as the lighting of a profile with its own
  color, a game profile or the screen timeout, the window shows "Working
  on the KB7" until the keyboard is back, as it does while saving buttons
  and pictures. Before, the window showed nothing for those seconds and
  the status said "KB7 not connected". The same goes for "Reload
  configuration" in the system tray.
- The project site follows 0.2.0-beta.3: the G703's idle times, the
  Logitech LampArray Service, the battery in Commander's own icon and the
  device switches in Settings. Its G703 known issue is spelled out, as the
  release notes no longer list it.
- The project site is in American English, like the rest of the project,
  and writes the date in its release line month first ("December 4,
  2026").
- The project site shows new pictures of the window, dark and light, at
  the top of the page: the KB7's lighting and buttons, the G703's lighting
  and the DisplayPad's buttons, one at a time with tabs, arrows and a short
  description each. A click opens a picture large, with a close button and
  arrows to the next one.
- The project site and the README say that Commander is an independent
  open-source project, not affiliated with other products or companies
  named Commander.
- The README's legal notice also names Elgato and NZXT and their marks,
  as the project site already did.
- The legal notice on the project site and in the README also names
  Microsoft and Windows, and the games in the examples, Star Citizen and
  Elite Dangerous, with their makers Cloud Imperium and Frontier
  Developments.
- Commander's message boxes no longer show Windows' error text. After what
  failed they say why in a sentence: a file or folder that is missing, one
  Windows won't let Commander open, or one another program is using. Any
  other reason is in the log.
- Buttons and Lighting: a status light is switched on or off, no longer
  "flipped": "Switch status light on or off" in the button editor, and "Press
  the key or keys that switch this status light on or off." on the Lighting
  tab, and "None: only a screen button switches it on or off" under a
  status light without a key.
- KB7, Defaults: after Restore default settings the line reads "The KB7
  has been restored to its default settings.", with "1 note is in the
  log." after it when there are notes, as on the G703's page. For a KB7
  that Commander never changed it reads "Commander never changed the KB7,
  so its current settings are saved as its default settings."
- The Setup's first page, the portable zip's README.txt and the README name
  the installer's box for updates: "The installer has the box "Check for
  updates automatically", ticked."
- Settings: a tab with a setting that could not be saved shows the warning
  triangle after its name, so the failure is seen from the other tabs too.
  Pointing at the triangle shows the error. It goes once the error does.
- The edges of buttons, fields, switches, choices, color boxes and the
  KB7's places and key caps are drawn in the muted text color, so they stand
  out from the page at 3:1 or more in both themes. On hover they take the
  text color, except a selected one, which keeps its accent edge, and a
  disabled one, whose edge does not change.

### Fixed
- After a save that did not go through, on every page with a save bar (the
  KB7's tabs, the G703's tabs, the DisplayPad, game profiles), the page
  scrolls to the first line that says what went wrong, so it no longer sits
  hidden under the save bar. The last line of a page can always scroll clear
  of the bar.
- The keyboard's focus ring on a tab stands around the tab's name and no
  longer cuts its first and last letters.
- Questions before a change, such as the one before a plugin is switched
  on: the button with the focus shows its focus ring also when a mouse
  click opened the question, and a click beside the question closes it as
  Cancel does. In Settings, Plugins, a long plugin name is cut with "…" and
  shown in full on hover.
- Lighting: the Remove button of a status light says "Remove this status
  light" on hover.
- A picture whose file claims a huge size (for example 60000 by 60000 pixels)
  can no longer make Commander run out of memory and stop at every start.
  Every picture a profile names, and the picture of kb7screen background,
  is now checked in the same way as an imported one (at most 4096 by 4096
  pixels and 20 MB) before it is read, and one over the limit is refused
  like a picture that cannot be read.
- Plugins: a plugin that sends endless different ids, hello or log messages can no
  longer fill Commander's memory or log file. A plugin may send 100 `log`
  messages per 10 seconds, ids in its messages are cut at 64 characters, each
  plugin has at most 256 "logged once" problems per run, and a later hello
  forgets the values and signals it no longer offers. Its standard error
  lines are limited the same way, to 100 per 10 seconds.
- Switching a service on now waits until it runs, and Commander sends
  nothing to a service that is starting or stopping, nor for 10 seconds
  after a switch, also one that failed. Before, switching Base Camp's service off right after
  switching it on could leave it running and refusing every control until
  its process was ended. The switch stays blocked in that time.
- The banner about Base Camp no longer shows above the notice about Base
  Camp's service while a switch runs or after it.
- Buttons: a step is never cut off any more. The cards under and beside
  the buttons are as high as what is in them and no card scrolls inside;
  when they are higher than the window, the page scrolls. Before, a high
  step, the choices of Add step or a recording could lie under Options or
  be cut off by a small list that scrolled.
- The save bar is a card like the others, as wide as the page's content,
  instead of a bar across the window that cut through the sidebar's edge.
- The battery in the system tray no longer stays "not known" for up
  to five minutes after a wireless device slept at a read: while the level
  is not known it is read again every 20 seconds, and a level the window
  read is shown there at once. The log says when a level goes away and
  when it is back.
- KB7: a place that a game profile leaves, taken off the KB7 or deleted,
  gets its factory name back (`DEFAULT 01` to `DEFAULT 05`) at the next
  save to the keyboard. Before, the keyboard kept showing the game
  profile's name there. A place Commander never named keeps its name.
- A game profile chosen on the KB7 or by a button's step stays the active
  one when it is renamed. Before, the sidebar and the DisplayPad fell back
  to the default profile after the save while the KB7 stayed on the game
  profile, and the log said that no game profile had the old name.
- KB7: a save that does not reach the keyboard, because it did not answer
  or for another reason, is written again by itself as soon as the KB7
  answers. The first try comes when the KB7 is back; when that fails too,
  the next ones wait at least 1, 5 and then 15 minutes. Commander keeps
  this across a restart (`defaults/owed`) and drops it when it stops using
  the KB7. Until it has worked, the KB7's page shows "Not on the KB7 yet"
  with Try again, and the work dialog of the save says that it failed,
  with Try again and Close, instead of closing as if it had worked. Before,
  only a notification said so, the window showed the game profile as on
  the KB7, and nothing tried again.
- After an update that could not be installed, the Updates card now says why.
  Before, only the notification did.
- After an update, the Updates page says "Commander updated to <version>",
  and Settings, Logging and files says "The log can't be written: <reason>"
  when the log could not be opened. Before, only a notification said so.
- KB7: after a save leaves the KB7 in upload mode, the window now advises
  to unplug the KB7 and plug it back in, and after a save to the KB7 it
  shows the outcome ("Saved to the KB7. 3 pictures sent, 9 unchanged.") as
  the system tray does. Before, only the system tray said so.
- While Commander works on a device, the window no longer says Commander
  stopped answering during a long save. If Commander really stops answering,
  the window says so after about 25 seconds and names the device it was
  working on.
- The red answer button in a question, such as "Factory reset the KB7" or
  "Delete", turns red with dark text on hover in the dark theme and light
  text in the light theme. Before, its red text stood on a gray that was
  hard to read.
- In the light theme, red error text is a little darker, as dark as the
  text of the red buttons, so that it is easy to read on the page and on a
  card.
- The small buttons, such as Open folder or Check now, have a border that
  is easy to see in both themes. On hover it turns to the color of the
  text.
- KB7: when a save or the Defaults tab fails because of the keyboard, the
  reason is in plain words: "The KB7 isn't connected.", "The KB7 isn't
  responding." or "More than one KB7 is connected. Unplug all but one."
  Before, it was a technical error such as "Device: KB7 not found.". The
  dialog of a failed save no longer says the KB7 isn't responding when it
  isn't connected, and gives no advice about the KB7's screen then.
- KB7: after a picture upload was interrupted, the advice to unplug the
  KB7 and plug it back in is given once, under the error, instead of
  twice.
- G703: while the mouse charges, the line under the heading of its page
  says so, "battery 95%, charging", as the tooltips do. Before, the battery
  was left out of the line while it charged.
- The place of Commander's icon is called the system tray everywhere: in
  the window, where the card in Settings is now "System tray", in the
  Setup and in the documentation.
- A name that doesn't fit its list is cut with "…" and shown in full on
  hover.

### Security
- Updates: Commander downloads an update only from the project's own
  release download address and follows a redirect only on https, to
  GitHub's hosts and at most three times. For any other address Commander
  does not download the update and says that its download link does not
  lead to Commander's releases on GitHub.
- Commander serves only a window it started itself on its pipe. Another
  program, also one of the same user, is cut off at once, so it can call
  nothing and cannot keep the window from connecting; the log names the
  program's file, at most once a minute.
- The pipe's name gets a random part at each start, which Commander hands
  only to the window it starts. Another account on the computer can no
  longer take the name first and so keep the window from opening.
- The log no longer holds the Windows user's profile folder, which often
  has the user's real name in it. Where a path starts with it, the log
  shows `%USERPROFILE%` in its place.
- Plugins: the yes to a plugin is kept with Commander's own settings,
  sealed for the Windows user and tied to the plugin's files. A yes in a
  configuration folder copied from someone else no longer counts, and a
  plugin whose files changed is off until you switch it on again, and its
  status in Settings says so: "Off. The plugin's files changed since you
  switched it on. Switch it on again if you trust the new files." When
  you update, plugins you switched on before stay on, except in a portable
  Commander in which you never changed any other setting: switch them on
  again there.
  A portable Commander made by an older version and copied whole from someone
  else still brings their yes along, once.

## [0.2.0-beta.3] - 2026-12-05

### Highlights
- G703: set after how many minutes of lying still the lighting dims and switches off.
- G703: Commander names the Logitech service that can leave the lighting off, and can switch it off and back on.
- Battery in the notification area: Commander's icon turns into the battery, or pick an icon of its own.
- Settings: the G703 has a switch of its own under Devices.
- A release is smaller: eight files instead of fourteen.

### Added
- The G703: its Lighting tab sets after how long of lying still the mouse
  dims its lighting and after how long more it switches the lighting off:
  1, 2, 5 or 10 minutes each. The mouse keeps both times itself, and they
  are saved with the lighting.
- The G703: its Lighting tab says when the Logitech LampArray Service runs,
  a Windows service of G HUB that can leave the mouse's lighting off, and
  offers to switch it off after Windows' permission prompt. In the same
  place it can be switched back on. Commander never switches a service by
  itself.
- Settings, Devices: the G703 has a switch next to the DisplayPad's. Switched
  off, Commander does not look for the mouse or read its battery, and it is
  not in the sidebar or the battery choice. Its page has Rename. The KB7
  has no switch yet.

### Changed
- Settings, Battery in the notification area: Commander's own icon now
  turns into the battery, and the helmet comes back with its warning when
  something is wrong. "Show it as" offers the icon of its own next to
  Commander's that 0.2.0-beta.1 showed; Windows puts such a new icon behind
  the arrow of the notification area until it is dragged to the taskbar.
  A battery icon that was on moves into Commander's icon.
- The project site names the guided write test for the Elgato Stream Deck
  XL, apart from the device test that only reads, and lists the Stream Deck
  XL and NZXT Kraken coolers next to Razer and the Gigabyte motherboard
  under what comes next. Its disclaimer names Elgato and NZXT too.
- The G703: the line after a save no longer says that the lighting changes
  when the mouse moves. Since 0.2.0-beta.2 the lighting shows at once.
- A release has eight files, down from fourteen: the license texts are in
  `LICENSES.zip` and the command line for Windows and Linux in
  `kb7screen-cli.zip`. Its notes are short: the highlights, the downloads
  and, folded away, the checksums; the details stay in this file.

## [0.2.0-beta.2] - 2026-12-04

### Highlights
- G703: the logo and the scroll wheel show the right colors straight after a save.
- Device test: pick several devices or all of them; one report file, one issue.
- Device test: also reads an Elgato Stream Deck XL and NZXT Kraken coolers with a screen.
- New: a guided write test for the Elgato Stream Deck XL.

### Added
- The guided write test, `commander-writetest.exe` (Windows), for an Elgato
  Stream Deck XL: after the reads of the device test, six steps that each
  wait for Enter (a key press it only listens for, the brightness at 30 %
  and at 100 %, a picture on the top-left key and one on the bottom-right
  key, the logo again), with a question after each about what the tester
  sees. It sends only a fixed list of commands from Elgato's HID
  documentation, which a test pins, nothing that the device keeps and no
  serial number read; it sends nothing while the Stream Deck software
  runs, and `stop` at any step shows the logo and ends. The steps, what was
  sent and the answers go into `writetest-<date>-<time>.txt` next to the
  program, with the same issue page and folder as the device test. Tested
  against fakes only.

### Changed
- The download buttons on the project site link straight to the Setup, the
  portable zip and the device test of the newest release, pre-releases
  included, with its version, date and a link to its release notes,
  SHA-256 and VirusTotal. The site is published again after every
  successful release, and its buttons fall back to the releases page when
  the release cannot be read.
- The project site describes Commander as one program for several devices:
  the KB7, the G703 and the DisplayPad, what works on each, the device test
  in every release, the safety rules as in the README, the Setup and the
  portable zip, and the wider aim (Razer and motherboard lighting next).
  The disclaimer names every maker.
- The device test reads several devices in one run (numbers with spaces
  between them, or `all`) into one report file,
  `devicetest-<date>-<time>.txt`, and opens one issue page for all of them
  and the folder with the report selected, so the file can be dragged onto
  the page.
- The device test names devices that Windows calls only "HID Device" (or
  its word in another language) from a short table of known ids, such as
  the Turtle Beach KB7, or from the Razer table; a name from Windows still
  wins.
- The device test reads an Elgato Stream Deck XL (five get feature reports:
  firmware versions, key layout, sleep time; as Elgato's HID documentation
  describes them) and an NZXT Kraken Elite V2, Elite 2023 or Kraken 2023
  (firmware, status and screen; as the Linux nzxt-kraken3 driver,
  GPL-2.0-or-later, and liquidctl's protocol notes, GPL-3.0-or-later, facts
  only, describe them). Only reads, each on a list a test pins; never a
  serial number, never the Kraken's start messages or duty writes. Tested
  against fakes only.
- The G703: right after a save or Restore default settings Commander sets
  the mouse's onboard mode to host and straight back, so the mouse loads
  its profile again. It replaces sending the lighting to the lamps after
  a save, which did nothing visible in onboard mode. This is the only
  time Commander sets the mode, and the mouse never stays in host mode;
  until now the mode was never set.

### Fixed
- The G703's logo and scroll wheel show their own lighting right after a
  save and after Restore default settings. Before, they could show each
  other's until the mouse had lain still for about a minute and was
  touched. For an instant after the save they can still show the other
  way round. Measured on the mouse on 2026-12-04; the code itself is
  tested against fakes only.

### Known issues
- G703 lighting: whether the logo and the scroll wheel also show their own
  lighting when the mouse wakes from a long sleep is not checked yet. If
  they show each other's, a minute lying still and a touch puts them
  right.

## [0.2.0-beta.1] - 2026-12-02

### Added
- Plugins: programs in `plugins\<id>\` of the configuration folder that
  Commander starts, without a window, and talks to over their standard
  input and output, one JSON object per line (`docs/PLUGINS.md`). A plugin
  gives values that buttons of the DisplayPad show, with a text, a color
  or a picture; it is told when such a button is pressed; it carries out
  the actions of the new step "Plugin action" (on the KB7 and the
  DisplayPad); and it switches signals that lighting states named
  `<plugin>.<signal>` follow. In the DisplayPad's button editor a button
  "Shows" its Title or a Plugin value (plugin, value and a text with
  `{value}`); until the plugin sends the value it shows `-`, and while the
  plugin is off "<plugin> is off.". The DisplayPad draws a changed value at
  once, at most 4 times a second per key. The KB7 shows no plugin values
  for now: its editor does not offer the choice, a KB7 layout button with
  `plugin`, `plugin_value` or `plugin_text` is refused, and a button moved
  or copied to the KB7 leaves its plugin value behind. Settings
  has a Plugins section with each plugin's switch, status and last log
  line. Every plugin is off until the user switches it on there, and the
  first time Commander asks whether the plugin is trusted. A plugin that
  exits or writes something that is not JSON is started again after 5 s,
  at most 3 times in 5 minutes; switching it off, or Commander ending,
  closes its input and ends it after 2 s at the latest. Commander ships no
  plugins of its own.
- Buttons can be moved and copied. In the grid a button is dragged to
  another place, and on a place that holds a button the two change places.
  Dragged onto a game profile's tab above the grid (on the KB7 its
  profiles), it moves to the first free place of that game profile (on the
  KB7 page 1, then 2, then 3); with Ctrl held it is copied. Copy to... and
  Move to... in the button editor send it to any device and game profile.
  From the KB7 to the DisplayPad the label is left out, with a note that
  says so; title, picture, title placement, size, font and steps go along,
  and a copy uses the same picture and font files. A lighting state goes
  along only to a KB7 profile that has it. A game profile without a free
  place changes nothing and says so. Everything waits for Save like any
  other change; the game profiles a move or copy changed are saved as one,
  and when one of their files cannot be written the ones written before it
  are put back, so a button is never lost or doubled. A DisplayPad game
  profile that showed Desktop's buttons gets its own with the first button
  it receives.
- A button's title can be placed, sized and set in another font, on the
  KB7 and on the DisplayPad alike. The button editor shows the button as
  the device does (for the DisplayPad with the rim of the key) and the
  title is dragged on that preview, or moved with the arrow keys (a pixel
  at a time, ten with Shift). Title size is Small, Medium or Large; Reset
  title position puts it back where a new button has it. The Font list
  offers the fonts built into Commander: Barlow Condensed SemiBold (the
  default), Orbitron, Rajdhani SemiBold and Share Tech Mono, all under the
  SIL Open Font License, whose texts now ship with the release next to
  `OFL-BarlowCondensed.txt`. Choose font copies a `.ttf` or `.otf` file
  into `fonts/` of the configuration folder, as own pictures are copied;
  a file that cannot be drawn with is refused with "Could not use this
  font file." Default font goes back to Barlow Condensed. The layout files
  keep this per button as `title_x` and `title_y` (the title's center as a
  fraction of the picture, 0 to 1), `title_size` and `font`; a title
  placed near an edge is moved in until all of it is in the picture. New
  DisplayPad buttons have the title in the middle; new KB7 buttons, and
  every button saved before, keep it in the band at the bottom, with the
  same pixels as before, so nothing is sent to a device again for it.
- An own picture can show part of itself: on a KB7 button, a DisplayPad
  button and the DisplayPad's lock picture. Under Choose picture (in the
  button editor, and on the DisplayPad's Screen tab for the lock picture)
  a preview with the shape of the space, a DisplayPad key with a line
  where its rim starts, is dragged to choose what shows, or moved with the
  arrow keys; Zoom makes the picture larger, from Fit (all of it, as
  before) to 4 times Fill; Fill covers the space; Reset picture goes back
  to Fit. The picture file is not changed: the layout files keep
  `picture_zoom`, `picture_x` and `picture_y` per button, and
  `displaypad/settings.toml` keeps `lock_picture_zoom`, `lock_picture_x`
  and `lock_picture_y`. Pictures without them draw with the same pixels as
  before, so nothing is sent to a device again for them.
- The Mountain DisplayPad as Commander's third device (Windows only), in
  place of Mountain's Base Camp. Its page has, per game profile, twelve
  buttons in two rows of six, made with the KB7's button editor (title,
  label, color, symbol or picture, steps, Hold while touched, Hold to
  confirm) and kept in `displaypad/<game profile>.toml`. Commander starts
  the DisplayPad, sends the pictures of the active game profile one key at
  a time (all twelve when a game starts or ends, the changed ones after a
  save) and runs a button's steps when its key is pressed. A game profile
  without DisplayPad buttons of its own shows Desktop's while it is active;
  once it has one it shows only its own twelve places. A switch between two
  game profiles that both show Desktop's sends nothing. The game profile
  page says which under "What each device does" ("DisplayPad · Desktop's
  buttons" or "own buttons", and "G703 · (don't switch)"), and the
  DisplayPad page says it under an empty grid. The Screen tab
  sets the brightness and a picture shown over the whole DisplayPad while
  Windows is locked (black without one), kept in
  `displaypad/settings.toml`. While Base Camp runs, Commander leaves the
  DisplayPad alone and says so on the page. Only the commands in
  `docs/DISPLAYPAD.md` are sent, each after the answer to the one before; a
  DisplayPad that does not answer the start is tried again after 5 s.
- A Screen tab on the KB7's page, between Profile and Defaults: "Turn off
  screen after", 1 to 30 minutes, the choice Swarm II offers. It opens with
  the value saved in Commander, else the one the KB7 has. Save keeps it in
  `kb7/settings.toml` in the configuration folder, and Commander writes it
  to the KB7 each time it starts using the KB7 (at start, after a replug,
  after Restore Commander settings), once, right after it reads the KB7's
  own value, and only when that differs. Without the file Commander leaves
  the timeout as the KB7 has it. The KB7's default settings now keep the
  timeout as Commander found it (`defaults/screen.bin`), and Restore default
  settings writes it back; default settings saved before this version have
  none, and restoring them leaves the timeout as it is. Whether the KB7
  keeps the value over a replug or a restart of the PC is not tested.
- The Logitech G703 LIGHTSPEED mouse in the window, as Commander's second
  device (Windows only). On its Buttons tab, Wheel click, Back, Forward and
  the DPI button can each be a mouse button, a key with Ctrl, Shift, Alt or
  Win, a DPI function or nothing; Left click and Right click stay as they
  are. The Pointer tab sets the DPI levels, the default DPI and the report
  rate, and the line under the heading shows the battery. It is all stored
  in the mouse, so it works without Commander, also on another computer.
  Before the first save Commander saves the mouse's default settings, which
  the Defaults tab restores. Every write is read back. Nothing can be
  changed while G HUB runs. The protocol notes are in `docs/G703.md`.
- The G703 is also found on its USB cable. On the cable it has its own USB
  ids and does not answer through its receiver, so Commander looks for the
  cable first and then for the receiver.
- The device test, `commander-devicetest.exe` (Windows): it lists the
  connected devices, reads the one picked, shows the report and saves it
  next to the program, and offers to open the page for a new issue on
  GitHub, where the file is attached. It writes nothing to any device. A
  Logitech device gets only a fixed list of HID++ reads, and a request
  outside that list is refused before it is sent; any other device gets
  nothing sent, only what Windows knows of its HID collections. The report
  holds no serial number and no device path. Not part of a release yet.
- The device test reads Razer keyboards and mice: the 126 keyboards
  (keypads and laptops included) and 118 mice OpenRazer lists get a fixed
  list of reads (firmware, device mode, keyboard layout, polling rate, DPI
  and DPI stages, battery, charging, idle time, low battery threshold,
  brightness), each only where OpenRazer sends it to that model, with its
  interface, transaction id and wait. Anything else is refused before it is
  sent, the serial number by name. A Razer product OpenRazer does not list
  gets nothing sent. Razer publishes no USB protocol; the source is
  OpenRazer (GPL-2.0-or-later). Tested against fakes only.
- The battery of the G703 in the notification area. Commander reads it when
  it starts, every 5 minutes and shortly after Windows reports a device
  change, read only, and not while G HUB runs. Commander's tooltip adds it:
  "· G703 95%" or "· G703 95%, charging". Settings has "Battery in the
  notification area": Off (the default) or the G703, which shows a battery
  icon of its own next to Commander's: green, orange below 30 %, red below
  15 %, blue while charging, gray without a bar while the level is not
  known. Its tooltip gives the level ("G703 battery: 95%"); clicking it does
  what clicking Commander's icon does. The choice is kept in
  `%APPDATA%\Commander\settings.toml`. Tested against fakes only.
- Switching game profiles by hand. Settings has a section "Switching game
  profiles" with "Follow the profile of": None (the default, as before) or
  KB7. With KB7, changing the profile on the KB7 itself switches to the
  game profile that uses it (the one listed first in the sidebar when
  several do), and the other devices follow; the KB7 is sent nothing for
  it. A KB7 profile that no game profile uses changes nothing else. The new
  step "Switch game profile" (`game <name>` in a layout file), on a button
  of any device, switches to the game profile picked in its field "Game
  profile": the KB7 goes to the profile that game profile uses and the
  DisplayPad to its buttons. A switch by hand holds until a game starts or
  ends, or another switch is made; a game that starts later switches as
  always. The setting is kept as `follow` in
  `%APPDATA%\Commander\settings.toml`.
- A game profile page says "DisplayPad · Desktop's buttons (Desktop has
  none yet)" when neither that game profile nor Desktop has DisplayPad
  buttons.
- The G703's lighting. The G703 page has a Lighting tab between Buttons and
  Pointer with the Logo and the Scroll wheel: the effect (Off, One color,
  Color cycle or Breathing), the color (One color and Breathing), the
  speed (Slow to Fast: 20 to 1 seconds a cycle, 10 to 1 seconds a
  breath), the brightness (1 to 100 %) and "Same as the logo" for the
  scroll wheel. Save stores it in the mouse's profile like the buttons, so
  it works without Commander; it shows once the mouse is moved. The
  lighting the mouse shows while it rests is written equal to the normal
  lighting. An effect set in other software that Commander does not know
  shows as "Set in other software" and is kept as it is. The tab notes
  that Windows Dynamic Lighting takes over the lighting while it is on.
  Restore default settings brings the lighting back too. Which LED entry
  of the profile is the logo and which the scroll wheel was measured on
  the mouse, and a breathing written as Commander writes it was seen on
  both lamps; the tab itself is tested against fakes only.
- The G703's lighting while lying still: the Lighting tab has the parts In use and While lying still, with Dimmed (50 % unless chosen otherwise), Lighting of its own or Off, in place of the copy of the normal lighting; and after every save and every Restore default settings Commander sends the lighting in use to the lamps at once, as G HUB does, so it shows on the right lamps without moving the mouse first.
- An installer, `Commander-Setup-<version>.exe` (Inno Setup): per user,
  without administrator rights, in `%LOCALAPPDATA%\Programs\Commander`,
  with a Start menu shortcut and an entry in Windows' apps list. It asks for
  the configuration folder (offering the one in the settings), Start with
  Windows and Check for updates (both ticked on a first install). Its
  uninstaller removes Start with Windows when it names the installed
  program, asks before it deletes the configuration folder and deletes
  Commander's own settings and logs only when asked; deleted folders go to
  the Recycle Bin. An installed Commander updates itself as before and then
  writes the new version to its entry in the apps list.
- A portable zip, `Commander-Portable-<version>.zip`: a folder `config`
  next to `commander.exe` makes Commander portable, unless an argument
  names another folder. It then keeps its settings, logs and the window's
  WebView2 data in `config\commander`, starts without Start with Windows
  and does not save its folder in the settings. Settings shows "Portable:
  Commander keeps its settings and log in this folder." under the folder.
- `commander.exe --setup "<folder>" --start-with-windows on|off
  --check-updates on|off`, which the installer runs: it saves the folder in
  the settings and sets the two choices, without starting Commander.
- Version information in `commander.exe`, `commander-devicetest.exe` (now
  with the helmet icon) and `kb7screen`, which Windows shows in the file's
  properties; release builds carry the tag.
- The device test is part of every release from now on.
- Settings has a Devices section with a switch per device: so far the
  DisplayPad's. A device switched off is not looked for: Commander starts
  no loop for it and opens nothing, and it is nowhere else in the window
  (no sidebar entry, no game profile row, no target for moving or copying
  a button). Its files are kept as they are. Every device is on until it
  is switched off. The switches are kept per PC in the `[devices]` table
  of `%APPDATA%\Commander\settings.toml`, or of the settings in
  `config\commander` of a portable Commander.
- The DisplayPad can be renamed on its page (Rename, the field Name, Use
  the product name). The name shows in the sidebar and as the page's
  heading, and is kept per PC with the switches.

### Changed
- The DisplayPad is the first device module (`internal/modules/displaypad`,
  design in `docs/design/device-modules.md`): one interface per device,
  one list of the modules built in, the same loop as before. The window
  draws it in the sidebar and opens its page from the state.
- The tray icon is larger and has no tile behind the helmet, which was lost
  against a dark taskbar. While the KB7 does not answer and has to be
  unplugged and plugged back in, the antenna of the helmet blinks red. The
  window and the program file keep the icon with the tile.
- Commander notices by itself when the keyboard stops answering commands.
  While the keyboard is in use it reads a button table once a minute, not
  while a lock key is held. When two such reads in a row get no answer, the
  log says between which times the keyboard stopped, and the tray says "KB7
  not answering: unplug it and plug it back in" at that moment, with a
  notification, instead of at the next profile switch. Lighting and buttons
  go on meanwhile, and the tray shows the profile again once a read is
  answered. Why the keyboard stops answering is not known; this only
  reports it.
- The list of programs on the volume mixer page is written after a table
  read, every time, as the other tables are. Whether that write had a part
  in the keyboard not answering is not known.
- The texts of the window, the tray, its notifications and `kb7screen`
  follow one guide, `docs/UI-TEXT.md`: one name for one thing, the words
  common software uses, and errors that start with "Could not". The
  keyboard defaults are now the "default settings", and what Commander puts
  on the KB7 is "your Commander settings". The status lines, the errors of
  saving, reloading and restoring, and the output of `kb7screen` now say
  whether Commander uses the KB7, and the status starts with a capital.
- The tray item "Apply buttons" is now "Save to the KB7", the same word as
  the window's Save.
- "Put Commander profiles back" is now "Restore Commander settings", on the
  Defaults tab, in the notice of a changed keyboard and in the tray menu.
- "Restore keyboard defaults" is now "Restore default settings", and the
  button of a question that changes nothing is "Cancel". The progress lines
  say "Saving buttons", "Saving lighting and names" and "Restoring default
  settings".
- A button dragged to another place, or moved or copied to another game
  profile, is no longer opened in the button editor, which made the page
  jump. The selection stays as it was, and the place the button landed on
  is outlined for a moment (without fading when the system asks for less
  motion).
- The button editor's settings can be folded away with "Hide button
  settings" at the top of the panel and opened again with "Show button
  settings". The choice holds for every button picked and is kept when the
  window is opened again.

### Fixed
- Commander started on a configuration folder without any layout file
  refused with "no *.toml layout files". It now starts with nothing set up,
  so a new, empty folder can be filled from the window. `kb7screen` still
  refuses such a folder.
- The status in the tooltip and the window showed the profile counted from
  0 when its name was not known. It now says "Profile 1" to "Profile 5".
- Errors of saving to the KB7 and of restoring its default settings named
  the profile counted from 0 in the window and the tray notifications
  ("profile 0: ..."). They now count 1 to 5 there; `kb7screen` keeps 0 to
  4, as its `--profile` does.
- The status in the title bar of the window could be selected by dragging
  over it with the mouse. It no longer can.
- The check whether the keyboard still answers commands took the error
  Windows gives for a feature report the keyboard does not take (the
  semaphore timeout) for an answer, so a keyboard that stopped answering
  during play was logged once and never reported. That error now counts as
  no answer.

### Known issues
- G703 lighting: right after a save, and sometimes after the mouse wakes
  from a long sleep, the logo and the scroll wheel can show each other's
  lighting. After about a minute lying still and a touch they show their
  own again.

## [0.1.0-beta.10] - 2026-11-30

Commander shows what it is doing while it works on the keyboard, and holds
the window meanwhile.

### Added
- Progress while Commander works on the keyboard. A save that puts buttons on
  the KB7, "Put Commander profiles back", "Restore keyboard defaults" and
  "Apply buttons" in the tray menu bring up a dialog over the window, with a
  progress bar and a line that says what is being done, such as "Sending
  pictures to the KB7: 7 of 13" or "Restoring keyboard defaults: profile 2 of
  5". The page behind it is dimmed and cannot be used until the work is
  done, so a click made meanwhile is no longer carried out afterward. The
  dialog closes by itself. The title bar of the window and the tooltip of
  the tray icon show the same line. `kb7screen apply` and `kb7screen
  defaults` print the lines as they happen.

### Changed
- "Check now" on the Updates page answers in the window only. It no longer
  shows a Windows notification as well; "Check now" in the tray menu and the
  automatic check still answer with one.

### Known limits
- The limits listed under 0.1.0-beta.9 still stand, except that putting the
  Commander profiles back now shows its progress.
- The dialog was seen on one computer, in the dark theme, on a current
  WebView2 runtime. On an old runtime the page behind may not be dimmed.

## [0.1.0-beta.9] - 2026-11-29

A held Scroll Lock no longer makes the keyboard stop answering, the keyboard
can be given back its defaults or a factory reset without Swarm II, and
Commander notices when other software changed the keyboard. Much of this
release was measured on one keyboard in one evening; see Known limits.

### Fixed
- The keyboard stopped answering commands, and the lighting and the keys
  stalled, when Scroll Lock, Num Lock or Caps Lock was held while Commander
  streamed lighting, for example as a push-to-talk key. Windows repeats the
  lock light report about 31 times a second while such a key is held, and a
  KB7 that gets those during a lighting stream stops answering until it is
  unplugged; Swarm II's own lighting does the same to it. Commander now sends
  no lighting, no mixer page and no profile switch for a game while a lock
  key is held, and the effects stand still meanwhile and go on where they
  stood. It asks Windows for the state of those three keys only and keeps
  nothing.
- A lighting set of which a frame was not acknowledged is finished the way
  Swarm II does it (each frame waited for 300 ms), and the next set follows
  in time. Before, the lighting stood still for 2.5 s after every missed
  acknowledgement.
- Commander no longer writes a table to the keyboard directly after the
  keyboard confirmed a profile switch or asked for a redraw: a table read
  comes in between. A write at that moment left the keyboard deaf for about
  5 s to what followed, and once until it was unplugged (removing a button
  on another profile than the active one).

### Added
- Keyboard defaults: the Defaults tab of the KB7 page has "Restore keyboard
  defaults", which gives the keyboard the buttons, profile names and stored
  lighting it had before using Commander. Commander saves those defaults the
  first time it puts buttons on the KB7. A folder already in use has none;
  there the defaults are the factory layout. Pictures and backgrounds are
  not part of the defaults. The keyboard's own reset is not used.
- After "Restore keyboard defaults" Commander leaves the KB7 alone (no
  profile switching, no lighting, no mixer page), also after a restart. The
  window and the tray say "KB7 on keyboard defaults", or "KB7 not in use by
  Commander" when you chose to keep the keyboard as it is. You can still
  edit and save; it goes on the KB7 when you put your Commander profiles
  back.
- "Put Commander profiles back", on the Defaults tab and in the tray menu
  while Commander is not using the KB7: your buttons, names, lighting and
  every picture go on the KB7 again.
- Commander notices at start that the KB7 no longer has your Commander
  profiles, for example after a reset in Swarm II. A bar in the window and a
  balloon say so, and nothing is written until you choose "Put Commander
  profiles back" or "Keep the keyboard as it is". The notice also comes up
  when restoring the keyboard defaults or putting the Commander profiles
  back did not finish, says which of the two it is, and stays up across a
  restart of Commander until you choose.
- `kb7screen defaults <config>`: restores the keyboard defaults from the
  command line.
- Factory reset: a section at the bottom of the Defaults tab sends the
  keyboard's own reset, which erases everything stored on the KB7, also what
  other software put on it, and cannot be undone. It asks first, and
  afterward Commander leaves the KB7 alone until you put your Commander
  profiles back; the window and the tray then say "KB7 on factory settings".
  It is for a keyboard you hand on: "Restore keyboard defaults" leaves
  pictures and backgrounds on it. From the command line: `kb7screen
  factory-reset <config> --yes`. Tried once from the window on one keyboard;
  what the reset erases beyond the names, buttons and stored lighting is not
  measured.

### Changed
- The rule that the keyboard's own reset is never sent changed on
  2026-11-29: it is now sent when you ask for a factory reset and confirm
  it, and at no other time. "Restore keyboard defaults" still writes its
  tables and never sends it. Firmware updates, the bootloader and Swarm II's
  "recover" function stay out of bounds.
- After `kb7screen defaults`, and while Commander is not using the KB7, only
  `kb7screen apply --full` puts the layouts on the keyboard; `apply` without
  `--full` is refused.
- A save while the notice of a changed keyboard shows sends every picture
  again, because Commander's record of the pictures on the keyboard cannot
  be trusted then.
- Putting buttons on the KB7 no longer goes through every profile. The
  button tables are read without switching (they read the same while another
  profile is active), and the keyboard switches only to a profile that has
  something to write. A save that changes nothing on the keyboard does not
  switch at all, and then leaves the keyboard on the profile it is on.
- Commander tells a save which profile the keyboard is on, so a save that
  only changes that profile sends no switch, and the lighting and the buttons
  come back afterward without a switch too. The keyboard cannot be asked
  which profile is active, only reports changes: Commander keeps every
  profile notification it reads, also while it waits for something else. A
  profile changed on the keyboard in the fraction of a second between
  Commander's last look and the save opening the keyboard is not seen.
- The log counts lighting frames the keyboard did not acknowledge, at most
  one line a minute (before: only the first one after the keyboard was
  opened).
- Commander's window grows in height to fit the page, to the height of the
  screen at most, until you size it by hand. When a page does not fit, a slim
  scroll bar in Commander's colors shows, and the page no longer moves
  sideways when it appears.
- The line beside a device in the sidebar is no longer cut off.

### Known limits
- The fix for a held lock key was tried in short sessions only, not yet in
  hours of play. That it holds when the window in front runs with higher
  rights than Commander is not known: Windows does not tell Commander the
  state of the keys then.
- "Restore keyboard defaults" writes the buttons, names and stored lighting
  back, and all sixteen tables read back equal to the saved ones. On the one
  keyboard it was tried on, the keyboard went on showing the last lighting
  Commander had sent instead of its own stored effect; a factory reset
  brought the effect back. What makes the keyboard play its own effect again
  short of a reset is not known.
- That Commander stays off the keyboard after the computer restarts was not
  tried; after a restart of Commander it was.
- Putting the Commander profiles back sends every picture again and took
  about 50 s for 13 pictures, with no progress shown.
- `kb7screen defaults` and `kb7screen factory-reset` were not tried on a
  keyboard; the same steps were, from the window.

## [0.1.0-beta.8] - 2026-11-23

Commander now has a window ("Open Commander" in the tray menu) where
everything is set up: the buttons, the lighting, game profiles that switch
the KB7 when a game starts, and the profiles. Saving checks the files first and
keeps a backup of any file you wrote by hand. The window needs the WebView2
runtime that Windows 11 has.

### Added
- Commander's window: "Open Commander", first in the tray menu, and
  a left click on the icon open it. It shows the KB7 (profiles on the
  keyboard), the desktop and game profiles,
  Settings (Start with Windows, check for updates, theme, open the folder and
  the log) and Updates (check now, install). It needs the Microsoft Edge
  WebView2 Runtime, which Windows 11 has; without it Commander says so. It
  runs as a separate process (`commander.exe --window`) and keeps its log in
  `%LOCALAPPDATA%\Commander\window.log`.
- `THIRD-PARTY-NOTICES.txt` is published with each release: the licenses of
  the libraries built into the executables.
- Game profiles: a `games/` folder in the configuration folder holds one file
  per game with its program and the KB7 profile to show while it runs, and
  `games/desktop.toml` sets the desktop profile. `switch_when_running` in a
  layout keeps working for programs that have no game file.
- Commander's window: the Lighting tab edits a KB7 profile's lighting in a
  simple view (One color, Wave, Breathing or Off, ripple when a key is
  pressed, Highlight keys, Key states) or an advanced view with the whole
  layer stack, shows it on a live preview drawn by the lighting engine, and
  sets what the keyboard shows when Commander is not running.
- A lighting layer can be switched off with `enabled = false`. Older versions
  of `kb7screen` refuse that key.
- Commander's window can edit and save: the Buttons tab of a KB7 profile edits
  each button's title, look (color, symbol or picture), steps (press keys,
  wait, start a program, open a website, file or folder) and options, and
  Save writes them. A save is checked first (the folder must load, the
  pictures must fit the 15 different pictures the KB7 holds), files are
  written atomically, and a file that holds comments or other formatting is copied to `backup/` first; the
  files Commander saves start with a note that comments are not kept. Picked
  pictures and symbols are copied into `pictures/` and `symbols/`.
- Commander's window: game profiles are edited in the window. Each game page
  has "Switch to this when" (the program, picked from the running programs or
  a file dialog) and "What each device does" (the KB7 profile, or "(don't
  switch)", or a slot that has no profile yet, which gets a new, empty profile
  named after the game when the game is saved); the game profiles are listed in
  the order they were made (`order` in a game file); a new game profile is made with "+ New" in the sidebar, and one can
  be deleted with "Delete" on its page. Saving or deleting a game reloads the configuration. Desktop
  always has a KB7 profile, has no program and cannot be deleted; when no
  `games/desktop.toml` exists it is written (pinning Desktop to the profile it
  has now) the first time a game profile or the Desktop page is saved, a game
  profile is deleted, or a KB7 profile is duplicated or deleted.
- Commander's window: the KB7's Mixer tab shows the system volume and the
  programs with sound, as the keyboard's mixer page does, updated every second
  (nothing is set from the window); without Windows audio it says "The volume
  mixer is not available right now."
- Commander's window: the KB7's Profile tab sets the name shown on the
  keyboard, duplicates the profile into the lowest free slot (named "... copy")
  and deletes it. A profile a game profile uses cannot be deleted ("Desktop
  and Star Citizen use this profile; choose another profile there first."),
  nor the last one ("The last profile cannot be deleted."); a deleted
  profile's layout is moved to `backup/`, so it can be restored. A sixth
  profile is refused ("The KB7 has five profiles and all five are in use.").
- Commander's window: "+" after the profiles on the KB7 page adds an empty
  profile in the lowest free slot.
- Commander's window: one Save for the whole window, in a bar at the bottom
  that shows while anything is unsaved (also Ctrl+S). It saves every tab with
  changes at once, and Commander writes to the keyboard once for all of them.
- Commander's window: the KB7 profiles are listed by slot.
- Commander's window: the top bar and the sidebar show the game profile that
  is active (the game started last, also one that leaves the keyboard alone;
  Desktop when none runs), and "Putting buttons on the KB7…" while Commander
  writes to the keyboard.
- Commander's window: a file of the configuration folder that is changed,
  added or removed outside Commander shows within a few seconds. Unsaved edits
  stay, and the tab says the file was changed.
- Commander's window: "When Commander is not running" can be set for a
  profile without lighting too, and a game profile's refusal ("Choose the
  program that starts it.") is shown at its field.
- The first save moves `switch_when_running` from the layouts into `games/`
  (the program `StarCitizen.exe` becomes the game `StarCitizen`).

### Changed
- When two game programs run, the one started last now decides the profile
  (before: the lowest profile).
- The project site describes Commander's window: its introduction and the
  list of what works today.

### Known limits
- The window refuses more than 15 different pictures. Slots 1 to 15 were seen
  taking pictures; whether the keyboard holds more has not been measured.
- A save that changes buttons takes the keyboard 15 to 25 seconds, and the
  keyboard visibly goes through its profiles while it is written.
- A symbol is chosen as a PNG file; the window has no built-in set of symbols.
- Saving two tabs at once and noticing files changed outside Commander were
  checked with tests and in a browser, not yet on a keyboard.

## [0.1.0-beta.7] - 2026-11-22

### Added
- A project site in `site/`: one page that says where Commander is going and
  what it does today, with a rendered example, and links to the releases for
  the downloads. It follows the visitor's light or dark setting and has a
  switch. The `Pages` workflow publishes it to GitHub Pages when `site/`
  changes on `main`.
- Diagnostics: Commander keeps the keyboard's recent traffic in memory (kinds
  of call, report IDs, lengths, durations and errors; never payloads, key
  presses or touch positions) and writes it to its log when the keyboard
  stops answering, at most once per five minutes, to show what came before a
  hang.

## [0.1.0-beta.6] - 2026-11-22

### Changed
- The repository is now `Bananenbaas/commander` (it was `kb7-commander`).
  Commander asks the new name for updates; older versions keep working
  through GitHub's redirect. The Go module path follows the new name.

## [0.1.0-beta.5] - 2026-11-19

### Added
- Volume mixer (Windows): while `run` or Commander holds the keyboard, the
  keyboard's mixer page shows the system volume and up to four programs with
  sound sessions on any output device (ones playing sound come first), by name (the program's own,
  else its executable's description), with their levels, and the sliders on
  the keyboard set those volumes in Windows. The page follows Windows as programs start and
  stop and as volumes change elsewhere. Not yet checked on the keyboard.
- Profile names: a `name` key in a layout file (1 to 19 printable ASCII
  characters) makes `apply` rename that profile on the keyboard, in one write,
  only when the name differs. Without `name` the name is left alone. Not yet
  checked on the keyboard.
- Buttons on pages 2 and 3 of the button screen: `page` takes 1 to 3 (page 3
  has positions 0 to 10). `apply`, `restore`, `clear-launchers` and `run`
  handle every page, a touch acts only for the button on the touched page,
  and `preview` writes a `panel-<profile>-<page>.png` for pages 2 and 3 with
  buttons. Not yet checked on the keyboard.
- Stored lighting: `apply` writes each profile's stored lighting (what the
  keyboard shows when nothing streams). A profile with `[light]` gets a still
  picture of its layers (no ripples, states at their `start` value); a new
  `[stored_light]` block with `color` and `brightness` overrides it or sets a
  profile without `[light]`. It is written only when it differs from what the
  keyboard holds; profiles with neither are left alone. Not yet checked on
  the keyboard.

## [0.1.0-beta.4] - 2026-11-18

### Changed
- A reload, or Apply buttons, no longer switches the keyboard back to the
  expected profile: the loop keeps the profile the keyboard was on, also one
  chosen by hand, unless a running program's profile differs. After a reload
  nothing is switched at all, so the screen no longer flashes another
  profile. After an unplug, and at the first start, the profile is chosen as
  before. Checked on the keyboard for a reload: it stayed on a profile chosen
  by hand, in about 2 seconds.

### Added
- When the keyboard stops answering (three failed attempts in a row to set it
  up or switch its profile, while it is still connected), `run` logs that it
  should be unplugged and plugged back in, and Commander's tooltip and a
  balloon say so; the message ends as soon as the keyboard answers again. Not
  yet checked on the keyboard.

## [0.1.0-beta.3] - 2026-11-18

### Added
- `kb7screen background <image>` uploads a screen background (and the
  thumbnail the keyboard's background picker shows), framed as Swarm II does.
- `kb7screen clear-launchers <config> --profile N` empties the launcher
  buttons Swarm II left on a profile, so their picture slots are free. The
  positions the folder manages are left as they are.
- Commander's tooltip and the log of `run` name the active profile as the
  keyboard stores it ("SC", "DESKTOP") instead of only its number.
- `docs/CAPTURES-WANTED.md`: the Swarm II captures the next session should
  record (renaming a profile, the volume mixer page, saving lighting, ...).

### Changed
- Up to 15 pictures instead of 9: slots 10 to 15 are used too. A ledger
  that holds a slot above 9 is refused by older versions of kb7screen and
  Commander, which report the slot as out of range; do not go back to one
  after applying with this version.
- `apply` reads the button tables of all five profiles and leaves the picture
  slots of launchers it does not manage alone, on every page. When too few
  slots are left it refuses before uploading any picture and names those launchers.
- A slot freed by a removed button keeps its picture in the ledger, so a
  button moved to another position is not uploaded again. New pictures go to
  slots of unknown content first.

## [0.1.0-beta.2] - 2026-11-18

Commander learns to update itself. Updating from `0.1.0-beta.1` is by hand,
once: that version does not have the update feature yet.

### Added
- Commander can update itself from the GitHub releases. **Check for updates**
  in the menu (off by default) checks at start and once a day; **Check now**
  checks at once. A newer release is offered in a balloon and as
  **Update to v...**; after a Yes in the confirmation, Commander downloads it,
  checks its SHA-256, replaces itself (keeping `.old`) and restarts on the same
  folder. Not yet checked on a real desktop.

### Changed
- Release builds keep their symbol tables (no `-s -w`), to see whether fewer
  virus scanners flag them.
- Releases ship `LICENSE.txt` and the title font's license,
  `OFL-BarlowCondensed.txt`, next to the executables.
- The READMEs say where to download the executables, how to check them, and
  that `--version` prints the version.

## [0.1.0-beta.1] - 2026-11-18

The first release: `kb7screen` and Commander as ready-built executables.

### Added
- Release builds: a version tag builds `kb7screen` for Windows and Linux and
  Commander for Windows, publishes them with their SHA-256 checksums and
  submits them to VirusTotal. `kb7screen --version` and Commander's log say
  which version runs.
- Commander, a program for the Windows notification area that keeps
  `kb7screen run` going. Its menu reloads the configuration, applies the
  buttons, switches Start with Windows and opens the configuration folder and
  the log. A balloon shows when a start or reload failed; a failed reload keeps
  the old configuration running, and a red dot on the icon means no
  configuration is running. It is built from `internal/supervisor`,
  `internal/tray`, `internal/autostart`, `internal/appdata` and
  `internal/icon`. It has been checked on the Windows 11 desktop (see
  `docs/design/commander-tray.md`, "Desktop check").
- `kb7screen stop <config>` and `kb7screen reload <config>` ask the running
  `run` for that folder to end cleanly or read its configuration again.
- One program owns the keyboard per user: a second Commander or `run` refuses
  to start, and `apply` and `restore` refuse while one of them runs.
- Lighting layers in `kb7screen`: a profile's layout file can have a `[light]`
  block with a stack of effects (`static`, `fixed`, `breathing`, `wave`,
  `ripple`, `state`), each declaring its own settings, which `run` streams to
  the LEDs. `run` reads the brightness at start and after a profile switch,
  scales the colors by the brightness notifications, keeps streaming while
  the RGB button has the LEDs off, and when the stream stops leaves the active
  profile's stored lighting (report `0x11`, read with the brightness) on the
  LEDs, or the last lit profile's layers at rest when that cannot be read.
  Buttons can flip a lighting state with `state = "name"`, with or without an
  action. The start-up brightness read has run on the keyboard without an
  error; the rest is pending hardware acceptance: whether that level is right,
  the brightness handling and the RGB button have not been tried yet.
- Reading the KB7's own key presses for the ripple and the states: Raw Input on
  Windows (measured with Star Citizen focused), `/dev/input/event*` on Linux,
  with an optional udev rule; the Linux reader has not been run on hardware.
  `kb7screen keytest` prints the keys pressed for a
  few seconds and saves nothing.
- `kb7screen light-preview`, an animated GIF of a profile's lighting with
  simulated key presses.
- `confirm = "hold <duration>"` on a button: it acts only after the finger has
  stayed on it that long.
- A run lock, `.kb7screen-run.lock`: a second `run` for a folder, and `apply`
  and `restore` while `run` holds it, refuse to start.
- Image slots 9 to 15 took uploads from Swarm II (`40-swarm-slots-pages-1`);
  15 as the highest slot is a hypothesis from Swarm II's own limit of 15
  application widgets.
- Pages 2 and 3 of the touchscreen: byte 2 of report `0x35` is the page,
  report `0x29` holds the pages one after the other, twelve entries each, and
  report `0x25` puts a marker before the twelve types of each page
  (`40-swarm-slots-pages-1`). Observed for page 2; page 3's `0x29` position
  comes from the table size only.
- `kb7screen`, a Go program in `screen/` that puts own buttons (built-in style
  or own PNG pictures) on the KB7's touchscreen per profile and carries out
  their actions on the PC: key chords, sequences with waits, programs, URLs.
  Commands: `check`, `read`, `preview`, `apply`, `restore` and `run`, which
  also switches profile when a named program starts. Builds for Windows and
  Linux.
- Application buttons: a screen button whose picture is uploaded by the host.
  The upload (`a5 41`) is 142 x 148 RGB565 followed by a one-byte-per-pixel
  alpha mask. A picture uploaded from our own code was drawn with its
  transparency, straight on the background and without any firmware tile. Its
  `0x29` label can be set (eleven characters were drawn in full) or left
  empty, which draws no text. A tap is reported as `0x33` plus a new `f1`
  notification once `0x0e` is written; the keyboard starts nothing itself.
- A key position turned into an application button from our own code, with
  its own picture: upload to an image slot, the slot in byte 3 of the `0x29`
  entry, and `0x35` type `05` / `06`. Positions can share a slot. Report `0x25`
  decoded as the page's whole type table, the same pairs as `0x35`.
- Image slots 1-9 seen, numbered across profiles, with slot 4 written from our
  own code; the top row's buttons can be application buttons too; each profile
  has its own button tables; the host switches the active profile with report
  `0x06`. Swarm II and our own code conflict over slots and labels, so only
  one of them should manage the buttons.
- The CPU temperature widget: `0x35` type `39`, drawn by the firmware, with the
  value pushed by the host as a number in an `a3` frame. The top row's buttons
  change type like any other position.
- Macro buttons: binding kind `07` in `0x29` and widget type `05` in `0x35`,
  drawn as a fixed "M" icon with the `0x29` label; Swarm II cuts the label to
  ten characters before sending it.
- Three upload pitfalls: the keyboard does not answer on interface 1 for about
  2 s after a `0x0e` write; an upload left open stops it working as a keyboard
  until it is unplugged; and `0x25` has to wait 200 ms after `0x29`.
- Second command replayed to the hardware: writing feature report `0x0e` as
  `0e 05 01 00 00` switches on the notifications that the keyboard otherwise
  only sends with Swarm II running; Fn and dial events were checked.
  `0e 05 00 00 00` switches them off again, and the setting is lost when the
  keyboard is unplugged.
- Fourth command replayed: report `0x35` on its own empties and restores a
  screen button; the keyboard redraws just that widget and the restored button
  works as before.
- Third command replayed: a background image uploaded from our own code, with
  framing verified byte for byte against Swarm II's before sending. The device
  sets the pace, so a full screen takes 32 seconds whoever sends it.
- Report `0x35` sets the widget type of one screen position; type `00` leaves
  the position empty, so the background image shows through.
- Hardware hints from the names and sizes of files in the Swarm II
  installation, marked as hypotheses: a Sonix main controller and a second
  microcontroller with its own firmware. The do-not-send list now names both
  firmware-update paths. `firmware/` is ignored so vendor files stay local.
- The clean-room rule stated precisely in the README, `CONTRIBUTING.md` and
  `docs/DEVELOPMENT.md`: the protocol is derived solely from observing USB
  traffic of hardware we own (EU Directive 2009/24/EC art. 5(3)), and Swarm II
  binaries, firmware images and assets are not analyzed, decompiled or
  included.
- Screen pixel order: row by row from the top left. The second, smaller image
  upload is the keyboard's thumbnail of the background: the image squashed to
  142 x 148, followed by what is most likely a fully opaque alpha mask.
- The keyboard without Swarm II: a plain keyboard with media keys. The dial,
  the buttons beside it and the screen's default page send ordinary Consumer
  reports, the brightness and profile keys work on the device alone, and the
  extra notifications (Fn, brightness level, dial, active profile, touch
  positions) stay off until Swarm II is running. The full Consumer bitmap is
  listed from the report descriptor.
- Development notes: injected descriptors can name the wrong device address
  after a reboot, which leaves that device's traffic unfiltered.
- `kb7cap` capture toolkit (stdlib only): pcap/pcapng reader, USBPcap and
  Linux usbmon transfer pairing, device/configuration/string/HID report
  descriptor parsing, and `summary`, `dump` and `diff` commands.
- Boot-keyboard reports are hidden by default in `dump` and `diff`.
- Capture guide for Phase 0, protocol notes skeleton, PNG test images with
  known pixel values.
- CI: unit tests on Python 3.10 and 3.12; Dependabot for GitHub Actions.
- Project documentation: `CONTRIBUTING.md`, `SECURITY.md`,
  `CODE_OF_CONDUCT.md` (Contributor Covenant 2.1) and
  `docs/DEVELOPMENT.md`.
- Issue forms for bug reports, protocol findings, capture contributions and
  open questions, plus a pull request template. All of them refuse raw
  captures.
- First real protocol notes: KB7 device identity (`10f5:5038`, bcdDevice
  `0x0139`, integrated hub `10f5:503d`) and the full interface/endpoint map:
  four HID interfaces, three of them with an OUT endpoint.
- Capture guide: the `00-descriptors` shortcut for pulling device and
  configuration descriptors without a full plug-in capture.
- The Swarm II startup exchange: a selector register (report `0x05`) that
  selects one of nineteen configuration blocks, whose report IDs and lengths
  match the report map exactly. Plus the `a1` state stream and `a3` frames on
  interface 1, and the device's own notification report `0x03`.
- The system-volume frame on interface 1, verified by predicting where the
  level would appear and then capturing a slider drag. Live PC values reach
  the screen as numbers, not as rendered images.
- The RGB lighting format: report `0x11` over the control endpoint, a 112-LED
  table stored as seven blocks of sixteen reds, greens and blues, and a
  trailing 16-bit sum as its checksum.
- Touch events: report `0x33` reports a screen button being touched and
  released, with the button's key in it, and the keyboard sends that key
  itself. The dial's volume-down bit, and the boot-complete notification
  about 4.9 s after plug-in. Report `0x33` carries the button's position on
  the page, confirmed by prediction on two more buttons, and the mute loop
  identifies the mute byte of the volume frame and the mute-state frame.
- Who handles which key: the keyboard reports Fn, its own keys and the new LED
  brightness through notification `0x03`; Swarm II applies brightness by scaling
  the colors it streams, the keyboard switches its LEDs off by itself, and
  Microphone Off is carried out on the host alone. Header byte 6 of report
  `0x11` is the brightness in percent.
- Default key and button functions from Turtle Beach's public support
  article, cited as such: the action bar's buttons now have names in the LED
  map, and the empty LED slots line up with the extra keys of the ISO and
  Japanese layouts the KB7 is sold in.
- Background image upload: `a5` frames on interface 1 carry a 480 x 800 RGB565
  image in 4096-byte blocks, every frame acknowledged by the device, at about
  23 KiB/s. The screen resolution and pixel format follow from it.
- Profile switching: the keyboard steps through its five slots itself when the
  profile name on the screen is tapped, announces each switch with notification
  `03 00 01 <slot>`, and Swarm II only follows by resuming its streams.
- Screen buttons and profiles: report `0x29` is the page's button table
  (binding and label per position, with the same checksum as the lighting
  block), and configuration blocks carry one of five profile slots in byte
  3, with all five profile names in report `0x16`. A button bound to a
  modifier on its own reports through notification `0x03`, not as a key.
- The complete LED map: 94 of the 112 slots identified, including the arrow
  keys, the top buttons and the ten-segment wrist rest strip, with the matrix
  shown to be wired for an ISO layout. With Swarm II closed, a written report
  `0x11` is what the keyboard displays.
- Lighting driven from our own code: streaming `a1` frames at 30 Hz rendered
  on the keyboard, contending with Swarm II's 20 Hz for a 56% share of the
  frames. Whoever streams last owns the LEDs.
- What actually drives the lighting: the `a1` stream on interface 1 carries the
  live 112-LED color table, in the same layout as report `0x11` and scaled by
  the current brightness. Report `0x11` is stored configuration, which is why writing it only
  makes the keyboard flicker before the stream wins.
- The LED addressing scheme, proved by lighting a single key: an LED's red,
  green and blue bytes sit sixteen apart inside its 48-byte block, and
  Escape is LED index 0.
- First command replayed to the hardware: an `a3` volume frame written to
  interface 1 set the level shown on the keyboard's screen, promoting that
  frame from `observed` to `confirmed`. Documented with the Windows HID
  details needed to repeat it.
- The volume dial's full round trip: the device reports a relative step as a
  Consumer bitmap plus a notification, and the host pushes the resulting
  absolute level back about 9 ms later. The screen is a slave display for
  host-side state.

### Fixed
- Transfers were timestamped and ordered by when the request was queued rather
  than when it completed. For interrupt IN that is wrong by up to the gap
  between two reports, so touch events appeared as duplicates and the order of
  reports within a dial click was reversed. Transfers now carry their
  completion time, with the queueing time kept in `Transfer.submitted`.
- The keystroke filter could still leak. A report was classified by the usage
  page in effect at its first main item only, so one that starts on a vendor
  page and switches to the keyboard page passed as vendor data, and usage pages
  carried in four-byte usages were ignored. Every page a report uses is now
  recorded, and when a HID interface's report descriptor is missing from the
  capture or truncated, its reports are hidden rather than shown.
- Keyboard reports on a vendor-defined interface were printed in full. Hiding
  only looked at boot-keyboard interfaces, but the KB7 also exposes a keyboard
  report on interface 2 alongside unrelated reports, so typed text could appear
  in `dump` output without `--show-keystrokes`. Hiding is now decided per report
  ID from the HID report descriptor, which keeps the other reports on that
  endpoint visible.
- USBPcap control transfers lost their payload. USBPcap 1.5.4 attaches the data
  of a control transfer to the COMPLETE stage and emits no DATA stage at all, so
  every control transfer in a real capture was parsed as empty and no device or
  configuration descriptor was ever recognized. `tests/synth.py` can now build
  both layouts, and the device-inventory test runs against each.
- `PROTOCOL.md` gave the selector write as `05 00 <selector> 00`. Byte 1 is the
  profile: Swarm II writes every selector with `00` to `04` at startup
  (`02-swarm-start-1`, `02-swarm-start-2`), and `05 01 b9 00` / `05 01 b8 00`
  read profile 1's tables (`34-read-profile-1`).
- `kb7screen apply` could change the wrong profile. It set each position's
  type with report `0x35`, which names no profile and which the keyboard
  queues: a profile switch sent right after it made the queued changes land
  on the profile switched to (`37-kb7screen-apply-sc-1`). `apply` and
  `restore` now write each profile's whole `0x25` table and wait for the
  keyboard's full redraw before anything else is sent.
- A profile switch to the profile that is already active is not confirmed by
  the keyboard, so `apply`, `restore` and `run` timed out when the keyboard
  was already on the profile (`38-copy-factory-to-desktop-1`). Where the
  active profile is not known they now switch to another profile first; `run`
  sends no switch when a program starts or stops and its profile is already
  active.
- `PROTOCOL.md` gave `0x29` plus `0x35` as the recipe for an application
  button. It now records that `0x35` is queued and names no profile, that a
  switch to the active profile is not confirmed, and that a whole `0x25` table
  from our own code is taken over with a full redraw.
