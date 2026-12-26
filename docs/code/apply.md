# apply

The order of the writes and the reads between them were measured. They are in
[`../PROTOCOL.md`](../PROTOCOL.md) and
[`../design/defaults.md`](../design/defaults.md).

## The active profile

- The keyboard can't be asked which profile is active, it only reports changes.
  So `session` reads the waiting input and asks `SeenProfile` before it leaves a
  switch out. A change made between the caller's last look and the opening of
  the keyboard stays unseen.
- `readStored`: that the button and type tables of an inactive profile read
  right was measured, for the lighting table (`0x11`) it wasn't. That is why it
  switches and reads again when the first read fails.
- `finalProfile` can't know in which order the running games were started, so it
  counts them as started together.

## The ledger

- The caller saves the ledger once more after `Apply`, `Restore`,
  `WriteDefaults` or `KeepAsIs`, also when it failed. The `save` they are given
  only covers fixed points on the way.
- `avoidForeign` refuses before any picture is sent, but the first pass may have
  written by then: it gives removed positions their originals back.

- `Ledger.Light` is called before the write, so a write that fails half way
  still counts for a place that is freed later. `Unlight` comes after a write
  that worked.
- `freeLighting` reads the snapshot only when a place is freed, so any other
  Apply does no extra reads. A snapshot that can't be read is a note, because
  an error would make every later save fail as well.

## Progress

- `newTally` counts beforehand what `send` and `write` will do. It assigns slots
  in the order of `send` and has the conditions of `write` for a redraw. A
  change to one of those needs the same change there, or the totals are wrong.
- `WithProgress`: the reporter runs on the goroutine that does the keyboard
  work, so it must return at once.

## The tests

- `fakeKB` behaves as the keyboard was measured to: type writes are queued and
  land on the profile that is active later, a switch to the active profile isn't
  confirmed, and a table directly after an event is refused. A test that fails
  on one of these found a real fault, so don't relax the fake.
