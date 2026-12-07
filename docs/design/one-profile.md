# One profile on every device

Status: proposal, not approved. Nothing of this is built. The KB7 and the
DisplayPad come first; the G703 as a device that holds profiles is a later
round.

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
5. **One profile is the main profile, and the user chooses which.** It is
   what shows when no game runs, what a new profile is a copy of, and what a
   device shows for a profile that is not on it. Today this is always
   Desktop. The main profile is on every device and cannot be taken off or
   deleted.
6. **A profile that is not on a device uses the main profile's there.** This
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
  the others gets a place of its own with a copy while places are free, and
  is otherwise not on the KB7; the page says so.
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

Proposed, for approval. `{n}` is a number, `{device}` a device's name.

| Where | Text |
|---|---|
| Profile page, device row, on the device | {device} · on the device |
| Profile page, device row, not on it | {device} · not on the device, shows Desktop |
| Profile page, device row, count | {n} of 5 profiles in use |
| Profile page, button | Put on the {device} |
| Profile page, button | Take off the {device} |
| Profile page, all places in use | The {device} holds five profiles and all five are in use. Take another profile off the {device} first. |
| Question before taking off | Take this game profile off the {device}? Its settings are kept, and the {device} shows Desktop while this game profile is active. |
| Name, too long or other characters | A name has at most 19 characters: letters, digits and common signs. |
| Device page, list of profiles | Profiles on the {device} |

Texts that go: "Name on the KB7", "Empty means: leave the KB7's name as it
is.", "(don't switch)", "{name} (slot {n})", "Profile {n} (slot {n})",
"New profile (slot {n})".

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

- A new profile starts as a copy of the main profile.
- A profile has a name and an optional short name for screens.
- A profile that is not on a device shows the main profile there.
- Deleting keeps the files unless the box is ticked; New can load a kept
  profile.
- The G703 comes later.
