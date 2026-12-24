# picture

## Errors

- `ErrBadFont`, `ErrFileTooLarge` and `ErrTooLarge`: users read these texts as they are.
- `IsOpenError`: the system's error for a file that can't be opened already names the path, so callers don't put the file's name in front of it.

## Titles

- `builtins` is in the order in which the button editor lists the fonts.
- `drawTitle` takes 0.7 of the ascent for a font without a cap height. That is about the cap height of most fonts.
- `TestDefaultPicturesUnchanged` pins the pixels of buttons with the default title. With other pixels, `apply` sends the pictures of all those buttons to the KB7 again.
