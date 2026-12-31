// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod common;

use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use common::{LARGE, RED, SMALL, open, printed, toys, writing};
use family::{Brand, Heard, May, Session, Trouble};
use family_nzxt::{Nzxt, Wrong};
use hid::{Packet, SendError, Stop};
use sim::nzxt::{
    self, CHIP_NUMBER, FAN, NOTHING, among_fan_reports, controller, fan_report, has_now, large,
    reply, small,
};
use sim::{Computer, Pretend};

const EVERY: [(&str, family::Look); 3] =
    [("channel-1", RED), ("channel-2", RED), ("channel-3", RED)];

const EVERY_200: &[u64] = &[200, 400, 600, 800, 1000];

fn asked() -> Vec<Packet> {
    printed(SMALL, "read", "", "")
}

fn red(channels: &[usize]) -> Vec<Packet> {
    let one = |channel: &usize| printed(LARGE, "color", &format!("channel {channel}"), "red");
    channels.iter().flat_map(one).collect()
}

#[test]
fn the_firmware_comes_first_and_then_what_is_connected() {
    let device = small([FAN; 3]);
    let (mut session, _) = open(&device, nzxt::SMALL);
    assert_eq!(device.steps(), 0);
    assert_eq!(session.begin(), Ok("1.5.0".into()));
    assert_eq!(device.sent(), asked());
    assert_eq!(session.information(), Ok(()));
    assert_eq!(device.sent(), asked());
}

#[test]
fn only_a_channel_with_something_on_it_gets_a_color() {
    let unknown = [0, 0, 0, 0, 0, 0xee];
    for (channels, there) in [
        ([FAN, FAN, FAN], &[1, 2, 3][..]),
        ([NOTHING, FAN, NOTHING], &[2]),
        ([unknown, NOTHING, NOTHING], &[1]),
        ([NOTHING; 3], &[]),
    ] {
        let device = small(channels);
        let mut session = writing(&device, nzxt::SMALL);
        let ids: Vec<String> = there.iter().map(|one| format!("channel-{one}")).collect();
        assert_eq!(session.connected(), Some(ids));
        assert_eq!(session.show(&EVERY), Ok(()));
        assert_eq!(device.sent()[2..], red(there));
    }
}

#[test]
fn a_channel_without_a_zone_in_the_model_gets_nothing_and_can_not_be_named() {
    let device = large([NOTHING, NOTHING, FAN, FAN, FAN, FAN]);
    let mut session = writing(&device, nzxt::LARGE);
    let there = ["channel-3", "channel-4", "channel-5", "channel-6"];
    assert_eq!(session.connected(), Some(there.map(String::from).into()));
    assert_eq!(session.show(&EVERY), Ok(()));
    assert_eq!(device.sent()[2..], red(&[3]));
    let unknown = session.show(&[("channel-4", RED)]);
    assert_eq!(unknown, Err(Trouble::NoPart("channel-4".into())));
    assert_eq!(device.sent().len(), 2 + 3);
}

#[test]
fn an_answer_that_takes_its_time_behind_other_reports_is_heard() {
    for (fans, after) in [(&[200, 450][..], 691), (EVERY_200, 1100)] {
        let device = small([FAN; 3]);
        device.says(&fan_report());
        device.replies_over_time(move |asked| {
            among_fan_reports(fans, reply(asked, [1, 5, 0], &[FAN; 3]), after)
        });
        let (mut session, told) = open(&device, nzxt::SMALL);
        let start = Instant::now();
        assert_eq!(session.firmware(), Ok("1.5.0".into()), "{after}");
        let took = start.elapsed();
        assert!(took >= Duration::from_millis(after));
        assert_eq!(session.begin(), Ok("1.5.0".into()), "{after}");
        assert_eq!(device.sent(), asked());
        assert_eq!(told.lock().expect("a list").len(), 2);
    }
}

#[test]
fn a_controller_that_says_nothing_ends_the_session() {
    let device = small([FAN; 3]);
    device.replies(|_| Vec::new());
    let (mut session, _) = open(&device, nzxt::SMALL);
    let ended = session.begin();
    assert_eq!(ended, Err(Trouble::Send(SendError::NoAnswer)));
    assert_eq!(device.sent().len(), 1);
}

#[test]
fn a_controller_that_says_only_other_things_ends_the_session_at_the_limit() {
    let device = small([FAN; 3]);
    device.replies_over_time(|_| {
        let fans: Vec<u64> = (1..40).map(|number| 200 * number).collect();
        among_fan_reports(&fans, None, 0)
    });
    let (mut session, _) = open(&device, nzxt::SMALL);
    let start = Instant::now();
    let ended = Err(Trouble::Answer(Wrong::AnotherReport));
    assert_eq!(session.begin(), ended);
    let took = start.elapsed();
    let longest = Nzxt::PATIENCE + 2 * Nzxt::PACE.within;
    assert!(took >= Nzxt::PATIENCE && took < longest, "{took:?}");
    assert_eq!(session.begin(), ended);
    assert_eq!(device.sent().len(), 1);
}

#[test]
fn a_controller_gives_a_sign_during_the_longest_wait_for_an_answer() {
    let device = small([FAN; 3]);
    device.replies_over_time(|asked| {
        let answer = reply(asked, [1, 5, 0], &[FAN; 3]);
        among_fan_reports(&[1000, 1700, 1950, 2900], answer, 3850)
    });
    let start = Instant::now();
    let signs = Arc::new(Mutex::new(vec![start]));
    let into = signs.clone();
    let devices = Computer::with(std::slice::from_ref(&device));
    let lease = devices.lease(nzxt::SMALL).expect("free");
    let lease = lease.tells_of_each_end(Arc::new(move || {
        into.lock().expect("a list").push(Instant::now());
    }));
    let session = Session::<Nzxt, _>::open(&toys(), &lease, &Stop::new(), Arc::new(|_| {}));
    let mut session = session.expect("open");
    assert_eq!(session.firmware(), Ok("1.5.0".into()));
    let took = start.elapsed();
    assert!(took >= Duration::from_millis(3850), "{took:?}");
    let signs = signs.lock().expect("a list");
    let longest = signs.windows(2).map(|two| two[1] - two[0]).max();
    let one_transfer = Nzxt::PACE.pause + Nzxt::PACE.within;
    let busy = Duration::from_millis(500);
    assert!(longest < Some(one_transfer + busy), "{longest:?}");
}

#[test]
fn a_wrong_answer_about_the_channels_stops_everything() {
    let answers = |cut: usize, count: u8| {
        move |asked: &[u8]| {
            let mut answer = reply(asked, [1, 5, 0], &[FAN; 3]).expect("a question");
            if asked[0] == 0x20 {
                answer.truncate(cut);
                answer[14] = count;
            }
            vec![answer]
        }
    };
    for (cut, count, why) in [
        (40, 3, Wrong::Length),
        (64, 6, Wrong::Channels(6)),
        (64, 0, Wrong::Channels(0)),
    ] {
        let device = small([FAN; 3]);
        device.replies(answers(cut, count));
        let (mut session, _) = open(&device, nzxt::SMALL);
        let ended = Err(Trouble::Answer(why));
        assert_eq!(session.begin(), ended);
        assert_eq!(session.begin(), ended);
        assert!(matches!(session.unlock(), May::Read(_)));
        assert_eq!(device.sent(), asked());
    }
}

#[test]
fn something_that_is_plugged_in_later_is_there_at_the_next_opening() {
    let device = small([NOTHING, FAN, NOTHING]);
    let mut session = writing(&device, nzxt::SMALL);
    has_now(&device, [1, 5, 0], &[FAN, NOTHING, NOTHING]);
    assert_eq!(session.show(&EVERY), Ok(()));
    assert_eq!(device.sent()[2..], red(&[2]));
    drop(session);
    let before = device.sent().len();
    let mut session = writing(&device, nzxt::SMALL);
    assert_eq!(session.connected(), Some(vec!["channel-1".into()]));
    assert_eq!(session.show(&EVERY), Ok(()));
    assert_eq!(device.sent()[before..], [asked(), red(&[1])].concat());
}

fn stays_read_only(device: &Pretend, usb: model::UsbId) {
    let (mut session, _) = open(device, usb);
    session.begin().expect("answers");
    assert!(matches!(session.unlock(), May::Read(_)));
}

#[test]
fn firmware_nobody_tried_is_only_read() {
    for firmware in [[1, 5, 1], [1, 7, 0], [1, 5, 10], [0, 0, 0], [15, 0, 0]] {
        let device = controller(nzxt::SMALL, firmware, &[FAN; 3]);
        stays_read_only(&device, nzxt::SMALL);
        assert_eq!(device.sent(), asked());
    }
}

#[test]
fn the_chip_number_is_never_told() {
    let has_it = |bytes: &[u8]| bytes.windows(3).any(|part| part == &CHIP_NUMBER[..3]);
    let device = small([FAN; 3]);
    let (mut session, told) = open(&device, nzxt::SMALL);
    session.begin().expect("answers");
    device.replies(|_| vec![vec![0x11, 0x01, b'M', b'A', b'D', b'E']]);
    let (mut session, wrong) = open(&device, nzxt::SMALL);
    assert_eq!(session.begin(), Err(Trouble::Answer(Wrong::Length)));
    for told in [told, wrong] {
        let told = told.lock().expect("a list");
        assert!(!told.is_empty());
        for one in told.iter() {
            let (Ok(Heard::Answer(heard)) | Ok(Heard::Wrong { start: heard, .. })) = &one.heard
            else {
                panic!("{one:?}");
            };
            assert!(heard.len() >= 6 && !has_it(heard), "{heard:02x?}");
        }
    }
}
