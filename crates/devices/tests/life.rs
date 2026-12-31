// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::time::Duration;

use common::bench::{Bench, color, colors};
use common::toy::{TOY, Toy};
use common::{code, until};
use hid::{Failure, Packet};
use serde_json::{Value, json};
use sim::razer::{KEYBOARD, READ_ONLY_MOUSE, keyboard, mouse, nothing_yet, read_only_mouse};
use sim::{Early, Fault, Pretend, Until};

const U1: (&str, u64) = ("u1", 1);
const ROWS: usize = 8;
const FRAME: usize = ROWS + 1;

fn command(packet: &Packet) -> [u8; 2] {
    [packet.bytes()[7], packet.bytes()[8]]
}

fn first_color(packet: &Packet) -> &[u8] {
    &packet.bytes()[14..17]
}

fn frames(keyboard: &Pretend) -> Vec<Vec<u8>> {
    let sent = keyboard.sent();
    let first = |packet: &&Packet| command(packet) == [0x0f, 0x03] && packet.bytes()[11] == 0;
    let first = sent.iter().filter(first);
    first.map(|packet| first_color(packet).to_vec()).collect()
}

#[test]
fn each_device_with_a_model_is_found_with_its_parts() {
    let mut bench = Bench::new(&[
        keyboard([1, 3]),
        mouse([1, 2]),
        read_only_mouse(),
        Toy::plug(),
    ]);
    let mut found: Vec<Value> = (0..4).map(|_| bench.found()).collect();
    found.sort_by_key(|line| line["data"]["usb"].to_string());
    assert!(found.iter().all(|line| line["n"] == 1));
    assert_eq!(found[0]["data"]["key"], "toy");
    let lighting = |zones: Value| {
        json!([{"part": "lighting", "v": 1, "scope": "profile", "zones": zones,
            "effects": [{"id": "color", "colors": 1, "brightness": true}, {"id": "off"}]}])
    };
    let three = json!([{"id": "logo", "label": "Logo"}, {"id": "wheel", "label": "Scroll wheel"},
        {"id": "strip", "label": "Light strip"}]);
    assert_eq!(
        found[1]["data"],
        json!({"key": "razer-toy-mouse", "family": "razer", "maker": "Razer", "name": "Toy Mouse",
            "kind": "mouse", "usb": "1532:ff01", "access": "write", "software": synapse(),
            "parts": lighting(three)})
    );
    assert_eq!(
        found[2]["data"],
        json!({"key": "razer-toy-keyboard", "family": "razer", "maker": "Razer", "name": "Toy Keyboard",
            "kind": "keyboard", "usb": "1532:ff02", "access": "write", "software": synapse(),
            "parts": lighting(json!([{"id": "keys", "label": "Keys"}]))})
    );
    assert_eq!(
        found[3]["data"],
        json!({"key": "razer-toy-read-only-mouse", "family": "razer", "maker": "Razer",
            "name": "Toy Read-Only Mouse", "kind": "mouse", "usb": "1532:ff03", "access": "read",
            "software": synapse(), "parts": []})
    );
    assert_eq!(bench.alive(), json!({"units": 4, "critical_ms": 0}));
}

fn synapse() -> Value {
    json!({"name": "Razer Synapse", "stays": false})
}

#[test]
fn a_device_that_was_only_found_is_not_opened_or_asked() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::new(std::slice::from_ref(&keyboard));
    bench.found();
    bench.later(Duration::from_secs(5));
    assert_eq!((keyboard.steps(), keyboard.open_handles()), (0, 0));
    assert!(bench.is_free(KEYBOARD));
}

#[test]
fn a_whole_life_with_its_packets() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::new(std::slice::from_ref(&keyboard));
    bench.found();
    bench.uses(U1);
    let opening = bench.state("u1", "opening");
    assert_eq!((&opening["n"], &opening["gen"]), (&json!(2), &json!(1)));
    let ready = bench.ready("u1", None);
    assert_eq!(ready["data"]["firmware"], "1.3");
    assert_eq!(keyboard.sent().len(), 1);
    assert!(!bench.is_free(KEYBOARD));

    let id = bench.apply(U1, color(7, "#ff8000"));
    bench.ready("u1", Some(7));
    assert_eq!(bench.answer(id)["result"], json!({}));
    let sent = keyboard.sent();
    assert_eq!(sent.len(), 1 + FRAME);
    assert_eq!(first_color(&sent[1]), [0xff, 0x80, 0]);
    assert_eq!(command(&sent[FRAME]), [0x0f, 0x02]);

    let id = bench.tells("release", U1);
    bench.state("u1", "closed");
    assert_eq!(bench.answer(id)["result"], json!({}));
    assert!(bench.is_free(KEYBOARD));
    assert_eq!(keyboard.open_handles(), 0);
    let again = bench.tells("release", U1);
    assert_eq!(bench.answer(again)["result"], json!({}));
    assert_eq!(keyboard.sent().len(), 1 + FRAME);

    bench.uses(("u1", 2));
    let ready = bench.ready("u1", None);
    assert_eq!(ready["gen"], 2);
    assert_eq!(bench.stops().last().unwrap()["result"], json!({}));
    assert_eq!(keyboard.open_handles(), 0);
}

#[test]
fn a_part_can_be_dimmed_and_off_and_a_part_without_a_word_is_dark() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(std::slice::from_ref(&keyboard));
    let zones = [
        json!([{"id": "keys", "effect": "color", "colors": ["#ff8000"], "brightness": 50}]),
        json!([{"id": "keys", "effect": "off"}]),
        json!([{"id": "keys", "effect": "color", "colors": ["#010203"]}]),
        json!([]),
    ];
    for (rev, zones) in (2..).zip(zones) {
        let wanted = json!({"rev": rev, "parts": [{"part": "lighting", "zones": zones}]});
        bench.apply(U1, wanted);
        bench.ready("u1", Some(rev));
    }
    let shown = [[0, 0, 1], [0x80, 0x40, 0], [0; 3], [1, 2, 3], [0; 3]];
    assert_eq!(frames(&keyboard), shown);
}

#[test]
fn settings_that_do_not_fit_the_device_are_refused_and_change_nothing() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(std::slice::from_ref(&keyboard));
    let sent = keyboard.sent().len();
    let zone = |zone: Value| json!([{"part": "lighting", "zones": [zone]}]);
    let keys = json!({"id": "keys", "effect": "off"});
    for parts in [
        json!([]),
        json!([{"part": "screen", "brightness": 30}]),
        json!([{"part": "lighting", "zones": []}, {"part": "lighting", "zones": []}]),
        json!([{"part": "lighting", "zones": [keys, keys]}]),
        zone(json!({"id": "logo", "effect": "off"})),
        zone(json!({"id": "keys", "effect": "color"})),
        zone(json!({"id": "keys", "effect": "color", "colors": ["#000001", "#000002"]})),
        zone(json!({"id": "keys", "effect": "off", "colors": ["#000001"]})),
        zone(json!({"id": "keys", "effect": "off", "brightness": 3})),
    ] {
        let id = bench.apply(U1, json!({"rev": 9, "parts": parts}));
        assert_eq!(code(&bench.answer(id)), "bad_args", "{parts}");
    }
    let older = bench.apply(U1, json!({"rev": 1, "parts": colors(2)["parts"]}));
    assert_eq!(code(&bench.answer(older)), "bad_args");
    let same = bench.apply(U1, colors(1));
    assert_eq!(bench.answer(same)["result"], json!({}));
    bench.apply(U1, colors(5));
    bench.ready("u1", Some(5));
    let id = bench.apply(U1, colors(4));
    assert_eq!(code(&bench.answer(id)), "bad_args");
    assert_eq!(keyboard.sent().len(), sent + FRAME);
}

#[test]
fn a_mouse_that_can_only_be_read_is_asked_once_until_it_is_gone() {
    let mouse = read_only_mouse();
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.found();
    bench.uses(U1);
    assert_eq!(bench.ready("u1", None)["data"]["firmware"], "1.2");
    assert_eq!(mouse.sent().len(), 1);
    let id = bench.apply(U1, colors(1));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    let id = bench.tells("release", U1);
    bench.answer(id);
    bench.uses(("u1", 2));
    assert_eq!(bench.ready("u1", None)["data"]["firmware"], "1.2");
    bench.later(Duration::from_secs(5));
    assert_eq!(mouse.sent().len(), 1);
    mouse.unplug();
    bench.tells_all("devices_changed");
    bench.gone("u1");
    mouse.plug_in();
    bench.tells_all("devices_changed");
    bench.found();
    bench.uses(("u2", 3));
    bench.ready("u2", None);
    assert_eq!(mouse.sent().len(), 2);
    assert!(!bench.is_free(READ_ONLY_MOUSE));
}

#[test]
fn a_wrong_answer_ends_the_questions_until_the_device_is_plugged_in_again() {
    let mouse = read_only_mouse();
    mouse.answers(|question| sim::razer::answer(question, 5, &[]));
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.found();
    bench.uses(U1);
    let refused = bench.state("u1", "refused");
    assert_eq!(
        refused["data"]["reasons"],
        json!([{"reason": "not_identified"}])
    );
    let id = bench.tells_all("devices_changed");
    bench.answer(id);
    bench.later(Duration::from_secs(60));
    let id = bench.tells("release", U1);
    bench.answer(id);
    bench.uses(("u1", 2));
    bench.state("u1", "refused");
    assert_eq!(mouse.sent().len(), 1);
}

fn silent_and_not_refused(bench: &mut Bench) {
    let stopped = bench.wait_for("silent or refused", |line| {
        line["data"]["state"] == "silent" || line["data"]["state"] == "refused"
    });
    assert_eq!(stopped["data"]["state"], "silent");
    assert_eq!(stopped["data"]["reasons"], json!([]));
}

#[test]
fn an_answer_that_stays_away_is_no_wrong_answer_and_the_device_is_tried_again() {
    let mouse = mouse([1, 2]);
    mouse.late_at(0, Until::Never, Early::Says(nothing_yet));
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.found();
    bench.uses(U1);
    silent_and_not_refused(&mut bench);
    assert_eq!(mouse.sent().len(), 1);
    bench.later(Duration::from_secs(2));
    assert_eq!(bench.ready("u1", None)["data"]["firmware"], "1.2");
    assert_eq!(mouse.sent().len(), 2);
}

#[test]
fn a_color_without_its_answer_is_no_refusal_and_is_shown_again() {
    for early in [Early::Says(nothing_yet), Early::AnswerBefore] {
        let mouse = mouse([1, 2]);
        let mut bench = Bench::new(std::slice::from_ref(&mouse));
        bench.found();
        bench.uses(U1);
        bench.ready("u1", None);
        mouse.late_at(1, Until::Never, early);
        let off = json!([{"id": "logo", "effect": "off"}]);
        let wanted = json!({"rev": 1, "parts": [{"part": "lighting", "zones": off}]});
        let id = bench.apply(U1, wanted);
        silent_and_not_refused(&mut bench);
        assert_eq!(code(&bench.answer(id)), "no_answer", "{early:?}");
        bench.later(Duration::from_secs(2));
        bench.ready("u1", Some(1));
        assert_eq!(mouse.sent().len(), 2 + 1 + 2);
    }
}

#[test]
fn a_device_that_never_answers_is_left_alone_after_four_tries() {
    let mouse = mouse([1, 2]);
    mouse.late(Until::Never, Early::Says(nothing_yet));
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.found();
    bench.uses(U1);
    silent_and_not_refused(&mut bench);
    let mut waited = 0;
    while mouse.sent().len() < 4 {
        assert!(waited < 120, "asked {} times", mouse.sent().len());
        waited += 1;
        bench.later(Duration::from_secs(1));
    }
    until("it is let go", || mouse.open_handles() == 0);
    bench.later(Duration::from_secs(120));
    assert_eq!(mouse.sent().len(), 4);
}

fn was_only_asked(device: &Pretend, times: usize) {
    let sent: Vec<[u8; 2]> = device.sent().iter().map(command).collect();
    assert_eq!(sent, vec![[0x00, 0x81]; times]);
}

fn only_read(bench: &mut Bench, of: (&str, u64)) {
    let ready = bench.ready(of.0, None);
    assert_eq!(ready["data"]["firmware"], "9.9");
    assert_eq!(ready["data"]["reasons"], json!([{"reason": "firmware"}]));
    let wanted = json!({"rev": 90, "parts": [{"part": "lighting", "zones": []}]});
    for name in ["apply", "save"] {
        let id = bench.call(name, Some(of), wanted.clone());
        assert_eq!(code(&bench.answer(id)), "not_allowed", "{name}");
    }
}

#[test]
fn a_device_that_gets_colors_is_only_read_on_other_firmware() {
    for device in [keyboard([9, 9]), mouse([9, 9])] {
        let mut bench = Bench::new(std::slice::from_ref(&device));
        assert_eq!(bench.found()["data"]["access"], "write");
        bench.uses(U1);
        only_read(&mut bench, U1);
        let id = bench.tells("release", U1);
        bench.answer(id);
        bench.uses(("u1", 2));
        only_read(&mut bench, ("u1", 2));
        bench.later(Duration::from_secs(60));
        was_only_asked(&device, 2);
        assert_eq!(device.open_handles(), 1);
        device.unplug();
        bench.tells_all("devices_changed");
        bench.gone("u1");
        device.plug_in();
        bench.tells_all("devices_changed");
        bench.found();
        bench.uses(("u2", 3));
        only_read(&mut bench, ("u2", 3));
        was_only_asked(&device, 3);
    }
}

#[test]
fn settings_that_came_before_the_firmware_are_answered_and_never_sent() {
    let keyboard = keyboard([9, 9]);
    let mut bench = Bench::new(std::slice::from_ref(&keyboard));
    bench.found();
    bench.computer.starts("RazerAppEngine.exe");
    bench.uses(U1);
    bench.state("u1", "held");
    let id = bench.apply(U1, colors(1));
    assert_eq!(code(&bench.answer(id)), "held");
    bench.computer.ends("RazerAppEngine.exe");
    bench.later(Duration::from_secs(2));
    only_read(&mut bench, U1);
    for quiet in ["pause", "resume"] {
        let id = bench.tells(quiet, U1);
        bench.answer(id);
    }
    only_read(&mut bench, U1);
    let id = bench.tells_all("sleep");
    bench.answer(id);
    bench.tells_all("wake");
    only_read(&mut bench, U1);
    was_only_asked(&keyboard, 3);
}

#[test]
fn settings_that_wait_for_the_firmware_are_not_allowed_when_nobody_tried_it() {
    let keyboard = keyboard([9, 9]);
    let mut bench = Bench::new(std::slice::from_ref(&keyboard));
    bench.found();
    bench.tells("use", U1);
    let id = bench.apply(U1, colors(1));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    let id = bench.apply(U1, colors(2));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    bench.settled();
    assert_eq!(keyboard.sent().len(), 1);
}

#[test]
fn settings_for_other_firmware_are_not_kept_while_another_program_has_the_device() {
    let keyboard = keyboard([9, 9]);
    let mut bench = Bench::new(std::slice::from_ref(&keyboard));
    bench.found();
    bench.uses(U1);
    only_read(&mut bench, U1);
    bench.computer.starts("RazerAppEngine.exe");
    bench.later(Duration::from_secs(2));
    let held = bench.state("u1", "held");
    assert_eq!(held["data"]["reasons"][0]["reason"], "maker_software");
    let id = bench.apply(U1, colors(1));
    let answer = bench.answer(id);
    assert_eq!(code(&answer), "not_allowed");
    let why = "nobody tried changes on this firmware";
    assert_eq!(answer["error"]["detail"], why);
}

#[test]
fn the_parts_of_a_mouse_get_their_own_colors() {
    let mouse = mouse([1, 2]);
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.found();
    bench.uses(U1);
    let zones = json!([{"id": "logo", "effect": "color", "colors": ["#ff8000"]},
        {"id": "strip", "effect": "color", "colors": ["#010203"]}]);
    bench.apply(
        U1,
        json!({"rev": 1, "parts": [{"part": "lighting", "zones": zones}]}),
    );
    bench.ready("u1", Some(1));
    let sent = mouse.sent();
    assert_eq!(sent.len(), 3);
    assert_eq!(sent[1].bytes()[14..20], [0xff, 0x80, 0, 0, 0, 0]);
    assert_eq!(sent[1].bytes()[20..47], [1, 2, 3].repeat(9));
    assert_eq!(command(&sent[2]), [0x0f, 0x02]);
}

#[test]
fn many_quick_applies_end_with_the_last_one_and_not_with_each() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(std::slice::from_ref(&keyboard));
    let ids: Vec<u64> = (2..=100).map(|rev| bench.apply(U1, colors(rev))).collect();
    let mut answered: Vec<u64> = Vec::new();
    let last = *ids.last().unwrap();
    while answered.last() != Some(&last) {
        let line = bench.hears();
        if let Some(id) = line["id"].as_u64() {
            assert_eq!(line["result"], json!({}));
            answered.push(id);
        }
    }
    answered.sort_unstable();
    assert_eq!(answered, ids);
    let frames = frames(&keyboard);
    assert_eq!(frames.last().unwrap()[..], [0, 0, 100]);
    assert!(frames.len() < 20, "{} frames", frames.len());
}

#[test]
fn a_call_for_a_use_that_does_not_count_is_refused() {
    let mut bench = Bench::lit(&[keyboard([1, 3])]);
    for (name, of, wanted) in [
        ("use", ("u2", 1), "not_connected"),
        ("release", ("u2", 1), "not_connected"),
        ("pause", ("u1", 2), "not_allowed"),
        ("use", ("u1", 1), "busy"),
        ("use", ("u1", 2), "busy"),
        ("read", U1, "not_allowed"),
    ] {
        let id = bench.tells(name, of);
        assert_eq!(code(&bench.answer(id)), wanted, "{name} {of:?}");
    }
    let save = bench.save(U1, 9);
    assert_eq!(code(&bench.answer(save)), "not_allowed");
    let id = bench.tells("release", U1);
    bench.answer(id);
    for (name, of) in [("use", U1), ("resume", U1)] {
        let id = bench.tells(name, of);
        assert_eq!(code(&bench.answer(id)), "not_allowed", "{name}");
    }
}

#[test]
fn a_device_is_gone_and_found_again_with_a_new_number() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(std::slice::from_ref(&keyboard));
    keyboard.unplug();
    let id = bench.tells_all("devices_changed");
    let gone = bench.gone("u1");
    assert_eq!(gone["data"], json!({}));
    assert_eq!(bench.answer(id)["result"], json!({}));
    let id = bench.tells("release", U1);
    assert_eq!(code(&bench.answer(id)), "not_connected");
    until("the lease is back", || bench.is_free(KEYBOARD));
    keyboard.plug_in();
    let id = bench.tells_all("devices_changed");
    assert_eq!(bench.found()["unit"], "u2");
    bench.answer(id);
    bench.uses(("u2", 2));
    bench.apply(("u2", 2), colors(1));
    bench.ready("u2", Some(1));
}

#[test]
fn unplugged_and_back_between_two_looks_is_another_connection() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(std::slice::from_ref(&keyboard));
    keyboard.unplug();
    keyboard.plug_in();
    bench.later(Duration::from_secs(2));
    bench.gone("u1");
    assert_eq!(bench.alive()["units"], 0);
    bench.later(Duration::from_secs(2));
    assert_eq!(bench.found()["unit"], "u2");
}

#[test]
fn a_device_that_is_lost_at_each_question_is_not_found_again_and_again() {
    let keyboard = keyboard([1, 3]);
    (0..100).for_each(|step| keyboard.fault_at(step, Fault::Fails(Failure::Gone)));
    let mut bench = Bench::new(std::slice::from_ref(&keyboard));
    for number in 1..=3 {
        let unit = bench.found()["unit"].as_str().unwrap().to_string();
        bench.uses((&unit, number));
        bench.gone(&unit);
        bench.tells_all("wake");
        bench.later(Duration::from_secs(1));
        assert_eq!(bench.alive()["units"], 0);
        bench.later(Duration::from_secs(1));
    }
    assert_eq!(keyboard.steps(), 3);
}

#[test]
fn another_place_in_the_list_is_not_another_device() {
    let keyboard = keyboard([1, 3]);
    let before = mouse([1, 2]);
    before.unplug();
    let mut bench = Bench::lit(&[before.clone(), keyboard.clone()]);
    before.plug_in();
    let id = bench.tells_all("devices_changed");
    assert_eq!(bench.found()["data"]["kind"], "mouse");
    bench.answer(id);
    let id = bench.apply(U1, colors(2));
    assert_eq!(bench.answer(id)["result"], json!({}));
}

#[test]
fn the_device_is_let_go_while_another_family_works_on() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::new(&[Toy::plug(), keyboard.clone()]);
    let units: Vec<Value> = (0..2).map(|_| bench.found()).collect();
    assert_eq!(units[0]["data"]["key"], "toy");
    bench.uses(U1);
    bench.uses(("u2", 2));
    bench.apply(("u2", 2), colors(1));
    bench.apply(U1, colors(1));
    bench.ready("u2", Some(1));
    let id = bench.tells("release", ("u2", 2));
    bench.answer(id);
    bench.apply(U1, colors(2));
    bench.ready("u1", Some(2));
    bench.toy.press(4, true);
    let press = bench.wait_for("press", |line| line["event"] == "press");
    assert_eq!(
        (&press["unit"], &press["data"]["index"]),
        (&json!("u1"), &json!(4))
    );
    assert_eq!(bench.toy.did(), ["open", "show 1", "show 2"]);
    assert!(bench.is_free(KEYBOARD) && !bench.is_free(TOY));
}
