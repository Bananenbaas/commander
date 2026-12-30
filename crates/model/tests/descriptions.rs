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
        mistake(|d| d.zones[1].columns = (1, 9)),
        Some(Mistake::ZonesOverlap)
    );
}
