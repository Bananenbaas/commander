# run

What the keyboard does after its own events, with a held lock key and with the
lighting stream is in [`../PROTOCOL.md`](../PROTOCOL.md).

## The loop

- `Run`: one goroutine owns the keyboard. New keyboard work gets a step of its
  own in the loop, such as `screenStep`, so that it falls between two lighting
  sets and never inside one.
- `Deps.Now` must follow real time: `Run` waits with the runtime's timers and
  only reads the clock to know what is due.
- `Deps.Light`: once `Run` has started, only `Run` may use the engine.
- `release` comes before `EnableNotifications` and before every switch, because
  the keyboard package drops the touch releases that arrive meanwhile. A chord
  still held then would stay pressed.
- `switchedStep` polls first when another device's loop ended the switch by
  hand. That loop saw a game start or end that this one hasn't seen yet, and
  without the poll the KB7 would switch twice.

- `Steps` is the one runner of every device with buttons. `op.at` is the moment
  the button came in, which `Executor.Tap` needs to drop a dangerous button that
  waited too long. The check is there and in `plugin.Manager.Action`, so an
  editor or a file that forgets to ask for holding can't get around it.
- `pendingTap.need` is set when the touch comes. When the plugin calls the action
  dangerous only while the button is held, the shorter wait ends in a refusal by
  the runner.

## Which profile the first connect takes

- `Resume.Active`: the keyboard is known to be on `Profile`. `Resume.Known`: it
  is known to be on `On`, as an apply left it. With neither, the switch goes
  through another profile first, because the keyboard doesn't confirm a switch
  to the profile it is on.

## A keyboard that doesn't answer

- `WaitReplug` has two causes that end differently. After failed connects or
  switches (`failures`), any input that is read ends it. After the reads of
  `healthStep`, only such a read ends it: a keyboard that stopped answering
  commands still sends its touches. So keep `health` apart from `failures`.
- `healthRetry`: the keyboard was seen not answering for about 5 s and then
  going on, so one read that timed out isn't reported yet.
- `silentDump`: one lighting set without any answer happens in passing, so two
  in a row count.
- `frame` waits for `quiet` only after a set of which no frame was answered. A
  set that was answered in part is followed by the next one in time, as Swarm II
  does.
- `lockWait`: that a mixer list or a profile switch sent while a lock key is
  held does harm was never measured. They wait to be safe.
