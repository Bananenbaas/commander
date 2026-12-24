# hidpp

What Commander sends, what it never sends and what our mouse answered is in
`docs/G703.md`.

## FakeMouse

- Set its fields before the first request, or while no request runs: they have
  no lock.
- `OffCode` is 9 because Solaar reads that error as a device that can't be
  reached. What the receiver answers for a mouse that is switched off wasn't
  measured.
- `codeUnknownDevice` is 8: our receiver gave that error for indexes 2 to 6,
  where no device is paired.
- `Fake.Write` calls `Answer` after it let go of its lock. A test needs that to
  see two requests overlap.
