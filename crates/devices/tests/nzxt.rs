// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::time::Duration;

use common::bench::{Bench, Take};
use common::{code, until};
use devices::{FamilyMaker, Program};
use family::Models;
use family_nzxt::Nzxt;
use serde_json::{Value, json};
use sim::Pretend;
use sim::nzxt::{
    FAN, NOTHING, SMALL, TOYS, among_fan_reports, controller, fan_report, has_now, large, reply,
    small,
};

const U1: (&str, u64) = ("u1", 1);
const CAM: &str = "NZXT CAM.exe";
const QUESTIONS: usize = 2;
const COLOR: usize = 3;

fn with_toys(take: Take) -> Program {
    Program::without_makers(take).with_maker(FamilyMaker::<Nzxt>::with(Models::made_up(TOYS)))
}

fn bench(device: &Pretend) -> Bench {
    let mut bench = Bench::with(std::slice::from_ref(device), with_toys);
    bench.found();
    bench.uses(U1);
    bench
}

fn red(rev: u64, channels: &[u8]) -> Value {
    let zone = |channel: &u8| {
        let id = format!("channel-{channel}");
        json!({"id": id, "effect": "color", "colors": ["#ff0000"]})
    };
    let zones: Vec<Value> = channels.iter().map(zone).collect();
    json!({"rev": rev, "parts": [{"part": "lighting", "zones": zones}]})
}

fn connected(status: &Value) -> Value {
    status["data"]["parts"].clone()
}

fn has(channels: &[&str]) -> Value {
    json!([{"part": "lighting", "zones": channels}])
}

fn masks(device: &Pretend, from: usize) -> Vec<(u8, bool)> {
    let sent = device.sent();
    let colors = sent[from..].chunks(COLOR);
    let one = |packets: &[hid::Packet]| {
        let bytes = packets[0].bytes();
        (bytes[2], bytes[4..].iter().any(|&byte| byte != 0))
    };
    colors.map(one).collect()
}

fn never_touches_a_fan(device: &Pretend) {
    for packet in device.sent() {
        let start = [packet.bytes()[0], packet.bytes()[1]];
        let known = [
            [0x10, 0x01],
            [0x20, 0x03],
            [0x22, 0x10],
            [0x22, 0x11],
            [0x22, 0xa0],
        ];
        assert!(known.contains(&start), "{packet:02x?}");
    }
}

#[test]
fn a_controller_tells_what_is_connected_and_colors_only_that() {
    let device = small([FAN, NOTHING, FAN]);
    let mut bench = bench(&device);
    let ready = bench.ready("u1", None);
    assert_eq!(ready["data"]["firmware"], "1.5.0");
    assert_eq!(connected(&ready), has(&["channel-1", "channel-3"]));
    let id = bench.apply(U1, red(1, &[1, 2, 3]));
    assert!(bench.answer(id)["result"].is_object());
    assert_eq!(masks(&device, QUESTIONS), [(1, true), (4, true)]);
    never_touches_a_fan(&device);
}

#[test]
fn a_channel_that_nobody_tried_is_told_and_never_gets_a_color() {
    let device = large([FAN, NOTHING, NOTHING, NOTHING, FAN, NOTHING]);
    let mut bench = Bench::with(std::slice::from_ref(&device), with_toys);
    let found = bench.found();
    let program = json!({"name": "NZXT CAM", "stays": true});
    assert_eq!(found["data"]["software"], program);
    let zones = &found["data"]["parts"][0]["zones"];
    let zone = |number: u8| {
        let mut zone = json!({
            "id": format!("channel-{number}"),
            "label": format!("Channel {number}"),
        });
        if number > 3 {
            zone["untried"] = json!(true);
        }
        zone
    };
    assert_eq!(*zones, (1..=6).map(zone).collect::<Value>());
    bench.uses(U1);
    let ready = bench.ready("u1", None);
    assert_eq!(connected(&ready), has(&["channel-1", "channel-5"]));
    let id = bench.apply(U1, red(1, &[1, 5]));
    assert_eq!(code(&bench.answer(id)), "bad_args");
    assert_eq!(device.sent().len(), QUESTIONS);
}

#[test]
fn channels_that_were_tried_and_not_tried_are_told_in_their_order() {
    let (name, text) = TOYS[1];
    let zone =
        "[[zone]]\nid = \"channel-2\"\nlabel = \"Channel 2\"\nrows = [1, 1]\ncolumns = [0, 39]\n";
    let untried = "[[untried]]\nid = \"channel-2\"\nlabel = \"Channel 2\"\n";
    let text = text.replace("\r\n", "\n");
    assert!(text.contains(zone));
    let text = text.replace(zone, untried);
    let device = large([FAN; 6]);
    let mut bench = Bench::with(std::slice::from_ref(&device), |take| {
        let toys = Models::made_up(&[(name, &text)]);
        Program::without_makers(take).with_maker(FamilyMaker::<Nzxt>::with(toys))
    });
    let found = bench.found();
    let zones = found["data"]["parts"][0]["zones"].as_array().unwrap();
    let told: Vec<(&str, bool)> = zones
        .iter()
        .map(|zone| (zone["id"].as_str().unwrap(), zone["untried"] == true))
        .collect();
    assert_eq!(
        told,
        [
            ("channel-1", false),
            ("channel-2", true),
            ("channel-3", false),
            ("channel-4", true),
            ("channel-5", true),
            ("channel-6", true),
        ]
    );
}

#[test]
fn a_channel_that_is_not_named_is_left_as_it_is() {
    let device = small([FAN; 3]);
    let mut bench = bench(&device);
    bench.ready("u1", None);
    for (rev, channel, mask) in [(1, 2, 2), (2, 1, 1)] {
        let before = device.sent().len();
        let id = bench.apply(U1, red(rev, &[channel]));
        assert!(bench.answer(id)["result"].is_object());
        assert_eq!(masks(&device, before), [(mask, true)]);
    }
    let before = device.sent().len();
    let id = bench.apply(U1, red(3, &[]));
    assert_eq!(bench.answer(id)["result"], json!({}));
    assert_eq!(device.sent().len(), before);
}

#[test]
fn a_controller_with_nothing_on_it_is_ready_and_gets_no_color() {
    let device = small([NOTHING; 3]);
    let mut bench = bench(&device);
    assert_eq!(connected(&bench.ready("u1", None)), has(&[]));
    let id = bench.apply(U1, red(1, &[1, 2, 3]));
    assert_eq!(connected(&bench.ready("u1", Some(1))), has(&[]));
    assert!(bench.answer(id)["result"].is_object());
    assert_eq!(device.sent().len(), QUESTIONS);
}

#[test]
fn a_channel_that_gets_something_later_is_seen_when_the_controller_opens_again() {
    let device = small([NOTHING, FAN, NOTHING]);
    let mut bench = bench(&device);
    let id = bench.apply(U1, red(1, &[1, 2, 3]));
    let ready = bench.ready("u1", Some(1));
    assert_eq!(connected(&ready), has(&["channel-2"]));
    assert!(bench.answer(id)["result"].is_object());
    has_now(&device, [1, 5, 0], &[FAN, FAN, NOTHING]);
    let sent = device.sent().len();
    bench.tells("pause", U1);
    bench.state("u1", "paused");
    bench.tells("resume", U1);
    let ready = bench.ready("u1", Some(1));
    assert_eq!(connected(&ready), has(&["channel-1", "channel-2"]));
    assert_eq!(masks(&device, sent + QUESTIONS), [(1, true), (2, true)]);
}

#[test]
fn a_wrong_answer_is_refused_and_nothing_more_is_sent() {
    for (length, count) in [(30, 3), (64, 6)] {
        let device = small([FAN; 3]);
        device.replies(move |asked| {
            let mut answer = reply(asked, [1, 5, 0], &[FAN; 3]).unwrap();
            if asked[0] == 0x20 {
                answer.truncate(length);
                answer[14] = count;
            }
            vec![answer]
        });
        let mut bench = bench(&device);
        let refused = bench.state("u1", "refused");
        let reasons = json!([{"reason": "not_identified"}]);
        assert_eq!(refused["data"]["reasons"], reasons);
        assert_eq!(connected(&refused), json!([]));
        bench.apply(U1, red(1, &[1]));
        bench.later(Duration::from_secs(60));
        assert_eq!(device.sent().len(), QUESTIONS);
    }
}

#[test]
fn firmware_nobody_tried_is_only_read() {
    let device = controller(SMALL, [1, 6, 0], &[FAN; 3]);
    let mut bench = bench(&device);
    let ready = bench.ready("u1", None);
    assert_eq!(ready["data"]["reasons"], json!([{"reason": "firmware"}]));
    assert_eq!(ready["data"]["firmware"], "1.6.0");
    let id = bench.apply(U1, red(1, &[1]));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    assert_eq!(device.sent().len(), QUESTIONS);
}

#[test]
fn a_controller_that_answers_late_behind_its_fan_reports_is_not_silent() {
    let device = small([FAN; 3]);
    device.says(&fan_report());
    device.replies_over_time(|asked| {
        among_fan_reports(&[200, 450], reply(asked, [1, 5, 0], &[FAN; 3]), 691)
    });
    let mut bench = bench(&device);
    until("it is asked", || device.sent().len() == 1);
    bench.later(Duration::from_millis(2500));
    let ready = bench.wait_for("ready or silent", |line| {
        line["data"]["state"] == "ready" || line["data"]["state"] == "silent"
    });
    assert_eq!(ready["data"]["state"], "ready");
}

#[test]
fn a_controller_whose_first_answer_stays_away_is_asked_again_also_when_it_reports_its_fans() {
    for fans in [&[][..], &[200, 400, 600, 800, 1000, 1200, 1400, 1600, 1800]] {
        let device = small([FAN; 3]);
        let mut first = true;
        device.replies_over_time(move |asked| {
            let answer = reply(asked, [1, 5, 0], &[FAN; 3]);
            if std::mem::take(&mut first) {
                among_fan_reports(fans, None, 0)
            } else {
                among_fan_reports(&[], answer, 0)
            }
        });
        let mut bench = bench(&device);
        let stopped = bench.wait_for("silent or refused", |line| {
            line["data"]["state"] == "silent" || line["data"]["state"] == "refused"
        });
        assert_eq!(stopped["data"]["state"], "silent", "{fans:?}");
        assert_eq!(stopped["data"]["reasons"], json!([]));
        assert_eq!(device.sent().len(), 1);
        bench.later(Duration::from_secs(2));
        assert_eq!(bench.ready("u1", None)["data"]["firmware"], "1.5.0");
        assert_eq!(device.sent().len(), 1 + QUESTIONS);
    }
}

#[test]
fn a_controller_waits_for_cam_and_a_color_stops_when_cam_starts() {
    let device = small([FAN; 3]);
    let mut bench = bench(&device);
    bench.ready("u1", None);
    let id = bench.apply(U1, red(1, &[1, 2, 3]));
    until("the first channel is on its way", || {
        device.sent().len() > QUESTIONS
    });
    bench.computer.starts(CAM);
    let held = bench.state("u1", "held");
    let cam = json!([{"reason": "maker_software", "name": "NZXT CAM"}]);
    assert_eq!(held["data"]["reasons"], cam);
    assert_eq!(code(&bench.answer(id)), "held");
    let sent = device.sent().len();
    assert!(sent < QUESTIONS + 3 * COLOR, "{sent}");
    assert_eq!(device.open_handles(), 0);
    bench.later(Duration::from_secs(10));
    assert_eq!(device.sent().len(), sent);
    bench.computer.ends(CAM);
    bench.later(Duration::from_secs(3));
    bench.ready("u1", Some(1));
    let again = [(1, true), (2, true), (4, true)];
    assert_eq!(masks(&device, sent + QUESTIONS), again);
    never_touches_a_fan(&device);
}
