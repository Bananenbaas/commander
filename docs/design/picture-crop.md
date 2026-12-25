# Choosing what part of a picture shows

Status: approved on 2026-12-02, texts included. Built.

## As built

- The zoom is a factor on Fit: 1 is Fit, and a file may give 1 to 64.
  What is drawn stops at 4 times Fill (Fill being the zoom at which the
  picture just covers its space, 1 when the two have the same shape), so
  the slider runs from Fit to 4 times Fill, in equal steps of the zoom's
  logarithm; for a picture whose Fill is past 16 times Fit, the slider and
  Fill stop at 64. Fill rounds up to three places, so the space stays
  covered.
- The point at the center is moved as far as needed for the picture to
  show no empty edge Fit would not show: a side still smaller than its
  space (between Fit and Fill) is centered, a side larger than its space
  keeps covering it. The page stores the point as drawn, to three
  places.
- Pictures without the keys, and pictures at zoom 1, are drawn by the same
  code as before (`picture.FitInto`), pinned by hashes of pictures drawn
  before the change, so nothing is sent to a device again for them.
- The spaces: a KB7 button 142 x 148; a DisplayPad key the 76 x 76 inside
  its 13 px rim, with the whole key (102 x 102) on the preview and a
  dashed line where the rim starts; the DisplayPad's panel 800 x 240.
- The preview is dragged with the pointer or moved with the arrow keys (a
  pixel of the space at a time, ten with Shift). Fit removes the zoom and
  keeps the point; Reset picture removes all three keys. Choosing another
  picture removes them too, and so does a button that shows a text, as the keys
  are refused without a picture. The lock picture's preview, slider and
  buttons are on the DisplayPad's Screen tab, under its picture.
- Refused, with the button's field `picture` (or the settings file): a
  zoom below 1 or above 64, a point outside 0 to 1, `x` without `y` or the
  other way round, and any of the keys without a picture.
- While the pointer drags a preview or a zoom slider the window does not
  redraw, as for a dragged button; a redraw moves the preview and the
  browser then ends the drag. The title's preview does the same now.
- No texts besides the table below and the existing ones.

## Intent

An own picture (a KB7 button, a DisplayPad button, the DisplayPad's lock
picture) is fitted whole into its space today. A large photo then shows
small, and the user cannot choose which part shows (found while choosing a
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
the center of the space, as fractions 0 to 1 of its width and height;
absent means the center). For the lock picture the same keys in
`displaypad/settings.toml` with `lock_` in front.

## Texts (approved)

| Place | Text |
|---|---|
| Under the preview | Drag the picture to choose what shows. |
| Slider | Zoom |
| Buttons | Fit, Fill, Reset picture |

## Open for the implementation

The drag and keyboard handling, the zoom range, and the tests (pictures
drawn with given values, defaults unchanged pixel for pixel).
