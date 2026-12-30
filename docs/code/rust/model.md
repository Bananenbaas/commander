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
- The descriptions are Rust code for now. A reader of model files makes the same
  `Description` and hands it to `Model::new`, so nothing after it changes. It
  then has to refuse an unknown key or name itself. The compiler does that today.

## Rights

| Support | Firmware not known yet | Another firmware | The firmware of the report |
|---|---|---|---|
| `Listed` | reads | reads | reads |
| `Reported` | reads | reads | its groups |
| `Tested` | reads | its groups | its groups |

- Every device starts read only, as its firmware is known only after it answered.
- The firmware is compared as a whole text: `1.30` isn't `1.3`.
- `Rights::allow` gets every cell that would light up. One cell outside the
  zones of the model refuses the whole packet. Dark cells aren't in the list: a
  frame has to name every cell of the device.
