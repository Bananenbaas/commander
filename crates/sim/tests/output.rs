// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

use std::time::{Duration, Instant};

use hid::border::{Course, Line};
use hid::{Kind, Pace, Packet, Reports, SendError, Stop};
use model::UsbId;
use sim::{Computer, Pretend};

const LONG: Duration = Duration::from_secs(5);
const SHORT: Duration = Duration::from_millis(60);
const HUB: UsbId = UsbId {
    vendor: 0x1234,
    product: 2,
};

fn hub() -> Pretend {
    let reports = Reports {
        input: 3,
        output: 2,
        ..Reports::default()
    };
    Pretend::new(HUB, 0, reports)
}

fn line(hub: &Pretend, within: Duration) -> Line {
    let pace = Pace {
        pause: Duration::ZERO,
        within,
    };
    Line::new(hub.handle().unwrap(), hub.reports(), pace, &Stop::new())
}

fn question(number: u8) -> Packet {
    Packet::new(Kind::Output, vec![number, 1])
}

#[test]
fn each_reply_to_an_output_report_comes_in_as_a_report_of_its_own() {
    let hub = hub();
    hub.replies(|asked| vec![vec![9, 9, 9], vec![asked[0] + 1, asked[1], 7]]);
    let mut line = line(&hub, LONG);
    for number in [1, 5] {
        let first = line.ask(&question(number), Course::MayStop);
        assert_eq!(first, Ok(vec![9, 9, 9]));
        let next = line.hear_again(&question(number), Course::MayStop);
        assert_eq!(next, Ok(vec![number + 1, 1, 7]));
    }
    assert_eq!(hub.sent(), [question(1), question(5)]);
}

#[test]
fn an_output_report_without_a_reply_is_only_sent() {
    let hub = hub();
    hub.replies(|_| Vec::new());
    let answer = line(&hub, SHORT).ask(&question(1), Course::MayStop);
    assert_eq!(answer, Err(SendError::NoAnswer));
    assert_eq!(hub.sent(), [question(1)]);
}

#[test]
fn a_reply_can_take_its_time() {
    let hub = hub();
    hub.replies_over_time(|_| vec![(SHORT, vec![2, 1, 0])]);
    let start = Instant::now();
    let answer = line(&hub, LONG).ask(&question(1), Course::MayStop);
    assert_eq!(answer, Ok(vec![2, 1, 0]));
    let took = start.elapsed();
    assert!(took >= SHORT && took < LONG, "{took:?}");
    hub.replies_over_time(|_| vec![(LONG, vec![2, 1, 0])]);
    let answer = line(&hub, SHORT).ask(&question(1), Course::MayStop);
    assert_eq!(answer, Err(SendError::NoAnswer));
}

#[test]
fn each_reply_comes_at_a_time_of_its_own_and_the_first_one_is_read_first() {
    let hub = hub();
    hub.replies_over_time(|_| vec![(2 * SHORT, vec![2, 1, 0]), (SHORT, vec![9, 9, 9])]);
    let mut line = line(&hub, LONG);
    let start = Instant::now();
    let first = line.ask(&question(1), Course::MayStop);
    assert_eq!(first, Ok(vec![9, 9, 9]));
    let took = start.elapsed();
    assert!(took >= SHORT, "{took:?}");
    let next = line.hear_again(&question(1), Course::MayStop);
    assert_eq!(next, Ok(vec![2, 1, 0]));
    let took = start.elapsed();
    assert!(took >= 2 * SHORT && took < LONG, "{took:?}");
}

#[test]
fn a_device_can_have_no_interface() {
    let hub = hub();
    let interface = |hub: &Pretend| {
        let devices = Computer::with(std::slice::from_ref(hub));
        devices.list(&[HUB]).unwrap()[0].interface
    };
    assert_eq!(interface(&hub), Some(0));
    hub.has_no_interface();
    assert_eq!(interface(&hub), None);
}
