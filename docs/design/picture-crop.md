# Choosing what part of a picture shows

Status: approved by the owner on 2026-12-02, texts included. Not built.

## Intent

An own picture (a KB7 button, a DisplayPad button, the DisplayPad's lock
picture) is fitted whole into its space today. A large photo then shows
small, and the player cannot choose which part shows (the owner, choosing a
lock picture for the DisplayPad).

## Goals

- After Choose picture, and whenever the button or the lock picture is
  edited, a preview at the real aspect ratio of the space: a KB7 button, a
  DisplayPad key (with its rim margin, 13 px, shown as not visible), the
  DisplayPad's panel (800 x 240).
- Dragging moves the picture; a Zoom slider makes it larger or smaller.
- Fit: the whole picture visible, black around it (as today). Fill: the
  space filled, the picture's edges cut off.
- Reset picture goes back to Fit.
- The picture file itself is not changed; Commander keeps the part chosen.

## Stored

Per own picture: `picture_zoom` (1 = Fit, larger values zoom in; absent
means Fit) and `picture_x`, `picture_y` (the point of the picture shown at
the centre of the space, as fractions 0 to 1 of its width and height;
absent means the centre). For the lock picture the same keys in
`displaypad/settings.toml` with `lock_` in front.

## Texts (approved)

| Place | Text |
|---|---|
| Under the preview | Drag the picture to choose what shows. |
| Slider | Zoom |
| Buttons | Fit, Fill, Reset picture |

## Left to the builder

The drag and keyboard handling, the zoom range, and the tests (pictures
drawn with given values, defaults unchanged pixel for pixel).
