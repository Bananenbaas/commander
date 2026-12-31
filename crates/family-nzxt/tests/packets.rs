// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod common;

use common::{LARGE, RED, SHADES, SMALL, printed};
use family::{Color, Look, packets_of};
use family_nzxt::{Nzxt, Variant, packet};
use hid::Packet;
use model::{Description, Zone};
use sim::nzxt::TOYS;

const BYTES_OF_A_COLOR: std::ops::Range<usize> = 4..64;

fn all_channels(channels: u8) -> Description<Nzxt> {
    let toys = common::toys().descriptions();
    let toy = toys
        .into_iter()
        .find(|toy| toy.variant.channels == channels);
    let mut model = toy.expect("a toy with that many channels");
    model.zones = (0..channels)
        .map(|row| Zone {
            id: format!("channel-{}", row + 1),
            label: "A channel".into(),
            rows: (row, row),
            columns: (0, 39),
        })
        .collect();
    model
}

fn painted(model: &Description<Nzxt>, parts: &[(&str, Look)]) -> Vec<Packet> {
    packets_of(model, parts).expect("known parts")
}

#[test]
fn the_questions_are_those_of_the_go_code() {
    for (channels, device) in [(3, SMALL), (6, LARGE)] {
        let ours = packet::questions(Variant { channels }).into_iter();
        let ours: Vec<Packet> = ours.map(|(_, packet)| packet).collect();
        assert_eq!(ours, printed(device, "read", "", ""));
    }
}

#[test]
fn the_colors_of_every_channel_are_those_of_the_go_code() {
    let mut count = 0;
    for (channels, device) in [(3, SMALL), (6, LARGE)] {
        let model = all_channels(channels);
        for channel in 1..=channels {
            for (name, look) in SHADES {
                let ours = painted(&model, &[(&format!("channel-{channel}"), look)]);
                let go = printed(device, "color", &format!("channel {channel}"), name);
                assert_eq!(ours, go, "{device} {channel} {name}");
                count += ours.len();
            }
        }
    }
    assert_eq!(count, (3 + 6) * 4 * 3);
}

#[test]
fn the_second_form_of_the_go_code_is_never_made() {
    for (channels, device) in [(3, SMALL), (6, LARGE)] {
        let model = all_channels(channels);
        let ids: Vec<String> = model.zones.iter().map(|zone| zone.id.clone()).collect();
        let every: Vec<(&str, Look)> = ids.iter().map(|id| (id.as_str(), RED)).collect();
        let ours = painted(&model, &every);
        assert_eq!(ours.len(), 3 * usize::from(channels));
        for second in printed(device, "second", "", "") {
            assert!(!ours.contains(&second));
        }
    }
}

#[test]
fn a_part_that_is_not_named_gets_no_packet() {
    let model = all_channels(3);
    assert_eq!(painted(&model, &[]), []);
    let two = painted(&model, &[("channel-3", RED), ("channel-1", Look::Off)]);
    let expected = [
        printed(SMALL, "color", "channel 3", "red"),
        printed(SMALL, "color", "channel 1", "off"),
    ];
    assert_eq!(two, expected.concat());
}

#[test]
fn a_color_is_sent_as_green_red_and_blue_and_gets_darker_itself() {
    let look = Look::One {
        color: Color {
            red: 200,
            green: 100,
            blue: 10,
        },
        brightness: 50,
    };
    let [first, second, _] = &painted(&all_channels(3), &[("channel-2", look)])[..] else {
        panic!("another number of packets");
    };
    for packet in [first, second] {
        let mut colors = packet.bytes()[BYTES_OF_A_COLOR].chunks(3);
        assert!(colors.all(|color| color == [50, 100, 5]));
    }
}

#[test]
fn the_toys_have_the_form_of_the_real_models() {
    assert_eq!(
        TOYS.len(),
        family_nzxt::descriptions().expect("good files").len()
    );
}
