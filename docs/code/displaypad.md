# displaypad

## Drawing

- `Margin`: the rim of a key hides its outer pixels at a normal viewing angle. On our DisplayPad a title drawn over the full 102 x 102 pixels wasn't visible (2026-12-02). Base Camp keeps 12 to 14 pixels clear on every side of its own buttons (capture 60).

- `drawKey` puts the finished 76 by 76 px picture on the key without scaling it. Only a button whose text was moved by hand before `title_on_key` existed still goes through `insetCrop`.

## Loop

- `Deps.Status`, `Deps.Pressed` and `Deps.InView` are called from the goroutine of `Run`. While they wait, key presses and pictures wait too.
- `tellInView` compares in every round instead of being called where the page changes, so no path that shows or clears the keys can forget it.
