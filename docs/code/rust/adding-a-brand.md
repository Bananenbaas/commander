# Adding a brand

A brand is a maker whose devices take packets that no brand here has yet. A next model of a brand
that is here needs only a text file, see [`adding-a-model.md`](adding-a-model.md).

This fits devices over HID with parts that get a color. It doesn't fit every device: see
[What needs work first](#what-needs-work-first).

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
| `crates/hid/src/makers/x.rs` | the rule for its packets and the maker's own programs |
| `crates/sim/src/x.rs`, `crates/sim/toys/` | a pretend device and made-up models |
| `crates/tester/src/brands/x.rs` | the words of the tester about its answers |
| `docs/devices/x/`, `docs/code/rust/family-x.md` | what was seen, and what is known of the packets |

## The lines in shared files

- `Cargo.toml`, `deny.toml`, `crates/devices/Cargo.toml` and `crates/tester/Cargo.toml` name the
  crate. Cargo writes `Cargo.lock`.
- `MAKERS` in `crates/hid/src/makers/mod.rs`, `Program::new` in `crates/devices/src/program.rs`, and
  `main.rs` and `brands/mod.rs` of the tester have the brand on their lists.
- `crates/sim/src/lib.rs` has the pretend device.
- `makers` in `screen/internal/guestdevices/makers.go` has the USB vendor and the name of the brand.
  A test there fails for a model whose maker isn't on it.

Nothing in the window belongs to one brand. A lighting controller with 1 to 8 channels gets its page,
its drawing and its messages from what its model file says.

A brand that needs a change in more shared code than this, and that isn't one of the devices below,
shows that something here isn't general yet.

## What needs work first

None of this is built, because its form depends on what a real device answers.

**A new kind of device**, such as a headset, needs a word in `model`, `wire` and Go, and a page in
the window.

**A lighting controller that takes the colors of all channels in one packet.** `paint` gets only the
channels that were set, and the others have to stay as they are. A brand with one packet for all of
them can't say that yet.

**A device that isn't HID, or that stores its colors**, needs work in `hid` or `devices`.

**A device behind a receiver**, such as a wireless mouse, also when it is only shown:

- The USB number is that of the receiver. `hid` and `devices` tell devices apart by a `Spot`, which
  can have a slot, but nobody makes one with a slot yet. `Maker::find` in `devices` gives one device
  for a number, and `found` tells its name before anything is asked. So nobody can say yet which
  mouse it is.
- `read` in `model` refuses two files with the same number, so two mice that come with the same
  receiver can't both have a model.
- `find` in `hid` takes a model with one collection. A receiver can have its short and its long
  reports in two.
- A mouse that is off or asleep can answer with an error. The brand has to say in
  `is_no_answer_yet` or `is_busy` that this is no wrong answer, or the mouse is refused until the
  receiver is plugged in again.
- A battery or a DPI has no way from `Brand` to `Values` in `devices`. Only `connected` does.

**A device whose questions depend on earlier answers.** `Brand::questions` is a fixed list from the
variant. When the device itself says at which number a function is, the same bytes can be a question
on one model and a change on another. `hid` can have a rule with a memory for that, and Logitech
has one, see [`logitech.md`](logitech.md). `family` can't ask in that way yet.

**A device with keys, pictures or a brightness**, such as a Stream Deck:

- `Shape` in `model` has no such kind. `Group` and `Brand::paint` in `family` know only colors, and
  `FamilyMaker` in `devices` takes only lighting.
- `places.rs` in `devices` refuses pictures, and nobody reads keys between two jobs.
- A question whose answer is only fetched, as a feature report without one that goes out first,
  can't be asked. `Kind` in `hid` has no word for it, and `Line::ask` always sends first.
- A new group has to say in `Group::only_reads` whether it changes something. If it does, a model
  with that group needs its line in `MAY_BE_SENT_COLORS`, just as for colors.

## Tests that every brand needs

- Its packets are the bytes of the device test, from a file that the Go code printed.
- Every pair of first bytes, and each known packet with every byte changed, on the gate alone and
  with all three checks.
- Its answers, also a short one, one of another packet, and none.
- `real_models.rs` in `crates/devices/tests/`, with a pretend device that says the firmware as it
  stands in the model file, in whatever form the brand writes it.
- An answer that comes late, one that stays away, and one that comes behind other reports, each at
  its own time.
- `MAY_BE_SENT_COLORS` has what its model files give and nothing else.

A device that also does something that can cause damage, such as cooling, needs its own look first.
[`family-nzxt.md`](family-nzxt.md) shows how the fans of a controller stay out of reach.
