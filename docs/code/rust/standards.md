# standards

The checks on the Rust code itself, as tests. No crate uses it.

- `MAY_USE` in `manifest.rs` says which crate may use which. A new crate needs a
  line there. An outside crate fails the test, also one that comes in through
  another crate.
- A family can't open a device by itself: the words for files, processes and the
  network are refused in every crate. Clippy refuses the same functions through
  `clippy.toml`. Both are checks in a test run, not promises of the compiler.
- `gate.rs` may not use the packets it has to check, and a gate stands only in a
  file of that name. The compiler can't know whether a gate is right, so those
  files are the ones to read twice.
- `tree.rs` reads files, so it has the one exception to `clippy.toml`.

To run everything, in the root of the repository:

```sh
cargo test --offline
cargo clippy --offline --all-targets -- -D warnings
cargo fmt --check
```
