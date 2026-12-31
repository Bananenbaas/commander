// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use std::sync::Arc;
use std::sync::mpsc::{Receiver, channel};
use std::thread;
use std::time::{Duration, Instant};

use hid::{
    Checks, Devices, Failure, Lease, NotAlone, NotOpened, Pace, Port, ReadOnly, Reports, SendError,
    Stop, Taken,
};
use model::{Model, Support, UsbId};
use sim::{Computer, Fault, Pretend};
use toy::{DEVICE, Group, Says, answered, firmware, model, reading, yes};

const LONG: Duration = Duration::from_secs(20);
const PACE: Pace = Pace {
    pause: Duration::ZERO,
    within: Duration::from_millis(50),
};

fn mouse() -> Pretend {
    let reports = Reports {
        usage: (0x0c, 0x01),
        feature: 91,
        ..Reports::default()
    };
    let mouse = Pretend::new(DEVICE, 3, reports);
    mouse.answers(answered);
    mouse
}

fn open(lease: &Lease) -> Port<Says, ReadOnly> {
    let checks = reading(yes(Group::Look, &[]));
    lease.open(checks, PACE, &Stop::new()).unwrap()
}

fn second(lease: &Lease) -> Option<NotOpened> {
    let checks = reading(yes(Group::Look, &[]));
    lease.open(checks, PACE, &Stop::new()).err()
}

fn is_taken(devices: &Devices) -> bool {
    devices.lease(DEVICE).err() == Some(Taken)
}

fn comes_back(devices: &Devices) {
    let start = Instant::now();
    while is_taken(devices) {
        assert!(start.elapsed() < LONG, "still taken");
        thread::yield_now();
    }
}

fn in_the_background<T: Send + 'static>(work: impl FnOnce() -> T + Send + 'static) -> Receiver<T> {
    let (tell, told) = channel();
    thread::spawn(move || tell.send(work()));
    told
}

fn still_works<T>(told: &Receiver<T>) -> bool {
    told.recv_timeout(Duration::from_millis(200)).is_err()
}

#[test]
fn a_model_whose_software_has_no_program_opens_nothing() {
    let mouse = mouse();
    let computer = Computer::new(std::slice::from_ref(&mouse));
    let lease = computer.devices().lease(DEVICE).unwrap();
    let mut description = model(Support::Reported, &[Group::Look])
        .description()
        .clone();
    description.software = "nobodys".into();
    let gate = yes(Group::Look, &[]);
    let checks = Checks::new(gate, Model::new(description).unwrap(), DEVICE).unwrap();
    let refused = lease.open(checks, PACE, &Stop::new()).err();
    assert_eq!(refused, Some(NotOpened::UnknownSoftware));
    assert_eq!((computer.lists(), mouse.open_handles()), (0, 0));
    assert!(second(&lease).is_none());
}

#[test]
fn a_device_has_one_owner() {
    let devices = Computer::with(&[mouse()]);
    let lease = devices.lease(DEVICE).unwrap();
    assert!(is_taken(&devices));
    assert!(is_taken(&devices.clone()));
    drop(lease);
    assert!(!is_taken(&devices));
}

#[test]
fn another_device_is_free() {
    let devices = Computer::with(&[mouse()]);
    let _lease = devices.lease(DEVICE).unwrap();
    let other = UsbId {
        product: 2,
        ..DEVICE
    };
    assert_eq!(
        devices.lease(other).map(|lease| lease.spot().usb()),
        Ok(other)
    );
}

#[test]
fn the_device_stays_taken_until_its_port_is_closed() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let port = open(&lease);
    drop(lease);
    assert!(is_taken(&devices));
    drop(port);
    assert_eq!((is_taken(&devices), mouse.open_handles()), (false, 0));
}

#[test]
fn a_lease_has_one_port_at_a_time() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let port = open(&lease);
    assert_eq!(second(&lease), Some(NotOpened::AlreadyOpen));
    assert_eq!(mouse.open_handles(), 1);
    drop(port);
    assert_eq!(second(&lease), None);
}

#[test]
fn a_question_that_still_runs_keeps_a_second_port_away() {
    let mouse = mouse();
    mouse.fault_at(1, Fault::CancelNeverEnds);
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let mut port = open(&lease);
    let told = in_the_background(move || port.ask(&firmware()).map(|_| ()));
    assert!(still_works(&told));
    assert_eq!(second(&lease), Some(NotOpened::AlreadyOpen));
    assert_eq!(mouse.sent().len(), 1);
    mouse.let_go();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
}

#[test]
fn a_lease_opens_nothing_during_a_slow_close() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = Arc::new(devices.lease(DEVICE).unwrap());
    let port = open(&lease);
    mouse.slow_to_close();
    let told = in_the_background(move || drop(port));
    assert!(still_works(&told));
    let same = lease.clone();
    let refused = in_the_background(move || second(&same)).recv_timeout(LONG);
    assert_eq!(refused, Ok(Some(NotOpened::AlreadyOpen)));
    mouse.let_go();
    told.recv_timeout(LONG).unwrap();
    assert_eq!(second(&lease), None);
}

#[test]
fn a_lease_opens_nothing_after_a_failed_close() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let port = open(&lease);
    mouse.fails_to_close();
    drop(port);
    for _ in 0..3 {
        assert_eq!(second(&lease), Some(NotOpened::AlreadyOpen));
    }
    drop(lease);
    assert!(is_taken(&devices));
}

#[test]
fn an_open_that_failed_leaves_the_lease_free() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    mouse.busy_to_open(true);
    let busy = NotOpened::Failed(Failure::Busy);
    assert_eq!(second(&lease), Some(busy));
    mouse.busy_to_open(false);
    assert_eq!(second(&lease), None);
}

#[test]
fn a_second_open_during_a_slow_close_is_refused() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let port = open(&devices.lease(DEVICE).unwrap());
    mouse.slow_to_close();
    let told = in_the_background(move || drop(port));
    assert!(still_works(&told));
    assert_eq!((is_taken(&devices), mouse.open_handles()), (true, 1));
    mouse.let_go();
    told.recv_timeout(LONG).unwrap();
    assert_eq!((is_taken(&devices), mouse.open_handles()), (false, 0));
}

#[test]
fn a_handle_that_does_not_close_keeps_the_device() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let port = open(&devices.lease(DEVICE).unwrap());
    mouse.fails_to_close();
    drop(port);
    assert!(is_taken(&devices));
}

#[test]
fn a_question_that_never_ends_keeps_the_device() {
    let mouse = mouse();
    mouse.fault_at(1, Fault::CancelNeverEnds);
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let mut port = open(&devices.lease(DEVICE).unwrap());
    let told = in_the_background(move || port.ask(&firmware()).map(|_| ()));
    assert!(still_works(&told));
    assert!(is_taken(&devices));
    mouse.let_go();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
    comes_back(&devices);
}

#[test]
fn a_device_thread_that_panics_gives_the_device_back() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let port = open(&devices.lease(DEVICE).unwrap());
    let thread = thread::spawn(move || {
        let _port = port;
        panic!("meant to happen");
    });
    assert!(thread.join().is_err());
    assert_eq!((is_taken(&devices), mouse.open_handles()), (false, 0));
}

#[test]
fn a_lease_opens_only_its_own_device() {
    let devices = Computer::with(&[mouse()]);
    let other = UsbId {
        product: 2,
        ..DEVICE
    };
    let lease = devices.lease(other).unwrap();
    let checks = reading(yes(Group::Look, &[]));
    let refused = lease.open(checks, PACE, &Stop::new()).err();
    assert_eq!(refused, Some(NotOpened::AnotherDevice));
}

#[test]
fn a_device_that_could_not_be_opened_is_free_again() {
    let mouse = mouse();
    mouse.busy_to_open(true);
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let checks = reading(yes(Group::Look, &[]));
    assert!(lease.open(checks, PACE, &Stop::new()).is_err());
    drop(lease);
    assert!(!is_taken(&devices));
}

#[test]
fn a_port_that_was_unplugged_can_be_opened_again() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let mut port = open(&lease);
    mouse.unplug();
    assert!(matches!(port.ask(&firmware()), Err(SendError::Failed(_))));
    drop(port);
    mouse.plug_in();
    assert!(open(&lease).ask(&firmware()).is_ok());
}

#[test]
fn a_device_that_changed_since_the_list_is_not_opened() {
    let other = |change: fn(&mut UsbId, &mut Reports)| {
        let (mut usb, mut reports) = (DEVICE, mouse().reports());
        change(&mut usb, &mut reports);
        Some((usb, reports))
    };
    for (opened, why) in [
        (other(|usb, _| usb.product = 2), NotOpened::AnotherDevice),
        (
            other(|usb, _| usb.vendor = 0x046d),
            NotOpened::AnotherDevice,
        ),
        (other(|_, r| r.feature = 90), NotOpened::OtherShape),
        (other(|_, r| r.usage = (0x01, 0x06)), NotOpened::OtherShape),
        (
            other(|_, r| r.feature_numbers = vec![7]),
            NotOpened::OtherShape,
        ),
        (None, NotOpened::CannotBeRead),
    ] {
        let mouse = mouse();
        mouse.opens_as(opened);
        let devices = Computer::with(std::slice::from_ref(&mouse));
        let lease = devices.lease(DEVICE).unwrap();
        assert_eq!(second(&lease), Some(why));
        assert_eq!((mouse.open_handles(), mouse.steps()), (0, 0));
    }
}

#[test]
fn a_changed_device_that_does_not_close_keeps_the_lease() {
    let mouse = mouse();
    mouse.opens_as(None);
    mouse.fails_to_close();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    assert_eq!(second(&lease), Some(NotOpened::CannotBeRead));
    assert_eq!(second(&lease), Some(NotOpened::AlreadyOpen));
}

#[test]
fn two_programs_never_have_the_devices_at_once() {
    let computer = Computer::new(&[mouse()]);
    let first = computer.start_a_program("name").unwrap();
    let port = open(&first.lease(DEVICE).unwrap());
    let second = || computer.start_a_program("name").err();
    assert_eq!(second(), Some(NotAlone::OtherCopy));
    drop(first);
    assert_eq!(second(), Some(NotAlone::OtherCopy));
    drop(port);
    assert_eq!(second(), None);
}

#[test]
fn a_list_an_opening_and_a_look_at_the_lamps_ask_only_for_the_wanted_numbers() {
    let other = UsbId {
        product: 2,
        ..DEVICE
    };
    let computer = Computer::new(&[mouse(), Pretend::new(other, 3, Reports::default())]);
    let devices = computer.devices();
    let usbs = |wanted: &[UsbId]| {
        let listed = devices.list(wanted).unwrap();
        listed.iter().map(|one| one.usb).collect::<Vec<_>>()
    };
    assert_eq!(usbs(&[]), []);
    assert_eq!(usbs(&[DEVICE]), [DEVICE]);
    assert_eq!(usbs(&[other, DEVICE]), [DEVICE, other]);
    drop(open(&devices.lease(DEVICE).unwrap()));
    assert_eq!(devices.lighting(DEVICE), Ok(Vec::new()));
    let wanted = [
        vec![],
        vec![DEVICE],
        vec![other, DEVICE],
        vec![DEVICE],
        vec![DEVICE],
    ];
    assert_eq!(computer.wanted(), wanted);
}

#[test]
fn a_lease_for_one_connection_never_opens_another_device() {
    let (ours, other) = (mouse(), mouse());
    other.unplug();
    let devices = Computer::with(&[ours.clone(), other.clone()]);
    let list = devices.list(&[DEVICE]).unwrap();
    let connection = hid::connection(&list, DEVICE, &[]).unwrap();
    let lease = devices.lease(DEVICE).unwrap().only(connection);
    drop(open(&lease));
    ours.unplug();
    other.plug_in();
    assert_eq!(second(&lease), Some(NotOpened::NotConnected));
    ours.plug_in();
    assert_eq!(second(&lease), Some(NotOpened::TwoAlike));
    other.unplug();
    drop(open(&lease));
    assert_eq!((other.open_handles(), other.steps()), (0, 0));
}
