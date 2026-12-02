# A button's title: where, how large, which font

Status: approved by the owner on 2026-12-02, texts included. Not built.

## Intent

Commander draws the picture of a KB7 screen button and of a DisplayPad
button itself, with the title in a band at the bottom (pixels 114 to 146 of
the KB7's 148). On the DisplayPad that band fell behind the key's rim. Base
Camp puts the title in the middle and lets the player move it; the owner
missed that on the KB7 too, and wants his own fonts as well.

## Goals

- In the button editor (KB7 and DisplayPad alike) the title can be dragged
  on the preview to any place. The preview shows the button as it will look,
  for the DisplayPad with the rim margin (13 px) that is not visible.
- Title size: Small, Medium, Large.
- Reset title position puts it back where a new button has it.
- A font per button: Commander's own fonts, or a font file the player
  chooses (`.ttf`, `.otf`), copied into the configuration folder
  (`fonts/`), as own pictures are.
- New DisplayPad buttons have the title in the middle; new KB7 buttons at
  the bottom, as now. Existing buttons do not change.
- The KB7's own label (drawn by the keyboard under the picture) stays as it
  is; leaving it empty leaves only Commander's picture.

## Fonts that ship with Commander

All under the SIL Open Font License, with the licence text next to each:
Barlow Condensed SemiBold (the default, already in Commander), Orbitron,
Rajdhani, Share Tech Mono. Downloaded from the Google Fonts repository on
GitHub, each file named with its size to the owner before downloading.
Fonts a player adds are the player's own responsibility (the owner,
2026-12-02).

## Stored

Per button in the layout file: `title_x`, `title_y` (the title's centre, as
a fraction of the picture's width and height, 0 to 1; absent means the
default place), `title_size` (`small`, `medium`, `large`; absent means
medium), `font` (a built-in font's name, or a path relative to the
configuration folder; absent means the default font).

## Texts (approved)

| Place | Text |
|---|---|
| Under the preview | Drag the title to place it. |
| Heading | Title size |
| Choices | Small, Medium, Large |
| Button | Reset title position |
| Heading | Font |
| Buttons | Choose font, Default font |
| A font file that cannot be used | Could not use this font file. |

## Left to the builder

The drag handling, the font list in the editor, how the picture code takes
a font, position and size, and the tests.
