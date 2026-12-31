// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing, clippy::unwrap_used)]

mod common;

use std::path::Path;
use std::sync::Arc;

use common::talk::devices;
use common::{BLACKWIDOW, Line, packets, printed, printed_for, toys};
use family_razer::packet::{Color, paint, questions};
use family_razer::{Group, Look, May, Models, NoChecks, Razer, Session, checks, packets_of};
use hid::{Packet, Refused, Stop, Unlocked};
use model::{Cell, Description, Model, Support, UsbId, Zone};
use sim::razer::{KEYBOARD, with_collection};

const RED: Color = Color {
    red: 0xff,
    green: 0,
    blue: 0,
};
const SHOWS_RED: Look = Look::One {
    color: RED,
    brightness: 100,
};

struct One {
    models: Models,
    model: Description<Razer>,
    usb: UsbId,
}

fn real() -> Models {
    Models::built_in().expect("good files")
}

fn each(models: &Models) -> Vec<One> {
    let mut all = Vec::new();
    for model in models.descriptions() {
        all.extend(model.usb.iter().map(|&usb| One {
            models: models.clone(),
            model: model.clone(),
            usb,
        }));
    }
    all
}

fn real_and_made_up() -> Vec<One> {
    let all: Vec<One> = [real(), toys()].iter().flat_map(each).collect();
    let gets = |one: &One| one.model.groups.contains(&Group::ColorFrame);
    assert!(all.iter().any(gets) && !all.iter().all(gets));
    all
}

impl One {
    fn gets_colors_on(&self, firmware: &str) -> bool {
        let tried = match self.model.support {
            Support::Listed => false,
            Support::Reported => self.model.firmware.iter().any(|known| known == firmware),
            Support::Tested => true,
        };
        tried && self.model.groups.contains(&Group::ColorFrame)
    }

    fn firmwares(&self) -> Vec<[u8; 2]> {
        let known = self.model.firmware.iter().map(|text| {
            let (first, second) = text.split_once('.').expect("two numbers");
            [first, second].map(|part| part.parse().expect("a number"))
        });
        let known: Vec<[u8; 2]> = known.collect();
        let near = known
            .iter()
            .flat_map(|&[a, b]| [[a, b + 1], [a, b * 10], [a + 1, b]]);
        near.chain(known.clone()).chain([[0, 0], [9, 9]]).collect()
    }

    fn red(&self) -> Vec<Packet> {
        let zones = self.model.zones.iter();
        let frames = zones.map(|zone| paint(self.model.variant.frame, &[(zone, RED)]));
        frames.flatten().collect()
    }

    fn go_code(&self, what: &str) -> Vec<Line> {
        let UsbId { vendor, product } = self.usb;
        printed_for(&format!("{vendor:04x}:{product:04x}"), what)
    }
}

fn text([a, b]: [u8; 2]) -> String {
    format!("{a}.{b}")
}

#[test]
fn every_description_is_a_model_and_stands_there_once() {
    let all = real().descriptions();
    assert!(!all.is_empty());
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
    for description in real().descriptions() {
        let page = root.join(&description.evidence);
        assert!(page.is_file(), "{}", description.id);
    }
}

#[test]
fn a_model_may_be_asked_every_question_of_its_list() {
    for one in real_and_made_up() {
        for (question, packet) in questions(one.model.variant.questions) {
            let checks = one.models.checks(one.usb).unwrap();
            let asked = checks.question(&packet);
            assert!(asked.is_ok(), "{} {question:?}", one.model.id);
        }
    }
}

#[test]
fn a_model_gets_a_color_only_on_the_firmware_in_its_file() {
    for one in real_and_made_up() {
        for firmware in one.firmwares().into_iter().map(text) {
            let checks = one.models.checks(one.usb).unwrap();
            let what = format!("{} {firmware}", one.model.id);
            match checks.unlock(&firmware) {
                Unlocked::ReadWrite(checks) => {
                    assert!(one.gets_colors_on(&firmware), "{what}");
                    for packet in one.red() {
                        assert!(checks.change(&packet).is_ok(), "{what}");
                    }
                }
                Unlocked::ReadOnly(checks) => {
                    assert!(!one.gets_colors_on(&firmware), "{what}");
                    for packet in one.red() {
                        let refused = checks.question(&packet).err();
                        assert_eq!(refused, Some(Refused::ChangesSomething), "{what}");
                    }
                }
            }
        }
    }
}

#[test]
fn a_light_outside_the_parts_of_a_model_gets_no_color() {
    let mut tried = 0;
    for one in real_and_made_up() {
        let frame = one.model.variant.frame;
        let cells = (0..frame.rows())
            .flat_map(|row| (0..frame.columns()).map(move |column| Cell { row, column }));
        let known = |cell: &Cell| one.model.zones.iter().any(|zone| zone.holds(*cell));
        for cell in cells.filter(|cell| !known(cell)) {
            let checks = one.models.checks(one.usb).unwrap();
            let firmware = one.model.firmware.first().map_or("", String::as_str);
            let Unlocked::ReadWrite(checks) = checks.unlock(firmware) else {
                break;
            };
            let zone = Zone {
                id: "part".into(),
                label: "Part".into(),
                rows: (cell.row, cell.row),
                columns: (cell.column, cell.column),
            };
            let packets = paint(frame, &[(&zone, RED)]);
            let refused: Vec<Refused> = packets
                .iter()
                .filter_map(|packet| checks.change(packet).err())
                .collect();
            assert_eq!(refused, [Refused::BeyondTheModel], "{cell:?}");
            tried += 1;
        }
    }
    assert!(tried >= 2 * 23, "{tried}");
}

#[test]
fn a_keyboard_without_strips_gets_no_color_for_a_strip() {
    let checks = toys().checks(KEYBOARD).unwrap();
    let Unlocked::ReadWrite(keyboard) = checks.unlock("1.3") else {
        panic!("still read only");
    };
    let refused = packets(&printed(BLACKWIDOW, "strip"))
        .iter()
        .filter_map(|packet| keyboard.change(packet).err())
        .collect::<Vec<_>>();
    assert_eq!(refused, [Refused::BeyondTheModel; 6]);
}

fn lit(packets: &[Packet]) -> Vec<(u8, usize)> {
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
}

#[test]
fn a_model_that_the_go_code_knows_has_the_same_parts_and_answers() {
    let mut known = 0;
    for one in each(&real()) {
        let lines = one.go_code("color");
        if lines.is_empty() {
            continue;
        }
        let answers = one.model.variant.answer_after_color;
        assert!(lines.iter().all(|line| line.answered == answers));
        assert_eq!(lit(&one.red()), lit(&packets(&lines)), "{}", one.model.id);
        known += 1;
    }
    assert!(known > 0);
}

#[test]
fn a_session_with_any_model_goes_as_its_file_says() {
    for one in real_and_made_up() {
        for firmware in one.firmwares() {
            let device = with_collection(one.usb, &one.model.collections[0], firmware).unwrap();
            let lease = devices(&device).lease(one.usb).unwrap();
            let session = Session::open(&one.models, &lease, &Stop::new(), Arc::new(|_| {}));
            let mut session = session.unwrap();
            assert_eq!(session.information(), Ok(()), "{}", one.model.id);
            let asked = device.sent().len();
            assert_eq!(asked, questions(one.model.variant.questions).len());
            let May::Write(mut session) = session.unlock() else {
                assert!(!one.gets_colors_on(&text(firmware)), "{}", one.model.id);
                continue;
            };
            assert!(one.gets_colors_on(&text(firmware)), "{}", one.model.id);
            let mut expected = Vec::new();
            for zone in &one.model.zones {
                let red = [(zone.id.as_str(), SHOWS_RED)];
                assert_eq!(session.show(&red), Ok(()), "{} {}", one.model.id, zone.id);
                expected.extend(packets_of(&one.model, &red).unwrap());
            }
            assert_eq!(device.sent()[asked..], expected);
        }
    }
}

#[test]
fn a_device_without_a_model_has_no_checks() {
    let known: Vec<UsbId> = each(&real()).iter().map(|one| one.usb).collect();
    let every = [0x1532, 0x046d].into_iter().flat_map(|vendor| {
        let usb = move |product| UsbId { vendor, product };
        (0..=u16::MAX).map(usb)
    });
    for id in every.filter(|id| !known.contains(id)) {
        assert_eq!(checks(id).err(), Some(NoChecks::NoModel), "{id:?}");
    }
}
