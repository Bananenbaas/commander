# Moving and copying buttons

Status: approved by the owner on 2026-12-02, texts included. Not built.

## Intent

Buttons are made per device and per game profile. The owner wants to move
or copy one to another place, another game profile, or the other device
(the KB7's screen buttons and the DisplayPad's buttons), instead of making it
again.

## Goals

1. **Within a page:** drag a button to another place. On a place that holds
   a button, the two change places.
2. **To another game profile of the same device:** drag a button onto a game
   profile's tab above the grid; it moves to the first free place of that
   game profile (on the KB7: the first free place on page 1, then 2, then
   3). With Ctrl held it is copied instead.
3. **To any device and game profile:** "Copy to..." and "Move to..." in the
   button editor open a choice of device and game profile; the button goes
   to the first free place there.
4. From the KB7 to the DisplayPad, the KB7's label (drawn by the keyboard
   under the picture) is left out and a note says so; title, picture, title
   placement, font and steps go along. From the DisplayPad to the KB7
   nothing is lost.
5. When the target has no free place, nothing changes and an error says so.
6. Every change goes through the editor's normal unsaved-changes and Save
   path; nothing is written before Save. A move between game profiles or
   devices saves both sides together, so a button is never lost or doubled
   by a half-done save.

## Texts (approved)

| Place | Text |
|---|---|
| Buttons in the editor | Copy to..., Move to... |
| Dialog heading | Copy the button to / Move the button to |
| Dialog fields | Device, Game profile |
| Dialog buttons | Copy / Move, Cancel |
| Hint under the grid | Drag a button to another place, or onto a game profile to move it there. Hold Ctrl to copy. |
| No free place (copy) | Could not copy the button. All places of that game profile are taken. |
| No free place (move) | Could not move the button. All places of that game profile are taken. |
| KB7 to DisplayPad | The KB7's label is not shown on the DisplayPad. |

The texts use three dots in the window as the approved table shows them
written with an ellipsis character ("Copy to…"); either form, as the other
menu items of the window use.

## Left to the builder

The drag handling (mouse and keyboard accessible), the dialog, how the two
sides are saved together, and the tests.
