# One profile on every device

Status: approved. Steps 2, 3 and 4 of "Order of building" are built for the
KB7 and the DisplayPad (see "As built"); step 5 is not. The G703 as a
device that holds profiles is a later round.

## The problem

A profile in Commander is two things today, and they show.

- A game profile has a name and points at a slot of the KB7. That slot has a
  name of its own, which is what the keyboard's screen shows. Renaming the
  game profile leaves the keyboard's name as it was: Desktop renamed to
  Desktop5 still reads "Desktop" on the KB7.
- Several game profiles can point at one slot, and a game profile can point
  at none ("(don't switch)").
- The G703 has room for five profiles and Commander uses one. Its row on a
  game profile page says "(don't switch)" and nothing is behind it.
- The DisplayPad already works the right way: its buttons belong to the game
  profile, and a rename takes them along.

Users make their profiles in Commander. For them a profile is one thing, and
it has one name wherever it shows.

## The model

1. **A profile is one thing with one name.** It is made, renamed and deleted
   in Commander, in one place: its page in the sidebar.
2. **A profile is on a device or it is not.** On a device it has a place of
   its own there, with its own settings for that device: keys, buttons,
   lighting. Two profiles never share a place.
3. **Every device shows how many profiles it holds.** The KB7 holds five.
   The G703's memory describes five (see "To measure first"). The DisplayPad
   keeps nothing itself and has no limit.
4. **When there are more profiles than places, the user chooses** which
   profiles are on the device. Commander never picks one to drop.
5. **One profile is the default profile, and the user chooses which.** It is
   what shows when no game runs, what a new profile is a copy of, and what a
   device shows for a profile that is not on it. Today this is always
   Desktop. The default profile is on every device and cannot be taken off or
   deleted.
6. **A profile that is not on a device uses the default profile's there.** This
   is the DisplayPad's rule today, and it becomes the rule for every device.
7. **One profile is active, and every device follows it.** A game that
   starts, a button step and the device chosen under "Follow the profile of"
   all switch the one profile; each device then shows its own part of it.

## What each action does

| Action | Commander | KB7 | G703 | DisplayPad |
|---|---|---|---|---|
| Make a profile | the profile, as a copy of Desktop | a free place gets Desktop's keys, buttons and lighting under the new name; with no place free the profile is not on the KB7 | the same, once measured | Desktop's buttons until it gets its own, as today |
| Rename | one name | the name on the keyboard and its screen | a name only if the mouse turns out to keep one | nothing to do, it shows no name |
| Take off a device | the settings for that device are kept in the configuration folder | the place is free; the keyboard shows Desktop while the profile is active | the same | does not apply |
| Put on a device | the kept settings come back, or Desktop's when there are none | written to a free place | the same | does not apply |
| Delete | the profile leaves the window; its files are kept unless the user ticks the box to delete them too | its place is free | its place is free | its buttons are kept or deleted with the rest |
| Load a kept profile | under New: a profile that was deleted from the window comes back with everything it had | a free place, or not on the KB7 | the same | its buttons are back |
| Switch | one active profile | switches to its place, or to Desktop's | the same | shows its buttons, or Desktop's |

Things that follow from this:

- **The name and the short name.** The KB7 stores a name of at most 19
  printable ASCII characters and its screen shows fewer (to measure: a name
  as long as StarCitizen lost letters). A profile has its name, and beside
  it an optional short name for screens, both on the profile's page. A
  device with a small screen shows the short name when there is one and the
  name otherwise. The short name is limited to what the screen shows.
- **"Name on the KB7" goes.** The KB7's Profile tab loses its name field and
  the line "Empty means: leave the KB7's name as it is.".
- **Button steps keep working after a rename.** A "Switch game profile" step
  names the profile by its name today and stops working when it is renamed.
  It will refer to the profile itself.
- **A place the keyboard has and Commander does not use** stays as it is.
  The profile key on the keyboard still passes it; nothing follows it.
- **"Follow the profile of" stays** as the user's own choice of which device
  leads. The G703 joins the list only if the mouse can change profile by
  itself (to measure).

## Deleting and loading

Deleting a profile asks first. The question has a box, not ticked, to
delete the profile's files from the disk as well. Without it the profile
only leaves the window and the devices: its files stay in the configuration
folder, and New offers to load a kept profile next to making a new one.

## The main device

Which device leads a switch is the user's choice too: the main device. It is
"Follow the profile of" today, with None and the KB7 to choose from. It
stays one setting, and every device that can change profile by itself can be
chosen.

## The limit on the page

On a profile's page, "What each device does" gets one row for each device
that holds profiles. The row says whether the profile is on the device and
how many of the device's places are in use, and has the button to put it on
or take it off. With all places in use, the row says so and names what to do:
take another profile off first. Taking a profile off asks first, since the
device loses it until it is put back.

The device's own page lists the profiles that are on it, as the KB7's chips
do today, with the same count.

## Existing configuration folders

Nothing is lost and nothing changes on a device until the user saves.

- **Names that differ.** The profile's name in Commander wins and is written
  to the keyboard: Desktop5 over "Desktop", StarCitizen over "SC". A name
  that does not fit the limit is shown with the request to shorten it; until
  then the keyboard keeps its old name.
- **Profiles that share a place.** The first in the list keeps it. Each of
  the others goes off the KB7 with its own copy kept, even when a place is
  free: the keyboard may hold something of the user's own there. The page
  says so, and "Put on the KB7" brings the copy back.
- **Profiles with "(don't switch)".** They are not on the KB7. The behavior
  changes here: the keyboard used to stay where it was, and now shows
  Desktop while such a profile is active.
- **Files.** The KB7's settings of a profile are found by the profile, not
  by a slot number, so that a profile can leave a device and come back. The
  folder is rewritten on the first save from the window, with the old files
  in `backup/`, as the earlier migration did.

## To measure first

On real hardware, each only after a "start", with the stored defaults as the
way back. The firmware is never touched.

KB7:
- measured on 2026-12-07: the screen cuts a name by its width, not by a
  number of characters. "StarCitizen" and "Star Citizen" show in full;
  "ABCDEFGHIJKLMNOPQRS" shows as "ABCDEFGHI...". A limit in characters
  cannot say whether a name fits, so the page says that the screen cuts off
  a name that is too wide, without promising how it shows the cut;
- whether the names can be written without stopping the keyboard's loop, so
  a rename does not take a full save;
- what a place keeps after Commander stops using it.

G703:
- whether a second profile can be enabled and written, and read back;
- whether Commander can switch between two profiles, and how long it takes;
- whether the mouse keeps a name for a profile;
- whether anything on the mouse changes profile by itself;
- what Logitech's software does to such profiles when it starts.

Until the G703 is measured, its row keeps saying what is true today.

## Texts

Proposed, for approval. No text names a device by itself: `{device}` is the
name of the device the row or the question is about, so every module that
holds profiles gets the same texts. `{name}` is the game profile, `{default}`
the default profile, `{n}` and `{max}` numbers that the device's module gives.

| # | Where | Text |
|---|---|---|
| 1 | Profile page, card "Name", second field | Short name |
| 2 | Under that field | Shown on devices with a small screen. Leave it empty to use the name. A name that's too wide gets cut off. |
| 3 | Profile page, the default profile, under the cards | This is the default profile. It shows when no game runs, and a new game profile starts as a copy of it. |
| 4 | Profile page, any other profile, button | Make this the default profile |
| 5 | Question for 4 | Make {name} the default profile? It shows when no game runs, and {default} becomes an ordinary game profile. |
| 6 | "What each device does", device row, on the device | {device} · Uses this profile's settings |
| 7 | The same row, not on the device | {device} · Uses {default}'s settings |
| 8 | In the row | {n} of {max} profiles in use |
| 9 | Button in the row, on the device | Take off the {device} |
| 10 | Button in the row, not on the device | Put on the {device} |
| 11 | Put on, with no place free | The {device} holds {max} profiles and all {max} are in use. Take another game profile off the {device} first. |
| 12 | Question for 9 | Take {name} off the {device}? Its settings for the {device} are kept in Commander. The {device} shows {default} while {name} is active. |
| 13 | Question for Delete | Delete {name}? This removes it from Commander and from every device. |
| 14 | Box in that question, not ticked | Also delete its files from the disk |
| 15 | Under the box | If you leave this off, its files stay on the disk, and you can load the game profile again from New. |
| 16 | New, second choice | Load a kept game profile |
| 17 | New, nothing kept | No kept game profiles. |

The short name is one field for the profile. A device's module says whether
it shows names on a screen and what a name may hold there; the field's
limit is the tightest of the devices that are switched on.

Texts that stay as they are: "Name", "What each device does", "Switch to
this when", "When the program ends: back to {default}.", "DisplayPad · own
buttons", "DisplayPad · {default}'s buttons", "Follow the profile of" (the
choice of the main device), "Duplicate", "Delete", "Cancel".

Texts that go: "Name on the KB7", "Empty means: leave the KB7's name as it
is.", "(don't switch)" as a choice for the KB7, "{name} (slot {n})",
"Profile {n} (slot {n})", "New profile (slot {n})", "Used by: ...", "No
game profile uses this profile.", "Shown when no game runs.".

## Order of building

After approval of the whole, and each step with its own check in the real
window:

1. The KB7 measurements.
2. The files: settings by profile, and the rewrite of an existing folder.
   Nothing visible changes.
3. One name: the limit, the name written to the keyboard, the Profile tab
   without its name field, button steps that survive a rename.
4. One place for each profile: on or off a device, the count, the choice,
   Desktop's as the fallback, making a profile as a copy of Desktop, a
   delete that leaves nothing behind.
5. The G703 measurements, and then the G703 as a device that holds
   profiles.

## Decided

- A new profile starts as a copy of the default profile.
- A profile has a name and an optional short name for screens.
- A profile that is not on a device shows the default profile there.
- Deleting keeps the files unless the box is ticked; New can load a kept
  profile.
- The short name is one field for the profile, not one for each device.
- "Follow the profile of" keeps its name; it is the choice of the main
  device.
- The G703 comes later.

## As built

Steps 2, 3 and 4: the files, one name, the default profile, deleting and
loading, and one place for each profile on a device. Texts 1 to 17 are in
the window.

### The files

- The KB7's settings of a game profile are in
  `kb7/profiles/<game file name>.toml`, named after the game profile's file
  in `games/` in lower case (`desktop.toml` for Desktop). Such a file holds
  what a layout held, without `name`: the name on the keyboard comes from
  the game profile. `[devices] kb7` in the game file stays the slot the
  profile has on the keyboard, and two game profiles never have the same
  slot.
- A folder with layouts in its root and no `kb7/profiles/` is read as before
  until the first save from the window, which rewrites it. Loading never
  rewrites or repairs anything by itself, and the rewrite writes nothing to
  a device; the next Apply does.
- The rewrite:
  - runs the older migration (layouts to game profiles) first when the
    folder still needs it;
  - gives each slot to the first game profile on it by the `order` in the files,
    Desktop first; that game profile gets the layout as its file;
  - gives a game profile a short name when the layout's name differs from
    the game profile's name (case counts) and it has no short name yet;
  - takes every other game profile on that slot off the KB7 with its copy
    kept, even when a slot is free. The default profile comes first in the
    list, so it always keeps its slot;
  - makes a layout that no game profile used a game profile without a
    program, named after the layout's name, or "Profile N", made unique;
  - puts every old file it replaces in `backup/`;
  - leaves a folder that already has `kb7/profiles/` alone.
- The rewrite is staged in `kb7/.rewrite/` with a `ready` mark, and
  `kb7/profiles/` appears in one rename. A rewrite that stops half way is
  finished by the next save. A test stops it at every write and rename and
  checks that the folder still loads and ends the same as an uninterrupted
  rewrite.
- `kb7screen` reads both forms.

On a copy of a real folder (Desktop renamed to Desktop5, StarCitizen,
DayZ): Desktop5 got the short name "Desktop" and `kb7/profiles/desktop.toml`,
StarCitizen kept its 13 buttons in `kb7/profiles/starcitizen.toml` without a
short name (its layout was called StarCitizen too), DayZ got
`kb7/profiles/dayz.toml`, and the three old layouts went to `backup/`.

### One name

- A game profile's page has the field "Short name" under its name. The
  keyboard gets the short name, or else the name made to fit. A short name
  longer than 19 characters or with other than printable ASCII is refused at
  the field with the texts the KB7's name field had.
- A rename or a new short name of a game profile on the KB7 is a change for
  Apply; of one that is not on the KB7 it writes nothing to the keyboard.
- The KB7's Profile tab has no name field. The names in the window, the
  KB7's chips included, are the game profiles' names.
- Two game profiles never have the same place on the KB7; the store
  refuses a place another game profile has (see "One place for each
  profile").
- A rename changes every "Switch game profile" step that names the old name,
  in the KB7's and the DisplayPad's files, also while the device is switched
  off (since 2026-12-27). Steps are still matched by name, without regard to
  case.
- A game profile switched to by hand (chosen on the KB7 or by a step) stays
  the active one when it is renamed: once found, the switch holds the game
  profile's file and program, and is looked up by those. Before, the loops looked
  for the old name after the save, logged that no game profile had it, and
  every device but the KB7 fell back to the default profile. The log line
  that names the profile the KB7 stays on after an Apply now gives the
  name the Apply wrote.
- New on the KB7's page makes a game profile without a program. Duplicate and
  Delete stood there too until 2026-12-25 (see "Duplicate").
- Desktop stays Desktop: it is shown when no game runs and cannot be
  deleted, until another game profile is made the default profile (see "The
  default profile").

Differences from the text above:

- "Names that differ": a name on the keyboard that differs from the game
  profile's becomes its short name, so the keyboard keeps showing it, rather
  than being replaced by the game profile's name.
- A game profile without a program can only be made by the rewrite, by
  Duplicate and by New on the KB7's page; New in the sidebar still asks for a
  program.
- A game profile on "(don't switch)" kept the behavior of before until
  step 4, which made it a game profile that is not on the KB7.

### The default profile

- `profiles/settings.toml` says which game profile is the default profile:
  `default = "games/sc.toml"`, the default profile's file. A folder without the
  file, as every folder before this step, has Desktop
  (`games/desktop.toml`) as its default profile. Loading never writes the
  file; **Make this the default profile** does.
- A choice that names no game file that can be the default profile (a file
  that is gone, a game profile that is not on the KB7, a path outside
  `games/`) loads, with `games/desktop.toml` as the default profile; a folder
  without that file then has none, as a folder that never had one, and the
  next save pins Desktop as before.
- The default profile has a KB7 profile and no program. Making a game profile
  the default profile removes its program; a program left in the default
  profile's file (a save that stopped half way, or a file edited by hand)
  is not used. The choice is written first and the game file after it, so
  the folder means the same at either point.
- The default profile of before becomes an ordinary game profile without a
  program: it can be deleted, given a program, or taken off the KB7.
  `games/desktop.toml` that is not the default profile is an
  ordinary game file; without a name it is still called Desktop.
- The default profile cannot be deleted; the refusal names it ("Star Citizen
  can't be deleted.").
- In the window the default profile's page stays the page "desktop", first in
  the sidebar under its own name. Its page has text 3 under the cards in
  place of "Shown when no game runs.". Another game profile's page has
  text 4 when the game profile is saved and on the KB7; it asks text 5 in
  the window's question with the action's wording on its first button and
  "Cancel", as the Defaults tab and Settings ask. Unsaved changes on the
  page are saved first; then the window opens the default profile's page.
- The texts that spoke of Desktop as the fallback ("When the program ends:
  back to Desktop.", the DisplayPad's rows on a game profile's page and the
  line of the DisplayPad's Buttons tab) put in the default profile's name, as
  they did for a renamed Desktop.
- A new game profile on the KB7, from New in the sidebar or New on the
  KB7's page, gets a copy of the default profile's KB7 file (empty when the
  default profile has none), and so does a game profile put on the KB7
  later without a file of its own (see "One place for each profile").
- The DisplayPad shows the default profile's buttons when no game runs and
  for a game profile without buttons of its own; Desktop, once ordinary,
  shows its own buttons, or the default profile's while it has none. Nothing
  is copied on the DisplayPad, as the table above says.
- The default profile is chosen only among game profiles on the KB7, so with
  the KB7 switched off or never seen only a game profile that still names a
  KB7 profile can become the default profile.
- On a game profile that is not on the KB7 the button is hidden. That was
  open until the rest of step 4; it is settled without a text of its own:
  the KB7's row right above it says "KB7 · {default}'s profile" and offers
  "Put on the KB7", which is the way to it. A game profile taken off in
  the page and not saved yet has no button either. The store keeps its
  rule: the default profile is on the KB7.

### Duplicate (2026-12-25)

Game profiles are managed in one place, the game profile's own page. The KB7's
Profile tab is gone, and Duplicate stands beside "Make this the default
profile", also on the default profile's page. The page of New has none.

- **What it copies.** The game file without its program, the KB7 file and the
  DisplayPad file. The G703 and the motherboard have no settings per game
  profile, so there is nothing of theirs to copy. This holds while the KB7 is
  switched off too. In a folder with its layouts still in the root, the copy's
  KB7 settings wait in `devices/kb7/copies/` until the rewrite. A KB7 file that is missing gives the copy the default profile's. A game profile without
  DisplayPad buttons of its own gives a copy without them. A dangerous plugin
  action has to be held again in the copy (`confirm_off` is not copied).
- **The name** gets " copy", then " copy 2". A short name gets the same
  ending when it fits in 19 characters; otherwise the copy has no short name
  and the KB7 shows its name.
- **The place on the KB7.** The copy of a game profile on the KB7 gets the
  lowest free place. With every place in use, or when the original isn't on the
  KB7, the copy is off it, and its KB7 settings are kept in
  `devices/kb7/profiles/<copy>.toml`, as after Take off. Put on uses them.
- **Unsaved changes** are asked about first, by the save bar: the copy is made
  of the game profile as it is saved.
- **After it** the page of the copy opens with the name selected, so a new name
  can be typed at once. When another page was opened meanwhile, or something was
  typed, the window stays there and the copy is only in the sidebar. A failure
  then also shows at the top of the page that is open.
- **Twice.** The button waits while a copy is made, and the second click of a
  double click does nothing. Two copies asked at the same time are made one
  after the other, each with its own name and place.
- **A failure** leaves nothing of the copy behind.

### Deleting and loading

- **The question.** Delete on a game profile's page asks text 13 in a dialog
  over the page, in the look of the work dialog: the page dimmed behind it,
  the question as its heading (the dialog is labeled by it), the box of
  text 14 with text 15 under it, then "Delete" (red) and "Keep", the words of
  the question before. The box is not ticked each time the dialog opens, and
  the focus starts on Keep. Tab and Shift+Tab go round the box and the two
  buttons; Keep and Escape close it without a delete, and the focus goes
  back to Delete. While the delete runs, "Delete" reads "Deleting" and the
  dialog stays. A refusal closes it and shows under the page's buttons, as
  before.
- **Delete on the KB7's page** (gone since 2026-12-25) deleted a game profile without a program
  (one that New or Duplicate there made), with the same question.
- **Without the box** the game profile leaves the folder: it is no longer in
  the sidebar, on a KB7 profile, shown on the DisplayPad, or a target of a
  switch. Its KB7 profile is free, as after any delete; the change is an
  Apply. Its files move into `kept/<name>/` at the paths they had:
  `kept/sc/games/sc.toml`, `kept/sc/kb7/profiles/sc.toml`,
  `kept/sc/displaypad/sc.toml`. `kept/` is a folder of its own in the root
  because loading reads only the root's `*.toml`, `games/`, `kb7/`,
  `profiles/settings.toml` and `displaypad/`, so nothing in `kept/` is ever
  taken for a game profile or a layout; `backup/` is for copies that are
  restored by hand, and `kb7/.rewrite/` belongs to the rewrite. The game
  file is moved there in one rename after the other two are copied, then
  those two are removed: a delete that stops half way leaves a folder that
  loads, a kept folder without its game file is not listed, and a copy left
  in place is a file that no game profile uses.
- **Two kept game profiles with one file name** never overwrite each other:
  the kept folder is named after the game file, and numbered when that
  name is taken (`kept/sc/`, then `kept/sc-2/`).
- **With the box** the files go to `backup/`, the game file too: until
  2026-12-25 only when it was written by hand, except on the KB7's page. The
  page then says where they went. The DisplayPad file now goes to `backup/`
  with them; before this step it stayed in `displaypad/`, unused.
- **A device that is switched off** keeps its file where it is, with or
  without the box: the KB7 file stays in `kb7/profiles/` and the DisplayPad
  file in `displaypad/`, each a file that no game profile uses, and loading
  the game profile under its old file name finds it there again.
- **Load a kept game profile** (text 16) is the second part of New's page:
  the kept game profiles by name, each a small button; text 17 when there
  are none. Choosing one asks about unsaved changes first, as leaving the
  page does, puts it back with its files and opens its page. Loading:
  - puts every file of the kept folder back, the DisplayPad file also while
    the DisplayPad is switched off: it comes back as it was and no file of
    `displaypad/` that is there changes. The KB7 file and the DisplayPad
    file are written first and the game file after them; then the kept
    folder goes;
  - keeps the game file's name, unless a file of that name is in `games/`
    (or in `kb7/profiles/` or `displaypad/` while the kept folder holds such
    a file too): then the files get the next free name, as a new game
    profile gets one (`sc-2`). `games/desktop.toml` is never given back, so
    a deleted Desktop that had become an ordinary game profile comes back as
    `desktop-2`;
  - on the KB7, as the table above says, gives it a free place: the KB7
    profile it had when that is free, else the lowest free one, else it is
    not on the KB7 with its KB7 file kept. A game profile on the KB7 without
    a KB7 file gets a copy of the default profile's, as a save gives (an
    empty one before step 4 was finished). In a folder whose layouts
    are still in its root (the KB7 switched off since before the rewrite) it
    keeps the profile it had when that is free, and is otherwise not on the
    KB7;
  - refuses a name or a program that another game profile has now with the
    sentences a save gives ("Another game profile is called SC.", "Star
    Citizen already switches on StarCitizen.exe."), under the list after
    "Could not save:"; nothing is written.
- The window's calls: `deleteGameProfile` takes `files`;
  `keptGameProfiles` lists the kept game profiles and `loadGameProfile`
  loads one, with the answer of a save and the id of its page. Loading the
  folder, the window's view of it and the list write nothing.
- A "Switch game profile" step that names a deleted game profile does what
  it did: the step still switches to that name, no game profile has it, so
  the KB7 stays where it is (the log says so once) and the DisplayPad shows
  what the running programs choose. The Buttons page keeps listing the
  name. Once the game profile is loaded again, the step works again.
- Not done here: a deleted game profile's files elsewhere (pictures,
  symbols, fonts) stay where they are, shared as before; a kept game profile
  cannot be deleted from the window, only by removing its folder.

### One place for each profile

- **The rows.** On a game profile's page, "What each device does" starts
  with a row for each device that holds game profiles, then the
  DisplayPad's and the G703's rows as before, and since 2026-12-30 the Everest
  Max's (`docs/design/displaypad.md`). A device module says how many
  game profiles it holds in `module.Info.Places` (the KB7: 5, the
  DisplayPad: 0). The `gameProfile` answer has `places`: per device its id,
  its name as the sidebar shows it, `max`, and `taken`, the places the other
  game profiles are on. The window builds the row from that alone and
  writes no device's name into a text. Today only the KB7 has a row: a
  module with places has no part of a game file yet that says where a game
  profile is on it, and gets its row once it has one. Without the KB7 in
  the window there is no row, as before.
- **What a row shows.** Text 6 or 7, then text 8 counted with the game
  profile as the page has it (a profile taken off in the page and not saved
  yet counts as off), then text 9 or 10, then **Edit** while the game
  profile is on the KB7 and has a KB7 profile there. The default profile's
  row has no button: it is on every device. The G703's row keeps saying
  "G703 · (don't switch)" until the G703 is measured.
- **Put on.** The game profile gets the place it has saved while that is
  free, so Take off and Put on before Save change nothing, and otherwise
  the lowest free place. The game profile's page has no choice of a number;
  that is on the device's own page (see "The places on the device's page"). With every
  place in use the row shows text 11 under it and nothing else changes; the text
  goes with the next change of the page. A place another game profile has
  is refused by the store as before, should the window's view be old.
- **Take off** asks text 12 in a dialog over the page in the delete
  dialog's look, labeled by its question, with "Take off the {device}" and
  "Cancel". The focus starts on Cancel and stays in the dialog; Cancel and
  Escape close it with nothing changed, and the focus goes back to the
  row's button, which after a Take off reads "Put on the {device}".
- **Saving.** Both are changes of the page, as the KB7 choice was: the bar
  of unsaved changes, Save or Discard, the version check and the refusals
  of a save, and Commander then puts the change on the keyboard (an
  Apply). No call is new; `saveGameProfile` sends the place in `kb7`, null
  for off the KB7.
- **The files.** Taken off, the game file loses `[devices] kb7`; its file
  in `kb7/profiles/` stays as it is and no game profile uses it, so its
  place is free and Put on finds the file again, byte for byte. Put on
  without such a file writes a copy of the default profile's (empty when
  that has none) first, then the game file; loading a kept game profile
  does the same. The form of the files did not change: a game file with
  `[devices] kb7 = <n>` is on the KB7 at place n, one without it is not on
  the KB7, in folders of every earlier version, and loading writes nothing.
- **The keyboard.** A game profile that is not on the KB7 shows the default
  profile there while it is active: when its program is the one started
  last (`layout.Config.Choose` returns the default profile's place and the
  game profile), and when it is switched to by hand or by a button's step.
  Before, the running games decided and the keyboard stayed where it was.
  The end of such a game's program is marked in the trace too, since it
  can now cause a switch.
- **A freed place.** A place that no game profile uses any more (its game
  profile was taken off, put on another place or deleted, on its page or
  on the KB7's page) gets the keyboard's factory name back at the next
  Apply: `DEFAULT 01` for the first place to `DEFAULT 05` for the fifth, in
  the one write of the names that Apply makes anyway, logged as any other
  rename. The ledger (`.kb7screen-state.json`) lists under `named` every
  place whose name Apply manages, written when Apply finds a game profile's
  name for it; a place in that list that nothing uses is freed, and leaves
  the list once its factory name is on the keyboard. A place given to
  another game profile before the Apply simply gets that one's name. A
  place Commander never named keeps the name the keyboard has, and so does
  every place of a ledger without the list, as before. Restoring the
  defaults, keeping the keyboard as it is and a factory reset empty the
  list. The buttons of a freed place get their originals back through the
  ledger, as before.
- **Its lighting.** The same Apply gives a freed place its default lighting:
  the lighting table of that place from the snapshot in the defaults folder,
  or the factory one when there is no snapshot, as Restore default settings
  does. The ledger lists under `lit` every place whose stored lighting Apply
  wrote, or found on the keyboard with the colors it would write. A place whose game
  profile has no lighting of its own gets its default lighting too: also when
  that game profile was moved there, so it never shows the lighting of the one
  before it. A place given to another game profile before the Apply gets that
  one's lighting. A write that failed is tried again by the next
  Apply. A place that was never in the list keeps its lighting, and so does
  every place of an older ledger until an Apply has listed it.
- **The keyboard on a freed place.** When the game profile the keyboard is on
  moves to another place, the keyboard goes along with it. When that game
  profile is deleted or taken off, the keyboard goes to the place of the game
  profile Commander shows. It does so
  too when a game started or ended during the save. Any other save leaves the
  keyboard where it is, also on a place that was chosen during the save or has
  no game profile. The rule is in `../code/run.md`.
- **New.** The page of New shows the row as the game profile will be
  saved: text 6 with the count when a place is free (it is put on the
  lowest), text 7 when none is. It has no button, as "Make a profile" gives
  no choice; once saved, its own page has the button.
- **The KB7's page** has text 8 in the line under its heading (the state's
  `kb7.places` and `kb7.inUse`). The Profile tab lost the card "Profile"
  with "Slot 3 of 5" and "Used by: ..." or "No game profile uses this
  profile.": every KB7 profile is one game profile's, named on its chip.
  The whole tab went on 2026-12-25 (see "Duplicate"). Since 2026-12-29 the
  chips are the places, with their numbers.

### The places on the device's page (2026-12-29)

A device that keeps game profiles has them in an order of its own: the KB7's
profile key and its screen step through them in that order. The sidebar's
order is Commander's and never causes a write to a device. So the device's
page shows the device's order and is the place to change it. The row is
`web/places.js`; it knows a device by its id, its number of places and the
functions its page gives (`places` in `web/kb7buttons.js`), so another device
with stored profiles gets the same row.

- **The row** has every place from the first to the last, with its number
  before the name. A place without a game profile has its number and "+". The
  chip of **+** alone is gone. The dot stands on the profile that is active on
  the device.
- **A free place** shows one card in place of the tabs: what the place is called
  on the device, which game profile to put there, and the button. New
  makes a game profile as **+** did (`newProfile` with `place`). One that
  was there is saved with this place, as Put on does. The name comes from the
  names the KB7's loop read when it connected (the state's `keyboard.names`);
  nothing is read for it. Without that the first sentence is left out.
- **A game profile without its KB7 file** has the same card, with itself as the
  only choice. The button makes the file (`newProfile` with `place`). Selecting
  a place never writes anything.
- **Moving.** A chip is dragged, or moved with its menu or with Alt and the left
  or right arrow, as a row in the sidebar is (`moves` in `web/roworder.js`). Onto
  a place in use the two change places. A free place can't be moved, and
  doesn't take a button from the grid.
- **Saving.** Moves wait for Save. The bar names the profiles that stand elsewhere
  than on the device, and moving them back leaves nothing to save. While
  something else is unsaved too, the order is the last in the bar's list, and it
  is saved last. `saveProfilePlaces` sends the profiles that moved with the
  version of the places (`store.PlacesVersion`, in the state as
  `kb7.placesVersion`). Another version means that something changed the places
  meanwhile: nothing is saved, and the line above the row says so. Save then keeps the
  user's order; a game profile that came gets its own place or a free one. While
  the configuration folder can't be read, the moves stay and the bar names the
  profiles as they were called before.
- **During that save** nothing on the page can be changed: all but the row and
  the tabs is inert (`hold`). That ends with the save, also when the answer
  stays away. Should the answer still come, the Buttons and Lighting editors
  go along with their profile to its new place, with what was changed in the
  meantime (`renumber`).
- **All or none.** `store.MoveProfiles` writes one game file per profile that
  moved. With more than one it first writes `devices/kb7/moving.toml`, which
  names each file with its old and its new place, and removes it at the end.
  Loading reads the new places from it, so a crash in between leaves every
  profile on its new place and never two on one. The next save finishes the
  game files. A write that fails puts the old files back and removes the record.
  When an old file can't be put back, the record stays, so the move counts as
  saved and the next save finishes it. The record counts only while the game
  files show a move that is half done; `../code/store.md` has the rule. Any
  other record changes nothing and blocks nothing, and the next save removes it.
- **On the keyboard** the Apply writes the places that changed and no other, and
  sends no picture again. A place that became free gets its own name, lighting
  and buttons back in the same way as after Take off (see "A freed place"). The
  keyboard goes along with the profile it is on (`../code/run.md`).
- **The sidebar's order.** While the profiles on the device stand in another
  order than in the sidebar, the row has the button "Use the sidebar's order" at
  its right end, under Rename, with a "?" after it. It puts them in that order on
  the places that are in use, as one move that waits for Save. In a narrow
  window the button and its "?" go to the right end of the profiles' last line, or to
  a line of their own when that one has no room.

