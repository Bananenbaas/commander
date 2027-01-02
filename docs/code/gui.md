# gui

What the scripts of the window need you to know. Scripts without a section here still say it in comments.

## The pages

- `app.js` has one list of pages: the KB7, the game profiles, the G703, the device modules, Settings, and Updates. `app.js`, `pages.js`, and `drawing.js` never say what a page does; they ask all of them, in that order, and a page leaves out what it has nothing to say on. The order is also that of the names in the save bar and of the saves.
- `takes` and `draw` are the only answers that every page has.

  | Answer | When it's asked | Who gives it |
  |---|---|---|
  | `start` | once, when the window opens | KB7, game profiles, G703 |
  | `takes(page)` | to find the page to draw. When none takes it, the window goes to the page it opens on | all |
  | `draw(page)` | at every redraw of that page; gives its parts | all |
  | `editors()` | by the save bar (`unsaved.js`) | all but Settings and Updates |
  | `refresh()` | when a state changed something, and when the window gets the focus: each editor reads again | KB7, game profiles, device modules |
  | `opening(page)` | before a page that was chosen is drawn | Settings, Updates |
  | `visited(page)` | after that | KB7 (Advanced), G703 |
  | `focused()` | when the window gets the focus, after `refresh` | KB7 (Advanced), G703 |
  | `before()` | just before a new state is taken; `stateCame` gets it back | G703 |
  | `stateCame(was, readAll)` | after `refresh`. `readAll`: the window asked for the state itself | KB7 (Advanced), game profiles, G703 |
  | `stopRecording(nodes)` | after every redraw, with what the window shows now | KB7, G703, device modules |
  | `drawn()` | after that: a question goes with its page | KB7, game profiles, G703, Settings |
  | `seen()` | last, and when the window is hidden or shows again | KB7 (Mixer) |

## drawing.js

- `renderMain` puts the open page in the window. Around it come the line of a window without an answer, that of a copy that failed, the line after a save, and the save bar.
- The save bar is drawn once the page is in the window, because Undo looks at which page of buttons shows. After that the pages end their recordings and questions, the bar moves into a popup that asks about its own changes, and the mixer starts or stops.
- `render` puts the focus back on the control with the same `data-key`, or on what took its place: a tab for a notice that went, the row beside a device's row, the plugin after an installed or removed one, or the place of a new KB7 profile. On the page of a device that has no tab now, because the device only reads or is a lighting controller without a channel to set, a control that went leaves the focus to the device's row.
- No redraw runs during a drag, because it would take away the element that is dragged. One follows when the drag ends. `app.js` lets no redraw through before the first state and settings are in.

## pages.js

- Which page is open, and the one the window opens on: the KB7's while the sidebar shows its row, else the first row there, else Settings on the tab where the devices are switched on. The window falls back to it (`goHome`) when no page takes the open one.
- `openPage` is for a page the user chose in the sidebar: it asks about unsaved changes first. `setPage` only changes which page is open; a save that fails, a game profile that got another id, and Edit on a game profile use it and draw themselves.
- Every visit has a number, so an answer to a read of an earlier visit to the same page doesn't count (`shows`).

## frame.js

- The window process itself answers `__theme` and `__height`, without a reply. `__theme` goes out only when the theme that shows changes.
- The window grows to fit the page. When the page or the sidebar is taller than its area, `postHeight` sends the height the inside of the window needs. The window process only makes the window taller, to the height of the screen at most, and stops once the user has sized the window.
- `watchHeight` runs after every redraw. It follows the size of the page and the sidebar, and of each part of the page. It measures once these have been still for a moment.
- A list whose chosen text is cut shows that text on hover. `titleCutList` measures it with a copy of the list that is as wide as its text.
- `refuseFiles` refuses files from outside. Dropped on the page, they would open in the browser in place of Commander. A drag that starts on the page carries no files and is left alone.
- `app.js` calls `refuseFiles` also when the page isn't in Commander's window. `followWindows` and `watchLists` come after that check.

## marks.js

- Each warning triangle needs its own mask id. The cutout lets the background show through in both themes.
- The update arrow stays in place. Its dot appears for an update to Commander, a device, or a plugin.

## devicemarks.js

- A device's row in the sidebar has one of three marks, for every device by the same rule. It comes from the fields of the state, never from its words.
  - `ok`, a green dot: the device works. The KB7 has it too while Commander writes to it; the work dialog shows how far that is.
  - `off`, a ring: the device isn't in use or isn't connected.
  - `alert`, a warning triangle: something is wrong and the user has to act.
- A mark comes with the lines of the row's popover. The first one names the state.
- `away` says that the device isn't connected and that nothing else is wrong. Only such a row can be hidden. While Commander starts, that isn't known yet for the KB7 (`isStarting`).
- `unplug` in the state is Commander's advice for an error that unplugging the KB7 solves. It ends the lines, also while the KB7 works.
- A device that needs a file of Commander's that is missing (`missing` in its entry in `devices`, always beside `failed`) says so in place of "The reason is in the log."
- A device that another program holds has the lines that its page registered. `heldLines` gives them, or a function that makes them with the names the devices have now. A device that comes as data has them in the state (`heldLines` of its entry in `devices`), and its page shows the same ones.
- `app.js` and `kb7notices.js` use `kb7Mark`, `ERROR`, `IN_LOG`, and `notConnectedText` for the notices on the pages, so a page and the sidebar say the same.

## work.js

- Work shows after 150 ms and stays up for at least 400 ms on a normal finish. A new failed save shows at once. The first state sets the count. A higher count opens the failure only while the KB7 still needs the changes.
- Close and Escape dismiss the failure. While the keyboard reloads after that save, the dialog waits for new work. Try again repeats the failed choice, retries the folder change, or asks for the save again.
- After 20 seconds without a message, the window asks Commander whether it is there. If 5 more seconds pass, the window lets the waiting calls go. A check that ends more than 2 seconds late runs again. The first answer after silence starts a fresh read of the state and of any settings or update still unread.
- The dialog gets the current tab and the open popup when it gives focus back. The save bar and the question about unsaved changes use the same focus functions.

## unsaved.js

- The save bar knows no page. `editors` in `app.js` asks every page for its own (see "The pages"), each in the same form, and the KB7 gives one for each tab with something to save. The bar asks each time it needs an answer, so nothing of it is kept.
- What each page answers:
  - `ed`, the page itself. `dirty` says whether it has unsaved changes, `save` promises whether the save went through, and `discard` drops the changes.
  - `label`: its name in the sentence of the bar.
  - `page` and `tab`: what opens when its save fails. Without them the window stays where it is.
  - `panel`: where to look for the reason of a failed save. Without it, that's the `node` of `ed`.
  - `isSent`: what it saves goes to the devices once everything is saved, so the bar has to say so when that fails.
  - `resting`: whether Commander leaves its device alone now. Only the KB7's have it.
- What `ed` can answer besides:
  - `changedTabs`: the names of its tabs with changes. They stand in the sentence in place of `label` while its page is open.
  - `more`: a sentence behind that one.
  - `buttonBar`: the undo of the page with buttons and what it says of the last step. The page whose `node` shows gives the button Undo.
  - `popup`: the popup that is open. Its changes count only when the window closes.
- Who gives which of these:

  | Page | `label` | `page` | `tab` and `panel` | `isSent` | `resting` | `ed` besides |
  |---|---|---|---|---|---|---|
  | KB7, Buttons | the tab | | yes | yes | yes | `buttonBar`, `popup` |
  | KB7, Lighting and Screen | the tab | | yes | yes | yes | |
  | KB7, order of its profiles | that order | yes | | yes | yes | `more` |
  | Game profile | its name | | | yes | | |
  | G703 | the device | yes | | | | `changedTabs` |
  | DisplayPad | the device | yes | | | | `changedTabs`, `buttonBar`, `popup` |
  | Motherboard, Everest Max, a device that comes as data | the device | yes | | | | `changedTabs` |

- A name typed in Rename isn't a page. It counts only when the window closes, and `typedEditor` then gives it in the same form.
- `whenSaved` runs what it gets at once, or after the user has answered the bar. With `closeWindow` it's the way out of the window, which `isClosing` tells.
- Save saves the pages with changes one by one between `saveBegin` and `saveEnd`, and stops at the first one that fails.

## kb7saved.js

- The line under a page after a save that reached the KB7, or that waits because Commander leaves the KB7 alone. The line that Commander couldn't send the changes yet has the same place, and goes after a minute.
- `putSavedAway` takes the line away on another page and with a new change. The first state only sets the count, so a window that opens shows no line of an earlier save.

## kb7notices.js

- The KB7 page shows the choice about changed profiles first, then a pending save if there is no choice. A redraw uses the same nodes.
- Each notice has its own 15-second wait after Commander accepts a request. The state can end either wait sooner. The choice remembers the last error so it can tell when work brings the same error back.
- A failed choice ends in the work dialog. A refused save from the notice puts the reason under Try again.
- The KB7 problem uses the same mark as its row in the sidebar. The page shows the advice below its tabs.

## kb7tabs.js

- The KB7's row of tabs, what each tab shows, and which one is open. `openTab` only remembers the tab; who calls it draws the page.
- Buttons and Lighting show a profile (`profileEditors`), so they follow another one. Screen and Advanced are the keyboard's own and show without profiles too; Mixer follows Windows. Mixer and Advanced have nothing to save.
- Each tab is made once, when the window opens. A redraw puts its node back in the page, so a field that is being typed in keeps its focus and text.
- `refreshDefaults` reads the default settings again only while Advanced shows: when it opens, after a state, and when the window gets the focus.
- The mixer asks for the volumes only while its tab shows and the window can be seen (`pollMixer`, `seen`).

## kb7page.js

- The KB7's page around its tabs: the heading, the notices, the row of places (`places.js`), and which profile the tabs show.
- `shownProfile` picks that profile: one just made or gone to, also before the state lists it, then the one the user picked, the one on the keyboard, and the lowest.
- The profile stays while something is unsaved and while the configuration folder can't be read, so no draft is lost.
- `kb7Free` is a place without a game profile that the user chose. The page then shows its card and no tabs, until a game profile is there.
- `openProfile` is for Edit on a game profile's page. `profileMade` shows a new profile on the tab that is open, and `added` lets the redraw put the focus on its place in the row.

## pagenotices.js

- The notices that a device's page puts at its top, in one form for every device (`notices.js` makes the box), and the banner for a configuration folder that can't be read.
- `problem` and `plain` take a "?" as `{ name, text }`. `plain` is the calm card without a sign, for a device that only reads.
- `notices.js` keeps one card per device. While its kind, its "?", and its buttons are the same, only the text in it changes, so the focus and an open explanation stay. Its role is given with it, because the card stays for the next notice. Asking for a notice changes that card, so a page compares the device's entry in the state, never the text of a notice.
- `awayNotice` says that the device isn't connected only when nothing else is wrong with it (`failedLines`).
- `work.js` is made earlier and asks for `failedLines` when it needs them.

## missingfile.js

- The notice of a device that needs a file of Commander's that isn't there, with the button that makes the `fetchFile` call. `awayNotice` asks it first.
- There is one file and so one download for all devices: every page that needs it shows the same state, also after another page was open.
- An answer that it worked asks for the state before the notice changes. Otherwise the first text would come back for a moment.
- An error of the call is a whole sentence of Commander's and stands under "Could not download the missing file (...).". It goes with the next try, and once no device misses the file (`stateCame`).
- The line is a live region, unlike that of the other notices: the user asked for the download, and the sidebar doesn't change meanwhile.
- The state can come before the answer, so each redraw puts the focus in its place: on the open tab when the button goes, or on the device's row on a page without tabs (`drawing.js`).

## gamepage.js

- Which game profile a page is, and what happens to the window after one was saved, copied, or deleted. The page itself is `games.js`, one for all game profiles and for New.
- A page is `desktop`, `new`, or `game:` with the id of the game profile. A save can give a game profile another id, and `gameSaved` and `gameCopied` follow it only while its page is open.
- `idOf` keeps a page whose game profile isn't in the state while `games.js` still shows it.
- The card "What each device does" is one grid (`gamedevices.css`), so all texts start at the same place: after the longest name, up to 30% of the card. A longer name is cut with "…" and shows whole on hover and with the focus.
- The G703 and every device that only reads (`onlyReads` in `state.js`) say "Not affected" there. They aren't in `lighting` of the `gameProfile` answer, because the window knows them from the state.
- `failedLine` tells of a copy that failed while another page was open. It goes when that page is left.

## modulepages.js and mousepage.js

- `modulepages.js` has the page of every device module: its heading, Rename, and the page that the device's own script registered. That page is made the first time it's opened, with what `pageApi` in `app.js` gives, and stays. A device without a script of its own that stands in `units` of the state gets the page of `devicepage.js`.
- `mousepage.js` does the same for the G703, which isn't a page of a device module yet. The page is made when the window opens.
- The G703 is read when its page opens, when the window gets the focus, and when Commander found or lost it or says something else about its firmware. Each read takes a moment, so another state doesn't start one. `before` keeps what `stateCame` compares with.
- `stopRecording` also has a page that no longer shows close its popup and stop its drawing.

## The drawings of a mouse and a keyboard

- `mousepic.js` has one outline and one set of buttons (`SHAPE`) for every mouse. A model adds its lamps: a dot, a lamp that lights a button, or `rim`, a strip along the rear edge that starts at that height. A click counts on the strip only, not on what it goes around.
- `keyboardpic.js` has the keys of a keyboard and how they are lit. `everestpic.js` draws the Everest Max with them. `full` is a whole keyboard with its number pad in one piece.
- `devicepic.js` draws a device that comes as data. `mouse` knows the parts `logo`, `wheel`, and `strip` by their id, and gives nothing when there is another one; the page then shows the cards alone. A keyboard is always full size, because the data doesn't say its size.
- `observe` in `boardpic.js` switches between a drawing with the cards beside it and the cards alone. `opts.stage` gives another drawing than the motherboard's.

## controllerpic.js

- The drawing of a lighting controller of any maker, as another `opts.stage` for `observe`. It is of no real box: up to four channels stand in one column on the left, and from five the first half stands left and the rest right. The numbers are the places in the list of channels.
- A channel without lights has an open connector: a dashed edge with pins, no line to its card, and no click. A channel that can't be set has a closed one with a line, and stays out of `pickable`.
- The rows are as far apart as a card is high, so every line is straight. More than three in a column make the drawing taller (`cp-tall`).
- A card is at least 158 px wide, so that "Not set by Commander" fits. With two columns the drawing then needs 550 px (`least`) before it is large enough for straight lines. With less room the cards stand alone. The longer "Can't be set in Commander yet" goes on two lines there, which a card with a color is high enough for.
- `controllerpic.css` hides the box when it has no cards and no drawing, as in a narrow window while no lights are connected.

## devicepage.js

- One page for every device that comes as data, made for each device when it's first opened. Its data is `units[id]` in the state; what is wrong with the device stands only in `devices`. A lookup in either goes by own keys, because the ids come with the data.
- A keyboard has the form of the Everest Max's page: its brightness stands under the picture, and Remove lighting in the card Effect. A mouse has the cards and the drawing of the motherboard's page, with "All parts" and Remove lighting under them, because Remove lighting is for the whole game profile. The button is described by "All parts", so a screen reader says it too. `Unit.Shown` in Go lets no other form through.
- A lighting controller has the page of a mouse with another drawing (`controllerpic.js`). `of` in `devicedraft.js` gives the sums for a kind, and only these differ:
  - A channel that isn't in the lighting was never set. That isn't Off: choosing Off there is a change. A save has only the channels that were set, so a fan that is connected later never stays dark because of a save.
  - A channel with `empty` or `untried` can't be selected (`canSet`). What was chosen for a channel before its lights went away isn't saved. What the profile had for it goes along in each save and shows again when the lights are back.
  - With one channel there is no "All parts", and Remove lighting is in the card Effect.
  - Without a channel to set there are no game profiles, no tab and no cards for lighting, only the drawing (`partsWithoutChoice`), and the draft goes. The notice about lights is there only when all channels are `empty`. A channel that can't be set but has lights shows its card.
  - A controller that only reads has only the notice, without a card with what was read.
- The draft has only the fields that were changed, per part, or that the lighting is removed. `own` lays it over what the state has now: the game profile's own lighting, else Desktop's, else Off. So a part that comes or goes, or lighting that changed on the disk, isn't overwritten. A save sends every part the device has at that moment.
- `devicedraft.js` has the sums of that draft, without the page: `own`, `isSame`, and `left` for what is still a change after a save. `devicestage.js` makes the box with the drawing and the cards of the parts.
- A change that leads back to what is saved is no change. After a late answer the draft is what differs from what was sent. A channel that can't be set anymore by then doesn't count, so what was saved for it stays.
- A device that is turned off keeps its draft and its name in the save bar. One that has no page anymore drops its draft: nothing can save it.
- A device that only reads (`readOnly` in `units`) has no row of game profiles, no tab, and no lighting: a calm notice and the card with what was read (`readings`). While something is wrong with it, only that notice shows. The page changes form when the device does, and then drops its draft. A focus on the "?" of one notice goes to the "?" of the next. No game profile is chosen until the device takes settings, so the page then opens on the active one.
- The battery stands in the line under the heading. As on every page, a new level alone draws nothing, so the line has it from the next redraw on.
- `notices` is the one place for what the page says about the device. The sentences are those of every device; for a device that is held they come from `module.HeldLines`.

## lightpage.js

- The cards Effect and the effect's own on the page of a device with lighting per game profile, for the Everest Max and for every device that comes as data. The page gives its id, its effects with their names, and what happens after a change.
- `has.remove` and `has.brightness` say which of the two stand in these cards. The other place is the strip under the drawing.
- One color shows the color it brings back, also while the effect is Off, when the page keeps that color.

## sidebar.js

- `renderNav` draws every row anew. `drawNavStatus` changes only the lines and the spoken state of the devices' rows, for a state in which nothing else changed.
- A row is one button with one line. Before its name is a column for a mark, so all names start at the same edge. Devices, "New", and the rows under Commander have something in it, and the active game profile has a bar.
- A click only says which page the user wants. `openPage` in `pages.js` asks about unsaved changes and opens it. Help is no page and never the current row.
- A row says no state in words. Its popover (`rowtips.js`) does, and a screen reader hears it after the name, without the name of the device when the line starts with it. The word "active" follows the name of the active game profile in the same way.

## sidefoot.js

- The foot has GitHub's mark, which makes the `openProject` call, and Commander's version, with "update available" beside it while an update is on offer. Commander has the address of the page; the window names none.
- The foot is made once, before the first answer, so a redraw keeps the focus on the mark. `renderFoot` changes only what is different.
- What doesn't fit is cut, and shows whole on hover.

## status.js

- `renderTop` draws the status under the sidebar. Only a screen reader hears it, except for `NO_COMMANDER`, which shows. The page itself uses the same words while there is no state.
- Without the KB7 in the window the status is the game profile that is active on the device that follows, and nothing while no device follows.
- While Commander leaves the KB7 alone, the status is Commander's own line, without a green dot.
- The text changes only when it is another one, so a redraw isn't announced.

## tabs.js

- `tabBar` makes the row of tabs of every page except the KB7's, which `kb7tabs.js` draws. That row has other ids, and its panel is `tabpanel`. Here each tab controls the panel with the id `tabpanel-` and the name of the row.
- The row has one tab stop. The arrow keys, Home, and End move between the tabs.
- A tab with a problem has the warning triangle. Its words come twice: as the hover text of the triangle, which a screen reader skips, and as text for a screen reader only.
- `advancedTab` leaves the tab out for a page without cards of its own while the vendor's service isn't installed.
- `refocus` of `advancedTab` runs when a redraw took the control with the focus away. After a click on the switch of the service the focus goes to the button that took its place, or else to the open tab.

## state.js

- `state.js` holds what Commander last said. `state` gives it, or nothing before the first answer. `takeState` puts a new one in its place; `app.js` calls it when Commander sends one and then draws what changed.
- `listed` says whether a device has an item in the sidebar: Commander reaches it now or knows it from before. A device whose module is switched off isn't in the state's `devices` at all.
- `moduleOf` gives nothing for a device that isn't a module or isn't built in.
- `mark` notes what the state says when a request is made, and `moved` says later whether Commander came to that request: it works on the keyboard or stopped using it, the notice or the rest flag changed, or an error arrived. Until then the buttons that made the request stay busy, so it isn't sent twice between Commander's answer and its work.
- `follower` is the active game profile with the device that follows. Commander picks that device; the window doesn't. `activeGame` is its place among the game profiles, or -1 for Desktop and while no device follows. `activeGameId` is its id as the device pages name it.
- `atRest`: Commander leaves the KB7 alone now, so a save puts nothing on it.
- `reloading`: the KB7 is away because Commander reloaded its configuration, after a save or for another reason. Commander says so only while the keyboard was in use before, until it is back, has stopped answering, or didn't come back in time. It never says so at the start, or while the KB7 is unplugged, switched off, left alone, or not listed.
- `progress` gives nothing while Commander isn't working on the keyboard or hasn't said how far it is.
- `withoutProgress` is the state as text, without what only says how far the work is and without the battery. When two states are the same in it, no page has to read anything again.
- `buttonTargets` has the devices a button can be copied or moved to, with their game profiles: the KB7's profiles as the row above its grid names them, and Desktop and the game profiles for each other device with buttons.
- Commander's answer to a save comes before the next state. The functions that start with `take` put what the answer says into the state, so every page shows it at once. No other script writes into the state.
- `takeOrder` gets the state it writes into. A new order is there before Commander has answered, and goes back when Commander refuses it. A state that comes while the order is being saved gets the new order before it becomes the state.
- `takeDeviceUpdate` writes into the state that the card was drawn from. When a newer state has come since, that one stays as it is.
- `takePlaces` lets the device's own script say what a move changes, because only that script knows where its places stand in the state.
- `takeZones`, `takeLighting`, and `takeDockSettings` get the id of the device that was saved. Its part of the state has the same name, or stands in `units` for a device that comes as data.

## settingsstate.js

- `settingsstate.js` holds the settings as Commander last gave them, and the error of the last read. No other script writes them. `settings` gives nothing before the first answer.
- `takeSettings` takes the answer to a read, and to every call that answers with all the settings. It clears the error, and `changed` then sets the theme and the width of the sidebar.
- `loadSettings` counts an answer or an error only if no answer to a later read counted before it, and nothing changed the settings after the read began (`changes`: a save that returns settings, or a new log path). A later read that is still waiting doesn't rule it out, because that one may never count: its visit can end first.
- `isShown` (`shows` in `pages.js`) is given for a visit to Settings and after a device was switched. It checks the page and the visit number, so leaving ends that visit even if the user comes right back. Reads at the start and after Commander was silent can finish on any page.
- `takeLogPath` changes only the log path and keeps the error from the last full read.
- `isUnread`: there are no settings yet, or the last read failed. Once Commander answers again after a silence, the settings are then read again.

## updatestate.js

- `updatestate.js` holds what Commander last said about an update to itself, and the error of the last read. No other script writes them.
- `takeUpdate` takes the answer to a read, a check, or an install, and the event that a check in the background sends. That event can come at any time, on every page, and before the window has drawn anything.
- `loadUpdate` and `isUnread` follow the same rules as `loadSettings` and `isUnread` for Settings, with their own counters. Here `changes` counts the calls to `takeUpdate`, also those for an event in the background.
- The error here is only that of the read. A check or an install that fails says so in the line of its button.

## wording.js

- Every text that names a device takes the name from here, by the device's id (`NAMES`, `api.names` on the pages). `docs/UI-TEXT.md` has the rule under "A device's name in a text". It is the same as `module.DeviceName` in Go.
- `naming` asks the modules first, because the answer to a rename brings those up to date at once. Then it asks the devices of the sidebar. A device in neither shows nowhere, so its id stands in.
- `capital` leaves a line alone that starts with the whole name a user gave a device. "Key" does not count in a line that starts with "Keys".
- `sentences` is `sentence.Join` in Go, and `oneSentence` is `sentence.One`. Change them together. In both, only a first word of lowercase letters gets a capital, so a path, a number, or a name with a capital in it stays as it is. `sentences` also leaves a given name alone; the reasons in Go never carry one.
- `plainText` takes the names of the calls off the front of an error ("saveSettings: ").

## requests.js

- `run`: when the answer comes, the control stops being busy, then `done` runs, then the page is drawn. `done` can still find the control in the page; the redraw replaces it.
- `run` gives the promise of the call that is already running when the control is used again.
- A setting whose lead is "Could not save" goes through `save` of `calls.js`, so an answer that comes late still counts.
- `setPlugin` can end after `forget` took its plugin away. `run` then drops the answer, because the control is gone.
- `noteLine` keeps one line per control across redraws. A screen reader hears a new text only on a line that was already there, so the texts are set by `syncNotes`, after the redraw.
- `forget` looks only at the controls that have a lead.
- `problemIn` finds an error by its line, or by the control it belongs to when the line isn't in the cards.

## settings/folders.js

- A folder change is busy in two steps: the control's own key while the user picks a folder, and the key with `:run` while Commander changes it. Both keep the control from starting again.
- `changeFolder` ends in a restart of Commander, so an answer that it worked draws nothing.
- `changeLogFolder` answers with all settings, or with only `logPath`. When Commander could only give `logPath`, `settings/folders.js` passes it to `takeLogPath`.
- `FOLDER_REASONS` has the codes that Commander gives as the error of these calls. The window has the sentences.

## settings/log.js

- `logLimitDraft` is the size chosen while the save before it still runs. It goes when that one has answered, so arrow keys pressed in a row end at the last value.
- `LOG_MIN` and `LOG_MAX` are `MinLogLimitMB` and `MaxLogLimitMB` of `appdata`. Change them together.

## settings/plugins.js

- Commander answers `setPlugin` with a question when the user hasn't allowed the plugin's files yet. The yes goes back as `files`, the fingerprint of the files that the question was about. Without an answer `files` is empty.
- `askPlugin` asks nothing when the plugin's switch isn't in the page, because the user left the tab.
- The question dialog is made at the first question. A redraw while it is open replaces the switch, so the focus goes back to the switch with the same `data-key`. After that the next question that waits opens.
- `pluginControls` is what `pluginupdates.js` needs to draw its part of a tile. It gets a new one for every card, because the script writes in it.

## settings/devices.js

- Only the KB7 has a question before it is switched off, as `docs/design/device-modules.md` has it.
- `followDeviceAsk` runs after every redraw. It closes the question when the KB7's switch has left the page or reads Off, and holds its button while the switch is busy.
- `setDevice` reads the settings again, because the devices offered for the battery and for "Device to follow" are those that are switched on.
- `devicesSection` gives nothing while Commander has no device module, and the tab is left out then.

## settings/page.js

- `draw` gives the parts of the page as a list. A card that has nothing to offer is left out, and a tab without cards too. When the open tab is gone, the first one opens.
- `drawn` runs after every redraw of the window, also when another page shows, so the question about the KB7 goes with the page.
- `open` only remembers the tab; who calls it draws the page.
- The cards are in the order of the focus. Two cards with the class `half` that follow each other share a row; one without a partner has the row to itself.

## settings/general.js and settings/switching.js

- `batterySection` stays while no device is offered but one is chosen, so the choice can be undone.
- A device has the name the sidebar shows, so a new name shows at once. One without a module keeps the name Commander sends with the settings.
