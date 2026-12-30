# plugin

## Fingerprint

- `Fingerprint` doesn't cover NTFS alternate data streams, file permissions or empty folders.
- `holdFiles` opens all files at the same time, so a plugin folder needs one handle per file. After an error it still returns the files it opened by then, and the caller releases them.

## Manager

- `Options.OnChange` and `Options.OnValues` are called from the Manager's own goroutines. While they wait, the plugin's messages wait too.
- `OnValues` is apart from `OnChange` because a changed value doesn't change `List`. Writing out that list for every value took most of the time of a value (0.1 ms with 372 entries). `valuesGap` limits it to 10 calls a second; the DisplayPad draws a key at most 4 times a second.
- `plug.run` is the run that counts and is nil as soon as it has to stop. `plug.latest` is also set while that run is still stopping, which can take `Grace` and a moment more. Until it is done its goroutine reads `plug.man` without the lock, so only change `man`, or start another run, when `latest` isn't alive.
- `wait` has one deadline for the end of the error output and of the program together, from the moment the input is closed. A program that quit can leave another one behind that holds the error output open until the deadline. `exitNotice` is there to see then that the plugin itself had ended, so it isn't logged as killed.
- A plugin that closes its input can go on sending values, so `plug.deaf` stops only its actions.
- On Windows, `startProcess` starts the plugin suspended, assigns it to a job with kill on close, and resumes its first thread. The usual wait gives the plugin time to close. Before the run returns, `endJob` ends the remaining processes and waits for them to exit.
- After a settings read error, `settingsLocked` reads the file again before a switch, a dismissal, an install, or a removal can save it.
- `SetOn` hashes the files without holding `Manager.mu`, because a large plugin takes a moment. After that it checks that the plugin is still the same one.
- `Info.Unseen` is the fingerprint of the files of a plugin that Commander turned off, until `Entry.Seen` is the same. `Seen` ignores any other fingerprint, so an answer about files that changed in the meantime hides nothing. Files that can't be read count as `noFiles`, but only when nothing was seen before: a file that another program has open for a moment then doesn't bring the dot back.
- `readFilesOfOff` reads those files in `Refresh`, because no run does it for a plugin that is off.
- `plug.ran` keeps the last press that ran each action, of every device. A press on a device that shows nothing has no `report`, and still takes the place of an earlier one on the DisplayPad.

## Installing, updating, and removing

- `updates.one` lets one action run at a time, and `updates.gate` keeps the plugins folder to itself. `alone` takes the gate only for the time that files move or a plugin stops and starts, the wait for its hello included. A download doesn't hold it. `replacement.look` therefore runs twice: before the download, and again once the gate is taken.
- `control` gives these actions and the check Commander's own context, because the one of a call ends with its window. `Close` cancels them.
- `UpdateInfo.Files` compares the fingerprint in the update history with the last one Commander made for another reason (`plug.files`). It never reads the files for this. So it is empty for a plugin that is off until it is turned on, and a change by hand shows only at the next start or switch.
- `History.Before` is the fingerprint of the version in `backup/plugins`, but only when Commander installed that one too. Without it, going back to files that someone else put there would count as installed by Commander. `History.Saved` is the same for the copy in `backup/removed-plugins`, and stays when the plugin is gone. An exchange deletes an earlier copy only when its files still match that fingerprint. Otherwise the copy gets the next free number (`Exchange.Prior`, `Exchange.Aside`). A history without `Files` or `Back` is of an earlier version.
- A backup folder that can't be used (`updates.noBackup`) refuses only what moves folders, until the next start. An unfinished exchange (`updates.broken`) holds its own plugin and refuses every action. `Refresh` keeps that plugin in the list, also when its folder is somewhere halfway.
- `Schedule` reads the opt-in setting and the next check time in milliseconds. Failed checks retry after an hour. A game or an unknown process list postpones the check by a minute. Turning the setting off cancels the active check.
- `AutoUpdate` uses the same replacement as Update. It compares the offer with the fresh list and rechecks the fingerprint and the game profiles before the download and again under the gate. If a game starts during the download, the checked archive stays in memory for the retry. Its size and checksum must still match. The unpacked files go through the same checks again.
- `History.Failed` and `History.Skipped` record the highest failed release and the highest one the user went back from. A release fails only on `ErrRejected` or a missing hello. An error of the file system is tried again at the next check, so `validate` compares the files with the zip before it judges the manifest: a file that another program took away isn't the fault of the release. Only automatic updates consult those limits. `History.Failure` supplies the error on Updates when the matching release is still offered.
- `Exchange` is also the journal, so its fields keep their names, and a new field must mean "as before" when it is missing.

## Reading messages

- `fields` reads every field on its own. With a struct, one example of the wrong type would lose the whole hello.
- `readFields` takes a field in other letter case when the exact name is missing, as `encoding/json` does for a struct. Plugins that depended on it keep working. It keeps everything a field was given, with the one that counts first: the last with the exact name, and otherwise the first one. For `confirm`, anything but `false` wins, whatever its place or letter case. Lists that come twice count as one (`entries`), as the second could otherwise name a dangerous action without its `confirm`.
- Reading takes work in proportion to the length of the line, also when it repeats one key thousands of times. The plugin's goroutine sees a stop only between two lines, so a slow line would hold up switching off and quitting.
- `skip` logs a problem once per kind of entry and field, so 190 wrong examples give one line and leave room in the 256 lines of a run.
- `inMenuOrder` sorts the lists here, so every device and page shows a plugin's groups in the same order.

- `cleanText` leaves out what users can't see. The window puts these texts in Commander's own sentences, so a mark that turns the reading direction would turn those too, and a name of only invisible characters would leave a gap where the action is named. A joiner (U+200C, U+200D) stays between two characters, because Persian and some emoji need it.
- `Cuts` measures a value that hasn't come yet as `NoValue`, also while the plugin is off. `Fill` draws "<plugin> is off." then, which says nothing about the user's own text.

## Icons

- `iconSet` is read once per run. The files can't change during a run without the plugin being asked about again, and a flood of hellos then doesn't read the folder each time. A failure to open or read isn't kept: a program can hold a file for a moment, so the next value that names the icon tries again. A file that was read and is no usable icon stays refused for the run.
- `os.Root` opens the icons, so a link that is put in place between the check and the opening can't lead out either.
- A broken PNG is found only when it is asked for: `iconsIn` looks only at the size of the file, so a start doesn't decode hundreds of icons.

## What is in view

- The list goes only to a plugin with `view` in its hello. The guide of v0.3.0-beta.3 and earlier doesn't say that a plugin must ignore a message it doesn't know, so a strict one could stop.
- `sendViewLocked` sends the newest list when it is called again. A full queue only makes it later.

## Dangerous actions

- `Manager.dangerous` keeps every action that ever had `confirm`, also when a later hello leaves it out. In doubt the button is held. Only the first `maxConfirms` of a plugin are saved for the next start. While Commander runs it keeps `maxDangers` of them. Past that nothing is forgotten either: every action of the plugin then counts as dangerous (`dangers.endless`), so a plugin that sends new ids without end costs no more memory and gets no action out at one tap.
- `dangers.forGood` is `"*"` in the saved list: more than Commander keeps came over from portable settings. It has the effect of `endless`, but also after a restart. The saved list then stays as it is, so the mark can't get lost.
- `Info.Held` tells the window which actions are dangerous when the list of actions doesn't: the plugin is off, hasn't sent its hello, or no longer offers the action. It has at most `maxConfirms` ids, or `"*"` when every action counts. Past that number it leaves out the ids that `Actions` marks with `confirm`, and is `"*"` when there are still too many: the window may ask for a hold that Commander doesn't need, but never the other way around. `fitPlugins` in `control` makes it `"*"` when it takes away a list with marks that `Held` doesn't name. Without it the window would show "When you press it" for a button that has to be held.
- `dangersIn` finds the dangerous actions apart from what the hello offers. So a hello that is ignored, two hellos in one message, an entry with two ids and the actions past `maxOffers` offer nothing, but still count as dangerous.
- `Manager.Action` sends only what the hello of this run lists. Before that hello, an update can have made an action dangerous that nobody knows of yet.
- `featureConfirm` promises all of it: the hold on every device, the check in the runner and the repair of a hold that fired after the release. Don't name a feature in `helloOut` that only a part of the devices has.
