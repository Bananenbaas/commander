# apply

The order of the writes and the reads between them were measured. They are in
[`../PROTOCOL.md`](../PROTOCOL.md) and
[`../design/defaults.md`](../design/defaults.md).

## The active profile

- The keyboard can't be asked which profile is active, it only reports changes.
  So `session` reads the waiting input and asks `SeenProfile` before it leaves a
  switch out or sends one, as a switch to the active profile isn't confirmed. A
  change made between the caller's last look and the opening of the keyboard
  stays unseen. `Report.Chosen` is the last profile chosen on the keyboard
  meanwhile; `Report.On` is where the keyboard ended.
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

- `noteLit` runs after the switch and right before the write, and saves the
  ledger. So a place is listed only when Commander writes its lighting, and a
  crash after the write doesn't lose it. Colors that are on the keyboard already
  are listed too, for a ledger from before the list. A brightness that is there
  already isn't, because the colors may be the user's own.
- `freeLighting` reads the snapshot only when a listed place has no lighting to show, so any other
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
