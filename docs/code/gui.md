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
