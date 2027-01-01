# devices

The program `commander-devices`. Commander starts it and talks to it over stdin
and stdout, see [`wire.md`](wire.md). It finds the devices, and opens, lights and
lets go of the ones that Commander uses. It knows Razer and NZXT. It has
never run with a real device.

## Threads

- The reader makes messages of the lines, the router decides, the writer writes.
  The router never waits: it hands a line to the writer or ends the program.
- **The program ends when Commander stopped reading** (`outbox.rs`): when 1,024 lines wait and none was
  read for 15 s, the same time after which Commander ends a program that is silent. A number of lines alone
  doesn't say it: a hundred devices that change four times a second fill 1,024 in little more than a
  second, and then one short pause would end them all. What waits never takes more than 16 MiB, whatever
  the time. Nothing is left out, as Commander counts the events and waits for the answers.
- **One thread per device in use** (`worker.rs`). It starts at `use`, holds the
  lease, and does one job at a time: open, show, look, or save. When it ends, the
  handle is closed and the lease is back. So a device that is let go, paused or
  asleep has no thread.
- **A thread knows which device it is for** (`works_on` of `hid`). When it ends the whole program, it says
  so in one last line, see [`hid.md`](hid.md#the-last-words-of-the-program). Commander leaves a device out
  after two of those.
- **The router has all the state** (`router.rs`, `places.rs`), with a `Desk` for each
  device in use (`desk.rs`). It has no thread, clock or pipe of its own. `happens` takes one
  thing that happened, with its time, and gives back what to do, in order. The same input
  always gives the same output. `hands.rs` is the thread around it: it waits, does those
  things, and decides nothing.
- **A job can be called off until the moment it begins** (`Turn` in `job.rs`). The thread
  takes its turn right before it starts, and a release, pause, sleep, stop or unplug
  takes it away. Only one of the two can win, so nobody has to guess whether a save began.
  The clock is read while the turn is taken, not before it. That one time counts for
  `critical_ms`, for the 180 s, and for the end of the program.
- **After the first message that can't be said no job begins** (`Heard` in `outbox.rs`). The
  router and the writer note it at once, and each thread looks at it while it takes its turn.
  So the rest of what the router had ordered does no harm. A write that had begun goes on,
  and the program waits for it.
- **What a thread does stays with that thread until it is over**: the call, the time of a
  write, and the handle. When a device is gone, its thread moves to `orphans` with all of
  that. `critical_ms`, `sleep` and the end of the program count those too.
- The list of devices is read in a thread of its own, one at a time and at least 250 ms
  apart: at the start, after `devices_changed`, after a wake, and when a device is lost or
  stops answering.
- A number in the `skip` of `hello` or of the last `devices_changed` is in no list, so nothing opens it. That
  is for a device that ends the program while it is listed.
- **A device that hangs while it is listed hides no other** (`lister.rs`). All numbers are listed at
  once, as that is the quickest. Only when that takes longer than 1 s each number is listed again in a
  thread of its own, which gets 1 s too. A number that gives nothing by then is `unknown`: its device
  stays as it was, gets no `gone` and no try, and the log names it once. Its thread is left alone, and
  as long as it hangs the number is left out of every next list. So it keeps one thread busy, however often
  the devices are listed, and the first list keeps one more.
- **An answer that comes too late is used all the same**, for that number only. So a device that always
  takes more than 1 s to be listed is found, and is seen to go, only later than the others. A new list
  follows only when one was made without that number in the meantime, as the answer can be older than what
  that list was for. It waits for its 250 ms like any other. Listing again after every late answer would
  never end with a device that is always slow. A late answer that is an error changes nothing, and is in the
  log. The lister gives the answer while it holds its lock, so no newer list can overtake it.
- That second runs on the real clock, also in a test with a made-up one. So most
  tests have a list that is never given up (`with_list_within` in `program.rs`), or a busy PC would add lists.
- `hello` is answered from a thread of its own, because being the only copy may
  take 10 s. A `stop` in that time still works, and `hello` then gets `stopping`.
  Any other call before the answer to `hello` gets `not_allowed`.
- A panic in the reader or the router is a `fault` without a device, and the program
  ends with an error. After a panic in the writer nothing can be said anymore, so it
  only ends. Every way out lets go of the devices. After a panic in the router `hands.rs`
  does that itself, and it still answers a save that had begun.

## The name

`alone.rs` takes `Local\Commander-Devices` before anything is listed. If another copy
has it, it tries again for 10 s and then answers `other_copy`. A later `hello` may try
again. The name stays until the program ends.

On a system without a side of its own in `hid`, Linux today, `hello` works. A line in
the log says why no devices can be found.

## A device in use

| State | When | What happens next |
|---|---|---|
| `opening` | after `use`, `resume`, a wake, the start of a sleep, a first fault | it opens, and shows the wanted settings |
| `ready` | it is open, and has the settings of `rev` | a look every 2 s: is it still there, and is it free |
| `ready`, `firmware` | it is open, and nobody tried changes on its firmware | the same looks. It can be read, and gets nothing that changes it, see below |
| `held` | the maker's program or Dynamic Lighting has it | the handle is closed. A look every 2 s, and it is lit again |
| `silent` | no answer in time, also when the device said something else in the meantime, no sign of life for a second longer than one transfer may take (see [When a device counts as hanging](#when-a-device-counts-as-hanging)), or it can't be opened | tries after 2, 10 and 30 s, then see below |
| `refused`, `two_alike` or `shape` | two of the same, also when the second one comes later, or another shape than the model | the same tries; they send nothing |
| `refused`, `not_identified` | an answer to the question that is wrong, such as one with another length or checksum | nothing until it is plugged in again |
| `refused` without a reason | the device said no to the newest settings | it waits for other settings |
| `paused` | after `pause` | nothing until `resume` |
| `failed` | a second fault in 10 minutes, or one during a save | nothing until a new `use` |

- A look sends nothing. While a device is held it doesn't list all devices either. It
  looks only at the programs and the setting of Dynamic Lighting. A list is made
  again when those could not be read.
- When the tries are used up, a wake starts them again, and so does a `resume` after a
  `pause`. So does a list on which the device looks different than before. A `devices_changed` without a difference
  gives one more try, at least 30 s after the last one. So quick calls can't make a
  device that fails be asked more often.
- **A unit is one device at one place.** `found` notes which device the list had, and the
  path of its control collection. When a list doesn't have that path anymore, the unit is `gone`,
  with its settings, its firmware and its refusal. That is also so when it was closed, paused,
  held, or one of two alike. What is there then is a new unit with a `found` of its own. No open
  handle is needed for this. The thread opens nothing but that one device, also when the
  list is older than what is plugged in.
- When a second one with the same USB number is on the list, the open handle is closed,
  whatever the collections of the second one look like. The unit is the one that was there first,
  or the first on the list. It goes on by itself when a list has only that one left. When only the
  other one is left, that is a new unit. A try that is under way when such a list comes is
  closed too, also when the device was `two_alike` already: its thread may have looked before the
  second one was there.
- **Firmware that nobody tried is only read.** What may be sent is decided in one place, the
  rights of the model. For such firmware `hid` gives a port that has no way to send a change.
  The maker says so with `no_changes` in `Values`, with the reason, and that is only there to
  tell it: without it the change would fail, and not go out. The thread then leaves out the
  settings it was given with `open`. The router forgets those it kept, and every `apply` and
  `save` that waits or comes later gets `not_allowed`. This stays so until the device is opened
  again and answers with firmware that somebody tried. That can be the same unit: a device that
  is held or paused can be unplugged, updated, and plugged in again between two lists.
- **A no is about the settings that were tried.** When the device says no to a frame or a save
  and other settings are wanted, it opens again at once with those and is `opening`, not
  `refused`. The call of the refused frame gets `refused`. Newer calls that wait go on. Only a
  device that says no before it got any settings ends the saves that wait, or it would be
  opened for them again and again.
- Two of the same model without a serial number that change places in the same port have the
  same path. A list between the two shows it, and so does an open handle. Without either, such
  as during a sleep, the second one passes for the first.
- A device that is unplugged and back between two looks is another connection. Its old
  handle is dead, so it is `gone` and found again. After a loss that no list explains it
  takes 2 s before it is found, or a bad cable would be a flood.
- A thread that hangs can't be ended. The device is `silent`, and nothing more goes out
  on that handle. That thread is never used again: when it is back after all, it closes,
  whatever it says. Then the device opens in a new one. `release` gets `no_answer` and the
  state `still_stopping`, and `closed` follows later. A device that is plugged in again
  waits for the old thread.
- A device that waits for its old thread is `silent` after the same time as one that hangs, however
  often the list changes. That thread may be in its last transfer.
- A handle that can't be closed keeps every device with that USB number shut until the program
  ends, also after it is plugged in again. It is `silent` from the first `status` on, never
  `opening`, and an `apply` gets `no_answer` at once.
- A frame is cut by `release`, `pause`, `sleep` and `stop`. A stored write never is.
- A fault of a thread is said with `fault`. The device opens once more by itself.

## When a device counts as hanging

- Each step that ends is a sign of life, also one that failed: a transfer, a look at who has the device,
  the list at an opening, and the opening of the handle. `hid` gives it, in the one place where every step
  of that kind goes through, so no brand can forget it.
- A device hangs when no sign came for the pause before a transfer, the time that one transfer may
  take (both from `PACE` of the brand), and a second more. That is `silence` in `family.rs`, the same
  sum for every brand: 2.01 s for Razer and 2.13 s for NZXT. The second is for a busy PC. Each step has
  all of that time for itself.
- So a slow device that keeps to its own limits is never called hanging, however many transfers one
  answer or one color takes, and however slow the PC is at listing it and at naming the running programs,
  as long as each of those takes less than that time too. Closing a handle gives no sign. There is no number to set by hand. Before this rule a sign came only after
  a whole question with its answer. That is at least two transfers, so 1 s was too short for a
  healthy Razer device that is slow.
- `silence.rs` in `tests/` has a pretend device of each family with transfers of 0.8 s, also on a computer
  that takes 0.8 s to list it and 0.4 s for each look at the programs. It fails for a new family until that
  has one there too.
- The router asks a maker for `silence` once, when the device gets into use. It never asks a maker
  anything that can wait for a device.

## Stored writes
No brand here has any, so only a pretend maker in the tests has them.

- A write that was begun is finished before the program ends: after a `stop`, when the
  input closes, and when the reader, the router or the writer fails. Every one of them has
  the same limit: 180 s after it began (`LONGEST_WRITE`) a write is told as `unknown`, its
  device is `silent`, and nothing waits for it anymore. That is also so after a panic in the
  router, and however many messages still come in.
- When such a write ends after the 0.8 s that devices get at the end, the program ends at
  once. It doesn't wait for the handle, which the system closes with the program. The write
  itself is over by then.
- A save that waits when the device is let go isn't started. It gets `stopping`.
- `critical_ms` counts the running write and those that wait, with the time that the
  maker gives for one. The time of a write starts when its thread begins it, and not
  when it gets the job. [`wire.md`](wire.md) says why it is never less than 3 s.
- A reopened device does the waiting saves first, and then shows the newest settings. The
  other way around `rev` would go down.

## Another maker

`maker.rs` has three traits. The router knows no maker by name.

- `Maker` says which USB numbers it has a model for, and gives the model of one. Only the numbers
  of the families in `hello` are listed. No other device is opened, also when it is of the same
  maker. A family with a wrong file has no numbers, and the log says so at each list. The devices of the
  other families are found as always.
- `Plugged` is one connection of a device, from `found` to `gone`. It checks settings
  without touching the device, says which collection the model is controlled with, and remembers
  what may be asked only once. Whether there are two of a device is for the router and `hid`,
  the same for every maker.
- `Device` lives in the thread. `Life` is its way back: a sign of life after each step,
  and the presses of its keys. The router passes a press on only while the device is
  `ready`. A device with keys also needs a way to read them between two jobs, and that
  isn't there yet.

`program.rs` has the list of makers. `with_maker` adds one, or takes the place of the one with
the same name. `Program::without_makers` starts with none, so a test says which there are.

## The brands

`FamilyMaker` in `family.rs` puts the sessions of [`family.md`](family.md) behind those traits, the
same way for every brand.

- A device with lights is asked for its firmware each time it is opened, because only an answer
  of that same connection unlocks its colors. Beside that only what its brand needs is asked. For
  Razer that is nothing, and for NZXT what is connected.
  After an answer with firmware that nobody tried it is asked again in the same way, and the
  last answer counts.
- A model that only reads is asked for its firmware once per unit. The version that is told can
  be old when the device was updated between two lists. Nothing is decided with it.
- `found` has lighting only when the model may get colors. Otherwise `parts` is empty and
  `access` is `read`.
- The `status` of a brand that knows it says which zones have something connected. That is as old as
  the last opening. When the brand's session leaves a part alone, `show` still names every zone, so
  a zone that isn't in the settings goes dark. Only in a lighting controller it names no more than
  the settings do, so a channel that was never set keeps what it has.
- The DPI that the Basilisk V3 can tell isn't asked, because `dpi` in `found` needs the
  highest DPI and no model file has that.
- **Mice and keyboards without a model file are not found.** They need the list of
  questions and the shape of the control collection of each model, with `support =
  "listed"`, and a yes to asking them by themselves. A gate exists for two lists of
  questions only.

## Things to know

- Nothing but messages may go to stdout. `standards` refuses `print!` and
  `stdout()` in every other file than `main.rs`. Rust itself writes the text of a
  panic to stderr, and `main` its last error.
- The exit code is 0 after `stop` or when stdin closed, otherwise 1, or what Windows gives when
  a fault ended it. At the end the
  devices get 0.8 s and the writer 1 s. A thread that hangs doesn't keep the program
  alive.
- The version is `COMMANDER_DEVICES_VERSION` at the build, otherwise `dev`. The
  script of the release sets it; see "The second program in a release" in
  [`DEVELOPMENT.md`](../../DEVELOPMENT.md).
- The clock of the program is read once a second, and ten times a second while something
  waits. A gap of 10 s counts as a wake.
- `health` isn't sent yet.
- `--echo` is for measuring, and uses no devices: every `ping` after `hello` also gives one
  `press` of `u1`, from another thread. Commander measures the time from `ping` to
  `press` with its own clock. That is there and back, so more than the delay of one
  press. No `found` comes first, and the press and the answer can come in either order.

## Never a real device in a test

- `Program::new` needs somebody to give it the devices. Only `main.rs` gives those of this
  computer, and `standards` checks that.
- `tests/program.rs` starts the real program, but never with a `hello`. Without one it takes
  no name and lists nothing.
- `examples/pretend.rs` is the same program with the made-up models of `crates/sim/toys/`: a
  keyboard, a mouse, a mouse that only reads, and a controller.
  `cargo test -p devices` builds it, `--test program` alone doesn't:

  ```sh
  cargo build --locked -p devices --example pretend
  target/debug/examples/pretend keyboard
  ```

  It takes the names of what is plugged in, `keyboard`, `mouse`, `read_only_mouse` and `controller`, or
  `--echo`. A line on stdin that starts with `pretend` is for the computer and not for the program:
  `plugged_in` or `unplugged` with a name, `hangs` or `goes_on` with a name,
  `overflows`, `panics_twice` or `list_overflows` with a name, `maker_software_starts`, `maker_software_ends`,
  and `later` with a number of seconds. `overflows` and `panics_twice` end the whole program when the device gets its next
  packet, and `list_overflows` ends it at the next list. The program of the maker
  is Razer Synapse, or NZXT CAM with `controller` behind the word. `lights_connected` and `lights_disconnected` with one or
  more numbers from 1 to 6 change what the controller has on its channels, and plug it in again. A line
  counts when it is read, so wait for an answer before it. With `--follow` and a text file, which the test version of [`guestdevices`](../guestdevices.md) uses, each
  finished line in that file is one too, without the word `pretend`. It counts within a moment, also when
  the file isn't there yet. A word that it doesn't know is said on stderr and ends nothing. Like with a real
  USB port, `plugged_in` is seen only at the next list. Each packet comes on stderr,
  such as `sent keyboard 00 00 ff ...`. Commander's own tests that start a program need this
  one and not the real one.
- `tests/chance.rs` does 70 things in a random order, for 8 seeds. With
  `COMMANDER_SEEDS=160` at the build it does 160. It has the real threads and pipes.

## A hundred devices, and one that hangs

`tests/hundred.rs` has a hundred pretend mice, each with a USB number of its own, that all get a
color four times a second and are read after each one. It runs on the real clock and with the real
threads, and has one test for each of these: all are well, one hangs in a write, one hangs in a read,
one is slow, one keeps coming and going, and one answers wrong. The time that counts is the one until
the color is there, for the other 99:

- It starts when the request was due, not when it was sent. While the program stands still its input
  fills up, and then the test can't send. Counted from the sending, those requests look quick.
- It ends at the first `status` with that `rev` or a newer one, not at the answer. An `apply` that a
  newer one overtakes is answered at once, and its color was never there.

What the test asks:

- Every request to the others has to be done, and all within 0.3 s. None of them may
  leave `ready`. The one that hangs has to be named within 5 s, and `stop` is answered within its 1 s.
- The 0.3 s is about four times what 95% of them take, and also holds when the whole test gets one core. All
  six fail when every device has to wait for one lock, when one thread serves all devices, and when
  every device looks at the running programs by itself.
- A look at the running programs takes 4 ms on the pretend computer, and only one can go on at a time.
  Windows needs about that long. Every color has three. See [`hid.md`](hid.md#who-else-has-the-device).
- One more test lets nobody read the output for 3 s. All devices have to stay `ready`, every request has to be
  done after it, and the next ones within 0.3 s again.
- At most 256 devices can be there at once (`UNITS` in `crates/wire/src/limits.rs`). One more is
  left out, with a line in the log. The made-up models have room for 256 numbers too.

This prints the times:

```sh
cargo test --offline --locked -p devices --test hundred -- --ignored --nocapture
```

Measured on December 31, 2026 on Windows 11 with 16 threads, in a test build. Most of each time are
the two pauses of 10 ms after the packets of a color, and the three looks at the running programs.
Windows probably makes each pause one tick of its clock, 15.6 ms:

| The one device | P50 | P95 | P99 | Longest | It is named | `stop` answered |
|---|---|---|---|---|---|---|
| is well | 59 ms | 77 ms | 79 ms | 85 ms | | 4 ms |
| hangs in a write | 59 ms | 77 ms | 89 ms | 120 ms | `silent` after 2.0 s | 881 ms |
| hangs in a read | 59 ms | 77 ms | 92 ms | 125 ms | `silent` after 2.0 s | 876 ms |
| takes 0.9 s per transfer | 58 ms | 76 ms | 78 ms | 82 ms | never `silent` | 769 ms |
| comes and goes every 0.3 s | 59 ms | 76 ms | 79 ms | 81 ms | | 4 ms |
| answers wrong | 58 ms | 76 ms | 78 ms | 79 ms | `refused` after 0.17 s | 5 ms |

With the real list of 321 running programs in place of those 4 ms, tried once by hand on the same PC,
P50 was 62 to 65 ms, P95 77 to 78 ms and the longest 139 ms. When every device looked by itself, half of
the colors took 1.8 s, with the made-up 4 ms.

## The search
`whatever_happens_next_the_rules_are_kept` in `seeds_tests.rs` runs the router alone, with everything around it
made up, for five million steps in a few seconds. After every step it checks the rules of
[`wire.md`](wire.md) and of this file, with an account of its own that takes nothing from
the router. Change both when a rule changes.

- `world_tests.rs`: three devices with a second one of each, that come and go, are held, fail,
  and close badly. The third has firmware that nobody tried, until it is updated between two
  lists, and the other way around. Each has two collections, and those of the second one can be others. Threads
  that are slow, hang, answer late, break, or stop between getting a job and beginning it. They
  use the real `Turn`, `Jobs`, `Thread` and `done`, and the search of `hid` for the right device.
- `lists_tests.rs`: a list that is late or hangs, or that misses a number whose answer comes later and
  can be old by then.
- `caller_tests.rs`: somebody who sends every call at every moment, a clock that jumps, and every way out,
  also a message that nobody hears in the middle
  of what the router ordered. Now and then all goes well again, and then each device has to be
  ready with the last settings.
- `search_tests.rs`: the rules. It also keeps the time as Commander does: one `ping` a
  second with an answer up to 1 s late, and no write may outlast that time.
- `rules_tests.rs`: more rules. Every unit is on the last list, a thread opens only the device its
  settings are for, a device that nobody can open says so, a device waits for other settings only
  after a no to the wanted ones, and an `id` that is still open is refused in every kind of line.
  A device with firmware that nobody tried is never given anything that changes it, says why, and
  has no `apply` or `save` that waits or that is told to be kept.
  Whether there are two is known from the last list or from what the thread saw when it
  opened, whichever came later.
- `orders_tests.rs`: single orders of events that once went wrong.

When it fails it says the rule and the seed, and what happened before. A longer search, with
the number of seconds:

```sh
COMMANDER_SEARCH=600 cargo test --offline --locked -p devices --lib -- --ignored --nocapture a_long_search
```

It starts at seed 1. `COMMANDER_SEED` gives another first one.

It doesn't have the threads themselves, Windows, or `hands.rs`. The other tests do, and
`hands_tests.rs` has two things of `hands.rs` that need an exact moment. The search
also leaves out one thing that only Commander could change: a PC that sleeps in the middle of
a write. The time asleep counts there, so its time can be over before the first answer after
the wake.

## The functions of Windows it uses

`tests/imports.rs` reads the list of imported functions out of the program itself.
No library but the named ones may be there, so nothing for the network or for
pressing keys, and no function that starts a program or changes files.

- Only a release build is checked. `lto` in `Cargo.toml` takes out what isn't used;
  without it, the network functions of Rust's own library stay in.
- The full list, `imports.txt`, is for the `gnu` build. The `msvc` build has other
  functions of its own C library, so it is only checked for libraries and for what
  may never be there.
- The build for `msvc` has the C library linked in (`crt-static` in
  `.cargo/config.toml`), so `vcruntime140.dll` isn't needed. A clean Windows doesn't
  have it. The list in `imports.rs` still allows it; the script of the release
  doesn't.
- `CreateFileW` is on the list because Rust reads the program's own file to
  describe a panic, and because it opens a device. Writing to stdout is the same
  function as writing to a file. So this can't show that nothing is written.
- A function that is looked up while running isn't in the list. So the test also
  searches the whole file for the names that may never be there.

What came with the devices, all from `crates/hid/src/win/`:

| Function | Why |
|---|---|
| `CreateMutexW` | the name `Local\Commander-Devices` |
| `LoadLibraryExW`, `GetSystemDirectoryW` | `hid.dll` and `cfgmgr32.dll`, by their full path in the folder of Windows. They list the devices and describe them |
| `DeviceIoControl` | a feature report out or in, which is every packet of Razer |
| `ReadFile`, `WriteFile` | input and output reports. Razer uses neither, but they are in the same function |
| `GetOverlappedResult`, `WaitForMultipleObjects`, `CancelIoEx` | the end of a transfer, the wait for it, and taking it back |
| `CreateEventW`, `SetEvent` | what that wait waits for, and a stop that ends it |
| `Process32FirstW`, `Process32NextW` | the names of the running programs, to see Synapse |
| `RegGetValueW`, from `advapi32.dll` | `AmbientLightingEnabled`, the setting of Dynamic Lighting. It only reads |
| `GetSystemTimePreciseAsFileTime` | the time at which a packet was handed over, for a report |
| `SetErrorMode` | no error message when a fault ends the program. Only `says_what_it_worked_on` brings it in, so the test also fails when it is missing: then `main` doesn't call that anymore |