// SPDX-License-Identifier: GPL-2.0-or-later

#[path = "../tests/common/mod.rs"]
mod common;

use common::{BASILISK, BLACKWIDOW, packets, printed, with_checksum};
use hid::{Checks, Kind, Packet, ReadWrite, Refused, Unlocked};
use model::{Collection, Description, Model, Shape, Software, Support, UsbId, Zone};

use crate::{Frame, Group, QuestionList, Razer, RazerGate, Variant};

const KEYBOARD_ROW: &str = "00 00 1f 00 00 00 4a 0f 03 00 00";
const MOUSE_ROW: &str = "00 00 1f 00 00 00 26 0f 03 00 00";

fn zone(id: &str, rows: (u8, u8), columns: (u8, u8)) -> Zone {
    Zone {
        id: id.into(),
        label: "Part".into(),
        rows,
        columns,
    }
}

fn tried(
    shape: Shape,
    product: u16,
    variant: Variant,
    zones: Vec<Zone>,
) -> Checks<RazerGate, ReadWrite> {
    let usb = UsbId {
        vendor: 0x1532,
        product,
    };
    let model = Model::new(Description::<Razer> {
        id: "tried-with-colors".into(),
        maker: "Razer".into(),
        name: "Tried".into(),
        shape,
        software: Software::RazerSynapse,
        support: Support::Tested,
        usb: vec![usb],
        firmware: vec!["1.0".into()],
        evidence: "this test".into(),
        variant,
        groups: vec![Group::Information, Group::ColorFrame],
        collections: vec![Collection {
            interface: 3,
            usages: vec![(0x0c, 0x01)],
            feature: 91,
            numbered: false,
        }],
        zones,
    });
    let checks = Checks::new(RazerGate::new(variant), model.unwrap(), usb).unwrap();
    match checks.unlock("1.0") {
        Unlocked::ReadWrite(checks) => checks,
        Unlocked::ReadOnly(_) => panic!("still read only"),
    }
}

fn mouse() -> Checks<RazerGate, ReadWrite> {
    let variant = Variant {
        questions: QuestionList::BasiliskV3,
        frame: Frame::OneRowOf11,
        answer_after_color: true,
    };
    let zones = vec![
        zone("logo", (0, 0), (0, 0)),
        zone("wheel", (0, 0), (1, 1)),
        zone("strip", (0, 0), (2, 10)),
    ];
    tried(Shape::Mouse, 0x0099, variant, zones)
}

fn keyboard() -> Checks<RazerGate, ReadWrite> {
    let variant = Variant {
        questions: QuestionList::BlackWidowV4,
        frame: Frame::EightRowsOf23,
        answer_after_color: false,
    };
    tried(
        Shape::Keyboard,
        0x0287,
        variant,
        vec![zone("keys", (0, 5), (0, 22))],
    )
}

fn passes(checks: &Checks<RazerGate, ReadWrite>, packet: &Packet) -> bool {
    checks.question(packet).is_ok() || checks.change(packet).is_ok()
}

#[test]
fn every_packet_of_the_go_code_passes() {
    for (checks, device) in [(mouse(), BASILISK), (keyboard(), BLACKWIDOW)] {
        for line in printed(device, "read") {
            let cleared = checks.question(&line.packet).unwrap();
            assert_eq!(cleared.packet(), &line.packet);
        }
        for line in printed(device, "color") {
            let cleared = checks.change(&line.packet).unwrap();
            assert_eq!(cleared.packet(), &line.packet);
        }
    }
}

#[test]
fn colors_for_strips_the_keyboard_does_not_have_are_refused() {
    let lit =
        |packet: &Packet| packet.bytes()[11] == 6 && packet.bytes()[14..89].iter().any(|&b| b != 0);
    let strips: Vec<Packet> = packets(&printed(BLACKWIDOW, "strip"))
        .into_iter()
        .filter(lit)
        .collect();
    assert_eq!(strips.len(), 6);
    for packet in strips {
        assert_eq!(
            keyboard().change(&packet).err(),
            Some(Refused::BeyondTheModel)
        );
    }
}

#[test]
fn the_packets_of_the_other_device_are_refused() {
    let own = |device| {
        [
            packets(&printed(device, "read")),
            packets(&printed(device, "color")),
        ]
        .concat()
    };
    for (checks, device, other) in [
        (mouse(), BASILISK, BLACKWIDOW),
        (keyboard(), BLACKWIDOW, BASILISK),
    ] {
        let known = own(device);
        let foreign: Vec<Packet> = own(other)
            .into_iter()
            .filter(|p| !known.contains(p))
            .collect();
        assert!(foreign.len() > 15);
        for packet in foreign {
            assert!(!passes(&checks, &packet), "{packet:02x?}");
        }
    }
}

fn never_for_either() -> Vec<&'static str> {
    vec![
        "00 00 1f 00 00 00 02 00 82",
        "00 00 ff 00 00 00 16 00 82",
        "00 00 1f 00 00 00 02 00 04 03 00",
        "00 00 ff 00 00 00 02 00 04 03 00",
        "00 00 1f 00 00 00 02 00 04 00 00",
        "00 00 1f 00 00 00 01 00 05 01",
        "00 00 1f 00 00 00 02 00 40 00 02",
        "00 00 1f 00 00 00 03 03 00 01 04 01",
        "00 00 1f 00 00 00 03 03 00 01 08 01",
        "00 00 1f 00 00 00 03 03 02 01 07 00",
        "00 00 1f 00 00 00 02 03 0a 05 01",
        "00 00 1f 00 00 00 46 03 0b ff 00 00 16",
        "00 00 1f 00 00 00 07 04 05 01 03 20 03 20",
        "00 00 1f 00 00 00 26 04 06 01",
        "00 00 1f 00 00 00 03 0f 04 01 01 ff",
        "00 00 1f 00 00 00 03 0f 04 00 01 ff",
        "00 00 1f 00 00 00 03 0f 04 01 05 ff",
        "00 00 1f 00 00 00 03 0f 04 00 05 ff",
        "00 00 1f 00 00 00 0c 0f 02 01 00 08",
        "00 00 1f 00 00 00 0c 0f 02 01 05 01",
        "00 00 1f 00 00 00 0c 0f 02 00 00 00",
        "00 00 1f 00 00 00 0c 0f 02 00 00 01",
        "00 00 1f 00 00 00 0c 0f 02 00 00 03",
        "00 00 1f 00 00 00 0c 0f 02 00 01 08",
        "00 00 1f 00 00 00 0c 0f 02 00 00 08 01",
        "00 00 ff 00 00 00 0c 0f 02 00 00 08",
        "00 00 1f 00 00 00 0b 0f 02 00 00 08",
        "00 00 1f 00 00 00 47 0f 03 00 00 00 00 0a ff",
        "00 00 1f 00 00 00 47 0f 03 00 00 00 00 16",
        "00 00 1f 00 00 00 26 0f 03 00 00 01 00 0a ff",
        "00 00 1f 00 00 00 26 0f 03 01 00 00 00 0a",
        "00 00 1f 00 00 00 4a 0f 03 01 00 00 00 16",
        "00 00 1f 00 00 00 4a 0f 03 00 00 00 01 16",
        "00 00 1f 00 00 00 4a 0f 03 00 00 00 00 15",
        "00 00 1f 00 00 00 4a 0f 03 00 00 08 00 16",
        "00 02 1f 00 00 00 02 00 84",
        "00 00 1f 00 01 00 02 00 84",
        "01 00 1f 00 00 00 0c 0f 02 00 00 08",
    ]
}

#[test]
fn the_packets_on_the_never_list_are_refused_with_a_good_checksum() {
    for checks in [mouse(), keyboard()] {
        for start in never_for_either() {
            assert!(!passes(&checks, &with_checksum(start)), "{start}");
        }
    }
}

#[test]
fn every_command_that_changes_something_but_two_is_refused() {
    let commands = (0..=255u8).flat_map(|class| (0..0x80u8).map(move |command| (class, command)));
    let (mouse, keyboard) = (mouse(), keyboard());
    let mut tried = 0;
    for (class, command) in commands.filter(|&c| c != (0x0f, 0x02) && c != (0x0f, 0x03)) {
        for (transaction, rest) in [
            ("1f", ""),
            ("ff", ""),
            ("1f", "00 00 08"),
            ("1f", "00 00 00 00 16"),
        ] {
            let packet = with_checksum(&format!(
                "00 00 {transaction} 00 00 00 03 {class:02x} {command:02x} {rest}"
            ));
            for checks in [&mouse, &keyboard] {
                let refused = Some(Refused::NotOpenForTheMaker);
                assert_eq!(checks.question(&packet).err(), refused);
                assert_eq!(checks.change(&packet).err(), refused);
            }
            tried += 1;
        }
    }
    assert_eq!(tried, (256 * 128 - 2) * 4);
}

#[test]
fn a_color_behind_the_last_column_is_refused() {
    for (checks, start, columns) in [(mouse(), MOUSE_ROW, 11), (keyboard(), KEYBOARD_ROW, 23)] {
        let last = columns - 1;
        for at in 0..75 {
            let packet =
                with_checksum(&format!("{start} 00 00 {last:02x} {} 01", "00 ".repeat(at)));
            let refused = (at >= 3 * columns).then_some(Refused::NotOnTheFamilysList);
            assert_eq!(checks.change(&packet).err(), refused, "{at}");
        }
    }
}

#[test]
fn another_kind_and_another_length_are_refused() {
    for (checks, device) in [(mouse(), BASILISK), (keyboard(), BLACKWIDOW)] {
        for line in printed(device, "read")
            .iter()
            .chain(&printed(device, "color"))
        {
            let bytes = line.packet.bytes().to_vec();
            for packet in [
                Packet::new(Kind::Output, bytes.clone()),
                Packet::new(Kind::Feature, bytes[..90].to_vec()),
                Packet::new(Kind::Feature, bytes[1..].to_vec()),
                Packet::new(Kind::Feature, [bytes, vec![0]].concat()),
            ] {
                assert!(!passes(&checks, &packet), "{packet:02x?}");
            }
        }
    }
}

fn different(device: &str) -> Vec<Packet> {
    let mut out: Vec<Packet> = Vec::new();
    for packet in [
        packets(&printed(device, "read")),
        packets(&printed(device, "color")),
    ]
    .concat()
    {
        if !out.contains(&packet) {
            out.push(packet);
        }
    }
    out
}

fn is_only_another_color_or_row(was: &Packet, at: usize, value: u8, known: &[Packet]) -> bool {
    let bytes = was.bytes();
    if bytes[7..9] != [0x0f, 0x03] {
        return false;
    }
    let keyboard = bytes[6] == 0x4a;
    let dark = bytes[14..89].iter().all(|&b| b == 0);
    match (keyboard, at) {
        (true, 11) => value < 6 || dark && value < 8,
        (true, 14..=82) => bytes[11] < 6,
        (false, 14..=46) => true,
        _ => known
            .iter()
            .any(|p| p.bytes() == bytes && p.bytes()[at] == value),
    }
}

#[test]
fn one_wrong_byte_is_refused_in_every_place() {
    for (checks, device) in [(mouse(), BASILISK), (keyboard(), BLACKWIDOW)] {
        let known = different(device);
        for was in &known {
            for at in 0..91 {
                for value in (0..=255).filter(|&value| value != was.bytes()[at]) {
                    let mut bytes = was.bytes().to_vec();
                    bytes[at] = value;
                    let broken = Packet::new(Kind::Feature, bytes.clone());
                    assert!(!passes(&checks, &broken), "{at} {value:02x} {was:02x?}");
                    bytes[89] = bytes[3..89].iter().fold(0, |sum, b| sum ^ b);
                    let mended = Packet::new(Kind::Feature, bytes);
                    let expected = known.contains(&mended)
                        || is_only_another_color_or_row(was, at, value, &known);
                    assert_eq!(
                        passes(&checks, &mended),
                        expected,
                        "{at} {value:02x} {was:02x?}"
                    );
                }
            }
        }
    }
}

struct Dice(u64);

impl Dice {
    fn byte(&mut self) -> u8 {
        self.0 ^= self.0 << 13;
        self.0 ^= self.0 >> 7;
        self.0 ^= self.0 << 17;
        (self.0 >> 32) as u8
    }
}

#[test]
fn a_hundred_thousand_random_packets_are_refused() {
    let mut dice = Dice(0x9e37_79b9_7f4a_7c15);
    let (mouse, keyboard) = (mouse(), keyboard());
    for _ in 0..100_000 {
        let bytes: Vec<u8> = (0..91).map(|_| dice.byte()).collect();
        let packet = Packet::new(Kind::Feature, bytes);
        assert!(
            !passes(&mouse, &packet) && !passes(&keyboard, &packet),
            "{packet:02x?}"
        );
    }
}

#[test]
fn a_hundred_thousand_random_commands_in_a_good_frame_are_refused() {
    let mut dice = Dice(0xbf58_476d_1ce4_e5b9);
    let (mouse, keyboard) = (mouse(), keyboard());
    let known = [different(BASILISK), different(BLACKWIDOW)].concat();
    let mut open = 0;
    for turn in 0..100_000 {
        let mut bytes = vec![0, 0, if turn % 2 == 0 { 0x1f } else { 0xff }, 0, 0, 0];
        bytes.extend([dice.byte() & 0x4f, dice.byte() & 0x0f, dice.byte() & 0x87]);
        bytes.extend((0..4).map(|_| dice.byte() & 0x0f));
        bytes.resize(89, 0);
        let checksum = bytes[3..89].iter().fold(0, |sum, b| sum ^ b);
        bytes.extend([checksum, 0]);
        let packet = Packet::new(Kind::Feature, bytes);
        if mouse.question(&packet).err() != Some(Refused::NotOpenForTheMaker) {
            open += 1;
        }
        if !known.contains(&packet) {
            assert!(
                !passes(&mouse, &packet) && !passes(&keyboard, &packet),
                "{packet:02x?}"
            );
        }
    }
    assert!(open > 1000, "only {open} came past the maker's list");
}
