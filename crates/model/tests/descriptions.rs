// SPDX-License-Identifier: GPL-2.0-or-later

mod toy;

use model::{Description, Mistake, Model, Support, UsbId};
use toy::{Group, Toy, reported, zone};

fn mistake(change: impl FnOnce(&mut Description<Toy>)) -> Option<Mistake> {
    let mut description = reported();
    change(&mut description);
    Model::new(description).err()
}

#[test]
fn a_description_without_mistakes_is_a_model() {
    assert_eq!(mistake(|_| ()), None);
    assert_eq!(mistake(|d| d.support = Support::Tested), None);
}

#[test]
fn an_id_is_lower_case_letters_digits_and_hyphens() {
    for id in ["", "Toy", "toy 1", "toy/1", "..", "toy_1", "-toy", "toy-"] {
        assert_eq!(mistake(|d| d.id = id.into()), Some(Mistake::Id), "{id}");
        assert_eq!(
            mistake(|d| d.zones[0].id = id.into()),
            Some(Mistake::ZoneId),
            "{id}"
        );
    }
}

#[test]
fn the_id_of_a_device_has_a_hyphen_and_the_one_of_a_zone_needs_none() {
    assert_eq!(mistake(|d| d.id = "toy1".into()), Some(Mistake::NoHyphen));
    assert_eq!(mistake(|d| d.id = "t-1".into()), None);
    assert!(reported().zones.iter().all(|zone| !zone.id.contains('-')));
}

#[test]
fn no_text_has_more_than_64_characters() {
    type Put = fn(&mut Description<Toy>, String);
    let texts: [(&str, Put); 4] = [
        ("id", |d, text| d.id = text),
        ("maker", |d, text| d.maker = text),
        ("name", |d, text| d.name = text),
        ("label", |d, text| d.zones[1].label = text),
    ];
    for (key, put) in texts {
        let long = |length: usize| format!("a-{}", "b".repeat(length - 2));
        assert_eq!(mistake(|d| put(d, long(64))), None, "{key}");
        let wrong = mistake(|d| put(d, long(65)));
        assert_eq!(wrong, Some(Mistake::TooLong), "{key}");
    }
    let zone = |length| mistake(|d| d.zones[1].id = "b".repeat(length));
    assert_eq!(zone(64), Some(Mistake::UnknownZone));
    assert_eq!(zone(65), Some(Mistake::TooLong));
}

#[test]
fn a_letter_of_several_bytes_is_one_character() {
    assert_eq!(mistake(|d| d.name = "\u{e9}".repeat(64)), None);
    let wrong = mistake(|d| d.name = "\u{e9}".repeat(65));
    assert_eq!(wrong, Some(Mistake::TooLong));
}

#[test]
fn no_text_has_a_control_character() {
    let text = |sign: char| mistake(|d| d.name = format!("One{sign}"));
    for sign in ('\0'..='\u{1f}').chain('\u{7f}'..='\u{9f}') {
        assert_eq!(text(sign), Some(Mistake::NotText), "{sign:?}");
    }
    for sign in [' ', '\u{a0}', '\u{e9}', '\u{2122}'] {
        assert_eq!(text(sign), None, "{sign:?}");
    }
}

#[test]
fn a_device_has_at_most_32_zones() {
    let zones = |count| mistake(|d| d.zones = vec![d.zones[0].clone(); count]);
    assert_eq!(zones(32), Some(Mistake::SameZoneTwice));
    assert_eq!(zones(33), Some(Mistake::TooManyZones));
}

#[test]
fn names_are_needed() {
    assert_eq!(mistake(|d| d.maker.clear()), Some(Mistake::Name));
    assert_eq!(mistake(|d| d.name = " ".into()), Some(Mistake::Name));
    assert_eq!(mistake(|d| d.zones[1].label.clear()), Some(Mistake::Name));
}

#[test]
fn the_usb_ids_are_there_once_and_of_the_familys_maker() {
    let other = UsbId {
        vendor: 0x4321,
        product: 1,
    };
    assert_eq!(mistake(|d| d.usb.clear()), Some(Mistake::NoUsbId));
    assert_eq!(
        mistake(|d| d.usb.push(other)),
        Some(Mistake::UsbIdOfAnotherMaker)
    );
    assert_eq!(
        mistake(|d| d.usb.push(d.usb[0])),
        Some(Mistake::SameUsbIdTwice)
    );
}

#[test]
fn a_collection_with_a_usage_is_needed() {
    assert_eq!(
        mistake(|d| d.collections.clear()),
        Some(Mistake::NoCollection)
    );
    assert_eq!(
        mistake(|d| d.collections[0].usages.clear()),
        Some(Mistake::NoCollection)
    );
}

#[test]
fn groups_are_there_once() {
    assert_eq!(mistake(|d| d.groups.clear()), Some(Mistake::NoGroup));
    assert_eq!(
        mistake(|d| d.groups.push(Group::Look)),
        Some(Mistake::SameGroupTwice)
    );
}

#[test]
fn a_listed_model_that_asks_for_changes_is_refused() {
    let listed = |groups: Vec<Group>| {
        mistake(|d| {
            d.support = Support::Listed;
            d.groups = groups;
        })
    };
    assert_eq!(
        listed(vec![Group::Look, Group::Paint]),
        Some(Mistake::ChangesWithoutATest)
    );
    assert_eq!(listed(vec![Group::Look]), None);
}

#[test]
fn a_model_that_was_tried_names_its_firmware_and_evidence() {
    for support in [Support::Reported, Support::Tested] {
        let tried = |change: fn(&mut Description<Toy>)| {
            mistake(|d| {
                d.support = support;
                change(d);
            })
        };
        assert_eq!(tried(|d| d.firmware.clear()), Some(Mistake::NoFirmware));
        assert_eq!(tried(|d| d.firmware[0].clear()), Some(Mistake::NoFirmware));
        assert_eq!(tried(|d| d.evidence.clear()), Some(Mistake::NoEvidence));
    }
}

#[test]
fn a_listed_model_needs_no_firmware() {
    let mistake = mistake(|d| {
        d.support = Support::Listed;
        d.groups = vec![Group::Look];
        d.firmware.clear();
        d.evidence.clear();
    });
    assert_eq!(mistake, None);
}

#[test]
fn zones_lie_apart_and_inside_the_device() {
    assert_eq!(
        mistake(|d| d.zones[1].id = "logo".into()),
        Some(Mistake::SameZoneTwice)
    );
    assert_eq!(
        mistake(|d| d.zones[1].id = "wing".into()),
        Some(Mistake::UnknownZone)
    );
    for outside in [
        zone("strip", (0, 2), (2, 9)),
        zone("strip", (0, 1), (2, 10)),
        zone("strip", (1, 0), (2, 9)),
        zone("strip", (0, 1), (9, 2)),
    ] {
        assert_eq!(
            mistake(|d| d.zones[1] = outside.clone()),
            Some(Mistake::ZoneOutsideTheDevice),
            "{outside:?}"
        );
    }
    assert_eq!(
        mistake(|d| d.zones[0].columns = (0, 2)),
        Some(Mistake::ZonesOverlap)
    );
    assert_eq!(
        mistake(|d| d.zones[1].columns = (1, 9)),
        Some(Mistake::ZoneOfTheFamily)
    );
}

#[test]
fn a_software_is_one_that_the_family_knows() {
    for (word, wrong) in [
        ("toy-center", None),
        ("toy-hub", None),
        ("razer-synapse", Some(Mistake::UnknownSoftware)),
        ("", Some(Mistake::UnknownSoftware)),
    ] {
        assert_eq!(mistake(|d| d.software = word.into()), wrong, "{word}");
    }
}
