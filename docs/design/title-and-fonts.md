# A button's title: where, how large, which font

Status: approved on 2026-12-02, texts included. Built.

## As built

- The title's place is a fraction of the KB7's picture (142 x 148), on the
  DisplayPad too, where that picture is fitted into the part of the key
  inside its rim. Absent `title_x` and `title_y` mean the band at the
  bottom on both devices, so buttons saved before keep their pictures pixel
  for pixel. The Buttons page writes `title_x = 0.5`, `title_y = 0.5`
  into a new DisplayPad button, and Move the text back puts that back on the
  DisplayPad and removes the two keys on the KB7. A button with an icon has its
  title in the band on both devices.
- Sizes: Small draws the title at 17 px, Medium at 23 px (as before) and
  Large at 30 px, each set smaller when it is long (Small down to 13 px,
  Medium and Large down to 17 px); a title that still does not fit is
  refused as before. Wide fonts such as Orbitron fit fewer characters.
- A title placed, sized or set in another font is moved in from an edge
  until all of it, outline included, is in the picture.
- The font is checked when the layout is loaded: a font file that is not
  there, or not one a title can be drawn with, is an error of the button's
  font. More fonts... gives "Could not use this font file." for any file it
  cannot take. The file dialog lists `*.ttf, *.otf` under that name only,
  with "Choose font" as its caption.

## Intent

Commander draws the picture of a KB7 screen button and of a DisplayPad
button itself, with the title in a band at the bottom (pixels 114 to 146 of
the KB7's 148). On the DisplayPad that band fell behind the key's rim. Base
Camp puts the title in the middle and lets the user move it; that was
missed on the KB7 too, as were fonts of the user's own.

## Goals

- In the popup of the Buttons page (KB7 and DisplayPad alike) the title can be dragged
  on the preview to any place. The preview shows the button as it will look,
  for the DisplayPad with the rim margin (13 px) that is not visible.
- Title size: Small, Medium, Large.
- Move the text back puts it back where a new button has it.
- A font per button: Commander's own fonts, or a font file the user
  chooses (`.ttf`, `.otf`), copied into the configuration folder
  (`fonts/`), as own pictures are.
- New DisplayPad buttons have the title in the middle; new KB7 buttons at
  the bottom, as now. Existing buttons do not change.
- The KB7's own label (drawn by the keyboard under the picture) stays as it
  is; leaving it empty leaves only Commander's picture.

## Fonts that ship with Commander

All under the SIL Open Font License, with the license text next to each:
Barlow Condensed SemiBold (the default, already in Commander), Orbitron,
Rajdhani, Share Tech Mono. Downloaded from the Google Fonts repository on
GitHub, each file named with its size before downloading.
Fonts a user adds are the user's own responsibility (decided on
2026-12-02).

## Stored

Per button in the layout file: `title_x`, `title_y` (the title's center, as
a fraction of the picture's width and height, 0 to 1; absent means the
default place), `title_size` (`small`, `medium`, `large`; absent means
medium), `font` (a built-in font's name, or a path relative to the
configuration folder; absent means the default font).

## Texts (approved)

| Place | Text |
|---|---|
| On the preview | Drag the text to move it. |
| Heading | Title size |
| Choices | Small, Medium, Large |
| Button | Move the text back |
| Heading | Font |
| Last line of the list | More fonts... |
| A font file that cannot be used | Could not use this font file. |

## Open for the implementation

The drag handling, the font list in the editor, how the picture code takes
a font, position and size, and the tests.
