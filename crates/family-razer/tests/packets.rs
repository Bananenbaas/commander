// SPDX-License-Identifier: GPL-2.0-or-later

mod common;

use std::time::Duration;

use common::{BASILISK, BLACKWIDOW, color, packets, printed};
use family_razer::packet::{Color, WAIT, paint, questions};
use family_razer::{Frame, QuestionList};
use hid::Packet;
use model::Zone;

const COLORS: [&str; 4] = ["red", "green", "blue", "off"];

fn zone(rows: (u8, u8), columns: (u8, u8)) -> Zone {
    Zone {
        id: "part".into(),
        label: "Part".into(),
        rows,
        columns,
    }
}

fn steps(frame: Frame, zones: &[Zone]) -> Vec<Packet> {
    zones
        .iter()
        .flat_map(|zone| COLORS.map(|name| paint(frame, &[(zone, color(name))])))
        .flatten()
        .collect()
}

fn asked(list: QuestionList) -> Vec<Packet> {
    questions(list)
        .into_iter()
        .map(|(_, packet)| packet)
        .collect()
}

#[test]
fn the_questions_are_those_of_the_go_code() {
    assert_eq!(
        asked(QuestionList::BasiliskV3),
        packets(&printed(BASILISK, "read"))
    );
    assert_eq!(
        asked(QuestionList::BlackWidowV4),
        packets(&printed(BLACKWIDOW, "read"))
    );
}

#[test]
fn the_colors_of_the_mouse_are_those_of_the_go_code() {
    let zones = [
        zone((0, 0), (0, 0)),
        zone((0, 0), (1, 1)),
        zone((0, 0), (2, 10)),
    ];
    assert_eq!(
        steps(Frame::OneRowOf11, &zones),
        packets(&printed(BASILISK, "color"))
    );
}

#[test]
fn the_colors_of_the_keyboard_are_those_of_the_go_code() {
    let keys = [zone((0, 5), (0, 22))];
    let strips = [zone((6, 6), (0, 8)), zone((6, 6), (9, 17))];
    assert_eq!(
        steps(Frame::EightRowsOf23, &keys),
        packets(&printed(BLACKWIDOW, "color"))
    );
    assert_eq!(
        steps(Frame::EightRowsOf23, &strips),
        packets(&printed(BLACKWIDOW, "strip"))
    );
}

#[test]
fn the_wait_after_a_packet_is_that_of_the_go_code() {
    for (device, what) in [
        (BASILISK, "read"),
        (BASILISK, "color"),
        (BLACKWIDOW, "read"),
        (BLACKWIDOW, "color"),
    ] {
        for line in printed(device, what) {
            assert_eq!(WAIT, Duration::from_millis(line.wait), "{}", line.name);
        }
    }
}

#[test]
fn brightness_makes_a_color_darker_and_never_brighter() {
    let color = Color {
        red: 255,
        green: 101,
        blue: 1,
    };
    let at = |percent| {
        let color = color.at(percent);
        (color.red, color.green, color.blue)
    };
    assert_eq!(at(100), (255, 101, 1));
    assert_eq!(at(50), (128, 51, 1));
    assert_eq!(at(1), (3, 1, 0));
    assert_eq!(at(0), (0, 0, 0));
    assert_eq!(at(255), at(100));
}

#[test]
fn two_parts_get_their_colors_in_one_frame() {
    let (logo, wheel) = (zone((0, 0), (0, 0)), zone((0, 0), (1, 1)));
    let packets = paint(
        Frame::OneRowOf11,
        &[(&logo, color("red")), (&wheel, color("blue"))],
    );
    let expected = "00 00 1f 00 00 00 26 0f 03 00 00 00 00 0a ff 00 00 00 00 ff";
    assert_eq!(packets.len(), 2);
    assert_eq!(packets[0].bytes()[..20], common::bytes(expected));
    assert_eq!(packets[0].bytes()[89], 0x20);
}
