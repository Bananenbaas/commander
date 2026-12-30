# guest

The Go side of `commander-devices`, the second program that will hold the devices
that moved to Rust. The messages are in [`rust/wire.md`](rust/wire.md), the program
itself in [`rust/devices.md`](rust/devices.md). Commander doesn't start it yet.

- `core.go`, `run.go`, `calls.go`, `uses.go`, `keys.go`, `writing.go`: the core. It has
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
| news | runs `Event`, `Changed`, and `Logf`, in order |
| one per report | runs the `report` of a device. One device never has two at once |
| process, reader, errors, writer | one of each per started program. They only pass on what happened, and do what they are told |
| one per `keep` | runs `Keep` |

There is no lock. `Now` and `Status` read an atomic value that only that goroutine writes. A new
rule goes in the core, and never in a goroutine.

What is due is never stored: `core.next` works it out from the state, for the timer and
for the work itself. When the timer goes off, what came in before it goes first.
So an answer that was there in time isn't late, also after the PC slept.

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

- `Press` and `Release` must not block: the next one waits, and so does a release. They
  may ask the `Program` anything but `Sleep` and `Stop`, which wait for the last
  `Release`. `Steps` fits, because it only adds to a queue.
- The other callbacks may block and may call the `Program`. They never hold up a press or
  a release. When `Event`, `Changed`, and `Logf` are 1,000 behind, the oldest are left
  out, but never a device that came or went, and never a `Now`. A `report` is left out
  when it is 100 behind.
- `sleep` is sent, and a program counts as ended, only after the last `Release` has
  returned.
- `Release` can come more than once, and for a device with no key down. A key that
  comes up is passed on also when it was let go before.
- `Program.Stop` and `Instance.Stop` can be called again. True means that Windows says
  that the program has ended, or that the program closed the device. Stopping can take
  8 s: 5 s for the devices, 1 s for `stop`, 2 s for the end. A stored write that is
  under way comes on top of that, see below. If Commander itself ends before
  `Stop` says true, Windows ends the program with it, also in the middle of a write.
- A `Stop` while Windows makes the process can't call that off. It says false when its wait
  is over, and the program is ended as soon as it is there. Before that, while the
  file is checked, a `Stop` means that nothing starts.
- `Start` does nothing until the old one has stopped.
- `Close` ends the goroutines, only after `Stop` said true. After it nothing works anymore.
- Nothing but `Start`, `Stop`, and `TakeOver` works before the answer to `hello`.
- `Sleep` before the PC sleeps, and `Wake` after it, also after a sleep that was
  called off. Without `Wake` the buttons can stay dead. A `Wake` calls off a `Sleep` that
  wasn't sent yet.
- `Now.Off`: it doesn't try again by itself. `Again` is for someone who asks for
  another try, or plugs something in.
- `TakeOver` says once and for the whole run whether an old engine in Go may have the
  devices: only when nothing was ever started, because the file is missing, is another
  one, or Windows doesn't run it. After a yes the program is never started. The caller
  must hold the name `Local\Commander-Devices` before it asks.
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
| `Stop`, or the end of the connection | nothing: the next program starts anew |

A `ready` that was on its way when the PC went to sleep is older than the answer to
`sleep`, because answers and events come in one line. So it opens nothing. Any answer
counts, also an error or one that is late.

An event with a number that was there already does nothing, but the keys are let go:
something is wrong. The highest number counts. After a gap the way stays open, so the
press that shows the gap is passed on after the release.

## A stored write is never cut

`run.writes` knows until when a write may take. Before that time Go doesn't send
`stop`, doesn't close the input, and doesn't end the program.

| What Go knows | Until when |
|---|---|
| a `save` is being written to the pipe, and the pipe is blocked | the time it got, from the start of that write |
| a `save` was written to the pipe | the time it got, from the end of that write, also when that is long after `Stop` |
| a `save` that still waits in the queue | nothing: it isn't there for the program |
| the answer to that `save` | over |
| a `ping` that was sent after the `save` | what `critical_ms` says, also when it is less |
| a `ping` from before the `save` | that `save` keeps its own time |
| a late answer to a `ping` | counts too; an older one than the last only adds time |
| any of these | at most 180 s from that moment |
| what `critical_ms` says after the end began | at most until 180 s after that beginning, or until the own time of the last `save` |

- After `Stop` begins, no `save` is sent anymore, also not one that waits in the
  queue: it gets `stopping` at once. Go then asks `ping` every second, and goes on as soon
  as the write is over. That is after 180 s at the latest. Only a `save` that was still
  stuck in a blocked pipe can take twice that: 180 s in the pipe, and 180 s for itself.
- `stop` that waits behind another line is taken back when a late `ping` says that a write
  goes on after all.
- When the line to the program breaks, nothing can be asked anymore. Go lets go of the
  keys at once, and waits for that time or for the program to end by itself.
- When a blocked pipe lets a `save` through in the same moment in which its time is over,
  that write can still be cut. Go can't see that the program has read it.
- A program that hangs is ended after 15 s of silence and 2 late pings, or when the
  time of its write is over. From the second late ping on a `save` gets `busy`, or each
  one would add its time. So a hang is found at most 180 s after the last `save`.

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
  end after that puts it off. A late `hello`, `other_copy` and another error of
  Windows at the start count too.
- A `ping` that finds the queue full counts as late. Otherwise a program that reads
  nothing would never be found.
- A `release` that was never written, or that the program says it didn't start in time,
  is asked again until the device is closed or the program has ended, also when it says
  so late. After any other error Go waits for the status `closed`, and the next `Stop` asks
  again. Rust must do the calls of one device in the order in which they came.
- After a stop was asked a device is only `stopping`, `still stopping` or `closed`,
  whatever its older statuses say.
- One late `ping` never ends the program, also after hours of silence, because a PC
  that wakes up looks just like that. When the timer goes off more than 5 s too late, the
  PC slept, and the late pings and the silence count from then. For a stored write the
  time asleep does count.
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
