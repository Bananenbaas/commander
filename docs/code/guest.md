# guest

The Go side of `commander-devices`, the second program that will hold the devices
that moved to Rust. The messages are in [`rust/wire.md`](rust/wire.md), the program
itself in [`rust/devices.md`](rust/devices.md). Commander doesn't start it yet.

- `message.go`, `strict.go`: reading and writing a line. The tests read
  `crates/wire/cases/`, the same files as the tests in Rust, and fail when the folder
  or a file isn't there. `encoding/json` takes a key in other capitals, a missing key
  and `null`, so `strict.go` goes over the keys itself. A line that Go writes is read
  back first: what Rust would refuse is never sent.
- `conn.go`: calls, answers and events over two pipes. `keys.go`: letting go of keys.
- `part.go`, `watch.go`, `process.go`: starting, watching and ending the program.
- `instance.go`: one device, as a `module.Instance`.

## What a caller must know

- `Options.Press`, `Release` and `Event` run on the goroutine that reads. They must not
  block, and must not call the `Program`: the next line waits for them, and so does a
  release. `Steps` fits, because it only adds to a queue. `Press` and `Release` are
  never called at the same time, so a release can't come before the press it is for.
- `Release` can come more than once, and for a device with no key down. A key that
  comes up is passed on also when it was let go before.
- `Program.Stop` and `Instance.Stop` ask once and can be called again. True means that
  Windows says that the program has ended, or that the program closed the device.
  Stopping can take 8 s: 5 s for the devices, 1 s for `stop`, 2 s for the end.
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

## Choices

- The program is started at most 3 more times in 10 minutes, after 1, 5 and 30 s. The
  end after that puts it off. A late `hello`, `other_copy` and another error of
  Windows at the start count too.
- A `save` that the program hasn't told about in a `ping` yet delays the end of a
  program that hangs by the time the save got. A `ping` from before the save doesn't
  change that.
- One late `ping` never ends the program, also after hours of silence, because a PC
  that wakes up looks just like that.
- A new `use` of a device, and a line that can't be read, let go of what is down too:
  the key that comes up may be in what was lost. A press right after a gap is passed on
  after the release.
- A call that nobody waits for anymore is taken out of the queue if it wasn't written.
- On Linux the file isn't held between the sum and the start, and there is no job.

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

In two runs the keys were let go 0.5 and 4.9 ms after the program was killed.
