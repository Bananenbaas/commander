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

- `worker` has two queues, each with a goroutine: `macros` for the steps of a tap,
  and `holds` for keys that go down, come up, or are all let go. So a button that
  is let go never waits for a macro. The order within a queue stays, and there is
  no order between the two. `release` waits only for `holds`: a profile switch
  doesn't end a macro, and doesn't wait for one either.
- At most 8 macros of a device wait in `macros` (`maxWaiting`), and 1 of the same
  button. The one that runs doesn't count, and neither does the first in the queue
  while nothing runs: `busy` tells the two apart, so the limit doesn't depend on how
  fast the goroutine starts. A press past the limit is reported as failed
  (`errTooMany`) on the goroutine that adds it, and it flips no state of the lighting.
  `crowded` keeps it to one line in the log until no macro runs or waits anymore. That
  line is written on a goroutine of its own: the log is a file, and a slow disk would
  otherwise hold up the release of a held button that comes next.
  `holds` has no limit, because a key would stay down.
- The text of an operation (`what`) is also the name of its button for `HoldDown`
  and `HoldUp`, so each button needs its own.
- The context of the worker is the loop's, so a macro also ends while the loop
  itself is still busy. The DisplayPad's module calls `Steps.End` for that.
- Every worker has an `Executor` of its own (`Fresh`), so a release that comes late from
  a loop that has ended can't let go of the buttons of the next one.
- `worker.stop` ends the macro that runs and drops the ones that wait, and lets
  every held key go last. A press that comes after it is dropped, or its key would
  stay down. A program that Windows is slow to start is left behind (see `action.md`),
  so the stop waits for nothing but a key that Windows is slow to take.
- `Steps` is the one runner of every device with buttons. `op.at` is the moment
  the button came in, which `Executor.Tap` needs to drop a dangerous button that
  waited too long. The check is there and in `plugin.Manager.Action`, so an
  editor or a file that forgets to ask for holding can't get around it.
- `pendingTap.need` is set when the touch comes. When the plugin calls the action
  dangerous only while the button is held, the shorter wait ends in a refusal by
  the runner.

## The last lighting set

A set sent after a profile switch replaces the colors the keyboard shows for
that profile, and stays. So when the active profile has no lighting, `run`
sends one last set with that profile's stored colors, and nothing follows it
that could correct a wrong one.

- Every set, including the last one, waits while a lock key is down and for
  `lockWait` (250 ms) after release. A set already started finishes. On stop,
  reload, apply, or handoff to Swarm II, `rest` allows 500 ms from entry for
  the key and the delay together. This gives a quick tap 250 ms to end and
  keeps a held key from delaying shutdown indefinitely. If time runs out,
  the KB7 keeps the colors it shows.

- `resting`: this last set is still to be sent. It is due in the loop like any
  other set and never waits inside a step, because buttons, profile switches
  and volume slides must still be read during the wait after a mixer list.
- `frame` first reads the events that are waiting (`restRead`) and picks the
  colors only when none is left. Another profile may have become active, or
  one with lighting, and then this set must not go out.
- `lightsFirst`: a new mixer list waits for the last set, and for one set after
  every list (`mixer.owed`). Each list holds the lighting back for `mixSettle`,
  so names that keep changing would otherwise keep the lighting away.
- `activate` sends the levels again after a profile switch, but not the mixer
  list, as Swarm II does (`08-profile-switch-desktop-sc-1`). A list after every
  switch kept the lighting away for 750 ms. Only a connect (`resetMixer`) and
  other names write it.
- `mixRedraw` lets the levels wait `mixSettle`, as Swarm II waits 0.44 to
  0.61 s after a switch. The lighting doesn't wait for it.
- `sendMixer` sends one frame with levels per step, `levelGap` apart. Of three
  frames sent within 3 ms the KB7 took only the first: programs 3 and 4 stayed
  at its own 50 and the system volume at 0.
- `settle` is the same wait when `run` stops or leaves the keyboard to Swarm
  II. The loop no longer runs then, so it reads the events itself and follows
  only the profile and the brightness. Touches are dropped, as the actions have
  already stopped. `levels` has the brightness of each profile as it was last
  read or reported since the connect, so a switch back to a known profile sends
  nothing extra to the keyboard.
  It also reads what is waiting when no wait is left: stopping can wait seconds
  for a key that Windows is slow to take, and a profile chosen in that time would
  get the colors of the one before it. That ends after `confirmRead`, so a keyboard
  that keeps sending doesn't hold up the stop.
- `frame` has no such limit. While Fn is held the keyboard sends hundreds of
  reports a second, so the last set can wait until it is let go. A set sent
  before the waiting events are read could be of the wrong profile, and nothing
  would correct it.

## Which place the keyboard shows

`place` in `place.go` is the only code that answers this, with the reason. The
first that applies wins:

1. `kept`: after a restart of the loop, the place the keyboard is on, or the one its game
   profile moved to.
2. `byHand`: the game profile switched to by hand.
3. `byProgram`: the game profile of the program that was started last.
4. `byDefault`: the default profile.

`kept` is what `follow` does while the loop runs: the keyboard moves only when
what Commander asks for changes. It ends in two cases:

- The place lost its game profile (`lost`): it was deleted or taken off the KB7. A game
  profile that moved to another place on the KB7 takes the keyboard along (`now`), also
  when it isn't the active one. `Resume.Game` is the game profile the
  keyboard showed there, empty when there was none. It is the active one when the
  keyboard was on its place, so a game profile that is put on the KB7 while the
  default profile's place stands in for it takes the keyboard along.
- Commander asks for another place than the game profile that was active before
  (`Resume.Was`, empty for the default profile) has now. This is how a game that
  started or ended during a save is seen. Both places come from the new
  configuration, so a change of the configuration alone doesn't count here.

A game profile that isn't on the KB7 gives the default profile's place. A new way
to choose a game profile sets the `gameswitch.Switch`, or gets a reason here.

- `Resume.Chosen`: the place was chosen on the keyboard during the save.
  `leadChosen` handles it as `read` handles a choice, before the first poll, so a
  game that started or ended meanwhile still ends it. The choice then takes the
  place of `Was`, or the keyboard would stay on it after its end.
- The order in which the games started is in the `gameswitch.Switch` (`Order`),
  because it must outlive this loop, and the DisplayPad must choose the same game.
  A loop whose configuration doesn't have a program leaves its place in the order
  alone. Two games that start between two polls count as started together.
- `gameswitch.Find` looks for the file, then for the program, because the first
  save of an older folder changes both the file and the name. It uses the name
  only for a switch without a file: another game profile may have the old name of
  a deleted one. `Pin` refreshes the file and the program of a switch each time
  it is found.
- `l.expected` is the place without `kept`. `follow` switches only when that
  changes, which leaves a place chosen on the keyboard alone.
- `apply.finalProfile` only decides where the keyboard waits until the loop
  starts again, and where `kb7screen apply` leaves it.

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
- `frame` waits for `quiet` only once the keyboard has answered no lighting for
  `longSilence` (1.8 s). That is how long a set without an answer took when each bank
  waited 300 ms, so a short pause of the keyboard doesn't stop the lighting for long.
  Until then `lightsReady` lets one set go at a time (see `LightsReady` in
  [`keyboard.md`](keyboard.md)), and reads what was pressed before each. With a keyboard
  that says nothing, the second set starts 1.5 s after the first, and the long rest
  begins 0.6 s later.
- `lockWait`: that a mixer list or a profile switch sent while a lock key is
  held does harm was never measured. They wait to be safe.
