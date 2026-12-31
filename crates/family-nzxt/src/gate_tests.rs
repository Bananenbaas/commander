// SPDX-License-Identifier: GPL-2.0-or-later

use family::Group;
use hid::{Checks, Gate, Kind, Packet, ReadWrite, Unlocked};
use model::Cell;
use sim::nzxt;

use crate::common::{LARGE, SMALL, printed, report, toys};
use crate::gate::NzxtGate;

const COLORS: [u8; 2] = [0x10, 0x11];
const SHOW: [u8; 16] = [
    0x22, 0xa0, 0x01, 0, 1, 0, 0, 0x28, 0, 0, 0x80, 0, 0x32, 0, 0, 1,
];
const GROUPS_OF_FANS: [u8; 4] = [0x60, 0x62, 0x66, 0x67];
const CHANNELS: [u8; 2] = [3, 6];

fn device(channels: u8) -> &'static str {
    if channels == 3 { SMALL } else { LARGE }
}

fn known(channels: u8) -> Vec<Packet> {
    let of = |what| printed(device(channels), what, "", "");
    let mut known = of("read");
    for packet in of("color") {
        if !known.contains(&packet) {
            known.push(packet);
        }
    }
    known
}

fn is_let_through(channels: u8, packet: &Packet) -> bool {
    NzxtGate::new(channels).look(packet).is_some()
}

fn all_locks(channels: u8) -> Checks<NzxtGate, ReadWrite> {
    let (usb, firmware) = match channels {
        3 => (nzxt::SMALL, "1.5.0"),
        _ => (nzxt::LARGE, "1.7.0"),
    };
    match toys().checks(usb).unwrap().unlock(firmware) {
        Unlocked::ReadWrite(checks) => checks,
        Unlocked::ReadOnly(_) => panic!("still read only"),
    }
}

fn passes(checks: &Checks<NzxtGate, ReadWrite>, packet: &Packet) -> bool {
    checks.question(packet).is_ok() || checks.change(packet).is_ok()
}

fn tails() -> Vec<Vec<u8>> {
    let mut tails: Vec<Vec<u8>> = vec![vec![0; 62]];
    for packet in known(6) {
        let tail = packet.bytes()[2..].to_vec();
        if !tails.contains(&tail) {
            tails.push(tail);
        }
    }
    tails
}

fn with(start: [u8; 2], tail: &[u8], kind: Kind) -> Packet {
    Packet::new(kind, [&start[..], tail].concat())
}

#[test]
fn every_packet_of_the_go_code_passes_the_gate() {
    for channels in CHANNELS {
        let all = known(channels);
        assert_eq!(all.len(), 2 + usize::from(channels) * (4 * 2 + 1));
        for packet in all {
            assert!(is_let_through(channels, &packet), "{packet:02x?}");
        }
    }
}

#[test]
fn a_packet_needs_every_cell_that_it_is_about_also_the_dark_ones() {
    let gate = NzxtGate::new(6);
    let cells = |row, columns: std::ops::Range<u8>| -> Vec<Cell> {
        columns.map(|column| Cell { row, column }).collect()
    };
    for row in 0..6 {
        for value in [0, 0xff] {
            for (part, columns) in COLORS.into_iter().zip([0..20, 20..40]) {
                let start = [&[0x22, part, 1 << row, 0][..], &[value; 60]].concat();
                let need = gate.look(&report(&start)).unwrap();
                assert_eq!(
                    (need.group, need.cells),
                    (Group::ColorFrame, cells(row, columns))
                );
            }
        }
        let mut show = SHOW;
        show[2] = 1 << row;
        let need = gate.look(&report(&show)).unwrap();
        assert_eq!(
            (need.group, need.cells),
            (Group::ColorFrame, cells(row, 0..40))
        );
    }
    for question in [[0x10, 0x01], [0x20, 0x03]] {
        let need = gate.look(&report(&question)).unwrap();
        assert_eq!((need.group, need.cells), (Group::Information, Vec::new()));
    }
}

#[test]
fn of_all_first_two_bytes_only_the_five_known_pairs_pass() {
    let tails = tails();
    assert!(tails.len() > 20);
    let pairs = [
        [0x10, 0x01],
        [0x20, 0x03],
        [0x22, 0x10],
        [0x22, 0x11],
        [0x22, 0xa0],
    ];
    let checks = all_locks(6);
    let mut let_through = Vec::new();
    for start in (0..=0xffff_u16).map(u16::to_be_bytes) {
        for tail in &tails {
            for kind in [Kind::Output, Kind::Feature] {
                let packet = with(start, tail, kind);
                let gate = is_let_through(6, &packet);
                let is_known = pairs.contains(&start) && kind == Kind::Output;
                assert!(!gate || is_known, "{packet:02x?}");
                if passes(&checks, &packet) {
                    assert!(gate);
                    let_through.push(start);
                }
            }
        }
    }
    let_through.dedup();
    assert_eq!(let_through, pairs);
}

#[test]
fn no_packet_for_a_fan_passes_whatever_stands_in_it() {
    let checks = all_locks(6);
    let tails = tails();
    let from_the_protocol = [
        "62 01 01 32",
        "62 01 07 64 64 64",
        "60 02 01 e8 03 01 e8 03",
        "60 03",
    ];
    for start in from_the_protocol {
        let bytes: Vec<u8> = start
            .split(' ')
            .map(|pair| u8::from_str_radix(pair, 16).unwrap())
            .collect();
        assert!(!passes(&checks, &report(&bytes)), "{start}");
        assert!(!is_let_through(6, &report(&bytes)), "{start}");
    }
    for number in GROUPS_OF_FANS {
        for second in 0..=255 {
            for tail in &tails {
                for kind in [Kind::Output, Kind::Feature] {
                    let packet = with([number, second], tail, kind);
                    assert!(!is_let_through(6, &packet) && !passes(&checks, &packet));
                }
            }
        }
    }
}

fn is_only_another_color(was: &Packet, at: usize) -> bool {
    let bytes = was.bytes();
    bytes[0] == 0x22 && COLORS.contains(&bytes[1]) && at >= 4
}

fn is_another_channel_or_a_color(was: &Packet, at: usize, value: u8, channels: u8) -> bool {
    let is_mask = value.count_ones() == 1 && value < 1 << channels;
    was.bytes()[0] == 0x22 && (at == 2 && is_mask || at == 1 && COLORS.contains(&value))
}

#[test]
fn one_other_byte_is_refused_in_every_place_but_in_a_color() {
    for channels in CHANNELS {
        let mut colors = 0;
        for was in known(channels) {
            for at in 0..64 {
                for value in (0..=255).filter(|&value| value != was.bytes()[at]) {
                    let mut bytes = was.bytes().to_vec();
                    bytes[at] = value;
                    let is_good = is_only_another_color(&was, at)
                        || is_another_channel_or_a_color(&was, at, value, channels);
                    let changed = Packet::new(Kind::Output, bytes);
                    let gate = is_let_through(channels, &changed);
                    assert_eq!(gate, is_good, "{at} {value:02x} {was:02x?}");
                    colors += usize::from(is_only_another_color(&was, at));
                }
            }
        }
        assert_eq!(colors, usize::from(channels) * 4 * 2 * 60 * 255);
    }
}

#[test]
fn a_mask_is_one_channel_that_the_controller_has() {
    for channels in 1..=6 {
        for start in [[0x22, 0x10], [0x22, 0x11], [0x22, 0xa0]] {
            for mask in 0..=255_u8 {
                let mut bytes = if start[1] == 0xa0 {
                    SHOW.to_vec()
                } else {
                    start.to_vec()
                };
                bytes.resize(64, 0);
                bytes[2] = mask;
                let is_one = (0..channels).any(|channel| mask == 1 << channel);
                assert_eq!(
                    is_let_through(channels, &report(&bytes)),
                    is_one,
                    "{mask:02x}"
                );
            }
        }
    }
}

#[test]
fn a_channel_that_nobody_saw_is_refused_also_for_the_dark() {
    let checks = all_locks(6);
    for channel in 1..=6 {
        let mut seen = 0;
        for color in ["red", "green", "blue", "off"] {
            for packet in printed(LARGE, "color", &format!("channel {channel}"), color) {
                seen += usize::from(checks.change(&packet).is_ok());
            }
        }
        assert_eq!(seen, if channel <= 3 { 12 } else { 0 }, "{channel}");
    }
}

#[test]
fn another_length_and_another_kind_are_refused() {
    for channels in CHANNELS {
        for packet in known(channels) {
            let bytes = packet.bytes().to_vec();
            for other in [
                Packet::new(Kind::Feature, bytes.clone()),
                Packet::new(Kind::Output, bytes[..63].to_vec()),
                Packet::new(Kind::Output, [bytes.clone(), vec![0]].concat()),
                Packet::new(Kind::Output, [vec![0], bytes].concat()),
                Packet::new(Kind::Output, packet.bytes()[..2].to_vec()),
            ] {
                assert!(!is_let_through(channels, &other), "{other:02x?}");
            }
        }
    }
}

#[test]
fn the_second_form_of_the_go_code_is_refused() {
    for channels in CHANNELS {
        for packet in printed(device(channels), "second", "", "") {
            assert!(!is_let_through(channels, &packet), "{packet:02x?}");
        }
    }
}
