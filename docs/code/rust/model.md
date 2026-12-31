# model

What is known of one device model, and what that model may be sent.

## Descriptions

- `Description` is open, and anyone can fill one in. `Model` is closed:
  `Model::new` is the only way to one, and it refuses a description with a
  mistake. It names the first mistake it finds.
- A family brings its own lists of groups and variants, through the trait
  `Family`. A name that isn't on such a list doesn't compile. There are no bytes
  in a description.
- A model with `Support::Listed` can't have a group that changes something.
  `Model::new` refuses it.
- `Family::ZONES` is the closed list of zone ids of a family, and `Family::SOFTWARE` that of the
  maker's own programs. `hid` knows what such a program is called while it runs.
- `Collection::interface` is empty for a device without an interface number, such as the controllers
  of NZXT. In a file that is `interface = "none"`. The key stays required, so a line that was
  forgotten is still an error.
- Commander's window refuses a device that goes over its limits, so `Model::new` refuses such a
  description first: an `id` without a hyphen inside, more than 64 characters in an `id`, `maker`,
  `name`, or `label`, a control character such as a tab in one of those texts, and more than 32
  zones. It counts characters and not bytes, as the window does.
- The window has limits for two more texts and two more lists. `kind` and `software` are words
  from a list in the code, and a test keeps those short. The parts and effects of a device
  aren't in its file: the code of its family makes them. `tests/real_models.rs` of `devices`
  checks what each real model of every brand says of itself.
- `Family::mistake_in` is for the parts of a variant that don't belong together. It
  gives the sentence that the reader of the file sees. `Family::mistake_in_a_zone` is the
  same for one zone, and also names the key that is wrong. For NZXT it keeps `channel-1` at the
  first channel. A family without such a rule leaves it out.

- `untried` has the parts of a device on which nobody saw a color work, each with only an `id` and a
  `label`. They are there so that people see that part. Without rows and columns no packet can be
  made for one, and `Rights::allow` refuses it. A part is a zone or untried, never both, and the
  two lists together have at most 32.

## Model files

- `read` takes the names and texts of all files of a family. It opens nothing
  itself. One wrong file refuses the whole family, so a model never goes missing
  without anyone noticing.
- Every key is needed and no other key is taken. Only `[[untried]]` can stay away. That also holds for the keys of
  a family's variant, but only if its struct has `deny_unknown_fields` and reads
  each name with `word`. A test of the family has to show it.
- `Description` and `Model` can't be read directly, only through `read`. It hands
  what it read to the same check as `Model::new`, so a file can't get more than
  code could.
- The name of a file is the first USB number in it. Two files can't have the same
  id or share a USB number.
- `WrongFile` has the file, the line, and what is expected. It is written for
  somebody who isn't a programmer. `words.rs` turns the words of `serde` and
  `toml` into plain ones by comparing texts. A new version of either can change
  its texts. The message is then less plain, and `tests/reading.rs` fails. With
  `WrongFile::about` a family can refuse a file for a reason of its own.

## Rights

| Support | Firmware not known yet | Another firmware | The firmware of the report |
|---|---|---|---|
| `Listed` | reads | reads | reads |
| `Reported` | reads | reads | its groups |
| `Tested` | reads | its groups | its groups |

- Every device starts read only, as its firmware is known only after it answered.
- `try_out` gives a `Listed` model one group beside its reads. It refuses every
  other model, a group that only reads, and a group for which `Family::is_stored`
  says that the device keeps it. Only the tester may call it.
- The firmware is compared as a whole text: `1.30` isn't `1.3`.
- `Rights::allow` gets every cell that would light up. One cell outside the
  zones of the model refuses the whole packet. Dark cells aren't in the list: a
  frame has to name every cell of the device.
