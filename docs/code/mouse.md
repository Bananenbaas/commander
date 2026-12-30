# mouse

What a save and a restore send, and why the profile is loaded again after them,
is in `docs/G703.md` and `docs/design/g703-lighting.md`.

- `Owner.OnBattery` and `Owner.OnVerdict` run while the owner holds its lock. A
  call to the owner from one of them never returns, so do that on a goroutine of
  its own.
- `Owner.Refusal` also says that the mouse failed or doesn't answer (`device.Failed`,
  `device.Silent`). On the cable, a timeout on the ping, name, or description counts
  as `device.Silent`. On the receiver it counts as "not found" because the mouse
  can be asleep or off.
- `Owner.reload` is only for after a select, on a mouse that was read in onboard
  mode in the same piece of work. That includes a save that didn't change the
  lighting: a write and a select always put the lighting of the two lamps the
  wrong way round.
- `missing`: a request without an answer in the middle of a save or restore only
  means that the mouse is gone when it isn't found again after it. A receiver
  that was pulled out always means that.
- `put` sets the rights of a file to 0644 because `os.CreateTemp` makes it 0600.
