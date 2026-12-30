# displaypad

## Drawing

- `Margin`: the rim of a key hides its outer pixels at a normal viewing angle. On our DisplayPad a title drawn over the full 102 x 102 pixels wasn't visible (2026-12-02). Base Camp keeps 12 to 14 pixels clear on every side of its own buttons (capture 60).

- `drawKey` puts the finished 76 by 76 px picture on the key without scaling it. Only a button whose text was moved by hand before `title_on_key` existed still goes through `insetCrop`.

## Loop

- `Deps.Status`, `Deps.Pressed` and `Deps.InView` are called from the goroutine of `Run`. While they wait, key presses and pictures wait too.
- `tellInView` compares in every round instead of being called where the page changes, so no path that shows or clears the keys can forget it.

## A key whose action failed

- Each press gets a `Press.Report` with a `token`: the key, the number of the press and the file of buttons it was in. The runner calls it from one of its two goroutines, or from the loop itself when too many presses wait. The plugin manager calls it when a plugin says later that an action failed. It only adds to `outcomes`, which never waits. `took` decides in the loop whether the button that was pressed still stands there.
- `sign.settled`: results of presses up to this number no longer count for that key. A failure settles its own press, so each press has one sign. A press that works settles only the ones before it, because its plugin can still say that it failed.
- `dropSigns` settles every press so far. `sendKeys` calls it whenever other buttons come or the keys were away (lock, unplugging, Base Camp), so a sign never comes back. `follow` calls it when another game profile shows the same buttons: `signsOf` is the game profile the signs belong to.
- `withSign` works on the finished picture in `drawn`, so nothing is drawn again for it. `drawn` stays without the sign.
- The 2 seconds start at release or when the sign can be sent, whichever comes later. `KeyGap` can delay it by 250 ms.
- The shape in `sign.go` is the window's `triangleMark`, in the same 16 by 16 units. Change both together.
