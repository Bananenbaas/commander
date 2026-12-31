# child

Starts another program with pipes and no window, and ends it. The plugins and [`guest`](guest.md) use it.

- On Windows the program is made inside a job with kill on close, suspended, and only then
  runs its first thread. So it can't start another program outside the job
  first, and Windows ends it when Commander ends, also after a crash, and also when that is
  before its first thread runs. `os/exec` can't give a job, so `create_windows.go` calls
  `CreateProcess` itself. A program that joined the job after it was made could stay behind,
  suspended, and keep its file in use.
- `Options.Alone` limits the job to one process: Windows then refuses every program
  it tries to start, also one that asks to leave the job. Without it, as for the
  plugins, a program may start others, and one that asks to leave the job stays when
  the job ends.
- `Options.Image` is an open file. The program runs only if it is that same file, by
  volume and file number; otherwise it is ended before its first instruction and `Start`
  gives `ErrOtherFile`. On other systems than Windows the option does nothing. The
  plugins don't use it.
- `StartChecked` starts a program that goes on by itself, without pipes or a job, and with
  the same check of the file. The updater starts Commander with it.
- `Ended` is true only after Windows has signaled the handle of the process. A
  program that was told to stop, but still waits for a driver, hasn't ended: it can
  still hold its device. `Ended` learns of the end through `Wait`, `Over`, or `End`, so it
  says false of a program that ended by itself until one of those is called.
- `End` ends the whole job and waits. It can be called again, and then waits
  again for the same end. `Kill` ends only the program and not what it started.
- `Over` gives a channel that closes once the program has ended, without ending it.
- `Wait`, `Over` and `End` close the pipes once the program has ended. Read what is still in them
  first, or it is lost.
- `Close` ends what is left in the job, waits at most `closeWait` for it, and closes
  the job. Its wait says nothing about the end, so ask `Ended`.
- `Refused`: Windows doesn't let the file run, for example because a virus scanner
  or a policy holds it back.
- On other systems there is no job. `End` and `Close` end only the program itself,
  `Alone` does nothing, and the program goes on when Commander crashes, unless it
  stops when its input closes.
