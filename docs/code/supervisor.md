# supervisor

Who may touch what

- `Supervisor`: `cur`, `applyDone`, `off`, `resume`, `restWhy`, `reloadAt`, `retries`, `triedAt` and the fields for `reloadWhenFixed` belong to the goroutine of `Serve`. `state`, `reported`, `lastRun` and `progressAt` are guarded by `smu`; `queue` and `over` by `qmu`.
- `applyOn` and `applyChosen`: written by the goroutine that does the work, and read by `Serve` only after the result of that work has arrived.
- `markChanged` and `markOwed`: call them only from the function given to `update`.
- `set`: replaces the whole `State`. A field that must outlive the phase, such as `Rest`, `Changed` or `Owed`, has to be copied there.

What the callbacks may do

- `Options.OnState`: runs while the state is locked, on the goroutine of `Serve` or of the loop. It must return soon, and must not call `State` or wait for `Serve`.
- `Options.Reloaded`: runs on the goroutine of `Serve` and must not wait for it.
- `Options.Logf`: is called from several goroutines at once.

The loop

- `stopLoop`: closing the keyboard doesn't change its profile, so the next loop takes the last one as active, unless the keyboard never confirmed the switch to it. It also passes on which game profile was on that place, and the loop decides whether the keyboard stays there (see `run.md`).
- `stopLoop` waits for the loop as long as it takes, so a second loop never starts
  beside it. Only once Commander has to end does it give up, after `loopEndWait`.
  `ending.stuck` is set then: nothing opens the KB7 anymore, and the locks stay
  until the program is gone.
- Work on the KB7 that runs when Commander has to end gets `saveEndWait` (3 min) to
  finish. The longest save has 15 pictures, as many as the KB7 has slots, which take
  about 1 min (13 took 50 s), and the stored lighting and tables of five profiles, an
  estimated 1.5 min (two profiles took half a minute). After that its context ends, so it stops at the next safe point
  of `apply`, between two pictures or tables, and the rest is written at the next start
  (`Owed`). A write that goes on may finish: Commander ends without it only when the KB7
  took or answered nothing for `loopEndWait` (`device.Trace.Moved`), or after
  `writeEndWait` (2 min). A picture takes 2.7 to 4 s, so that is enough for one that goes
  30 times as slow. Then `ending.stuck` is set.
- `expectBreak` notes on the disk, before the first write, that work was broken off, and
  `noBreak` puts it right once the work has ended. So a next start knows it, also after a
  crash or when Windows ended Commander: a save is done again (`defaults.Interrupted`),
  and after restoring default settings or a factory reset the KB7 counts as changed. A
  save that was broken off sends every picture again, because the ledger can say of the
  picture that was being sent that the old one is still there.
- `Options.KeepLocks`: `Serve` and `End` leave the locks, and `FreeLocks` gives them
  back. Commander does that after its other devices have stopped. Call it only when
  `Serve` or `End` has returned. `Close` gives them back in any case.
- `runLoop`: passes `LockHeld` without lighting too, because the mixer page waits for it.
- `watchHeld`: runs as long as `Serve`, so it also sees a held key during a save. The key reader stops with the loop, and the log then says that Commander isn't reading the KB7's keys. `usesKB7` turns it off while Commander doesn't use the KB7.
- `notedKeyboard`: tells `keys.Held` about the profile switches for its log lines. It leaves out the mixer list and the lighting, because they come so often that they would hide the switch.
- `openAudio`: gives a plain nil on an error. A nil `*audio.Windows` in the `run.Audio` interface would not equal nil.
