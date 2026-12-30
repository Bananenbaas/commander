// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used)]

mod common;

use std::path::Path;

use common::{BASILISK, BLACKWIDOW, packets, printed};
use family_razer::packet::{Color, paint};
use family_razer::{Group, NoChecks, Razer, RazerGate, checks};
use hid::{Checks, Packet, ReadOnly, ReadWrite, Refused, Unlocked};
use model::{Description, Model, Support, UsbId};

const RED: Color = Color {
    red: 0xff,
    green: 0,
    blue: 0,
};

fn usb(product: u16) -> UsbId {
    UsbId {
        vendor: 0x1532,
        product,
    }
}

fn descriptions() -> Vec<Description<Razer>> {
    family_razer::descriptions().expect("good files")
}

fn opened(product: u16) -> Checks<RazerGate, ReadOnly> {
    checks(usb(product)).expect("a model")
}

fn keyboard() -> Checks<RazerGate, ReadWrite> {
    match opened(0x0287).unlock("1.3") {
        Unlocked::ReadWrite(checks) => checks,
        Unlocked::ReadOnly(_) => panic!("still read only"),
    }
}

fn frame_of_all_parts(product: u16) -> Vec<Packet> {
    let all = descriptions();
    let found = all.iter().find(|d| d.usb == [usb(product)]);
    let description = found.expect("a description");
    let parts: Vec<_> = description.zones.iter().map(|zone| (zone, RED)).collect();
    paint(description.variant.frame, &parts)
}

#[test]
fn every_description_is_a_model_and_stands_there_once() {
    let all = descriptions();
    assert!(all.len() >= 2);
    for (at, description) in all.iter().enumerate() {
        assert_eq!(Model::new(description.clone()).err(), None);
        for other in &all[at + 1..] {
            assert_ne!(description.id, other.id);
            assert!(!description.usb.iter().any(|id| other.usb.contains(id)));
        }
    }
}

#[test]
fn the_evidence_of_every_model_is_there() {
    let root = Path::new(env!("CARGO_MANIFEST_DIR")).join("../..");
    for description in descriptions() {
        assert!(
            root.join(&description.evidence).is_file(),
            "{}",
            description.id
        );
    }
}

const MAY_BE_SENT_COLORS: &[(&str, &[&str])] = &[("1532:0287", &["1.3"])];

fn colored(models: &[Description<Razer>]) -> Vec<(String, Vec<String>)> {
    let on = |d: &Description<Razer>| match d.support {
        Support::Listed => Some(vec!["any, with the tester".into()]),
        Support::Reported | Support::Tested if !d.groups.contains(&Group::ColorFrame) => None,
        Support::Reported => Some(d.firmware.clone()),
        Support::Tested => Some(vec!["any".into()]),
    };
    let all = models.iter().filter_map(|d| Some((d, on(d)?)));
    all.flat_map(|(d, on)| {
        let name = |id: &UsbId| format!("{:04x}:{:04x}", id.vendor, id.product);
        d.usb.iter().map(move |id| (name(id), on.clone()))
    })
    .collect()
}

#[test]
fn only_the_devices_on_the_list_may_be_sent_colors() {
    let text = |known: &[&str]| known.iter().map(|one| one.to_string()).collect();
    let listed: Vec<(String, Vec<String>)> = MAY_BE_SENT_COLORS
        .iter()
        .map(|(id, firmware)| (id.to_string(), text(firmware)))
        .collect();
    let now = colored(&descriptions());
    assert!(
        now == listed,
        "\n\nThe model files and the list MAY_BE_SENT_COLORS in \
         crates/family-razer/tests/models.rs differ.\nA color goes to the device itself, so \
         each device and each firmware that may get one stands there too. A mistake in a model \
         file then can't send colors to a device where nobody saw them work.\nIf the model file \
         is right, make the list:\n{now:?}\n"
    );
}

#[test]
fn each_change_that_gives_a_device_colors_needs_the_list() {
    let was = colored(&descriptions());
    let changes: [fn(&mut Description<Razer>); 6] = [
        |d| d.firmware.push("1.6".into()),
        |d| d.firmware = vec!["1.4".into()],
        |d| d.usb.push(usb(0x0288)),
        |d| d.support = Support::Tested,
        |d| d.support = Support::Listed,
        |d| d.groups = vec![Group::Information],
    ];
    for (at, change) in changes.iter().enumerate() {
        let mut models = descriptions();
        let keyboard = models.iter_mut().find(|d| d.usb == [usb(0x0287)]);
        change(keyboard.expect("one"));
        assert_ne!(colored(&models), was, "{at}");
    }
    let changes: [fn(&mut Description<Razer>); 2] = [
        |d| d.support = Support::Listed,
        |d| d.groups.push(Group::ColorFrame),
    ];
    for change in changes {
        let mut models = descriptions();
        let mouse = models.iter_mut().find(|d| d.usb == [usb(0x0099)]);
        change(mouse.expect("one"));
        assert_ne!(colored(&models), was);
    }
}

#[test]
fn both_devices_answer_the_questions_of_the_go_code() {
    for (product, device) in [(0x0099, BASILISK), (0x0287, BLACKWIDOW)] {
        for question in packets(&printed(device, "read")) {
            assert!(opened(product).question(&question).is_ok(), "{device}");
        }
    }
}

#[test]
fn the_keyboard_gets_every_color_of_the_go_code_on_firmware_1_3() {
    for packet in packets(&printed(BLACKWIDOW, "color")) {
        assert!(keyboard().change(&packet).is_ok());
    }
}

#[test]
fn the_keyboard_gets_no_color_for_a_strip() {
    let refused = packets(&printed(BLACKWIDOW, "strip"))
        .iter()
        .filter_map(|packet| keyboard().change(packet).err())
        .collect::<Vec<_>>();
    assert_eq!(refused, [Refused::BeyondTheModel; 6]);
}

#[test]
fn the_keyboard_stays_read_only_on_a_firmware_nobody_tried() {
    for firmware in ["", "1.2", "1.4", "1.5", "1.30", "2.0"] {
        let unlocked = opened(0x0287).unlock(firmware);
        assert!(matches!(unlocked, Unlocked::ReadOnly(_)), "{firmware}");
    }
}

#[test]
fn the_mouse_stays_read_only_as_nobody_saw_a_color_on_it() {
    let all = descriptions();
    let mouse = all.iter().find(|d| d.usb == [usb(0x0099)]).expect("one");
    assert_eq!(mouse.groups, [Group::Information]);
    assert_eq!(mouse.support, Support::Reported);
    for firmware in ["1.2", "1.3", ""] {
        let Unlocked::ReadOnly(checks) = opened(0x0099).unlock(firmware) else {
            panic!("unlocked by {firmware}");
        };
        for packet in packets(&printed(BASILISK, "color")) {
            let refused = checks.question(&packet).err();
            assert_eq!(refused, Some(Refused::ChangesSomething));
        }
    }
}

#[test]
fn the_parts_of_a_model_are_those_the_go_code_lights() {
    for (product, device, cells) in [(0x0099, BASILISK, 11), (0x0287, BLACKWIDOW, 6 * 23)] {
        let lit = |packets: &[Packet]| {
            let rows = packets.iter().filter(|p| p.bytes()[8] == 0x03);
            let mut lit: Vec<(u8, usize)> = rows
                .flat_map(|p| {
                    let bytes = p.bytes();
                    let on = (0..25).filter(|&c| bytes[14 + 3 * c..17 + 3 * c] != [0, 0, 0]);
                    on.map(|column| (bytes[11], column))
                })
                .collect();
            lit.sort_unstable();
            lit.dedup();
            lit
        };
        let ours = lit(&frame_of_all_parts(product));
        assert_eq!(ours, lit(&packets(&printed(device, "color"))));
        assert_eq!(ours.len(), cells);
    }
}

#[test]
fn whether_an_answer_is_read_after_a_color_is_as_in_the_go_code() {
    for (product, device) in [(0x0099, BASILISK), (0x0287, BLACKWIDOW)] {
        let all = descriptions();
        let found = all.iter().find(|d| d.usb == [usb(product)]).expect("one");
        for line in printed(device, "color") {
            assert_eq!(found.variant.answer_after_color, line.answered);
        }
    }
}

#[test]
fn a_device_without_a_model_has_no_checks() {
    let known: Vec<UsbId> = descriptions().into_iter().flat_map(|d| d.usb).collect();
    assert!(known.contains(&usb(0x0099)) && known.contains(&usb(0x0287)));
    let other_maker = UsbId {
        vendor: 0x046d,
        product: 0x0287,
    };
    let every = (0..=u16::MAX).map(usb).chain([other_maker]);
    for id in every.filter(|id| !known.contains(id)) {
        assert_eq!(checks(id).err(), Some(NoChecks::NoModel), "{id:?}");
    }
}
