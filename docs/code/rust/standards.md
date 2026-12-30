# standards

The checks on the Rust code itself, as tests. No crate uses it.

- `MAY_USE` in `manifest.rs` says which crate may use which, outside crates
  included. A new crate needs a line there.
- A family can't open a device by itself: the words for files, processes and the
  network are refused in every crate. Clippy refuses the same functions through
  `clippy.toml`. Both are checks in a test run, not promises of the compiler.
- `gate.rs` may not use the packets it has to check, and a gate stands only in a
  file of that name. The compiler can't know whether a gate is right, so those
  files are the ones to read twice.
- `tree.rs` reads files, so it has an exception to `clippy.toml`. The other two are
  tests of `devices`: `program.rs` starts the program, and `imports.rs` reads its
  file. `NAMED_TESTS` in `source.rs` has both.
- Only `main.rs` of `devices` may write to stdout, because Commander reads
  messages there.
- A `.json` or `.jsonl` file has its license as a value in the first line.
- `models.rs` compares the model files with the list that builds them in. A file
  that isn't on that list would do nothing, without a message.

## Outside crates

- `toml` is only for `model`, and `serde_json` for `wire`. `devices` has it too, but
  only its tests use it. A family has `serde`, to give the names on its
  lists the form they have in a file.
- `ALLOWED` in `outside.rs` has every outside crate with its exact version, also
  the ones that come in through another crate. `Cargo.lock` must hold those and
  no others.
- `WITH_A_BUILD_SCRIPT` has the ones that run something of their own during a
  build. The test looks in the downloaded source of each crate, so it needs that
  source on the computer. A macro such as the one of `serde_derive` runs during a
  build too. It isn't on this list, but it is on the first.
- `deny.toml` has the same two lists for `cargo deny check`, and the licenses. A
  test compares the lists. The file itself was never run through `cargo-deny`.
- `.cargo/config.toml` makes Cargo wait 7 days before it takes a new version. A
  version that turns out to be malware is mostly gone by then. A security fix
  comes 7 days late too.
- `toml` is used without its `std` switch. With it, four crates that are never
  built come into `Cargo.lock`.
- Nothing of these crates ships yet. When it does, their license texts belong in
  `screen/THIRD-PARTY-NOTICES.txt`, with the Unicode license of
  `unicode-ident`.

To run everything, in the root of the repository:

```sh
cargo test --offline
cargo clippy --offline --all-targets -- -D warnings
cargo fmt --check
```
