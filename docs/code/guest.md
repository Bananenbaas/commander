# guest

The Go side of `commander-devices`, the second program that will hold the devices
that moved to Rust. The messages are in [`rust/wire.md`](rust/wire.md), the program
itself in [`rust/devices.md`](rust/devices.md). [`guestdevices`](guestdevices.md) decides when
it runs. Its path and SHA-256 come from [`secondfile`](secondfile.md).

- `core.go`, `run.go`, `blame.go`, `calls.go`, `uses.go`, `keys.go`, `writing.go`: the core. It has
  all state and all rules, and no goroutine, lock, clock, or pipe. `step` takes one thing
  that happened, with the time, and gives back what to do, in order. `happened.go` lists
  both. The same input always gives the same output.
- `shell.go`, `process.go`, `program.go`: the shell around it. It has no rules.
- `message.go`, `strict.go`: reading and writing a line. The tests read
  `crates/wire/cases/`, the same files as the tests in Rust, and fail when the folder
  or a file isn't there. `encoding/json` takes a key in other capitals, a missing key
  and `null`, so `strict.go` goes over the keys itself. A line that Go writes is read
  back first: what Rust would refuse is never sent.

## The goroutines

| Goroutine | What it does |
|---|---|
| core (`shell.live`) | the only one that touches the core. It takes one thing at a time from one channel, and never waits for another goroutine |
| keys | runs `Press` and `Release`, in order |
| news | runs `Event`, `Listed`, `Blamed`, `Changed`, and `Logf`, in order |
| one per report | runs the `report` of a device. One device never has two at once, also when it is used again, and they come in the order in which things happened |
| process, reader, errors, writer | one of each per started program. They only pass on what happened, and do what they are told |
| one per piece | runs `Keep`. One device never has two at once, and its pieces come in the order in which the program sent them |

There is no lock. `Now` and `Status` read an atomic value that only that goroutine writes. A new
rule goes in the core, and never in a goroutine.

What is due is never stored: `core.next` works it out from the state, for the timer and
for the work itself. When the timer goes off, what is in the channel by then goes first. So
an answer that is in the channel isn't late, also after the PC slept. The channel holds 64
things. An answer behind more than that, or one that is still in the pipe, can count as late
although the program wrote it in time.

## The search

`TestNoOrderOfWhatHappensBreaksARule` lets a small Rust program and callers do things in a
random order, three million steps, and checks the tables below after each step. The checks
are in `judge_test.go`, written apart from the core. Change both when a rule changes. The
test names the seed when it fails:

```sh
COMMANDER_SEARCH_SEED=<seed> go test -count=1 -run NoOrder ./internal/guest
COMMANDER_SEARCH_TIME=10m go test -count=1 -v -timeout 20m -run NoOrder ./internal/guest
```

The second one takes other seeds each time.

## What a caller must know

- `Press` and `Release` must not block: the next one waits, and so does a release of any
  other device. Of the `Program` they may call only what doesn't wait for the program:
  `Now`, `Status`, `Start`, and `Again`. Everything else goes in a goroutine of the
  caller. `Wake` waits up to 5 s and `Use` up to 2 s, `Instance.Stop` waits as long as the
  caller says, and `Sleep` and `Stop` wait for the last `Release` themselves. `Steps`
  fits, because it only adds to a queue.
- The other callbacks may block and may call the `Program`. They never hold up a press or
  a release. When `Event`, `Changed`, and `Logf` are 1,000 behind, the oldest are left
  out, but never a device that came or went, never a `Listed`, and never a `Now`. When the `report` of a
  device is 100 behind, the oldest are left out, but never the last one of a use.
- A `report` that hangs holds up those of the next use of that device too. A device that is
  plugged in again, or that the next program finds, has another number, and so its own order.
- A `Keep` that hangs holds up the other pieces of that device. When the connection ends,
  its context ends too, and the pieces that still wait are never kept. The program got no
  answer for those.
- `sleep` is sent, and a program counts as ended, only after the last `Release` has
  returned.
- `Release` can come more than once, and for a device with no key down. A key that
  comes up is passed on also when it was let go before.
- `Program.Stop` and `Instance.Stop` can be called again. True means that Windows says
  that the program has ended, or that the program closed the device. Stopping can take
  8 s: 5 s for the devices, 1 s for `stop`, 2 s for the end. A stored write that is
  under way comes on top of that, up to 180 s, see below. If Commander itself ends before
  `Stop` says true, Windows ends the program with it, also in the middle of a write.
- A `Stop` while Windows makes the process can't call that off. It says false when its wait
  is over, and the program is ended as soon as it is there. Before that, while the
  file is checked, a `Stop` means that nothing starts. Then it says true when the file is
  closed, after one more block of it at most. So after a true the file can be replaced.
- `Start` does nothing until the old one has stopped.
- `Close` ends the goroutines, only after `Stop` said true. After it nothing works anymore.
  It waits for the callbacks that run or still have to come, so after a true none comes
  anymore. It says false when that takes more than 2 s, and always when a callback calls
  it. Then it is closed all the same, and another `Close` waits again.
- A device has at most three calls open beside a `release`. One more gets `busy`. The
  program takes four, so there is always room for the `release`. A `save` counts until its
  answer, also when its caller stopped waiting, or until a `ping` says that all is written.
- Nothing but `Start`, `Stop`, and `TakeOver` works before the answer to `hello`.
- `Sleep` before the PC sleeps, and `Wake` after it, also after a sleep that was
  called off. Without `Wake` the buttons can stay dead. A `Wake` calls off a `Sleep` that
  wasn't sent yet.
- `Now.Off`: it doesn't try again by itself. `Again` is for someone who asks for
  another try, or plugs something in. It starts the count of the ends anew, also while the program runs or
  waits for its next start.
- `TakeOver` says once and for the whole run whether an old engine in Go may have the
  devices: only when nothing was ever started, because the file is missing, is another
  one, or Windows doesn't run it. After a yes the program is never started. The caller
  must hold the name `Local\Commander-Devices` before it asks.
- `Use` takes a `Place`: the number of a device and of the program that found it, from
  `Event.Place`. So a use that was meant for a device of an earlier program gets
  `not_connected`, and never another device that has its number now. `Apply` of a use that
  is over gets the same. Nothing is written for either.
- `Apply` returns as soon as its context ends. The call goes on, and a `Stop` calls it off.
- Each `DevicesChanged` gives one `Listed`, with the number of the program. It comes after
  every device that came or went because of it, in the same order as `Event` and `Changed`. With an
  error it says nothing about what is there.
- `Skip` takes the USB numbers that the program may not list, such as `1532:ff02`. They count from the next
  `hello` and the next `DevicesChanged`, until another `Skip`.
- `Blamed` comes right before the `Changed` that says that the program has stopped, see below.
- The numbers of the devices start again with each new program. `gen` doesn't, so a
  late `Stop` of an old use can't touch a device of the next program. After a restart
  the devices are found again, and somebody has to call `Use` again.
- When the connection ends during a `Use`, the caller gets an error at once, but `report`
  only says the end when the program is gone.
- Without a sum only a build with version `dev` starts the file.
## When a press gets through

Only after a `ready` of the use that counts now. This closes the way, and at the same
moment every key is let go:

| What | What opens it again |
|---|---|
| another state than `ready`, a `fault` of the device, or one of the program itself | the next `ready` |
| the device is let go, or its state is `closed` | a new `use`, and its `ready` |
| `Sleep` | a `ready` that comes after the answer to that `sleep`, or to a later `wake` |
| `Stop`, a line that can't be written, or the end of the connection | nothing: the next program starts anew |

A `ready` that was on its way when the PC went to sleep is older than the answer to
`sleep`, because answers and events come in one line. So it opens nothing. Any answer
counts, also an error or one that is late.

An event with a number that was there already does nothing, but the keys are let go:
something is wrong. The highest number counts. After a gap the way stays open, so the
press that shows the gap is passed on after the release.

## A stored write is never cut

A `save` that was written to the pipe is over only when its answer came, or when the
program says `critical_ms` 0 in the answer to a `ping` that was sent after it. As long as
neither is so and the program answers, Go doesn't send `stop`, doesn't close the input, and
doesn't end the program. That lasts at most 180 s.
How long a write takes is only a guess, of the caller and of the maker. So it counts only
when the program doesn't answer anymore.

The program does the saves of one device one after the other. So a stop asks for the `release`
of every device at once: that calls off the saves that haven't begun, and the device closes
after the one that has. Without it a save could begin long after the stop, and its time would
be over before it was.

`run.writes` knows both times, and `run.answers` says which one counts:

| What Go knows | The program answers: until | It doesn't: until |
|---|---|---|
| a `save` is being written to the pipe, and the pipe is blocked | 180 s after the start of that | the time that the `save` got, from the same moment |
| a `save` was written to the pipe | 180 s after the end of that, also when that is long after `Stop` | the time that it got, from the same moment |
| two of them | each has its own time, and the last one counts | the same |
| a `save` that still waits in the queue | nothing: it isn't there for the program | the same |
| the answer to a `save`, also an error or a late one | that `save` is over | the same |
| the answer `unknown` to a `save` from before a sleep of the PC | 180 s after the PC woke, or until the device is `ready` or `closed`: the program counts the time asleep and gives up too early, while its write goes on | what it was before that answer |
| an answer to a `save` that can't be read | nothing: the next `ping` tells | the same |
| `critical_ms` is 0 | every `save` from before that `ping` is over | the same |
| `critical_ms` is more than 0 | 180 s after that answer, and so does every `save` from before that `ping` | what it says, from that answer, also when a `save` got more |
| a `ping` from before a `save` | says nothing about that `save` | the same |
| an answer to a `ping` that comes late | counts too. When a later `ping` had its answer already, it only adds time | the same |
| an error as the answer to a `ping` | it answers, and nothing is over | |
| what `critical_ms` says after the end began | at most 180 s after the first answer to a `ping` that was sent after the `release` of every device. Only then is it sure that no other `save` begins | the same |
| a `fault` without a device | 180 s after it, for what may run then | the same as before it |
| the PC slept | that time doesn't count, give or take 3 s | the same |

- **It answers** until two pings in a row are late, or the connection breaks. Any answer to a
  `ping`, also a late one, makes it answer again.
- After a `fault` without a device it counts as a program that answers, although no `ping` gets
  an answer anymore. It finishes its write and then ends by itself. A new `save` gets `failed`.
- A guess is never less than 2 s. That is the time in which one more answer can come.
- While a write may run, Go asks `ping` every second, also when nothing stops. When nothing
  can be asked anymore, it still looks at the clock every second, or it wouldn't see that the
  PC slept.
- After `Stop` begins, no `save` is sent anymore, also not one that waits in the
  queue: it gets `stopping` at once. Go goes on as soon as the write is over. That is about
  180 s after the stop at the latest. It is later only when the `release` comes late: behind a
  `save` in a blocked pipe, which can take 180 s there, or when the program refuses it with
  `busy` or `too_late`. Then the 180 s start again with the next `release`.
- A program that answers again after its guess was over can still be writing. What was done by
  then isn't undone. A `stop` that waits behind another line is taken back. After a `stop` that
  was sent, or once the input is closed, nothing can be asked: then the program ends by itself
  after its write, and Go ends it 180 s after its last answer at the latest.
- When a line can't be written, Go lets go of the keys at once and sends nothing more. The
  connection ends only when all that the program wrote before is read, or after 1 s. So an
  answer that was on its way still reaches its caller, and the log has the last lines.
- When the connection ends, Go waits for the guess or for the program to end by itself.
- A program that hangs is ended after 15 s of silence and 2 late pings, or when the
  guess for its write is over. From the second late ping on a `save` gets `busy`, or each
  one would add its time. So a hang is found at most 180 s after the last `save`.

**A write can still be cut** when it takes more than 180 s, and when it takes longer than the
guess in a program that doesn't answer, or after the connection broke. The same goes for a
`save` in a blocked pipe that gets through in the moment in which its time is over, and for one
that the program reads long after it was written and before it answers another `ping`: Go
can't see when the program has read it.

## Who ended the program

A thread that ends the program says on stderr which device it was working on: `fault c0000005 1532:ff02`.
[`rust/hid.md`](rust/hid.md#the-last-words-of-the-program) says how, and for which ends nobody is named.
Go believes that line only when all of this is so:

- it has exactly that form, and nothing else is in it;
- the program ended by itself: nobody asked for a stop, not even while it was ending, and it didn't hang;
- the number in it is the exit code that Windows gives for the process. A program that Go or somebody else ends has
  another one.

When lines with the same exit code name two devices, the last one counts. Where the line stands between the others says
nothing, as other threads can still write after it. `Blamed` gets the USB number. What follows from it is up to
[`guestdevices`](guestdevices.md).

## Which file runs

Commander holds the file open while it takes the sum and starts it, so nobody can
change or replace the file itself. Windows looks up the name once more at the start,
though, and a folder in it can be a link that now leads elsewhere. So before the first
instruction runs, `child` compares the file behind the new process with the open one,
by volume and file number. Another file never runs, and counts as `CauseChanged`.

**What remains when others can write in the folder:** they can put a library beside the
program, which Windows then loads, and nothing here checks that. With good timing they
can also put another file in place for the start and a link to the right one for the
check. So the folder must be one that only the user and administrators can write to.

## Choices

- The program is started at most 3 more times in 10 minutes, after 1, 5 and 30 s. The
  end after that puts it off, also when a device is named each time. `guestdevices` starts that count anew when it
  leaves a device out. A late `hello`, `other_copy` and another error of
  Windows at the start count too.
- A `ping` that finds the queue full counts as late. Otherwise a program that reads
  nothing would never be found.
- A `release` that was never written, or that the program refuses with `busy` or
  `too_late`, is asked again until the device is closed or the program has ended, also when
  it says so late. After any other error Go waits for the status `closed`, and the next
  `Stop` asks again. After a write, `stop` waits up to 5 s for a device that answered its
  `release` with `no_answer`, or not at all. Rust must do the calls of one device in the
  order in which they came.
- After a stop was asked a device is only `stopping`, `still stopping` or `closed`,
  whatever its older statuses say.
- One late `ping` never ends the program, also after hours of silence, because a PC
  that wakes up looks just like that. When something happens more than 5 s after the timer
  should have gone off, the PC slept. While a write may run, 2 s is enough: Go then looks at
  the clock every second, and a sleep that isn't seen would be taken from the time of the
  write. The late pings and the silence count from then, what is
  down is let go, and a `ping` that was out gets its second again.
- When 1,024 calls whose answer still matters have none, the program counts as hung. Go
  can't forget them: a late answer to `ping` can still protect a write, and one to
  `release` can close a device.
- A `use` with a result that can't be read may have opened the device, so it counts as one
  without an answer.
- A new `use` of a device, and a line that can't be read, let go of what is down too:
  the key that comes up may be in what was lost. A press right after a gap is passed on
  after the release.
- A call that nobody waits for anymore is taken out of the queue if it wasn't written.
  A `use` that was never written failed, so the device isn't open.
- After a flood without a line end Go still reads and drops what comes, or the program
  would end because nobody reads, in the middle of a write.
- On Linux the file isn't held between the sum and the start, nothing compares it, and
  there is no job.

## The tests with the program from Rust

`COMMANDER_PRETEND_EXE` with the path of the example `pretend` runs the tests in
`real_test.go`: a whole life of a pretend keyboard, one that the maker's program holds, one
that hangs, a kill in the middle, and 10,000 presses. **Never give it the real
`commander-devices`**, which would open the devices of this PC.
[`rust/devices.md`](rust/devices.md) says more about the example.

```sh
cargo build --release --locked -p devices --example pretend
COMMANDER_PRETEND_EXE=<full path> go test -count=1 -v -run Pretend ./internal/guest
```

The delay of a press, measured on December 30, 2026 on Windows 11, with a release build
and other work on the PC (the processor was 31 to 100% busy). The worst of three runs:

| 10,000 presses, there and back | Within |
|---|---|
| 50% | 0.20 ms |
| 95% | 0.26 ms |
| 99% | 0.44 ms |
| the slowest | 2.3 ms |

None was missing. This is the time from `ask` for a `ping` to the call of `Press` for the
press that the program makes of it: two pipes, the goroutines on this side, and three
threads in Rust. One press from a device takes only the way back. It doesn't show what USB,
a device, the actions or Windows' own key press add, nor what happens with many devices or
right after a rest: the presses came 5.2 ms apart.

The keys were let go 1.1 to 2.1 ms after the program was killed.
