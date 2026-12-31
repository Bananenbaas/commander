# What doesn't compile

These examples are tests of `family-razer`: `cargo test` builds each one, and
fails when one that must be refused compiles. The first example is the right
way. Each of the others tries one way around it. The number behind
`compile_fail` is the error it must give. A stable compiler only looks whether
an example fails; set `RUSTC_BOOTSTRAP=1` to have it compare the number too.

The right way: the checks of a device with a model, here a made-up one, a question,
the firmware that was answered, and then a change.

```rust
use family_razer::{Frame, Models, QuestionList, RazerGate, packet};
use hid::{Changing, Cleared, Unlocked};
use sim::razer::{KEYBOARD, TOYS};

fn send(change: Cleared<RazerGate, Changing>) -> usize {
    change.packet().bytes().len()
}

let checks = Models::made_up(TOYS).unwrap().checks(KEYBOARD).unwrap();
let (_, firmware) = packet::questions(QuestionList::BlackWidowV4).remove(0);
assert!(checks.question(&firmware).is_ok());

let Unlocked::ReadWrite(checks) = checks.unlock("1.3") else {
    panic!("still read only");
};
let show = packet::paint(Frame::EightRowsOf23, &[]).remove(8);
assert_eq!(send(checks.change(&show).unwrap()), 91);
```

## A packet that no check has seen

It isn't a cleared packet:

```compile_fail,E0308
use family_razer::RazerGate;
use hid::{Changing, Cleared, Kind, Packet};

fn send(_: Cleared<RazerGate, Changing>) {}

send(Packet::new(Kind::Feature, vec![0; 91]));
```

Nobody can make a cleared packet by hand:

```compile_fail,E0451
use family_razer::RazerGate;
use hid::{Changing, Cleared, Packet};
use model::UsbId;

fn by_hand(packet: Packet, usb: UsbId) -> Cleared<RazerGate, Changing> {
    Cleared { packet, usb, by: std::marker::PhantomData }
}
```

Its bytes can't be changed afterward:

```compile_fail,E0594
use family_razer::RazerGate;
use hid::{Changing, Cleared};

fn change(cleared: Cleared<RazerGate, Changing>) {
    cleared.packet().bytes()[9] = 0x01;
}
```

It can't be kept and sent twice:

```compile_fail,E0599
use family_razer::RazerGate;
use hid::{Changing, Cleared};

fn copy(cleared: Cleared<RazerGate, Changing>) {
    let _ = cleared.clone();
}
```

```compile_fail,E0382
use family_razer::RazerGate;
use hid::{Changing, Cleared};

fn send(_: Cleared<RazerGate, Changing>) {}

fn twice(cleared: Cleared<RazerGate, Changing>) {
    send(cleared);
    send(cleared);
}
```

## A change on a device that only reads

The checks of such a device have no `change`:

```compile_fail,E0599
use family_razer::RazerGate;
use hid::{Checks, Packet, ReadOnly};

fn change(checks: &Checks<RazerGate, ReadOnly>, packet: &Packet) {
    let _ = checks.change(packet);
}
```

They can't be turned into the other kind without `unlock`:

```compile_fail,E0308
use family_razer::RazerGate;
use hid::{Checks, ReadOnly, ReadWrite};

fn turn(checks: Checks<RazerGate, ReadOnly>) -> Checks<RazerGate, ReadWrite> {
    checks
}
```

Checks that may change something can't be made at once:

```compile_fail,E0599
use family_razer::{Razer, RazerGate};
use hid::{Checks, ReadWrite};
use model::{Model, UsbId};

fn at_once(gate: RazerGate, model: Model<Razer>, usb: UsbId) {
    let _ = Checks::<RazerGate, ReadWrite>::new(gate, model, usb);
}
```

A cleared question isn't a cleared change:

```compile_fail,E0308
use family_razer::RazerGate;
use hid::{Asking, Changing, Cleared};

fn send(_: Cleared<RazerGate, Changing>) {}

fn swap(question: Cleared<RazerGate, Asking>) {
    send(question);
}
```

## A write around the port

A port takes a packet, and checks it itself:

```rust
use family_razer::RazerGate;
use hid::{Packet, Port, ReadWrite};

fn change(port: &mut Port<RazerGate, ReadWrite>, packet: &Packet) {
    let _ = port.send(packet);
}
```

A port that only reads can't send, not alone and not in a series:

```compile_fail,E0599
use family_razer::RazerGate;
use hid::{Packet, Port, ReadOnly};

fn change(port: &mut Port<RazerGate, ReadOnly>, packet: &Packet) {
    let _ = port.send(packet);
}
```

```compile_fail,E0599
use family_razer::RazerGate;
use hid::{Course, Packet, Port, ReadOnly, SendError};

fn change(port: &mut Port<RazerGate, ReadOnly>, packet: &Packet) {
    let _ = port.series::<(), SendError>("colors", Course::MayStop, |s| s.send(packet));
}
```

What lies under a port can't be reached:

```compile_fail,E0616
use family_razer::RazerGate;
use hid::{Course, Packet, Port, ReadWrite};

fn around(port: &mut Port<RazerGate, ReadWrite>, packet: &Packet) {
    let _ = port.line.send(packet, Course::MayStop);
}
```

Nor can the checks be taken out of it, or others put in:

```compile_fail,E0616
use family_razer::RazerGate;
use hid::{Checks, Port, ReadWrite};

fn swap(port: &mut Port<RazerGate, ReadWrite>, other: Checks<RazerGate, ReadWrite>) {
    port.checks = other;
}
```

Nor can the devices of the computer be opened without a lease:

```compile_fail,E0616
use hid::{Devices, Listed};

fn around(devices: &Devices, listed: &Listed) {
    let _ = devices.system.open(&listed.place);
}
```

## A firmware that no device answered

A port is unlocked with the `Firmware` of its gate. For Razer only `session.rs` can
make one, from an answer. So nobody else can open a port for changes, and what a
session sends is a whole frame:

```compile_fail,E0308
use family_razer::RazerGate;
use hid::{Port, ReadOnly};

fn made_up(port: Port<RazerGate, ReadOnly>) {
    let _ = port.unlock("1.3");
}
```

The same goes for trying out a model:

```compile_fail,E0061
use family_razer::{Group, RazerGate};
use hid::{Port, ReadOnly};

fn never_asked(port: Port<RazerGate, ReadOnly>) {
    let _ = port.try_out(Group::ColorFrame);
}
```

A session has no way to send one packet:

```compile_fail,E0599
use family_razer::Session;
use hid::{Packet, ReadWrite};

fn one(session: &mut Session<ReadWrite>, packet: &Packet) {
    let _ = session.send(packet);
}
```

```compile_fail,E0616
use family_razer::Session;
use hid::{Packet, ReadWrite};

fn around(session: &mut Session<ReadWrite>, packet: &Packet) {
    let _ = session.port.send(packet);
}
```

## Two owners of one device

A lease can't be copied:

```compile_fail,E0599
use hid::Lease;

fn copy(lease: Lease) -> Lease {
    lease.clone()
}
```

After it is given back it can't open anything:

```compile_fail,E0382
use family_razer::RazerGate;
use hid::{Checks, Lease, Pace, ReadOnly, Stop};

fn later(lease: Lease, checks: Checks<RazerGate, ReadOnly>, pace: Pace) {
    drop(lease);
    let _ = lease.open(checks, pace, &Stop::new());
}
```

A port can't be copied either:

```compile_fail,E0599
use family_razer::RazerGate;
use hid::{Port, ReadWrite};

fn copy(port: Port<RazerGate, ReadWrite>) {
    let _ = port.clone();
}
```

## Another gate or another model

Nobody outside `family-razer` can make its gate, so nobody can put it together
with a model of their own that may do more:

```compile_fail,E0624
use family_razer::{RazerGate, descriptions};

let gate = RazerGate::new(descriptions().unwrap().remove(0).variant);
```

```compile_fail,E0451
use family_razer::{RazerGate, descriptions};

let gate = RazerGate { variant: descriptions().unwrap().remove(0).variant };
```

A gate of their own for this family isn't taken either. `Guarded` names the one
gate of a family, and only the crate of the family can write that line:

```compile_fail,E0271
use family_razer::{Group, Razer};
use hid::{Checks, Gate, Need, Packet};
use model::{Model, UsbId};

struct SaysYes;

impl Gate for SaysYes {
    type Family = Razer;
    type Firmware = str;

    fn look(&self, _: &Packet) -> Option<Need<Group>> {
        Some(Need { group: Group::ColorFrame, cells: Vec::new() })
    }
}

fn with_it(model: Model<Razer>, usb: UsbId) {
    let _ = Checks::new(SaysYes, model, usb);
}
```

Nor can a family of somebody else borrow the gate of Razer:

```compile_fail,E0271
use family_razer::{Group, RazerGate};
use hid::Guarded;
use model::Family;

#[derive(Clone, Debug)]
struct Mine;

impl Family for Mine {
    type Group = Group;
    type Variant = ();

    const VENDOR: u16 = 0x1532;
    const ZONES: &'static [&'static str] = &[];
    const SOFTWARE: &'static [&'static str] = &[];

    fn only_reads(_: Group) -> bool {
        false
    }

    fn is_stored(_: Group) -> bool {
        false
    }

    fn rows_and_columns((): ()) -> (u8, u8) {
        (1, 1)
    }
}

impl Guarded for Mine {
    type Gate = RazerGate;
}
```

What does compile is a family of their own with a gate of their own. That one is
found by a check on the source, see [`standards.md`](standards.md).

What another gate cleared isn't taken as cleared by this one:

```compile_fail,E0308
use family_razer::RazerGate;
use hid::{Changing, Cleared};

struct SaysYes;

fn send(_: Cleared<RazerGate, Changing>) {}

fn swap(cleared: Cleared<SaysYes, Changing>) {
    send(cleared);
}
```

A description isn't a model before it was looked at:

```compile_fail,E0423
use family_razer::descriptions;
use model::Model;

let model = Model(descriptions().unwrap().remove(0));
```

Only `model::read` makes a model from a file. A model can't be read around it:

```compile_fail,E0277
use family_razer::Razer;
use model::Model;
use serde::de::DeserializeOwned;

fn read_it<T: DeserializeOwned>() {}

read_it::<Model<Razer>>();
```
