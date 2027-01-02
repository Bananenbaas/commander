# Texts in Commander

Status: agreed on 2026-12-01, the four decisions at the end
included. The program does not follow it everywhere yet; the texts that
differ are listed and changed in a separate step.

Every text a user reads goes by this page: the window, the system tray menu and
its notifications, its tooltip, dialogs,
and the output of `kb7screen`. The log is for finding faults and may be
terser, but it uses the same names for the same things.

A new device gets no words of its own for something another device already
has a word for.

## Principles

1. **Say what happens to the device, in the user's words.** "The KB7 is on
   its default settings", not "Commander is at rest".
2. **Use the words common software uses.** Save, Restore, Cancel, Delete,
   default settings, factory settings, DPI. No coined phrases.
3. **One thing, one name, everywhere.** The glossary below decides it.
4. **Short.** A notice is one or two sentences. A button is one to four
   words.
5. **Measured only.** A text says what Commander did or will do, never what
   the user will notice, unless that was seen on the device.

## Writing

- English, sentence case everywhere: only the first word and names get a
  capital ("Restore default settings", not "Restore Default Settings").
  Headings and tabs are shown in capitals by the style; they are written in
  sentence case.
- American spelling: color.
- No em dash and no en dash. Use a colon, a full stop or "to" (1 to 5).
- The middle dot `·` only between parts of one status or description line:
  "Running · Desktop", "Saved 29 Nov 2026 · factory settings".
- Dates as "29 Nov 2026". Times as "14:05". Durations in words: "about 30
  seconds".
- Numbers as digits. Units after a space: "500 ms", "1000 Hz", "800 DPI". The
  percent sign has none: "60%".
- No exclamation marks. No "please". No "successfully".
- A sentence ends with a full stop; a button, tab, heading or menu item has
  none.
- A comma before "and" and "or" in a list of three or more: "a website, a file,
  or a folder".
- Contractions: "isn't", "doesn't", "didn't", "can't". Three things keep the
  long form: the lead "Could not", the status words "not connected" and "not
  responding", and "is not using the KB7".
- "Commander" is the program, always with a capital, never "the app".
- The place of Commander's icon is the **system tray** ("the system
  tray", "System tray" as a heading), never "tray" alone or "notification
  area" (2026-12-13).

## Glossary

### Words with one job (2026-12-25)

| Use | For | Do not use |
|---|---|---|
| **turn on**, **turn off** | a device, a service, a setting, a plugin, a status light, holding. Where turning off a device could sound like its own power switch, the text says "in Commander" | switch on, switch off |
| **switch** | only going from one game profile to another | |
| **select** | something you see on the screen: a button, a key on the picture, Save | click (except "right-click", and with a key you hold: "Hold Ctrl or Shift while you click"), pick |
| **choose** | something from a list, a menu, or a file dialog | pick |
| **spot** | where a button sits on a page: "an empty spot", and "Row 1, column 2" for a screen reader | place |

### Devices

| Use | For | Do not use |
|---|---|---|
| the model name: **the KB7**, **the G703**, or the name the user gave the device, without "the" (see "A device's name in a text") | a device in a sentence | the device, it (as the first mention) |
| **keyboard**, **mouse** | the kind, where the model does not matter: "Keep the keyboard plugged in", "does not type" | KB7 in such a sentence |
| **connected**, **not connected** | whether Commander can reach the device | found, available, present |
| **receiver** | the G703's USB receiver | dongle |

### What is on a device

| Use | For | Do not use |
|---|---|---|
| **default settings** | what Restore default settings puts back on the device: what it held before Commander first changed it, or what the user saved with Save as default settings. A text doesn't say "before you used Commander", because that isn't always so | defaults (in a sentence), standard, keyboard defaults, mouse defaults |
| **Defaults** | only as the heading of the card on the Advanced tab | |
| **factory settings** | what the device holds after a factory reset | factory layout, as it left the factory, stock |
| **factory reset** | the device's own erase-everything command | reset to default, hard reset |
| **your Commander settings** | everything Commander puts on a device from the configuration folder: buttons, names, lighting, pictures, mouse buttons and DPI | Commander profiles, Commander layout, your layout |
| **profile** | one of the KB7's five slots, "profile 1" to "profile 5" | slot, layout |
| **game profile** | the sidebar's entries, which choose a profile per game | game, mode |
| **default profile** | the role: the game profile that shows when no game runs ("This is the default profile.", "Make this the default profile") | Desktop, as the name of the role |
| **Desktop** | the name the default profile has at first, which the user can rename | |

Decided on 2026-12-01 in place of "Commander profiles"; see
decision 1.

### What Commander does

| Use | For | Do not use |
|---|---|---|
| **save** | the user's Save: the change is stored in the configuration folder and, where it belongs there, written to the device | apply, put on, write, store |
| **Saving to the KB7** | the status while a save goes to the device | Putting the buttons on the KB7, Applying |
| **restore** | writing saved settings back: default settings, Commander settings | put back (except in the decided button), bring back |
| **uses the KB7**, **is not using the KB7** | whether Commander drives the device; "KB7 not in use by Commander" is the agreed short status form of it (2026-12-01) | at rest, paused, leaves it alone, back on, resume |
| **changed outside Commander** | a file or a device changed by something else | changed by other software (in one place and not the other) |
| **reload** | reading the configuration folder again | refresh (refresh is only for a list, such as the running programs) |

### Buttons and settings of a device

| Use | For | Do not use |
|---|---|---|
| **button** | a screen button of the KB7, a button of the G703 | key (for a screen button), widget, tile |
| **key** | a key of a keyboard, also as what a mouse button sends | button (for a key) |
| **text** | the words on a button: "Text on the button", "Text size", "button without text" | title |
| **step** | one thing a button of the KB7 or the DisplayPad does: press keys, wait, start a program, open a website | action (only for what a plugin can do) |
| **lighting**, **effect**, **layer** | the KB7's lighting, as today | RGB, LED (except in technical notes) |
| **status light** | a named on/off color on keys that a key or a screen button turns on or off | key state, lighting state, state (for this thing) |
| **not responding** | a device that is connected but does not reply | did not answer, not answering, no answer |
| **DPI**, **DPI level**, **default DPI** | the mouse's pointer speed settings | step, sensitivity, CPI |
| **report rate** | how often the mouse reports | polling rate |

## Patterns

### Buttons and menu items

A verb and its object: "Save", "Restore default settings", "Factory reset
the KB7", "Open folder", "Check now". The system tray menu uses the same words as
the window for the same action.

### A choice between situations (2026-12-25)

A choice between situations names both in the same form: the same thing
first, then the state it is in. Each name is then clear without the other.

| Where | The choice |
|---|---|
| The KB7's Lighting | Commander running / Commander closed |
| The G703's Lighting | Mouse in use / Mouse idle |

Not "In use" beside "When Commander is not running": "In use" doesn't say what
is in use. A sentence about one of the situations uses its name ("the lighting
under Mouse idle") or its words ("Color when Commander is closed").

### Questions before something that cannot be undone or changes a device

1. The question, naming the device: "Restore the default settings of the
   KB7?"
2. One or two sentences under it, in normal text: what changes, what stays,
   whether it can be undone. The heading holds nothing but the question.
3. Two buttons: the action, in the same words as the button that opened the
   question, and **Cancel**. Focus goes to Cancel.

### Errors

"Could not" and what failed, then why when Commander knows it, then what
did or did not change:

- "Could not save. The KB7 isn't responding. Nothing has been changed."
- "Could not read the volume mixer."

Never "Something went wrong" when the reason is known. Never the raw error
text of Windows; it goes to the log.

When an action on the KB7 fails because of the keyboard itself, the reason
after the lead is one of these, with the device's name (2026-12-13):

- not connected: "The KB7 isn't connected.", "My board isn't connected."
- no answer, or the connection dropped: "The KB7 isn't responding.", "My
  board isn't responding."
- more than one connected: "More than one KB7 is connected. Unplug all but
  one." ("KB7" is the kind of device here, also when it was renamed.)
- firmware Commander doesn't support, once the notice about it shows (2026-12-24):
  "Could not save. Commander doesn't support the KB7's firmware yet." The
  G703's page shows only the notice then, as it shows only "not connected" for
  a G703 that isn't there.

The raw error goes to the log. Under a failed save, the advice "Close the
menu on the KB7's screen. If that doesn't help, unplug the KB7 and plug it
back in." shows only when the KB7 isn't responding or the error is another
one; not when it isn't connected or more than one is.

Where Commander knows the cause of another failure, the reason follows the
lead in the same way, one sentence per cause, from one place in the code
(2026-12-14). Any other cause keeps "The reason is in the log." as the
reason, and the raw error goes to the log. A low-level package returns a
typed error or a sentinel, and the layer above words it (`errors.Is` and
`errors.As`, never the text of an error):

- A device's switch or name, when the settings file is the cause: "Could not
  turn off the G703. Commander can't save its settings.", "Could not
  turn on My board. Commander can't read its settings.", and for a rename
  "Could not save. Commander can't save its settings." (the window puts
  "Could not save." in front). The sentence names no device.
- The G703, with the device's name ("The G703 ...", "My board ..."):
  - "Could not save. Commander can't store the G703's default settings.
    Nothing has been changed." (the first save could not keep the default
    settings, so it wrote nothing to the mouse)
  - "Could not save. The G703 didn't accept the changes. Nothing has been
    changed."
  - "The changes are saved on the G703, but the G703 isn't using them."
    (no lead: the changes did reach the mouse)
  - "G703 not connected. Turn it on, or plug in its receiver." (also when
    the receiver was pulled out while Commander read or wrote the mouse)
  - "Could not restore the default settings. Commander can't read the G703's
    saved default settings."
  - "The default settings are saved on the G703, but the G703 isn't using
    them." (no lead, as above)
- The DisplayPad: "Could not send the pictures to the DisplayPad. The
  DisplayPad isn't responding." ("... to My pad. My pad isn't responding.")
- The motherboard, when its settings file has an error: "Could not save.
  devices/motherboard/settings.toml has an error, fix it first: ...". At the
  top of its page, under "Could not read the configuration folder", stands
  the file's name with the error, as for the KB7 and the DisplayPad:
  "devices/motherboard/settings.toml: ...".
- Something of the window's own, under its button, followed by the reason:
  "Could not open the help page.", "Could not open Commander's page on
  GitHub.", and in Settings "Could not check for new plugins."
- A button whose icon or picture can't be used, in the card "What this button
  shows" and in the popup: "Could not draw this button. The icon can't be
  read. Choose another one.", "... The picture can't be read. Choose another one.",
  "... star.png is missing. Put the file back or choose another one.", or the
  sentence about a file that is too large. The lock screen picture on the DisplayPad's
  Screen tab has the same reasons: "Could not use this file. The picture can't be
  read. Choose another one."
- A save on a page of the KB7, the DisplayPad, or a game profile, when another program
  keeps the file open: "Could not save. Another program is using
  C:\Games\Commander\devices\kb7\profiles\desktop.toml. Close that program, then try
  again.", as in a message box (below).
  When Windows protects the file, the reason is "Windows won't let Commander open
  C:\Games\Commander\devices\kb7\profiles\desktop.toml.", and when there is no room
  "The drive is full." Any other cause keeps its own text.
- A save on the KB7's Lighting tab that a button doesn't work with. The button's spot is
  the row and column, as everywhere in the window: "Could not save. The button on page 1,
  row 2, column 2 doesn't work with this lighting: this profile's lighting has no status
  light called "caps"." When a button has another problem, such as an icon that can't be
  read: "Could not save. Fix the problem on one of your buttons first."
- The end of a save, when the files are saved and Commander still has to send
  them: "Could not send the changes to your devices yet. Commander tries
  again within a minute."
- A check for updates without an internet connection: "Could not check for updates.
  Check your internet connection and try again." Any other cause, such as an error at
  GitHub: "Could not check for updates. Try again later." The notification has the first
  sentence as its title. The cause itself goes to the log.
- An update that is there, in the notification: "Commander v0.3.0 is available" as its
  title, then "To install it, select this notification, or select Update to v0.3.0 in the
  menu."
- An update that can't be installed, in the notification and on the Updates page:
  "Could not install the update." with the reason about GitHub, "The drive is full.",
  a sentence about the file as in a message box (below), or "The reason is in the
  log." A file from an earlier update that another program has open: "Another program is
  using C:\Games\Commander\commander.exe.old, a file left over from an earlier update.
  Close that program, then try again." When it can't be removed for another reason:
  "A file from an earlier update is in the way." with that reason.
- A failure that came without a reason: "Could not save. The reason is
  unknown."
- A plugin, in Settings, after "Could not start.":
  - "The plugin's program file is missing."
  - "Commander can't read the plugin's plugin.toml file."
  - "Windows won't let Commander run the plugin's program."
  - "The plugin's program quit before it finished starting."
  - "The plugin is made for another version of Commander."
  - "The plugin's program sent a message Commander can't read."
  - "Another program is using the plugin's files. Close that program, then turn the
    plugin off and on again."
  - "Commander can't read the plugin's files."
- Turning a plugin on or off, under its switch: "Could not turn on the plugin.
  Another program is using the plugin's files. Close that program, then try again.",
  "... Commander can't read the plugin's files.", or with the reason about
  Commander's settings from the first point.
- A plugin that was on, but that Commander may not run here, such as after a move
  from a portable Commander: "Off. Commander needs your permission to run this
  plugin. Turn it on again if you trust it."
- A plugin that isn't running, in the settings of a button that uses it (2026-12-26),
  with the plugin's name. One function in `web/buttons/words.js` makes the sentence:
  - its files changed: "SC Link (unofficial) is off because its files changed. If you
    trust the new files, turn it on again in Settings, under Plugins."
  - Commander needs a new yes: "SC Link (unofficial) is off because Commander needs your
    permission to run it. If you trust it, turn it on again in Settings, under Plugins."
  - you turned it off: "SC Link (unofficial) isn't running. Turn it on in Settings,
    under Plugins."
  - it stopped or could not start: "SC Link (unofficial) isn't running. See why in
    Settings, under Plugins."

  In the last two, the menu of values says "isn't running, so these are examples." when
  it shows examples.

After a save that left the KB7 in upload mode, the error says what
happened and no more: "Could not save to the KB7. Commander was interrupted while
sending a picture." The words "upload mode" stay in the log. The advice "Unplug the KB7 and plug it back in."
("Unplug My board and plug it back in.") stands once: under the error in
the window, and as the title of the system tray's notification.

A message box of Commander's (a failure at its start, in the system tray
menu or of the window) has the form of an error in the window: its lead as a sentence, then the
reason as a sentence, never the raw error (2026-12-13):

- a file or folder that does not exist: "C:\Games\Commander is missing."
- one Windows refuses: "Windows won't let Commander open C:\Games\Commander."
- one another program has open: "Another program is using C:\Games\Commander. Close
  that program, then try again."
- any other cause: "The reason is in the log.", and the error goes to the
  log. Only when the log itself could not be opened does the box keep the
  error.

The path is the one Windows names, as it is.

### Status (system tray tooltip, the sidebar)

Short, sentence case, what the device is doing now: "Saving to the KB7: 7 of 13
pictures", "KB7 on default settings", "KB7 not connected".

The window has no line with the status. A screen reader hears each change of it at the
foot of the sidebar, with the active game profile as "Running · Desktop". Only
"Commander not responding" shows there, while Commander doesn't answer (2026-12-27).

### A device's name in a text (2026-12-12)

Every device can be renamed, and every text that names a device uses the
name it has now. One rule for every device:

- **The product's name keeps its article**: "The KB7 isn't responding.",
  "Saved to the KB7.", "the KB7's screen".
- **A name the user gave stands bare**, exactly as typed: no "the", and no
  change of case, also at the start of a sentence: "My board isn't
  responding.", "Saved to My board.", "My board's screen".
- **A label without an article** ("KB7 not responding", "KB7 error") takes
  the name in place of the product's: "My board not responding".

The possessive is always "'s", also after an s. The code has one place for
the rule in each language: `module.DeviceName` in Go, and the naming
functions of `wording.js` (`api.names` on the pages) in the window. A text
never adds "the" or "The" to a device's name itself.

Where the rule holds:

- **The window**: every text that names a device, on its pages, in the
  sidebar and its popover, in dialogs, notices and the game profiles'
  device rows.
- **Texts Commander makes in Go and the window shows**: the KB7's status
  ("My board not connected"), the progress of a save ("Sending pictures
  to My board: 7 of 13"), the refusals of a page's calls, and the notes
  and errors of the KB7's loop.
- **The system tray**: notifications, the tooltip of Commander's
  icon, the menu item "Save to ...", and the battery icon's tooltip and
  the tooltip's part for the batteries.

The name is read each time a text is made, so a rename shows in the next
text without a restart. The tooltips are made again at the rename itself.

A line that starts with a name the user gave keeps it as typed: the
window's rule for a capital at the start of a line (`capital` in `wording.js`,
`api.capital` on the pages) leaves such a line alone ("keys not
connected"), and only a whole name counts, so "Key" does not start "Keys
not connected".

Text only for the log keeps the product's name, except a log line that
repeats a text the user sees. A low-level package (the store, a device's
protocol) never learns a device's name: it returns a sentinel or a typed
error, and the layer above words it with the name (`store.ErrProfilesFull`,
`*store.PicturesError`).

Settings shows the name too: the label of each device's switch in
Settings, Devices and the battery icon's choice in Settings, General show
the name as the sidebar does, cut with "…" where it does not fit and in
full on hover, and the line under a device that is turned off names it in the
sentence ("Turned off. Commander doesn't look for My board."). The name
there is the one in Commander's settings, so a device that is turned off
keeps it.

Only the product's line keeps the product's name, also for a renamed
device: the line under a page's heading and under a switch that is on in
Settings, Devices ("Logitech G703 LIGHTSPEED · wireless mouse"). It says
which product the device is.

### The sidebar's devices (2026-12-09)

A device's row has its name and a mark before it, and no words beside it.
One rule for every device:

- **a green dot**: the device works (for the KB7 also while Commander
  writes to it);
- **a hollow ring**: the device is not in use or not connected;
- **a warning triangle**: something is wrong and the user must act.

Every device's row says its state in a popover, while the pointer is anywhere on the
row or the row has the keyboard's focus. The first line is the state in the
status's words, without the name that stands beside it (2026-12-27): "Connected", "Not
responding", "Error", "Not in use by Commander", "Waiting for Swarm II to close",
"Stopped". While the name in the row is cut, the line has the name too: "Button box on
the left side of my desk connected". A sentence that names the device stays whole:
"Base Camp is controlling the DisplayPad." For a device that works, at most
one line follows, and only when Commander knows it now: "Battery: 82%" or "Battery:
82%, charging" for a device with a battery, or else "Game profile: Desktop" for a
device with settings per game profile. For a ring or a triangle, a sentence
follows only where the user must do something more: "Close the menu on the KB7's screen.
If that doesn't help, unplug the KB7 and plug it back in." After
"Error" follows the error Commander has, and when the error is one that
unplugging solves (a save left the KB7 in upload mode), "Unplug the KB7 and
plug it back in." follows that. The advice goes once the KB7 is in use again.

Settings, under Devices, has the section "Sidebar" with one switch (2026-12-30):

- "Show devices that aren't connected"
- its "?": "Turn this off to see only connected devices in the sidebar. A device comes back
  there as soon as you connect it."
- while no device shows: "No devices connected yet. Devices show up here when you connect
  them."

A device that is there but that Commander can't use needs attention, so it isn't "Not
connected" (2026-12-30). When it doesn't answer, the popover says "Not responding" and its
page "The DisplayPad isn't responding." For any other failure the popover says "Error" with
"The reason is in the log.", and the page:

- "Commander can't use the X570 AORUS MASTER." / "The reason is in the log."

After a save "Saved." stands alone then. The G703's page keeps "Could not read the G703." with
its reason.

A KB7 whose control interface stops responding is **not responding**, in
every text: the system tray tooltip and its notification, the popover.

The other rows of the sidebar use the same popover (`web/rowtips.js`, 2026-12-27), but
only when it says more than the row's name:

- Settings, while it has its orange dot: "Plugin turned off: Clock", or "Plugins turned
  off: Clock, Gauges";
- Updates, while an update is on offer: "Update available: v0.9.1";
- Help: "Opens in your browser".

A game profile's row has none. The blue bar marks the active one, and a screen reader
hears "active" after its name.

The popover opens after 0.4 seconds under the pointer, and at once with the keyboard's
focus or while another row's is open. It stays while the pointer is on it. Esc and a
click on the row close it. A screen reader hears a line only when the row doesn't say
it already. A row without a popover shows its name on hover when the name is cut.

### The order of the sidebar's rows (2026-12-29)

- The menu of a row: "Move up" and "Move down", with "Alt+↑" and "Alt+↓".
- After a move a screen reader hears the row and its new place: "Everest Max, 2 of 5".
  Desktop counts as the first game profile.
- When the order isn't saved, under the rows: "Could not save the order. Commander can't
  save its settings."

### The places on a device's page (2026-12-29)

The texts stand in `web/places.js`, for every device that keeps game profiles.

- A free place, as the heading of its card: "Profile 4 isn't in use by Commander"
- Under it: "On the KB7 it's called DEFAULT 04. Commander doesn't change it until you put
  a game profile here." Only the second sentence stands there when the name isn't known.
- The field "Game profile" with "New game profile" as its first choice, and the button "Use
  profile 4". While it is added the button reads "Adding". When that fails: "Could not add a
  profile. ..." for a new one and "Could not save. ..." for one that was there.
- A game profile with a place but without its KB7 file has the same card, with that game
  profile as the only choice.
- The menu of a profile: "Move left" and "Move right", with "Alt+←" and "Alt+→".
- After a move a screen reader hears the profile and its place: "Deep Dive, 4 of 5". The
  place itself is "Profile 4, not in use" or "Profile 3, Deep Dive". The first also shows on
  hover.
- The bar for unsaved changes: "You have unsaved changes in the order of the profiles on
  the KB7. Saving writes the buttons and lighting of Elite Dangerous to the KB7 again."
  With more: "of Elite Dangerous and Star Citizen", "of Elite Dangerous, Star Citizen, and
  Desktop". Beside other changes: "You have unsaved changes in Buttons and the order of the
  profiles on the KB7. Saving writes ..."
- When the places changed meanwhile: "The profiles on the KB7 were changed outside Commander
  since you moved them. Select Save to keep your order, or Discard to load the outside
  changes."
- The button "Use the sidebar's order", with the "?": "The sidebar has these profiles in
  a different order." A screen reader calls the "?" "About this order".

### The orange dot at Settings and Updates (2026-12-26)

The dot on the icon of Updates means that an update is on offer. The words for it are
"update available" at the sidebar's foot. The same dot on the icon of Settings means that
Commander turned a plugin off itself: its files changed, or Commander needs your
permission again. The name of the Plugins tab in Settings has it too, as Settings opens on
another tab. A screen reader hears "plugin turned off" after "Settings" and after
"Plugins". The popover of each row says what its dot means (see "The sidebar's devices"),
and the plugin's line in Settings says why the plugin is off. Both dots
stay while the Plugins tab is open, and go when you leave it after that line was in view.

### Facts that the window and the system tray both tell (2026-12-13)

Each is one sentence from one function (see "Notices and one form"), with
the device through the name helper:

- **After a save to the KB7 that worked**: "Saved to the KB7. 3 pictures
  sent, 9 unchanged." ("Saved to My board. ..."). `control.SavedTextFor`: the
  notification's title and its note as two sentences. It stands above the save
  bar of the KB7's page, also for a save asked in the system tray, and goes
  with another page, a new change or new work on the KB7. A window that
  opens shows none.
- **After an update**: "Commander updated to v0.3.0" on the Updates page,
  under the version (`control.UpdatedText`).
- **A log that could not be opened**: "The log can't be written: <reason>"
  under the log's row in Settings, Logging and files, for as long as this
  run of Commander lasts (`control.LogFailedText`).

### Settings, Logging and files: changing a folder (2026-12-21)

The configuration folder and the log each have a small button **Change**
after their Open button. While the folder dialog is open it reads
**Choosing**. Cancel in the dialog changes nothing. A portable Commander
has no Change button for the configuration folder; the log's stays. Under
its folder's row it says: "Portable: Commander keeps its settings in this
folder."

The configuration folder itself and a folder inside it are refused right
after the folder dialog, before the question, in the dialog of a failure
below.

The configuration folder asks first, in the form of "Questions before
something that cannot be undone or changes a device", each sentence on a
line of its own:

- "Use this folder for Commander's settings?"
- the chosen folder, on a line of its own
- a folder without Commander settings (no `profiles/desktop.toml`, no
  `settings.toml` that names a default profile, no `settings.toml` of a
  device in `devices/`, no settings of an earlier version and no copy of
  them from a conversion):
  "Commander copies its current settings to this folder and then
  restarts."
- a folder with Commander settings: "This folder already has Commander
  settings." / "Commander switches to them and then restarts." / "Your
  current settings stay in the old folder."
- the buttons **Restart Commander** and **Cancel**

After Restart Commander, Commander stops its devices and plugins and starts
the new Commander, which tells it when it runs; only then does the old one
end, and the window opens again by itself in the new Commander. The new one
remembers the folder, and changes Start with Windows to it, only after it
has told the old one that it runs. When the
new one doesn't start, or doesn't say within 30 seconds that it runs, the
old one removes the copy it made, remembers the old folder again, starts
its devices and plugins again and shows "Could not restart Commander."
with its reason. It removes only the files it copied; a file that a program
still has open is tried again, for three seconds in total. What the new one
wrote there itself stays, is named in the log and counts neither as a clash
nor as Commander settings when the same folder is chosen again. Only what is
then in the way of the copy, `profiles/desktop.toml`, `settings.toml`, the
`settings.toml` of a device, the lighting of an Everest Max or of a device
that comes as data when its game profile doesn't stay there, and every file
of an earlier version move to `leftovers-1/` in that folder;
every other file stays where it is. When that
putting back fails itself, the
reason is the one for anything else. That is also the reason when the new
one can't be ended: the old one then keeps its devices and plugins stopped
until the new one is gone, and puts everything back after that.

A Commander started by hand or with Windows during this change ends right
away without a message, with a line in the log.

Under the log's row: "New log entries go to the folder you choose. The old
log stays where it is."

A failure shows in the dialog of a failed save, with **Try again** (which
opens the folder dialog again) and **Close**, one sentence per line: the
lead, the reason, then "Commander keeps using the old folder."

Leads:

- "Could not copy Commander's settings to this folder."
- "Could not use this folder for the log."
- "Could not restart Commander."

Reasons (never the error text of Windows):

- access denied: "Windows doesn't let Commander write to this folder."
- not found: "This folder doesn't exist anymore."
- disk full: "The drive is full."
- a file that is already there: "This folder already has a file with one
  of Commander's file names."
- a folder inside the configuration folder: "This folder is inside
  Commander's current configuration folder."
- the configuration folder itself: "This is already Commander's
  configuration folder."
- a file in use: "Another program has one of Commander's files open."
- the new Commander did not start (with "Could not restart Commander."):
  "Windows didn't let Commander start again."
- a device that didn't stop within 5 seconds, so the new Commander wasn't
  started (with "Could not restart Commander."): "Commander couldn't stop using
  one of your devices."
- anything else: "Something unexpected happened. Commander's log has the
  details." The error itself goes to commander.log.
### The sign of life (2026-12-13)

While Commander works, the window waits for a sign of it. When none comes
for about 25 seconds, the line at the top of every page says: "Commander
isn't responding. It was working on the G703." The device is named through
the helper ("It was working on My board."); when no device is known the
first sentence stands alone. The sidebar's status says "Commander not
responding" meanwhile. The old sentence that pointed to the icon in the
system tray is gone: the line says what is the case and the device, nothing else.

This also holds while a button waits for Commander without a dialog, such as
Duplicate (2026-12-25). The button then works again, and the failure under it has the
same sentence as its reason: "Could not duplicate. Commander isn't responding."

When Commander responds again, the window reads the page again, so the line goes
and so does an error about something it couldn't read. Unsaved changes stay.
When a save gets its answer only then, the page takes it as if it came in time:
"Could not save. Commander isn't responding." goes when the save went through, or
makes room for the real reason. What was changed after that save still counts as unsaved.
When Save was selected again before that answer, and the answer says that something
was changed outside Commander, the page shows that first and saves nothing yet.

### Notices (a card on a device page, a system tray notification)

What is the case, then why if known, then what the user can do, as
small square icon buttons to the right of the text, or one sentence: "The KB7 no longer has your Commander settings.
Other software changed it, or it was reset." with "Restore Commander
settings" and "Keep it as it is".

What a device's page says about the state of its device has one form on every
page (2026-12-25, `web/notices.js`): a card under the tabs, or under the heading of
a page without tabs, with the sidebar's sign before the text and each sentence on a
line of its own.

- The warning triangle, with an orange edge: something is wrong, or another program
  controls the device. "G HUB is controlling the G703." / "Close G HUB to use the
  G703 in Commander."
- The hollow ring, with a gray edge: the device isn't connected. "KB7 not
  connected.", and only where users can do more than plug it in: "Turn it on, or plug
  in its receiver." The G703's page then shows nothing else, unless it has unsaved
  changes: those stay on the page under the notice, also after a Save that failed
  because the mouse was gone.

The vendor-service notice has the same sentences for every device, with the service's own
name. When the service didn't stop: "Mountain's Base Camp service is still running. It
won't start with Windows anymore. Restart the PC to stop it." The "?" says what the service
does to the device, with the device named again: "This service also talks to the
DisplayPad, so the DisplayPad's buttons and pictures may not work."

A device whose firmware Commander doesn't support (2026-12-24) has these
sentences on its page, in the sidebar's popover and, for the KB7, in the one
notification per start of Commander, from `module.RefusalLines`:

- "The KB7 is connected, but Commander doesn't support its firmware (version
  1.42) yet.", or without a version, for every device whose version was never
  measured: "The DisplayPad is connected, but Commander doesn't support its
  firmware yet."
- "Check for a Commander update."
- "If there's no update, select Help to report the problem."

The status is "KB7 not in use by Commander", and the first line of the popover is "Not
in use by Commander" for every device. The page's notice takes
the place of "not connected". What would go to the device once it is connected
or responds again doesn't go there, so that sentence is left out: after a save
"Saved." alone, and on the KB7's page "The KB7 doesn't have your changes yet."
alone.

When a part is missing of a KB7 with firmware that is known to work, the
firmware is not blamed: "KB7 not responding", "The KB7 isn't responding." and
"Unplug the KB7 and plug it back in."

### Explaining things (2026-12-08)

Three forms, each with one job. A thing gets one of them, never two.

- **A heading** names what is in the card, as a noun: "Linked program",
  "Screen timeout", "Lock screen picture". Not half a sentence that the
  control below has to finish ("Switch to this when").
- **A note** under a field or a row of buttons says what the user needs to
  know before choosing: what the setting does, and what it applies to. It
  is always visible and one or two short sentences: "Commander uses this
  profile while this program is running."
- **A "?"** behind a word or a line says what it means, for whoever does
  not know yet. The page stays quiet until someone asks: the "?" is a button
  whose explanation shows while the pointer is on the "?" or on the explanation, while
  the "?" has the keyboard's focus, and after a click. It closes 0.3 seconds after the
  pointer leaves both, so the pointer can move from one to the other, and Esc closes it
  at once (`web/tips.js`, for every "?"). It
  stands behind a step's name, behind a row of "What each device does", beside the
  checkbox "Use the brightness set on the KB7", behind "Where it lights up" of an
  effect that only lights the keys you select, after "Not set by Commander" on the
  motherboard's page, and in a vendor service
  notice (there a click opens the help page). A screen reader hears its name
  first: "About Press keys", "About KB7", "About this setting".

A line that says what a device does names the device and uses a verb:
"Uses this profile's settings", "Uses Desktop's buttons", "Not affected".
Never "own" without saying whose: "this profile's", "Desktop's", "custom"
(a picture the user chose) or "separate" (an icon beside Commander's).

A device with lighting per game profile has the row of the DisplayPad, with "lighting" in
place of "buttons" (2026-12-30): "Everest Max · Uses this profile's lighting", "Everest Max ·
Uses Desktop's lighting", or "Everest Max · Uses Desktop's lighting (none yet)". The "?"
says "The Everest Max shows this profile's lighting when the profile is active." or "This
profile has no Everest Max lighting, so the Everest Max shows Desktop's."

Write the sentence as shipped software would, with contractions where
they read naturally ("isn't", "it's"). Every text must be clear at first
read to someone who never saw the design.

### A game profile's page (2026-12-25)

A game profile is managed on its own page and nowhere else: its name, its
program, its place on a device, Make this the default profile, Duplicate and
Delete. A device's page only lists the game profiles.

Under the buttons stands one line about Duplicate:

- "Duplicate copies everything in this game profile except the program that
  starts it." (approved word for word)
- on the default profile's page, which has no program: "Duplicate copies
  everything in this game profile."
- while every place on the device is in use: "The KB7 already has 5 profiles, so
  the copy won't be on it. Take one off, then put the copy on."

The copy is called "Space Trader copy", then "Space Trader copy 2". Its page
opens with "This is a copy of Space Trader." A failure stands under the line:
"Could not duplicate. ..." with the reason. When another page is open by then, it
also stands at the top of that page, with the name: "Could not duplicate Space
Trader. The drive is full." It goes when you leave that page. Only the game profile
that is copied has a button that reads "Duplicating".

A device's row has the button "Take off the KB7" or "Put on the KB7". The line
about Duplicate uses the same words, and so do the question ("Take Star Citizen off
the KB7?" with "Commander keeps Star Citizen's KB7 settings. While Star Citizen is
active, the KB7 shows Desktop.") and the line while every place is in use: "All 5 profiles on the KB7 are
in use. Take another game profile off the KB7 first."

After a delete the default profile's page says "Space Trader was deleted." With
"Also delete its files" selected, a second line says where they are:

- one file: "Its file is now in backup/changed/profiles-space-trader-....toml, in
  case you want it back."
- more than one: "Its files are now in backup/changed, in case you want them back."

Under the box "Also delete its files" it says: "If you don't, its files stay on this
PC, and you can restore the game profile under New." There it is under "Restore a deleted
game profile". A failure stands under the buttons: "Could not restore. The drive is
full."

### The bar for unsaved changes (2026-12-25)

The bar names what has changes as the screen shows it: the tabs of a device's page
("You have unsaved changes in Buttons and Screen."), and the name of a page without
tabs ("You have unsaved changes in Space Trader.", "... in New game profile."). For
a device whose page isn't the one shown, it is the device's name.

### After a save (2026-12-25)

- a change that shows at once: "Saved. Your changes are in effect now."
- a change the device gets later: "Saved. The DisplayPad will get your changes when
  you connect it." The other cases have the same form ("The KB7 will get your
  changes when ...", "The KB7 doesn't have your changes yet. It will get them when
  it responds again.").
- a file someone wrote by hand: "Commander doesn't keep comments in the files it
  saves. Your original is in backup/game.toml."

A page whose file changed outside Commander says: "This profile was changed outside
Commander since you opened it. Select Save to keep your version, or Discard to load
the outside changes." When a save also changes another game profile, and that is the
one that changed, the first sentence names it: "Desktop on the DisplayPad was changed
outside Commander in the meantime." When Commander no longer has that game profile:
"A game profile on the DisplayPad was removed or changed outside Commander in the
meantime." The G703's page normally shows the mouse's new settings right away ("You now see
its current settings."). It has the second sentence of the other pages when you changed
more while a save had no answer yet.

When another game profile took its place on the device, nothing was changed outside
Commander, and Save puts the changes in that other one. The Buttons page then says:
"Deep Dive took Space Trader's place on the KB7. Select Save to put your changes in Deep
Dive, or Discard to throw them away." When Space Trader isn't the one on the
page, the second sentence says whose changes: "Select Save to put your Space Trader
changes in Deep Dive, or Discard to throw them away." Without a name for the other one:
"Another game profile took Space Trader's place on the KB7. Select Save to put your changes
in that game profile, or Discard to throw them away." The popup of a button has the
first sentence only. Both come from `web/buttons/words.js`. The Lighting page saves the
lighting as a whole, so its second sentence says what goes: "Select Save to replace all
lighting in Deep Dive with the lighting shown here, or Discard to throw your changes
away." ("... all lighting in that game profile ..." without a name.) The line always names
the game profile that has the place now, also after yet another one took it, and it goes
when Space Trader is back.

### A button (2026-12-25)

- The three steps of the popup have one form: "What this button shows", "How this
  button looks", "What this button does".
- Under Picture, "On the picture" offers "Nothing", "Text", and, where the device
  can show values, "Plugin". Choose "Nothing" to show the picture alone. The popup
  keeps the text until Save. Use "Reset position" to put the text back at the bottom.
  "Plugin" opens the list of values first. A text that is left empty is saved as "Nothing".
- On either tab, the preview says "Drag the text to move it." over text or a plugin
  value and "Drag the picture to choose what shows." beside it when the picture can move.
- "When to run" has the choices "When you press it", "After you hold it", and "While
  you hold it".
- A dangerous action asks before one press runs it: "Turn off holding for this
  button?" with the button "Turn off holding". After a move it has to be held again, and
  the line under the cards says so: "You have to hold this button again before it runs,
  because it moved.", or "You have to hold these buttons again before they run, because
  they moved."
- Under Plugin, one list has everything the plugins offer. The columns "What you'd see
  now" and "When you press it" say what a line does. The second one names the choice,
  such as "Toggle", or says "You choose", "Runs right away", or "Runs after you hold the
  button". A column that no line needs is left out.
- "You choose" opens the choices under "Choose what happens when you press the button."
  The last one is "Nothing", unless the button would show nothing either.
- The field with the choice is "From the plugin". One line under it always says what a
  press does: "Pressing this button runs Landing gear: toggle.", "Holding this button
  for 1.5 s runs Eject.", "Pressing this button does nothing.", or "Pressing this button
  still runs your own step. You can change it under What this button does." ("... your
  own steps. You can change them under What this button does.")
- "Text before the value" and "Text after the value" stand around a plugin's value.
- The switches "Show text" and "Show frame" stand above everything in "How this
  button looks", for every button that isn't a picture. The rows under them are "Icon",
  "Icon size", "Icon color", "Text color", and "Font". A row with nothing to act on is
  hidden, and its choice comes back with it. The card names the color "Icon color" too.
- "More icons..." opens the same kind of list as Plugin: a search field and groups. First
  come "Standard icons" and "From a file" under "Commander", then the groups of each
  plugin. The name of the icon under the pointer or the arrow keys stands at the bottom
  of the popup.
- In every list with plugins, a plugin's name is a heading that folds and unfolds, with a
  small arrow before it. With one plugin it is open. With more, only the one with the
  chosen thing is open. Searching also looks in what is folded.
- When the text is off, the card has the line "Text" with "None" and no line "Font".
  Under "Text on the button" stands "The text is off. You can turn it on under How this
  button looks."
- When the text is off and there is no icon, the bottom of the popup says "This button
  would be empty. Turn on the text, or choose an icon.", and Save is off.
- Turning off the text hides the text fields, text color, and font. Turning it
  back on restores the saved text, including the words around a plugin value.

### The Buttons page (2026-12-25)

The Buttons page is the same for every device that has buttons to set up. The
texts of the page, of its popup, and of the dialog of Copy to... and Move to...
stand in one file, `web/buttons/words.js`. None of them holds the name of a device:
a sentence that needs one takes the name the device has now. A line that is true
for one device only stands with that device's page.

- The page says what is set in two cards, "What this button shows" and "What this
  button does", each with **Change**. A line in a card is a label and a value; what
  isn't there reads "None", and an empty spot "Nothing".
- The popup has the same headings over its steps. **Next** goes on, **Save**
  saves the button, **Cancel** drops what was changed, and **Back** goes back.
- A problem with a field stands under that field, any other at the bottom of the
  popup.
- With several buttons selected, the same page and popup speak of "these buttons", and
  the popup says how many: "How these 3 buttons look". A value that isn't the same
  for all of them reads **Mixed**, never "various" or "multiple". In the popup, Mixed is
  the first choice, and it means that each button keeps its own.
- The first line of the card names what the buttons show: "Text", or "Text or plugin"
  and "Text, plugin, or picture" when they don't show the same kind.
- What can't be changed for several says what to do, in the place of Change: "Select
  one button to change this." A button that would be empty without its text keeps it:
  "Discord keeps its text, because it has nothing else to show."
- A problem with one of several buttons starts with the name of that button: "Gear: This
  text doesn't fit on the button. Shorten it."
- "3 buttons selected" stands beside the picture, also for a screen reader.
- The line under the cards says "Drag one of these buttons to move both. Hold Ctrl
  while you drag to copy them." With three or more it says "move all 3".
- The menu of a spot offers Copy, Paste, Copy to..., Move to..., Delete, and Select
  all. Undo stands beside Save and Discard in the save bar.
- When the buttons don't fit, the bar says why. For example, "Could not paste 3
  buttons. This page has only 2 empty spots." A failed copy can also say "Could
  not copy the button. The spot you chose is taken." For a game profile: "Could not
  move 3 buttons. All spots in that game profile are taken.", "... Desktop has no page
  with enough empty spots.", or "... Desktop has only 2 empty spots."
- After several buttons went to another page, game profile, or device, the bar says
  where: "Moved 3 buttons to Desktop, page 1." On another device: "Copied 3 buttons to
  Desktop on the DisplayPad." The page number stands there only when the device has
  more than one. After Delete: "Deleted 3 buttons."
- The dialog for several buttons has the heading "Copy 3 buttons to" or "Move 3 buttons
  to". Its line says "Choose an empty spot. The preview shows the result.", or "Choose
  a spot. ..." where they can swap. When they don't fit: "This page has only 2 empty
  spots. Choose another page or game profile." or "These buttons don't fit anywhere else
  on this page. Choose another page or game profile."
- What several buttons lose is said once: "The KB7 can't show plugin values, so those
  buttons show only their name and icon." A button that only shows a value stays behind,
  and the others go: "One button only shows a plugin value, so it stays where it is.", or
  "2 buttons only show a plugin value, so they stay where they are." For a copy:
  "... so it's left out." or "... so they're left out." Afterward: "The KB7 can't show plugin
  values, so one button that only shows a value stayed where it was.", or "... so 2 buttons
  that only show a value stayed where they were." For a copy: "... was left out." or
  "... were left out."
- Any other button without a step stops all of them: "Could not move 3 buttons. Gear has
  no steps. Add at least one first." When one changed before its turn: "Could not move 3
  buttons. One of them changed in the meantime."
- A new button gets its text from its first step until the user types one. A plugin's
  action with choices gives the action's name with the choice under it:
  "Gravity compensation", and "On" on the second line. The choice "Toggle" gives
  the name alone; "Toggle all" says more than that, so it stays. This goes for every
  such action, also when all of it fits on one line, so that the buttons of one
  action look alike. The name of an action without choices gets the small text
  size when it's too long, then two lines, and only then loses words in the middle.
  The text of a button that is there already never changes by itself.
- The lines under the cards are one sentence each: what a save did, what was
  left out or shortened on the way to another device or game profile, and the hints
  about selecting and dragging. Each says why and what happened: "The text didn't fit on the
  button, so it was shortened to "Distance left to"." Each shortened text has its own
  line. When more buttons get the same one, it says how many: "The text didn't
fit on 2 buttons, so it was shortened to "Distance left to" on each of them."
- A game profile that can't be read is named: "Could not read the game profile Space
  Trader.", and with its device when it isn't the one on the page: "Could not read the
  game profile Desktop on the DisplayPad." The reason follows.

### A device page

Every device page has the same parts where the device has them, in this
order: Buttons, Lighting, Sensitivity (mouse), Mixer (KB7),
Screen (KB7, DisplayPad), Advanced. The Advanced tab is always last and holds
what users rarely need. This is the standard for every device, also for one
added later:

- A device with settings per game profile has the row of game profiles above
  its tabs, on every tab, with a dot on the active one. A device that keeps the
  profiles itself, the KB7 today, has a number for each of its places there, "+" on a
  free one, and the count of its places. The G703 and the motherboard have no settings per
  game profile, so they have no row.
- The heading, the line under it, Rename, the row and the tabs stand in the same
  place and look the same on every tab of a device, in a window of any width. They
  look the same on every device, and stop at 1100 px in a wide window, as the
  Buttons page does.
- On a page with that row, a setting that is the same in every game profile says
  so at the end of its explanation: "This applies to all game profiles." The
  Advanced tab doesn't say it: its cards are about the whole device or a Windows
  service, and restoring the default settings changes no game profile in
  Commander.
- Its cards come in this order: Defaults, Factory reset, then the card of the
  vendor's Windows service. A device has only the cards it needs. A device
  without any has no Advanced tab.
- The service card has the service as its heading ("Mountain's Base Camp
  service"), and under it the sentence, the "?" and the power button of the
  vendor-service notice. It shows whether the service runs or is turned
  off. When the service is not installed there is no card.
- The vendor-service notice on the other tabs shows only while the service
  runs. When the service is turned off the notice is gone, and the Advanced
  tab is where users turn the service on again. The Advanced tab shows the
  card and not the notice too.
- The tab and the card come from one piece of code for every device
  (`advancedTab` in `web/tabs.js`, `card` in `web/service.js`).

The Everest Max's Media dock tab (2026-12-29). Its settings belong to the dock, so the row
of game profiles isn't there. The texts stand in `web/everestdock.js`:

- "The media dock isn't attached. It will get your changes when you attach it." After a
  save "Saved." stands alone then.
- under the menus, while only one is on: "Volume is the only menu that's on. Turn on
  another menu first."
- under a time: "Enter a time of 5 to 3600 seconds."

The Lighting tab says "You haven't set any lighting here yet. Choose an effect to
start.", or "This profile uses Desktop's lighting. Choose an effect to give it its own."

The Defaults card of every device has the same sentences with the
device's name in them:

| Text |
|---|
| Default settings: what Restore default settings puts back on the KB7. |
| Saved 29 Nov 2026 · factory settings |
| Restore default settings |
| Restore the default settings of the KB7? ... |
| The KB7 has been restored to its default settings. |
| ... followed, only when there are notes, by "1 note is in the log." or "2 notes are in the log." |
| Commander hasn't changed the KB7 yet, so it saved the current settings as the default settings. |
| Factory reset the KB7 (only where the device has a factory reset) |

A device whose changes stay in Commander while it isn't connected says so
after a save, in one sentence for every device (`savedLater` in
`web/app.js`): "Saved. The DisplayPad will get your changes when you connect it." While the device is
connected but Commander can't use it, "Saved." stands alone.

While the maker's program has the device, its page says so in two sentences,
the same for every device, and the sidebar's popover has the same two: "Base
Camp is controlling the DisplayPad. Close Base Camp to use the DisplayPad in
Commander.", "RGB Fusion is controlling the X570 AORUS MASTER. Close RGB Fusion
to use the X570 AORUS MASTER in Commander.", "G HUB is controlling the G703. Close
G HUB to use the G703 in Commander."

The motherboard's page has one tab, Lighting (approved 2026-12-24):

Each part has a card. It uses the effect names and summaries from the
G703's Lighting tab. The color dot goes before the effect. Speed and
brightness appear on their own lines when the effect has those settings.
For example, Breathing at speed 2 and full brightness shows "One breath
every 2.6 seconds" and "100%". At speed 5 it says "One breath every
second". Color cycle at speed 3 says "One cycle every 8.4 seconds".
Off stands alone. The "?" follows "Not set by Commander".

| Text |
|---|
| Gigabyte X570 AORUS MASTER · motherboard (the line under the heading) |
| Fans and strips (D_LED1, D_LED2) |
| I/O cover |
| PCIe lights |
| Fans and strips (LED_C1, LED_C2) |
| Not set by Commander (a part that was never set) |
| About I/O cover (the name of the "?" after it, with the part's name) |
| This part can go dark when another part has a moving effect, such as Breathing or Color cycle. Give it an effect of its own to light it. (the "?") |
| Saved to the X570 AORUS MASTER. |

A device that comes as data has one page for every maker, with one tab, Lighting
(2026-12-30). It has the texts of the Everest Max's and the motherboard's
pages, and these:

| Text |
|---|
| Razer Basilisk V3 · mouse (the line under the heading: maker, name, kind) |
| All parts (before Remove lighting under the drawing of a device with several parts) |
| Logo, Light strip (names of parts; they come with the device's data, never from the window) |
| Saved. (after a save for a game profile that isn't active, while the device is connected) |
| Razer Viper V2 Pro · wireless mouse · battery 82% (a wireless device, and one whose battery Commander can read) |

A lighting controller has the page of a mouse, with a channel in place of each part (approved
2026-12-31):

| Text |
|---|
| NZXT RGB & Fan Controller · lighting controller (the line under the heading) |
| RGB 1 (the name of a channel, as printed on the device; it comes with the device's data) |
| No lights connected (a channel without lights) |
| Not set by Commander (a channel that was never set) |
| Can't be set in Commander yet (a channel with lights that Commander can't set, approved 2027-01-02) |
| No lights are connected to the RGB & Fan Controller. / To set lighting here, turn off your PC, then connect a light strip or a fan with lights to the RGB & Fan Controller. (while no channel has lights) |

- "No lights connected" only shows when the device said so. While Commander couldn't ask yet, every
  channel shows as usual.
- No text here says anything about fan or pump speeds: nobody has measured what they do.

When such a device is held, the notice has a "?" that says how to free it. The first one is
only for a program that keeps running in the system tray; the data says so.

| Text |
|---|
| About Razer Synapse (the name of the "?") |
| Razer Synapse keeps running after you close its window. To close it completely, right-click its icon in the system tray and select Exit. |
| Windows Dynamic Lighting is controlling the BlackWidow V4. / Turn off Dynamic Lighting in Windows Settings to use the BlackWidow V4 in Commander. |
| About Dynamic Lighting (the name of the "?") |
| In Windows Settings, open Personalization, then Dynamic Lighting, and turn off "Use Dynamic Lighting on my devices". |

A device that Commander only reads has a calm notice without a sign, and a card with what
was read. It has no game profiles and no tab. A value that wasn't read has no line.

| Text |
|---|
| Commander can read the Viper V2 Pro, but can't change its settings yet. |
| About changing settings (the name of the "?") |
| Commander only changes settings on a model after someone has tested that model. |
| About this mouse, About this keyboard (the card) |
| Firmware, Report rate |

When the file of the second program is missing, every device that needs it says so, with a
button that gets it. The button is dimmed while it works. A failure is red.

| Text |
|---|
| Commander can't use the Basilisk V3. / Download the missing file (commander-devices-0.5.0.exe) to use it. |
| About this file (the name of the "?") |
| Commander needs this file for some devices, such as those from Razer. The download button gets it from Commander's page on GitHub. If the file goes missing again, your antivirus program may have removed it. |
| Download the file (the button) |
| Downloading the missing file (commander-devices-0.5.0.exe). |
| Could not download the missing file (commander-devices-0.5.0.exe). / Check your internet connection and try again. |
| One of Commander's files is missing. (the sidebar's popover, under "Error") |

For another cause the second line of the failure is "The reason is in the log."

RGB Fusion keeps running after its window is closed, and it is a program, not
a Windows service. While it runs without a window the page shows the
vendor-service notice, in the same form as on the other devices, with these
words in place of the ones that say "service" (approved 2026-12-24):

| Text |
|---|
| Gigabyte's RGB Fusion (RGBFusion.exe) is running in the background. |
| Turn RGB Fusion off (the power button) |
| About RGB Fusion (the name of the "?") |
| RGB Fusion only controls lighting and keeps running after you close it. Turning it off stops it and keeps it from starting with Windows. Opening it again undoes that. Windows asks for permission. You only need it for lighting Commander doesn't control, such as memory. Select the ? to read more. (the "?" on hover) |
| You didn't allow the change at the Windows prompt, so RGB Fusion is still running. |
| Gigabyte's RGB Fusion wasn't turned off and is still running. |
| Gigabyte's RGB Fusion isn't responding. Restart the PC to stop it. |
| Gigabyte's RGB Fusion has stopped, but it still starts with Windows. |

The last sentence is in red like the other failures. It shows only after a use
of the power button, when RGB Fusion has ended but its entry for the next start
of Windows is still there. The power button stays beside it, to try again. The
sentence goes away when the entry is gone, when RGB Fusion runs again (then the
first sentence comes back) and when Commander is started again.

Commander can't turn RGB Fusion back on: opening it does that. So the notice
goes away once it is turned off, and the page has no Advanced tab for it.
When the motherboard's page gets more tabs, the card goes on its Advanced tab
too, as on every device. While RGB Fusion's window is open the page shows the
two sentences above ("RGB Fusion is controlling ..."), without a power
button.

The names of the parts come from the table of motherboards
(`internal/gigabyte/models.go`), never from the window.

A device with a battery has its level in the line under the page's
heading, in the words of the tooltips: "Logitech G703 LIGHTSPEED ·
wireless mouse · battery 95%", and "... · battery 95%, charging" while it
charges. Without a known level the line has no battery part. The words for
a level come from one place in Go (`battery.LevelText`), for the page and
the tooltips alike.

## Marks, colors and layout

### The marks "?" and "!"

- **?** means more explanation of a function. **!** means something is
  wrong, and it explains what to do. Each has one meaning, everywhere in
  the window.
- What is wrong always stands in words beside the "!", for example "not
  responding". Only the "what now" sits behind it. Where there is room,
  such as on a device's own page, the advice is written out.

### Colors, icons and motion

- Colors are held against WCAG 2.2 AA in the dark and the light theme: text
  4.5:1; icons, control borders and state marks 3:1. A state is never shown
  by color alone. Measure from rendered colors.
- Icons are welcome, but no pill shapes, and only existing color variables.
  A sign stays rare so that it means something: no mark of approval on
  every row that is fine.
- Motion only draws attention to a problem: a few pulses, then still. None
  with reduced motion.

### Notices and one form

- A notice is one card, one line per sentence, with small square icon
  buttons to the right of the text, never under it.
- Before writing a text, a notice or a control, find the existing one of
  that kind and use its exact form for every device. The vendor-service
  notice is the model: "[Vendor]'s [name] service ([name in Windows]) is
  running." Where the maker has a program instead of a service, only the words
  that say "service" differ; they are fields of the device's entry in
  `web/service.js`.
- A fact that the window and the system tray both tell comes from one Go
  function, so the two can't differ: `control.UnplugTextFor`,
  `control.SavedTextFor`, `control.UpdatedText` and `control.LogFailedText`.
  The window shows the sentence Commander made and never words it again.

### Layout

- Layout must hold for any device and any name: users rename devices, more
  devices will come, and themes may change fonts. A fit problem is never
  solved with an exact fixed size.
- The sidebar has a minimum width, its edge can be dragged and the width is
  remembered. Content never sets the width. Text that does not fit is cut
  with "…" and shown in full on hover.
- Before designing a control or a layout rule, look at how common
  applications (Explorer, Discord, VS Code) solve it and use that.

## Decisions (2026-12-01)

1. **"your Commander settings"**, not "Commander profiles", with the
   button "Restore Commander settings" on every device. "Commander profiles"
   would mean two things once the mouse is in.
2. **"Save to the KB7"** in the system tray menu, in place of "Apply buttons": the
   same verb as the window.
3. **"Cancel"** is the negative button of every question, except "Keep
   editing" in the save bar, which is not a question about the
   device.
4. **"factory settings"** also in the line under the saved default
   settings, in place of "factory layout".

## Further decisions (2026-12-01)

5. The Desktop entry of the sidebar says "active" when it is active, not
   "default · active": "default" there meant something else than default
   settings.
6. Progress lines use "Saving": "Saving buttons: profile 2 of 3", "Saving
   lighting and names", "Restoring default settings: profile 2 of 5".
   "Sending pictures to the KB7: 7 of 13" stays.
7. The Defaults card of every device opens with "Default settings: what Restore
   default settings puts back on the KB7." (with the device's name). The line
   under it says where they come from.
