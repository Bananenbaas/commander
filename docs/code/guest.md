# guest

The Go side of `commander-devices`, the second program that will hold the devices
that moved to Rust. The messages are in [`rust/wire.md`](rust/wire.md), the program
itself in [`rust/devices.md`](rust/devices.md). Commander doesn't start it yet. Its path
and SHA-256 come from [`secondfile`](secondfile.md).

- `message.go`, `strict.go`: reading and writing a line. The tests read
  `crates/wire/cases/`, the same files as the tests in Rust, and fail when the folder
  or a file isn't there. `encoding/json` takes a key in other capitals, a missing key
  and `null`, so `strict.go` goes over the keys itself. A line that Go writes is read
  back first: what Rust would refuse is never sent.
- `conn.go`: calls, answers and events over two pipes. `keys.go`: letting go of keys.
  `writing.go`: how long a stored write may still take.
- `part.go`, `watch.go`, `end.go`, `process.go`: starting, watching and ending the
  program.
- `instance.go`: one device, as a `module.Instance`.

## What a caller must know

- `Options.Press`, `Release` and `Event` run on the goroutine that reads. They must not
  block, and must not call the `Program`: the next line waits for them, and so does a
  release. `Steps` fits, because it only adds to a queue. `Press` and `Release` are
  never called at the same time, so a release can't come before the press it is for.
  No lock is held during a call. When one of them runs, the next one waits until it
  has returned, and then comes on that same goroutine. `sleep` is sent, and a program
  counts as ended, only after the last `Release` has returned.
- `Changed` runs on the goroutine that watches the program, so it must not block
  either. The `report` of a device has a goroutine of its own: it may block, and may
  stop its own device. When it is 100 reports behind, the oldest are dropped.
- `Release` can come more than once, and for a device with no key down. A key that
  comes up is passed on also when it was let go before.
- `Program.Stop` and `Instance.Stop` can be called again. True means that Windows says
  that the program has ended, or that the program closed the device. Stopping can take
  8 s: 5 s for the devices, 1 s for `stop`, 2 s for the end. A stored write that is
  under way comes on top of that, at most 180 s. If Commander itself ends before
  `Stop` says true, Windows ends the program with it, also in the middle of a write.
- `Sleep` before the PC sleeps, and `Wake` after it, also after a sleep that was
  called off. Without `Wake` the buttons can stay dead.
- `Now.Off`: it doesn't try again by itself. `Again` is for someone who asks for
  another try, or plugs something in.
- `TakeOver` says once and for the whole run whether an old engine in Go may have the
  devices: only when nothing was ever started, because the file is missing, is another
  one, or Windows doesn't run it. After a yes the program is never started. The caller
  must hold the name `Local\Commander-Devices` before it asks.
- The numbers of the devices start again with each new program. `gen` doesn't, so a
  late `Stop` of an old use can't touch a device of the next program. After a restart
  the devices are found again, and somebody has to call `Use` again.
- Without a sum only a build with version `dev` starts the file.

## When a press gets through

Only after a `ready` of the use that counts now. This closes the way, and at the same
moment every key is let go:

| What | What opens it again |
|---|---|
| another state than `ready`, a `fault` of the device, or one of the program itself | the next `ready` |
| the device is let go | a new `use`, and its `ready` |
| `Sleep` | a `ready` that comes after the answer to that `sleep`, or to a later `wake` |
| `Stop`, or the end of the connection | nothing: the next program starts anew |

A `ready` that was on its way when the PC went to sleep is older than the answer to
`sleep`, because answers and events come in one line. So it opens nothing. Any answer
counts, also an error or one that is late.

An event with a number that was there already does nothing, but the keys are let go:
something is wrong. The highest number counts. After a gap the way stays open, so the
press that shows the gap is passed on after the release.

## A stored write is never cut

`conn.writes` knows until when a write may take. Before that time Go doesn't send
`stop`, doesn't close the input, and doesn't end the program.

| What Go knows | Until when |
|---|---|
| a `save` was written to the pipe | the time it got, from the end of that write |
| a `save` that still waits in the queue | nothing: it isn't there for the program |
| the answer to that `save` | over |
| a `ping` that was sent after the `save` | what `critical_ms` says, also when it is less |
| a `ping` from before the `save` | that `save` keeps its own time |
| a late answer to a `ping` | counts too; an older one than the last only adds time |
| any of these | at most 180 s from that moment |

- After `Stop` begins, no `save` is sent anymore, also not one that waits in the
  queue: it gets `stopping`. Go then asks `ping` every second, and goes on as soon as
  the write is over, after 180 s at the latest.
- When the line to the program breaks, nothing can be asked anymore. Go lets go of the
  keys at once, and waits for that time or for the program to end by itself.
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
  is asked again until the device is closed or the program has ended. After any other
  error Go waits for the status `closed`, and the next `Stop` asks again. A late answer
  counts as well.
- After a stop was asked a device is only `stopping`, `still stopping` or `closed`,
  whatever its older statuses say.
- One late `ping` never ends the program, also after hours of silence, because a PC
  that wakes up looks just like that.
- A new `use` of a device, and a line that can't be read, let go of what is down too:
  the key that comes up may be in what was lost. A press right after a gap is passed on
  after the release.
- A call that nobody waits for anymore is taken out of the queue if it wasn't written.
  A `use` that was never written failed, so the device isn't open.
- After a flood without a line end Go still reads and drops what comes, or the program
  would end because nobody reads, in the middle of a write.
- On Linux the file isn't held between the sum and the start, nothing compares it, and
  there is no job.

## The delay of a press

`COMMANDER_DEVICES_EXE` with the path of a `commander-devices` runs the tests in
`real_test.go`: hello, ping and stop, a kill in the middle, and 10,000 presses.

```sh
cargo build --release --locked -p devices
COMMANDER_DEVICES_EXE=<full path> go test -count=1 -v -run RealProgram ./internal/guest
```

Measured on December 30, 2026 on Windows 11, with a release build of the program and
other work on the PC (the processor was 73 to 85% busy):

| 10,000 presses, there and back | Within |
|---|---|
| 50% | 0.17 ms |
| 95% | 0.35 ms |
| 99% | 1.01 ms |
| the slowest | 9.4 ms |

None was missing. This is the time from sending a `ping` to the press that the program
makes of it, so two pipes, both readers and three threads in Rust. One press from a
device takes only the way back. It doesn't show what USB, a device, the actions or
Windows' own key press add, nor what happens with many devices or right after a rest:
the presses came 5.2 ms apart.

In four runs the keys were let go 0.5 to 6.4 ms after the program was killed.
