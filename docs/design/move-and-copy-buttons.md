# Moving and copying buttons

Status: approved on 2026-12-02, texts included. Built.

## Intent

Buttons are made per device and per game profile. The goal is to move
or copy one to another place, another game profile, or the other device
(the KB7's screen buttons and the DisplayPad's buttons), instead of making it
again.

## On the Buttons page

The grid uses the page's device description. The rules for a drop and its
preview are in `buttons/landing.js`. A group moves as far as the grid edge.
A button in its way takes the spot that opens up behind it, following the
move back through the group. Hold Ctrl to copy to empty spots.

Copy keeps a snapshot in the window. Paste works on another page, game
profile, or device. Outside the game profile the buttons came from it goes
through `placeButton`, as Copy to... does, so the same things are left out
and checked. One copy can replace one selected button.
Several copies go to empty spots. The page tries their shape first, then
fills empty spots from the chosen spot, going back to the start as needed.
When the group doesn't fit, the save bar gives the reason.

Undo in the save bar or Ctrl+Z on the grid takes back one move, copy,
paste, or deletion at a time. Save and Discard end that history.
A move or copy to another page of the same game profile is one such change.
One to another game profile or device isn't: only Discard takes that back.

### Several buttons to another page, game profile, or device

- `placeButton` takes a list, `group`, with the page and position of each
  button (`internal/control/movegroup.go`). Either all are placed or none. The
  answer has one `why` (`full`, `room`, `taken`, `step`, or `file`), and
  `buttons/words.js` makes the sentence. Every rule for one button holds for
  each of them.
- A button that only shows a plugin value has no step. It stays where it is
  when the other device can't show values, and the others go. The answer
  counts them in `skipped`.
- The window sends the chosen spots. For a drop on a game profile it sends none:
  the buttons then go to the first page with enough empty spots, in their own
  arrangement where that fits, else to the empty spots from there on.
- The rules of the dialog are in `buttons/goals.js`, for one button and for
  several. For several the grid shows the result at the spot under the pointer
  or the keyboard, before the choice. It isn't drawn again between pressing and
  letting go of the mouse button, or the click would get lost.
- What waits for Go's answer, or for a save, is in `buttons/sending.js`.
- While several buttons are dragged, the pointer carries the picture of the one
  that was grabbed, the edges of up to two more, and the number.

## Goals

1. **Within a page:** drag a selected button to move the selection together.
   A button outside the selection moves by itself. A right-click or the Menu
   key opens the actions for that spot.
2. **To another game profile of the same device:** drag a button onto a game
   profile's chip above the tabs; it moves to the first free place of that
   game profile (on the KB7: the first free place on page 1, then 2, then
   3). With Ctrl held it is copied instead.
3. **To any device and game profile:** "Copy to..." and "Move to..." on the
   Buttons page open a choice of device, game profile, and spot.
4. From the KB7 to the DisplayPad, the KB7's label (drawn by the keyboard
   under the picture) is left out and a note says so; title, picture, title
   placement, font and steps go along. From the DisplayPad to the KB7
   only a plugin's value is left out, as the KB7 shows none.
5. When the target has no free place, nothing changes and an error says so.
6. Every change goes through the page's normal unsaved-changes and Save
   path; nothing is written before Save. A move between game profiles or
   devices saves both sides together, so a button is never lost or doubled
   by a half-done save.

## Texts (approved)

| Place | Text |
|---|---|
| Buttons beside the preview | Copy to..., Move to... |
| Dialog heading | Copy the button to / Move the button to |
| Dialog fields | Device, Game profile, Page |
| Dialog button | Cancel |
| Hint under the cards | Drag a button to another spot, or onto a game profile to move it there. Hold Ctrl to copy. |
| No free place (copy) | Could not copy the button. That game profile is full. |
| No free place (move) | Could not move the button. That game profile is full. |
| KB7 to DisplayPad | The DisplayPad can't show the KB7's small label under this button, so the label was left out. |

The texts use three dots in the window as the approved table shows them
written with an ellipsis character ("Copy to…"); either form, as the other
menu items of the window use.

## As built

- Within a page a drag onto a spot that holds a button swaps the two. With
  Ctrl held, a drag onto an empty spot copies the button there; a taken spot
  doesn't take the copy. The grid is one tab stop, and the arrow keys choose a
  spot; with the keyboard, Copy to... and Move to... cover moving and copying.
- The game profiles above the tabs take a dragged button: on the KB7 its profile
  chips, on the DisplayPad the game profile chips. Without Ctrl it moves,
  with Ctrl it is copied, both to the first free spot there; the chip of the
  game profile that shows takes nothing.
- Copy to... and Move to... stand above Delete, beside the large preview, and
  open a dialog (`web/buttons/place.js`) with Device, Game profile, Page (only
  for a device with more than one), and the places of that page with their
  pictures. On the KB7 the game profiles are its profiles, named as on its
  chips; on the DisplayPad Desktop and the game profiles. A click on a place
  sends the button there and closes the dialog, so it has no Copy or Move
  button. Copy offers the empty places. Move offers them too, and on the page
  the button is on also the taken ones: the two buttons change places. The
  button's own place has a frame. When the page has no empty place and another
  one does, the dialog opens that page. Escape or Cancel closes the dialog
  with nothing changed.
- What the dialog knows of a device is its shape: columns, rows, pages, and
  the places it doesn't have. The script of each device's page puts it in
  `CommanderButtonPlace.shapes`; a device without one isn't offered.
- First free place: on the KB7 page 1 positions 0 to 11, page 2, then page
  3 positions 0 to 10; on the DisplayPad positions 0 to 11. A DisplayPad
  game profile that shows Desktop's buttons gets its own by receiving one.
- Commander works the place out (`placeButton`, in `internal/control`): on
  the window's drafts, writing nothing. It leaves out the KB7's label on
  the way to the DisplayPad (the note shows once, in the lines under
  the cards, until the next change), every status light on the DisplayPad, and a status light
  the target KB7 profile does not have. For a status light the note is "The
  DisplayPad doesn't have the status light "Gear", so that step was left
  out." or "That game profile doesn't have the status light "Gear", so that
  step was left out." A full game profile answers the
  approved error and changes nothing.
- A button whose holding was turned off has to be held again in its new place.
  After a move, also within the page, the note says "You have to hold this button again
  before it runs, because it moved.", or for more than one "You have to hold these buttons
  again before they run, because they moved." Dragging it back doesn't bring the choice back.
- On the way to the KB7 a button leaves its plugin's value behind. The
  dialog says so before a place is chosen: "The KB7 can't show plugin values,
  so the button only shows the text before the value there.", or without such a
  text "..., so the button has no text there." The text before the value
  becomes its title, unless it has one. A title that doesn't fit is cut, after
  a whole word where it can. A button that only shows a value
  would do nothing there, so the dialog offers no places and says "The KB7
  can't show plugin values, and this button does nothing when you press it. Add
  a step first." `placeButton` refuses every button that would arrive without a
  step and without a status light: "Could not copy the button. Add at least
  one step first." (or "move"). So what goes to another device can be saved
  there.
- `placeButton` also takes a chosen place (`page` and `position` in `to`), the
  one the user picks in the dialog. A taken place changes nothing and
  answers "Could not copy the button. That spot already has a button." or "Could not move
  the button. That spot already has a button." A place the device doesn't have is an
  error. Without a chosen place it stays the first free one. Moving a button
  within its game profile stays the window's own work.
- From the choice on, a move or copy counts as an unsaved change, also while
  Commander works it out or a save is still running. A choice made during a
  save waits for it. When the user picks something else for a button whose move
  still waits, that move is dropped; copies are all made. When the button
  changed or went away before its turn, the page says "Could not copy the
  button. It changed in the meantime." (or "move").
- The dialog closes by itself when another button stands on the place it was
  opened for.
- The other game profiles a move or copy changed are unsaved changes of
  the page, shown by the window's save bar like any other. Save sends
  them all in one call, `saveDeviceProfiles`; the game profile shown is in
  it only when it changed. `store.SaveSides` checks every version and loads
  the folder with every new file before it writes anything, writes them in
  turn, and when one fails puts the ones before it back (old bytes, or the
  file removed when it was not there). Commander reloads or applies, and
  the DisplayPad reloads, once, after the last write.
- A copy refers to the same picture, symbol and font files; none is
  copied.
- Tests: `internal/store/together_test.go` (a swap within a page, a move
  between profiles, a copy to the DisplayPad, refusals before writing, the
  first file put back), `internal/control/move_test.go` (move between game
  profiles, copy to the DisplayPad without the label and back with it, a
  full game profile, states, the save's errors), and in
  `internal/gui/browsertest` `buttonplace_test.go` (the dialog with the places),
  `buttonwaits_test.go` (dragging, and what waits for Save), `buttonkept_test.go`
  and `buttonelsewhere_test.go` (moves while something else goes on).
