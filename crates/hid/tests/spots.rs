// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::indexing_slicing, clippy::unwrap_used)]

mod toy;

use std::time::Duration;

use hid::{
    Checks, Failure, InUse, Lease, NotOpened, Pace, Port, ReadOnly, Refused, Reports, SendError,
    Setting, Spot, Stop, Taken, connection, find, is_there_twice,
};
use model::{Collection, Support};
use sim::{Computer, Pretend};
use toy::{DEVICE, Group, Says, firmware, model, yes};

const PACE: Pace = Pace {
    pause: Duration::ZERO,
    within: Duration::from_millis(50),
};

fn receiver() -> Pretend {
    let reports = Reports {
        usage: (0x0c, 0x01),
        feature: 91,
        ..Reports::default()
    };
    Pretend::new(DEVICE, 3, reports)
}

fn two() -> ([Pretend; 2], Computer) {
    let both = [receiver(), receiver()];
    let computer = Computer::new(&both);
    (both, computer)
}

fn behind(computer: &Computer, at: usize, slot: u8) -> Spot {
    let listed = computer.devices().list(&[DEVICE]).unwrap();
    Spot::behind(&listed[at], slot).unwrap()
}

fn checks(spot: impl Into<Spot>) -> Checks<Says, ReadOnly> {
    let model = model(Support::Reported, &[Group::Look]);
    Checks::new(yes(Group::Look, &[]), model, spot).unwrap()
}

fn open(lease: &Lease, spot: impl Into<Spot>) -> Result<Port<Says, ReadOnly>, NotOpened> {
    lease.open(checks(spot), PACE, &Stop::new())
}

fn collections() -> Vec<Collection> {
    let model = model(Support::Reported, &[Group::Look]);
    model.description().collections.clone()
}

#[test]
fn two_receivers_with_one_number_are_two_spots_and_each_opens_its_own() {
    let (both, computer) = two();
    let devices = computer.devices();
    let spots = [behind(&computer, 0, 1), behind(&computer, 1, 1)];
    assert_ne!(spots[0], spots[1]);
    let leases = spots.clone().map(|spot| devices.lease(spot).unwrap());
    let first = open(&leases[0], spots[0].clone()).unwrap();
    assert_eq!([both[0].open_handles(), both[1].open_handles()], [1, 0]);
    let second = open(&leases[1], spots[1].clone()).unwrap();
    assert_eq!([both[0].open_handles(), both[1].open_handles()], [1, 1]);
    drop((first, second, leases));
    let alike = devices.lease(DEVICE).unwrap();
    assert_eq!(open(&alike, DEVICE).err(), Some(NotOpened::TwoAlike));
}

fn all_spots(computer: &Computer) -> [Spot; 3] {
    [
        Spot::from(DEVICE),
        behind(computer, 0, 1),
        behind(computer, 0, 2),
    ]
}

#[test]
fn one_receiver_has_one_owner_by_whatever_spot_it_is_taken() {
    let one = receiver();
    let computer = Computer::new(std::slice::from_ref(&one));
    let devices = computer.devices();
    let spots = all_spots(&computer);
    for ours in &spots {
        let lease = devices.lease(ours.clone()).unwrap();
        assert_eq!(lease.spot(), ours);
        let _port = open(&lease, ours.clone()).unwrap();
        for other in &spots {
            assert!(devices.is_taken(other.clone()), "{ours:?} {other:?}");
            assert_eq!(devices.lease(other.clone()).err(), Some(Taken));
        }
        assert_eq!(one.open_handles(), 1);
    }
    assert!(!spots.iter().any(|spot| devices.is_taken(spot.clone())));
}

#[test]
fn a_receiver_that_never_closed_stays_taken_by_whatever_spot() {
    let one = receiver();
    let computer = Computer::new(std::slice::from_ref(&one));
    let (devices, spots) = (computer.devices(), all_spots(&computer));
    one.fails_to_close();
    let lease = devices.lease(spots[1].clone()).unwrap();
    drop(open(&lease, spots[1].clone()).unwrap());
    drop(lease);
    for spot in spots {
        assert!(devices.is_taken(spot.clone()), "{spot:?}");
        assert_eq!(devices.lease(spot).err(), Some(Taken));
    }
    assert_eq!(one.open_handles(), 1);
}

#[test]
fn another_receiver_is_free_while_the_number_alone_takes_both() {
    let (_, computer) = two();
    let devices = computer.devices();
    let (one, other) = (behind(&computer, 0, 1), behind(&computer, 1, 1));
    let first = devices.lease(one.clone()).unwrap();
    assert!(!devices.is_taken(other.clone()));
    let second = devices.lease(other.clone()).unwrap();
    drop(first);
    assert!(!devices.is_taken(one.clone()));
    assert_eq!(devices.lease(DEVICE).err(), Some(Taken));
    drop(second);
    let _both = devices.lease(DEVICE).unwrap();
    assert!(devices.is_taken(one) && devices.is_taken(other));
}
#[test]
fn a_receiver_whose_body_nobody_can_tell_has_no_spot() {
    let (_, computer) = two();
    let mut listed = computer.devices().list(&[DEVICE]).unwrap();
    assert!(Spot::behind(&listed[0], 1).is_some());
    listed[0].body = None;
    assert_eq!(Spot::behind(&listed[0], 1), None);
    let known = Spot::behind(&listed[1], 1).unwrap();
    let found = find(&listed[..1], known, &collections(), None);
    assert_eq!(found, Err(NotOpened::NotConnected));
}

#[test]
fn a_lease_takes_no_checks_of_another_spot() {
    let (both, computer) = two();
    let spots = [
        Spot::from(DEVICE),
        behind(&computer, 0, 1),
        behind(&computer, 0, 2),
        behind(&computer, 1, 1),
    ];
    for ours in &spots {
        let lease = computer.devices().lease(ours.clone()).unwrap();
        for other in spots.iter().filter(|other| *other != ours) {
            let refused = open(&lease, other.clone()).err();
            assert_eq!(refused, Some(NotOpened::AnotherDevice));
        }
    }
    assert_eq!(both[0].open_handles() + both[1].open_handles(), 0);
}

#[test]
fn a_receiver_that_is_gone_is_not_replaced_by_another_with_its_number() {
    let (both, computer) = two();
    let spot = behind(&computer, 0, 1);
    let devices = computer.devices();
    let before = devices.list(&[DEVICE]).unwrap();
    let ours = connection(&before, spot.clone(), &collections()).unwrap();
    assert!(!is_there_twice(&before, spot.clone()));
    assert!(is_there_twice(&before, DEVICE));
    both[0].unplug();
    let after = devices.list(&[DEVICE]).unwrap();
    assert_eq!(after.len(), 1);
    assert!(!ours.is_in(&after));
    assert_eq!(connection(&after, spot.clone(), &collections()), None);
    assert!(connection(&after, DEVICE, &collections()).is_some());
    let lease = devices.lease(spot.clone()).unwrap();
    assert_eq!(open(&lease, spot).err(), Some(NotOpened::NotConnected));
    assert_eq!(both[1].open_handles(), 0);
}

#[test]
fn the_lamps_of_another_receiver_do_not_count() {
    let (both, computer) = two();
    both[1].has_lamps();
    let devices = computer.devices();
    let lamps = |spot: Spot| devices.lighting(spot).unwrap().len();
    assert_eq!(lamps(behind(&computer, 0, 1)), 0);
    let listed = devices.list(&[DEVICE]).unwrap();
    assert_eq!(lamps(Spot::behind(&listed[1], 1).unwrap()), 1);
    assert_eq!(lamps(DEVICE.into()), 1);
}

#[test]
fn a_collection_that_may_be_of_the_receiver_keeps_it_closed() {
    let one = receiver();
    one.has_lamps();
    let computer = Computer::new(std::slice::from_ref(&one));
    let devices = computer.devices();
    let spot = behind(&computer, 0, 1);
    let lease = devices.lease(spot.clone()).unwrap();
    computer.sets_lighting(Some(DEVICE), Setting::On);
    let in_use = NotOpened::InUse(InUse::WindowsLighting);
    assert_eq!(open(&lease, spot.clone()).err(), Some(in_use));
    one.hides_the_body_of_its_lamps();
    assert_eq!(open(&lease, spot.clone()).err(), Some(NotOpened::TwoAlike));
    assert_eq!(devices.lighting(spot.clone()), Err(Failure::Unreadable));
    let listed = devices.list(&[DEVICE]).unwrap();
    assert!(is_there_twice(&listed, spot));
    assert_eq!(one.open_handles(), 0);
}

#[test]
fn a_maker_without_slots_has_nothing_open_behind_a_receiver() {
    let (both, computer) = two();
    let spot = behind(&computer, 0, 1);
    let lease = computer.devices().lease(spot.clone()).unwrap();
    let mut port = open(&lease, spot).unwrap();
    let closed = SendError::Refused(Refused::NotOpenForTheMaker);
    assert_eq!(port.ask(&firmware()), Err(closed));
    assert_eq!(both[0].steps(), 0);
}

#[test]
fn a_spot_prints_no_name_of_a_device() {
    let (_, computer) = two();
    let spot = behind(&computer, 0, 1);
    assert!(format!("{spot:?}").contains("<device>"));
}
