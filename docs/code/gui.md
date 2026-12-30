# gui

What the scripts of the window need you to know. Scripts without a section here still say it in comments.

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
- `changeLogFolder` answers with all settings, or with only `logPath`. The short one, without `folder`, comes when the settings couldn't be read.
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

- Only the KB7 has a question before it is switched off, because its lighting then changes to what is stored on it.
- `followDeviceAsk` runs after every redraw. It closes the question when the KB7's switch has left the page or reads Off, and holds its button while the switch is busy.
- `setDevice` reads the settings again, because the devices offered for the battery and for "Device to follow" are those that are switched on.
- `devicesSection` gives nothing while Commander has no device module, and the tab is left out then.
