# picture

## Errors

- `ErrBadFont`, `ErrFileTooLarge` and `ErrTooLarge`: users read these texts as they are.
- `IsOpenError`: the system's error for a file that can't be opened already names the path, so callers don't put the file's name in front of it.

## Titles

- `builtins` is in the order in which the Buttons page lists the fonts.
- `drawTitle` takes 0.7 of the ascent for a font without a cap height. That is about the cap height of most fonts.
- `TestDefaultPicturesUnchanged` and `TestTitlesOnOneLineUnchanged` pin the pixels of buttons with a title on one line. With other pixels, `apply` sends the pictures of all those buttons to the KB7 again.
- `FitTitle` takes a title in a font that can't be read as one that fits. The error comes when the button is drawn.
- `FitName` is for the text a new button takes from a plugin's action. Names of actions that belong together often differ only at the end ("Activate module 1", "Activate module 2"), so it never drops the end. It takes the small size first, then two lines: split at the colon or the parenthesis of the name, else into halves. When that isn't enough, the start stays above and the last words that fit stay below. A name with a choice has two lines already. When the choice doesn't fit, it keeps its first word and the last words that fit; when those two don't fit side by side either, the choice takes both lines and the name goes. `CutTitle` and `FitTitle` keep the start only; they are for a text that a user typed and for a plugin's value.
- A name takes the small size only when `TitleSize` is empty. `SizeMedium` means that the user chose that size.
- `fitting` measures a text in one pass and stops at four times the width: kerning can take a letter back, but never that far. Titles have no limit on their length, and a line to the window can hold one of 1 MiB. It counts in an `int64`, because the width of such a title no longer fits in a `fixed.Int26_6` and would come out negative.
- A title with a line break is a name above a value (`splitTitle`). `twoSlots` keeps room for accents and descenders whatever the text is, so the name doesn't move when a plugin sends another value.
