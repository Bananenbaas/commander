// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use hid::{Checks, Gate, Kind, Need, Packet, ReadOnly, ReadWrite, Refused, Unlocked};
use model::{Cell, Collection, Description, Family, Model, Shape, Software, Support, UsbId, Zone};

const DEVICE: UsbId = UsbId {
    vendor: 0x1532,
    product: 1,
};

#[derive(Clone, Debug)]
struct Toy;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Group {
    Look,
    Paint,
}

impl Family for Toy {
    type Group = Group;
    type Variant = ();

    const VENDOR: u16 = DEVICE.vendor;
    const ZONES: &'static [&'static str] = &["logo"];

    fn only_reads(group: Group) -> bool {
        group == Group::Look
    }

    fn rows_and_columns((): ()) -> (u8, u8) {
        (1, 2)
    }
}

#[derive(Debug)]
struct Says(Option<Need<Group>>);

impl Gate for Says {
    type Family = Toy;

    fn look(&self, _packet: &Packet) -> Option<Need<Group>> {
        self.0.clone()
    }
}

fn yes(group: Group, columns: &[u8]) -> Says {
    let cells = columns.iter().map(|&column| Cell { row: 0, column });
    Says(Some(Need {
        group,
        cells: cells.collect(),
    }))
}

fn model(support: Support, groups: &[Group]) -> Model<Toy> {
    let description = Description {
        id: "toy".into(),
        maker: "Toy".into(),
        name: "One".into(),
        shape: Shape::Mouse,
        software: Software::RazerSynapse,
        support,
        usb: vec![DEVICE],
        firmware: vec!["1.3".into()],
        evidence: "a page".into(),
        variant: (),
        groups: groups.to_vec(),
        collections: vec![Collection {
            interface: 3,
            usages: vec![(0x0c, 0x01)],
            feature: 91,
            numbered: false,
        }],
        zones: vec![Zone {
            id: "logo".into(),
            label: "Logo".into(),
            rows: (0, 0),
            columns: (0, 0),
        }],
    };
    Model::new(description).unwrap()
}

fn reading(gate: Says) -> Checks<Says, ReadOnly> {
    let both = [Group::Look, Group::Paint];
    Checks::new(gate, model(Support::Reported, &both), DEVICE).unwrap()
}

fn changing(gate: Says) -> Checks<Says, ReadWrite> {
    match reading(gate).unlock("1.3") {
        Unlocked::ReadWrite(checks) => checks,
        Unlocked::ReadOnly(_) => panic!("still read only"),
    }
}

fn packet(start: &[u8]) -> Packet {
    let mut bytes = vec![0; 7];
    bytes.extend(start);
    bytes.resize(91, 0);
    Packet::new(Kind::Feature, bytes)
}

fn firmware() -> Packet {
    packet(&[0x00, 0x81])
}

fn show() -> Packet {
    packet(&[0x0f, 0x02, 0x00, 0x00, 0x08])
}

#[test]
fn what_passes_all_three_checks_is_cleared_unchanged_and_for_one_device() {
    let question = reading(yes(Group::Look, &[]))
        .question(&firmware())
        .unwrap();
    assert_eq!((question.packet(), question.usb()), (&firmware(), DEVICE));
    let change = changing(yes(Group::Paint, &[0])).change(&show()).unwrap();
    assert_eq!((change.packet(), change.usb()), (&show(), DEVICE));
}

#[test]
fn a_model_is_not_used_for_another_device() {
    for other in [
        UsbId {
            product: 2,
            ..DEVICE
        },
        UsbId {
            vendor: 0x1234,
            ..DEVICE
        },
    ] {
        let model = model(Support::Reported, &[Group::Look]);
        let refused = Checks::new(yes(Group::Look, &[]), model, other).err();
        assert_eq!(refused, Some(Refused::AnotherDevice));
    }
}

#[test]
fn a_gate_that_says_yes_opens_nothing_the_maker_has_closed() {
    for closed in [
        packet(&[0x00, 0x82]),
        packet(&[0x00, 0x04, 0x03]),
        packet(&[0x0f, 0x02, 0x01, 0x05, 0x01]),
        packet(&[0x0f, 0x04, 0x01, 0x05, 0xff]),
        Packet::new(Kind::Output, firmware().bytes().to_vec()),
    ] {
        for group in [Group::Look, Group::Paint] {
            let checks = changing(yes(group, &[]));
            let refused = Some(Refused::NotOpenForTheMaker);
            assert_eq!(checks.question(&closed).err(), refused);
            assert_eq!(checks.change(&closed).err(), refused);
        }
    }
}

#[test]
fn a_change_never_passes_as_a_question() {
    for group in [Group::Look, Group::Paint] {
        let refused = Some(Refused::ChangesSomething);
        assert_eq!(
            reading(yes(group, &[])).question(&show()).err(),
            refused,
            "{group:?}"
        );
        assert_eq!(changing(yes(group, &[])).question(&show()).err(), refused);
    }
}

#[test]
fn a_question_never_passes_as_a_change() {
    let checks = changing(yes(Group::Look, &[]));
    assert_eq!(checks.change(&firmware()).err(), Some(Refused::OnlyAsks));
}

#[test]
fn a_gate_that_calls_a_change_a_question_is_not_believed() {
    let checks = changing(yes(Group::Look, &[]));
    let refused = Some(Refused::NotOnTheFamilysList);
    assert_eq!(checks.change(&show()).err(), refused);
}

#[test]
fn a_gate_that_says_no_is_enough_to_refuse() {
    let refused = Some(Refused::NotOnTheFamilysList);
    assert_eq!(changing(Says(None)).question(&firmware()).err(), refused);
    assert_eq!(changing(Says(None)).change(&show()).err(), refused);
}

#[test]
fn a_part_the_model_does_not_have_stays_dark() {
    let checks = changing(yes(Group::Paint, &[0, 1]));
    assert_eq!(checks.change(&show()).err(), Some(Refused::BeyondTheModel));
}

#[test]
fn a_group_the_model_does_not_have_is_refused() {
    let model = model(Support::Reported, &[Group::Paint]);
    let checks = Checks::new(yes(Group::Look, &[]), model, DEVICE).unwrap();
    let refused = Some(Refused::BeyondTheModel);
    assert_eq!(checks.question(&firmware()).err(), refused);
}

#[test]
fn only_the_firmware_of_the_report_unlocks_changes() {
    for other in ["", "1.2", "1.30"] {
        let Unlocked::ReadOnly(still) = reading(yes(Group::Look, &[])).unlock(other) else {
            panic!("unlocked by {other}");
        };
        assert!(still.question(&firmware()).is_ok());
    }
}

#[test]
fn a_model_without_changes_never_unlocks() {
    for support in [Support::Listed, Support::Reported, Support::Tested] {
        let model = model(support, &[Group::Look]);
        let checks = Checks::new(yes(Group::Look, &[]), model, DEVICE).unwrap();
        let unlocked = checks.unlock("1.3");
        assert!(matches!(unlocked, Unlocked::ReadOnly(_)), "{support:?}");
    }
}
