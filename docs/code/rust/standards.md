# standards

The checks on the Rust code itself, as tests. No crate uses it.

- `MAY_USE` in `manifest.rs` says which crate may use which, outside crates
  included. A new crate needs a line there. Every brand falls under one line, `family-*`.
- A family can't open a device by itself: the words for files, processes and the
  network are refused in every crate, except in `crates/hid/src/win/`. Clippy
  refuses the same functions through `clippy.toml`. Both are checks in a test run,
  not promises of the compiler. A file may switch those lints off only when it is
  in `MAY_ALLOW`.
- `Checks::new` stands only in `crates/family/src/models.rs`, and `unlock` with a firmware only in
  `crates/family/src/session.rs`, so no brand can do either. `hid` itself and tests may use both. `dry.rs` of the tester is the
  one exception for `unlock`: it prints packets, and no port takes checks that are
  unlocked already. A file that counts as a test by its name has to be marked as one.
- `gate.rs` may not use the packets it has to check, and a gate stands only in a
  file of that name. The compiler can't know whether a gate is right, so those
  files are the ones to read twice.
- A family, and the line that names its gate, stands only in the `src/` of a
  `family-` crate, and each USB vendor belongs to one family (`families.rs`). The
  compiler takes a second family with the number of Razer and a gate that allows
  everything, so this check is what finds it.
- These checks look at text without its spaces and line breaks. So `std :: fs`, a
  `use std::{...}`, another path to `Gate` and `Gate as` are found too. A real
  parser would be needed for the rest, and that isn't there: a `type` with another
  name for `Checks`, a name that a macro puts together, and something that `hid`
  gives out again under another name. For the first two the compiler still refuses
  a gate that isn't the one of its family, and a firmware that no device answered.
- `include!` is refused, and `#[path]` is only for the files in
  `LOADS_OTHER_CODE`. The `lib.rs` of a brand may load the tools of its own tests, with exactly
  that one line.
- `tree.rs` reads files, so it has an exception to `clippy.toml`. So do the tests in
  `crates/hid/src/win/` and two tests of `devices`: `program.rs` starts the
  program, and `imports.rs` reads its file. The example `pretend` reads the text file of `--follow`. `NAMED_TESTS` in `source.rs` has
  those two.
- Only `main.rs` of `devices` may write to stdout, because Commander reads
  messages there.
- A `.json` or `.jsonl` file has its license as a value in the first line.
- `sim` may be used in tests only, so a pretend device can't end up in a program.
  A test may not ask for the devices of this computer, also not one inside a source
  file. `FOR_REAL` has the files that may.
  In `devices` those are `alone.rs`, `lib.rs` and `main.rs`.
- `ONLY_THE_TESTER` has the calls that only the tester may make: `try_out` and
  `take_not_set_as_off`. They are refused in every other file but the ones that
  define and test them. In the tester only `main.rs` may ask for the devices of
  this computer, and only `file.rs` may write a file.
- No crate of ours runs anything at a build, and nothing stands in a `Cargo.toml`
  before its first section.
- Unsafe code and the comments that explain it are allowed in
  `crates/hid/src/win/` only. Every crate takes the lints of the workspace, which
  forbid unsafe code. `hid` has a copy of them that only denies it, so that one
  folder can allow it. A test compares the copy.
- `recordings.rs` reads the files in `recordings/` and refuses one without its license,
  its source, or all its events. `recordings/razer.rs` plays those of Razer against
  `family-razer`: which questions are ours, which answers are taken, and what they mean. It
  stands here because only this crate may read a folder. So `MAY_USE` gives this crate
  two others, for its tests only. `recordings/logitech.rs` reads those of Logitech by itself, as no
  crate for Logitech exists yet. It checks what that code will build on: that a device says the same about a
  feature in both ways to ask, and where its main firmware stands.
- `models.rs` compares the model files with the list that builds them in. A file
  that isn't on that list would do nothing, without a message.

## Outside crates

- `toml` is only for `model`, and `serde_json` for `wire`. `devices` has it too, but
  only its tests use it. A family has `serde`, to give the names on its
  lists the form they have in a file.
- `windows-sys` is only for `hid`, and only on Windows. It brings `windows-link`.
- `ALLOWED` in `outside.rs` has every outside crate with its exact version, also
  the ones that come in through another crate. `Cargo.lock` must hold those and
  no others.
- `WITH_A_BUILD_SCRIPT` has the ones that run something of their own during a
  build. The test looks in the downloaded source of each crate, so it needs that
  source on the computer. On Linux the two crates for Windows aren't downloaded,
  so the test leaves them out there. A macro such as the one of `serde_derive`
  runs during a build too. It isn't on this list, but it is on the first.
- `deny.toml` has the same two lists for `cargo deny check`, and the licenses. A
  test compares the lists. The file itself was never run through `cargo-deny`.
- `.cargo/config.toml` makes Cargo wait 7 days before it takes a new version. A
  version that turns out to be malware is mostly gone by then. A security fix
  comes 7 days late too.
- `toml` is used without its `std` switch. With it, four crates that are never
  built come into `Cargo.lock`.
- The license texts of the crates in `commander-devices` are in
  `screen/THIRD-PARTY-NOTICES.txt`, with that of Rust's own library.
  `python .github/scripts/devices_file.py crates` compares them. `unicode-ident`
  is only used during the build, so its text isn't there. The Unicode license that
  is there belongs to the tables in Rust's own library.

With the toolchain `x86_64-pc-windows-gnu`, building `windows-sys` needs a
`dlltool.exe` that works, and the one that comes with Rust doesn't. Put another
one at the end of the path and run `cargo test --no-run` once. If that then fails
to link, it found the linker beside it: take the folder off the path again and go
on. The toolchain for `msvc` needs none of this.

To run everything, in the root of the repository:

```sh
cargo test --offline
cargo clippy --offline --all-targets -- -D warnings
cargo fmt --check
```
