# displaypad

## Drawing

- `Margin`: the rim of a key hides its outer pixels at a normal viewing angle. On our DisplayPad a title drawn over the full 102 x 102 pixels wasn't visible (2026-12-02). Base Camp keeps 12 to 14 pixels clear on every side of its own buttons (capture 60).

## Loop

- `Deps.Status` and `Deps.Pressed` are called from the goroutine of `Run`. While they wait, key presses and pictures wait too.
