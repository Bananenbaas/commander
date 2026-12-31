// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;

use hid::{ReadOnly, Stop};
use model::{NotTried, UsbId};
use sim::Pretend;
use sim::razer::{KEYBOARD, MOUSE, READ_ONLY_MOUSE, keyboard, listed_toys, mouse, read_only_mouse};

use crate::common::{self, BASILISK, BLACKWIDOW, packets, printed, talk};
use crate::{Group, Look, May, Models, Session, Trouble, Wrong};

fn open(pretend: &Pretend, usb: UsbId) -> Session<ReadOnly> {
    let lease = talk::devices(pretend).lease(usb).unwrap();
    let files = listed_toys();
    let files: Vec<(&str, &str)> = files.iter().map(|(name, text)| (*name, &**text)).collect();
    let listed = Models::made_up(&files).unwrap();
    Session::open(&listed, &lease, &Stop::new(), Arc::new(|_| {})).unwrap()
}

fn one(name: &str) -> Look {
    Look::One {
        color: common::color(name),
        brightness: 100,
    }
}

#[test]
fn a_listed_model_never_unlocks_by_itself() {
    for (pretend, usb) in [(mouse([1, 2]), MOUSE), (keyboard([1, 3]), KEYBOARD)] {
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
    let mouse = mouse([1, 2]);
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
        let mouse = mouse([1, 2]);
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
    let mouse = mouse([1, 2]);
    let refused = open(&mouse, MOUSE).try_out(Group::ColorFrame).err();
    assert_eq!(refused, Some(crate::NoTry::NoFirmware));
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn a_group_that_only_reads_is_not_tried_out() {
    let mut session = open(&mouse([1, 2]), MOUSE);
    session.firmware().unwrap();
    let refused = session.try_out(Group::Information).err();
    assert_eq!(refused, Some(crate::NoTry::Model(NotTried::OnlyReads)));
}

#[test]
fn a_model_with_a_report_is_not_tried_out() {
    for (pretend, usb) in [
        (read_only_mouse(), READ_ONLY_MOUSE),
        (mouse([1, 3]), MOUSE),
        (keyboard([1, 5]), KEYBOARD),
    ] {
        let mut session = talk::open(&pretend, usb);
        session.firmware().unwrap();
        let refused = session.try_out(Group::ColorFrame).err();
        assert_eq!(refused, Some(crate::NoTry::Model(NotTried::NotListed)));
    }
}
