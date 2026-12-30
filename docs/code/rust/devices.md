# devices

The program `commander-devices`. Commander starts it and talks to it over stdin
and stdout, see [`wire.md`](wire.md). Today it answers `hello`, `ping` and
`stop`. It opens no device, and every other call gets `not_allowed`.

## Threads

- The reader makes messages of the lines, the router decides, the writer writes.
  The router never waits: it hands a line to the writer or ends the program.
  1,024 lines may wait. More means that Commander stopped reading.
- `hello` is answered from a thread of its own, because being the only copy may
  take 10 s. A `stop` in that time still works, and `hello` then gets `stopping`.
  Any other call before the answer to `hello` gets `not_allowed`.
- A panic is caught at the start of each thread. In the thread of a device it is
  a `fault` with that device, and the program goes on. In the reader or the router
  it is a `fault` without a device, and the program ends with an error. After a
  panic in the writer nothing can be said anymore, so it only ends.
- The router remembers the last status of each device, and sends it again after a press
  that was left out. A device that said nothing yet, or whose thread failed, is
  `opening`, so Go lets no press through until it says `ready` itself.
- A line with an `error` that can't be read goes to the log and gets no answer.
- **Before the first `save` works:** today `stop`, a closed input and a failure end the
  program at once. That must first wait for a stored write, see `wire.md`.
- At the end the writer gets 1 s for what still waits. A thread that hangs doesn't
  keep the program alive.

## Things to know

- Nothing but messages may go to stdout. `standards` refuses `print!` and
  `stdout()` in every other file than `main.rs`. Rust itself writes the text of a
  panic to stderr, and `main` its last error.
- The exit code is 0 after `stop` or when stdin closed, otherwise 1.
- `alone.rs` is the place for the named object that keeps a second copy away. It
  says yes to everything now. What `claim` gives is kept until the program ends.
- The version is `COMMANDER_DEVICES_VERSION` at the build, otherwise `dev`. The
  script of the release sets it; see "The second program in a release" in
  [`DEVELOPMENT.md`](../../DEVELOPMENT.md).
- `--echo` is for measuring: every `ping` after `hello` also gives one `press` of
  `u1`, from another thread, as a real device would. Commander measures the time
  from `ping` to `press` with its own clock. That is there and back, so more than
  the delay of one press. The limit of 200 presses a second counts here too. No
  `found` comes first, and the press and the answer can come in either order.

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
  describe a panic, and writing to stdout is the same function as writing to a
  file. So this can't show that nothing is written. A function that is looked up
  while running doesn't show either.
