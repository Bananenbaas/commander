# Adding a brand

A brand is a maker whose devices take packets that no brand here has yet. A next model of a brand
that is here needs only a text file, see [`adding-a-model.md`](adding-a-model.md).

This fits devices over HID with parts that get a color. A device that isn't HID, that stores its
colors, or that has keys needs work in `hid` or `devices` first.

## The files of the brand

NZXT is the smallest example.

| File | What |
|---|---|
| `crates/family-x/src/variant.rs` | how its devices differ, and the questions |
| `crates/family-x/src/packet.rs` | the packets |
| `crates/family-x/src/gate.rs` | the same packets once more, with its own numbers |
| `crates/family-x/src/answer.rs` | what the answers mean |
| `crates/family-x/src/brand.rs` | the traits `Family` and `Brand`, see [`family.md`](family.md) |
| `crates/family-x/src/models.rs`, `may_change.rs`, `lib.rs` | the list of models, and who may get colors |
| `crates/family-x/models/` | a text file per model |
| `crates/hid/src/makers/x.rs` | the open commands and the maker's own programs |
| `crates/sim/src/x.rs`, `crates/sim/toys/` | a pretend device and made-up models |
| `crates/tester/src/brands/x.rs` | the words of the tester about its answers |
| `docs/devices/x/`, `docs/code/rust/family-x.md` | what was seen, and what is known of the packets |

## The lines in shared files

- `Cargo.toml`, `deny.toml`, `crates/devices/Cargo.toml` and `crates/tester/Cargo.toml` name the
  crate. Cargo writes `Cargo.lock`.
- `MAKERS` in `crates/hid/src/makers/mod.rs`, `Program::new` in `crates/devices/src/program.rs`, and
  `main.rs` and `brands/mod.rs` of the tester have the brand on their lists.
- `crates/sim/src/lib.rs` has the pretend device.
- `makers` in `screen/internal/guestdevices/makers.go` has the USB vendor. Commander doesn't ask for
  the devices of the brand before that line is there. NZXT isn't there yet.

A brand that needs a change in more shared code than this shows that something here isn't general
yet. A new kind of device, such as a headset, is the exception: it needs a word in `model`, `wire`
and Go, and a page in the window.

## Tests that every brand needs

- Its packets are the bytes of the device test, from a file that the Go code printed.
- Every pair of first bytes, and each known packet with every byte changed, on the gate alone and
  with all three checks.
- Its answers, also a short one, one of another packet, and none.
- `real_models.rs` in `crates/devices/tests/` with its pretend device.
- `MAY_BE_SENT_COLORS` has what its model files give and nothing else.

A device that also does something that can cause damage, such as cooling, needs its own look first.
[`family-nzxt.md`](family-nzxt.md) shows how the fans of a controller stay out of reach.
