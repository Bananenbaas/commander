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
