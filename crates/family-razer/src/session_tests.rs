// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;

use hid::{Checks, Devices, ReadOnly, Stop};
use model::{Model, NotTried, Support, UsbId};
use sim::razer::{KEYBOARD, MOUSE, keyboard, mouse};
use sim::{Computer, Pretend};

use crate::common::{self, BASILISK, BLACKWIDOW, packets, printed};
use crate::{Group, Look, May, Razer, RazerGate, Session, Trouble, Wrong, descriptions};

fn listed(usb: UsbId) -> Checks<RazerGate, ReadOnly> {
    let all: Vec<_> = descriptions().unwrap();
    let mut description = all.into_iter().find(|d| d.usb == [usb]).unwrap();
    description.support = Support::Listed;
    description.groups = vec![Group::Information];
    description.firmware = Vec::new();
    let gate = RazerGate::new(description.variant);
    Checks::new(gate, Model::<Razer>::new(description).unwrap(), usb).unwrap()
}

fn devices(pretend: &Pretend) -> Devices {
    Computer::with(std::slice::from_ref(pretend))
}

fn open(pretend: &Pretend, usb: UsbId) -> Session<ReadOnly> {
    let lease = devices(pretend).lease(usb).unwrap();
    Session::with(listed(usb), &lease, &Stop::new(), Arc::new(|_| {})).unwrap()
}

fn one(name: &str) -> Look {
    Look::One {
        color: common::color(name),
        brightness: 100,
    }
}

#[test]
fn a_listed_model_never_unlocks_by_itself() {
    for (pretend, usb) in [(mouse(), MOUSE), (keyboard([1, 3]), KEYBOARD)] {
        let mut session = open(&pretend, usb);
        session.information().unwrap();
        assert!(matches!(session.unlock(), May::Read(_)));
    }
}

#[test]
fn a_listed_keyboard_that_is_tried_out_gets_the_colors_of_the_go_code() {
    let keyboard = keyboard([9, 9]);
    let mut session = open(&keyboard, KEYBOARD);
    session.firmware().unwrap();
    let mut session = session.try_out(Group::ColorFrame).unwrap();
    for look in [one("red"), one("green"), one("blue"), Look::Off] {
        session.show(&[("keys", look)]).unwrap();
    }
    let colors = packets(&printed(BLACKWIDOW, "color"));
    assert_eq!(keyboard.sent()[1..], colors);
}

#[test]
fn a_listed_mouse_that_is_tried_out_is_heard_after_each_color() {
    let mouse = mouse();
    let mut session = open(&mouse, MOUSE);
    session.firmware().unwrap();
    let mut session = session.try_out(Group::ColorFrame).unwrap();
    for part in ["logo", "wheel", "strip"] {
        for look in [one("red"), one("green"), one("blue"), Look::Off] {
            session.show(&[(part, look)]).unwrap();
        }
    }
    let colors = packets(&printed(BASILISK, "color"));
    assert_eq!(mouse.sent()[1..], colors);
    assert_eq!(mouse.steps(), 2 * (1 + colors.len()));
}

#[test]
fn a_color_that_the_mouse_refuses_ends_the_session() {
    for (status, shown) in [
        (1, Ok(())),
        (3, Err(Trouble::Answer(Wrong::Failed))),
        (0, Err(Trouble::Answer(Wrong::Status(0)))),
    ] {
        let mouse = mouse();
        let mut session = open(&mouse, MOUSE);
        session.firmware().unwrap();
        let mut session = session.try_out(Group::ColorFrame).unwrap();
        mouse.answers(move |question| sim::razer::answer(question, status, &[]));
        assert_eq!(session.show(&[("logo", one("red"))]), shown);
        let sent = mouse.sent().len();
        assert_eq!(sent, if shown.is_ok() { 3 } else { 2 });
        assert_eq!(session.show(&[("logo", one("red"))]), shown);
    }
}

#[test]
fn a_try_out_needs_a_device_that_said_who_it_is() {
    let mouse = mouse();
    let refused = open(&mouse, MOUSE).try_out(Group::ColorFrame).err();
    assert_eq!(refused, Some(crate::NoTry::NoFirmware));
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn a_group_that_only_reads_is_not_tried_out() {
    let mut session = open(&mouse(), MOUSE);
    session.firmware().unwrap();
    let refused = session.try_out(Group::Information).err();
    assert_eq!(refused, Some(crate::NoTry::Model(NotTried::OnlyReads)));
}

#[test]
fn a_real_model_with_a_report_is_not_tried_out() {
    for (pretend, usb) in [(mouse(), MOUSE), (keyboard([1, 5]), KEYBOARD)] {
        let lease = devices(&pretend).lease(usb).unwrap();
        let session = Session::open(&lease, &Stop::new(), Arc::new(|_| {}));
        let mut session = session.unwrap();
        session.firmware().unwrap();
        let refused = session.try_out(Group::ColorFrame).err();
        assert_eq!(refused, Some(crate::NoTry::Model(NotTried::NotListed)));
    }
}
