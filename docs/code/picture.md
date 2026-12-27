# picture

## Errors

- `ErrBadFont`, `ErrFileTooLarge` and `ErrTooLarge`: users read these texts as they are.
- `IsOpenError`: the system's error for a file that can't be opened already names the path, so callers don't put the file's name in front of it.

## Button appearance

The KB7 and DisplayPad use the same renderer. `Style.Shape` says for which device
it draws, and `placementOf` chooses the frame,
icon box, and room for the title before the renderer draws any pixels.
Title fitting uses `HasSymbol` when the icon file has yet to load.

On the KB7:

| What the icon shares the button with | Automatic size | Largest size |
|---|---|---|
| Frame and text | 60% | 70% |
| Frame | 70% | 80% |
| Text | 70% | 75% |
| Neither | 90% | 100% |

The percentages use the 142 px width. With the frame and text, automatic
size uses the original 94 by 84 px box to keep existing pictures identical.
The same box and frame apply to a button with all four defaults, even if
the title is empty. An explicit size uses a square box. Clamp it at draw
time so the saved size takes effect again when the button has more room.

Without a frame the icon has a black outline two pixels wide. Each pixel
takes the greatest alpha of the icon and the shifted masks. Only the icon
contributes color. This keeps a dimmed icon at 40% opacity where the masks
overlap. For text, the outline is black at a relative luminance of 0.18 or
higher and white below that. White is the default text color.

Without a frame the title can use more room. With an icon it starts below
the icon. On its own it starts in the middle and can wrap to two lines.
Hiding the title leaves the saved text and its position available for later.
An uploaded picture goes straight to the crop code on both devices.

### A DisplayPad key

A key is drawn on the 76 by 76 pixels that its rim leaves visible, not shrunk from
the KB7's button. The frame fills that square, and the icon and text stand inside it.
Percentages count from the 76 px width:

| What the icon shares the key with | Automatic size | Largest size |
|---|---|---|
| Frame and one text | 50% | 54% |
| Frame, name, and value | 34% | 36% |
| Frame | 70% | 73% |
| One text | 48% | 55% |
| Name and value | 35% | 38% |
| Neither | 90% | 100% |

`Style.OnPad` keeps the KB7's shape for a button whose text was moved by hand,
because its place was chosen on that drawing. `TitleOnKey` says that the place was
chosen on the key, so such a button has the key's shape. `moveTo` then shifts the lines
of the unmoved text as one block and keeps their sizes. The block's middle follows from
the letter sizes and the parts of the key, not from the letters themselves, so a name
stays where it is while the value under it changes. `TextPlace` gives the middle of the
text as drawn. The window starts a drag there. The middle of a button without a visible
icon doesn't count as moved: every new button without an icon gets that place.
`lineRooms` gives each line its part of the key, and `keyLine` takes the largest
letters that stay clear of the frame and its cut corner.

## Titles

- `builtins` is in the order in which the Buttons page lists the fonts.
- `drawTitle` takes 0.7 of the ascent for a font without a cap height. That is about the cap height of most fonts.
- `TestDefaultPicturesUnchanged` and `TestTitlesOnOneLineUnchanged` pin the pixels of buttons with a title on one line. With other pixels, `apply` sends the pictures of all those buttons to the KB7 again.
- `FitTitle` takes a title in a font that can't be read as one that fits. The error comes when the button is drawn.
- `FitName` is for the text a new button takes from a plugin's action. Names of actions that belong together often differ only at the end ("Activate module 1", "Activate module 2"), so it never drops the end. It takes the small size first, then two lines: split at the colon or the parenthesis of the name, else into halves. When that isn't enough, the start stays above and the last words that fit stay below. A name with a choice has two lines already. When the choice doesn't fit, it keeps its first word and the last words that fit; when those two don't fit side by side either, the choice takes both lines and the name goes. `CutTitle` and `FitTitle` keep the start only; they are for a text that a user typed and for a plugin's value.
- A name takes the small size only when `TitleSize` is empty. `SizeMedium` means that the user chose that size.
- `fitting` measures a text in one pass and stops at four times the width: kerning can take a letter back, but never that far. Titles have no limit on their length, and a line to the window can hold one of 1 MiB. It counts in an `int64`, because the width of such a title no longer fits in a `fixed.Int26_6` and would come out negative.
- A title with a line break is a name above a value (`splitTitle`). `twoSlots` keeps room for accents and descenders whatever the text is, so the name doesn't move when a plugin sends another value.
