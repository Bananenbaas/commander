# picture

## Errors

- `ErrBadFont`, `ErrFileTooLarge` and `ErrTooLarge`: users read these texts as they are.
- `IsOpenError`: the system's error for a file that can't be opened already names the path, so callers don't put the file's name in front of it.

## Titles

- `builtins` is in the order in which the button editor lists the fonts.
- `drawTitle` takes 0.7 of the ascent for a font without a cap height. That is about the cap height of most fonts.
- `TestDefaultPicturesUnchanged` and `TestTitlesOnOneLineUnchanged` pin the pixels of buttons with a title on one line. With other pixels, `apply` sends the pictures of all those buttons to the KB7 again.
- `FitTitle` takes a title in a font that can't be read as one that fits. The error comes when the button is drawn.
- A title with a line break is a name above a value (`splitTitle`). `twoSlots` keeps room for accents and descenders whatever the text is, so the name doesn't move when a plugin sends another value.
