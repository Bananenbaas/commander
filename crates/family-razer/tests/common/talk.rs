// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Mutex};

use family_razer::packet::Color;
use family_razer::{Exchange, Look, May, News, Session};
use hid::{Devices, ReadOnly, ReadWrite, Stop};
use model::UsbId;
use sim::{Computer, Pretend};

use super::toys;

pub const RED: Look = Look::One {
    color: Color {
        red: 255,
        green: 0,
        blue: 0,
    },
    brightness: 100,
};

pub type Told = Arc<Mutex<Vec<News>>>;

pub fn is_sent(news: &News) -> bool {
    matches!(news, News::Exchange(_))
}

pub fn exchanges(told: &Told) -> Vec<Exchange> {
    let told = told.lock().expect("a list");
    let one = |news: &News| match news {
        News::MayChange => None,
        News::Exchange(exchange) => Some(exchange.clone()),
    };
    told.iter().filter_map(one).collect()
}

pub fn devices(pretend: &Pretend) -> Devices {
    Computer::with(std::slice::from_ref(pretend))
}

pub fn open_with(pretend: &Pretend, usb: UsbId, stop: &Stop) -> (Session<ReadOnly>, Told) {
    open_on(&devices(pretend), usb, stop)
}

pub fn open_on(devices: &Devices, usb: UsbId, stop: &Stop) -> (Session<ReadOnly>, Told) {
    let told = Told::default();
    let into = told.clone();
    let tell = Arc::new(move |news| into.lock().expect("a list").push(news));
    let lease = devices.lease(usb).expect("free");
    let session = Session::open(&toys(), &lease, stop, tell).expect("open");
    (session, told)
}

pub fn open(pretend: &Pretend, usb: UsbId) -> Session<ReadOnly> {
    open_with(pretend, usb, &Stop::new()).0
}

pub fn writing(pretend: &Pretend, usb: UsbId, stop: &Stop) -> (Session<ReadWrite>, Told) {
    let (mut session, told) = open_with(pretend, usb, stop);
    session.firmware().expect("a firmware");
    match session.unlock() {
        May::Write(session) => (session, told),
        May::Read(_) => panic!("still read only"),
    }
}
