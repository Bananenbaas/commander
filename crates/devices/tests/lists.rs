// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::time::Duration;

use common::bench::{Bench, LISTS_APART, colors};
use common::toy::Toy;
use common::{Go, HELLO, code, ping, razer_toys, until};
use devices::{FamilyMaker, Program};
use family_razer::{Models, Razer};
use model::UsbId;
use serde_json::{Value, json};
use sim::razer::{KEYBOARD, MOUSE, READ_ONLY_MOUSE, keyboard, mouse, read_only_mouse};
use sim::{Computer, Pretend};
use wire::limits::PRESSES;

const U1: (&str, u64) = ("u1", 1);
const A_LIST: Duration = Duration::from_millis(200);

#[test]
fn a_list_that_hangs_holds_nothing_else() {
    let mouse = mouse([1, 2]);
    mouse.unplug();
    let mut bench = Bench::lit(&[keyboard([1, 3]), mouse.clone()]);
    bench.computer.list_hangs(true);
    mouse.plug_in();
    let lists = bench.computer.lists();
    let first = bench.tells_all("devices_changed");
    until("it lists", || bench.computer.lists() == lists + 1);
    let second = bench.tells_all("devices_changed");
    let id = bench.apply(U1, colors(2));
    assert!(bench.answer(id)["result"].is_object());
    bench.later(Duration::from_secs(4));
    for id in [first, second] {
        assert_eq!(code(&bench.answer(id)), "no_answer");
    }
    assert_eq!(bench.alive()["units"], 1);
    assert_eq!(bench.computer.lists(), lists + 1);
    bench.computer.list_hangs(false);
    assert_eq!(bench.found()["data"]["kind"], "mouse");
}

#[test]
fn a_number_that_is_skipped_is_not_listed_until_a_list_without_it() {
    let skip = |numbers: &[&str]| json!({"skip": numbers});
    let mut bench = Bench::new(&[keyboard([1, 3]), mouse([1, 2])]);
    assert_eq!(bench.found()["data"]["usb"], "1532:ff01");
    assert_eq!(bench.found()["data"]["usb"], "1532:ff02");
    let id = bench.call("devices_changed", None, skip(&["1532:ff02"]));
    bench.gone("u2");
    assert!(bench.answer(id)["result"].is_object());
    let lists = bench.computer.lists();
    bench.tells_all("wake");
    bench.passes(LISTS_APART);
    until("it lists", || bench.computer.lists() > lists);
    let last = bench.computer.wanted().pop().unwrap();
    assert!(last.contains(&MOUSE) && !last.contains(&KEYBOARD));
    bench.tells_all("devices_changed");
    assert_eq!(bench.found()["unit"], "u3");
}

#[test]
fn a_number_that_is_skipped_in_hello_is_never_opened() {
    let computer = Computer::new(&[keyboard([1, 3]), mouse([1, 2])]);
    let devices = computer.devices();
    let mut go =
        Go::with(Program::without_makers(move || Ok(devices.clone())).with_maker(razer_toys()));
    let hello = HELLO.replace(r#"["razer"]"#, r#"["razer"],"skip":["1532:ff02"]"#);
    go.say(hello.as_bytes());
    assert!(go.hears()["result"].is_object());
    assert_eq!(go.hears()["data"]["usb"], "1532:ff01");
    let all = computer.wanted().concat();
    assert!(all.contains(&MOUSE) && !all.contains(&KEYBOARD));
}

#[test]
fn a_device_that_hangs_while_it_is_listed_hides_no_other() {
    let (mouse, other) = (mouse([1, 2]), read_only_mouse());
    mouse.unplug();
    other.unplug();
    let all = [keyboard([1, 3]), mouse.clone(), other.clone()];
    let mut bench = Bench::that_gives_up_a_list(&all).with_a_color();
    bench.computer.list_hangs_at(Some(MOUSE));
    mouse.plug_in();
    other.plug_in();
    bench.tells_all("devices_changed");
    assert_eq!(bench.found()["data"]["usb"], "1532:ff03");
    other.unplug();
    let id = bench.tells_all("devices_changed");
    bench.gone("u2");
    assert!(bench.answer(id)["result"].is_object());
    let id = bench.apply(U1, colors(2));
    assert!(bench.answer(id)["result"].is_object());
    assert_eq!(bench.alive()["units"], 1);
    let alone = |wanted: &&Vec<UsbId>| **wanted == [MOUSE];
    assert_eq!(bench.computer.wanted().iter().filter(alone).count(), 1);
    bench.computer.list_hangs_at(None);
    assert_eq!(bench.found()["data"]["usb"], "1532:ff01");
}

fn with_a_slow_mouse(mouse: &Pretend) -> Bench {
    mouse.unplug();
    let mut bench = Bench::with(std::slice::from_ref(mouse), |take| {
        Program::without_makers(take)
            .with_maker(razer_toys())
            .with_list_within(A_LIST)
    });
    let id = bench.tells_all("devices_changed");
    bench.answer(id);
    bench.computer.list_takes_at(MOUSE, A_LIST * 3 / 2);
    bench
}

#[test]
fn a_device_that_is_always_slow_to_be_listed_is_found_and_seen_to_go() {
    let mouse = mouse([1, 2]);
    let mut bench = with_a_slow_mouse(&mouse);
    let (lists, numbers) = (bench.computer.lists(), bench.computer.wanted()[0].len());
    mouse.plug_in();
    bench.tells_all("devices_changed");
    assert_eq!(bench.found()["data"]["usb"], "1532:ff01");
    mouse.unplug();
    bench.tells_all("devices_changed");
    bench.gone("u1");
    bench.later(Duration::from_secs(1));
    while bench.go.hears_within(10 * A_LIST).is_some() {}
    let rounds = (bench.computer.lists() - lists).div_ceil(1 + numbers);
    assert!((2..=3).contains(&rounds), "{rounds} rounds");
}

#[test]
fn a_change_while_a_slow_device_is_listed_is_seen_after_it() {
    let mouse = mouse([1, 2]);
    let mut bench = with_a_slow_mouse(&mouse);
    mouse.plug_in();
    let first = bench.tells_all("devices_changed");
    let alone = [MOUSE];
    until("it is listed alone", || {
        bench
            .computer
            .wanted()
            .iter()
            .any(|wanted| *wanted == alone)
    });
    mouse.unplug();
    let second = bench.tells_all("devices_changed");
    let (mut answers, mut is_found) = (0, false);
    while answers < 2 || !is_found {
        let line = bench.hears();
        is_found |= line["event"] == "found";
        if [first, second].iter().any(|id| line["id"] == *id) {
            assert!(line["result"].is_object(), "{line}");
            answers += 1;
        }
    }
    bench.later(LISTS_APART);
    bench.gone("u1");
}

#[test]
fn a_device_in_use_that_hangs_while_it_is_listed_stays_and_goes_on() {
    let mut bench = Bench::that_gives_up_a_list(&[keyboard([1, 3])]).with_a_color();
    bench.computer.list_hangs_at(Some(KEYBOARD));
    for rev in [2, 3] {
        let id = bench.tells_all("devices_changed");
        assert!(bench.answer(id)["result"].is_object());
        let id = bench.apply(U1, colors(rev));
        assert!(bench.answer(id)["result"].is_object());
        assert_eq!(bench.alive()["units"], 1);
    }
    bench.computer.list_hangs_at(None);
}

#[test]
fn no_more_than_four_changes_wait_and_the_last_is_still_seen() {
    let mouse = mouse([1, 2]);
    mouse.unplug();
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.computer.list_hangs(true);
    let lists = bench.computer.lists();
    let mut ids = vec![bench.tells_all("devices_changed")];
    until("it lists", || bench.computer.lists() > lists);
    ids.extend((0..9).map(|_| bench.tells_all("devices_changed")));
    for id in &ids[4..] {
        assert_eq!(code(&bench.answer(*id)), "busy");
    }
    mouse.plug_in();
    bench.computer.list_hangs(false);
    bench.later(Duration::from_millis(250));
    bench.found();
    assert!(bench.computer.lists() <= lists + 3);
}

#[test]
fn a_call_with_an_id_that_is_still_open_is_wrong() {
    let mut bench = Bench::new(&[]);
    bench.computer.list_hangs(true);
    let first = bench.tells_all("devices_changed");
    let line = format!(r#"{{"id":{first},"call":"ping","within":1000,"args":{{}}}}"#);
    bench.go.say(line.as_bytes());
    assert_eq!(code(&bench.answer(first)), "bad_args");
    bench.computer.list_hangs(false);
    bench.later(Duration::from_millis(250));
    assert!(bench.answer(first)["result"].is_object());
}

#[test]
fn a_change_during_a_list_is_answered_after_a_new_list() {
    let mouse = mouse([1, 2]);
    mouse.unplug();
    let mut bench = Bench::new(std::slice::from_ref(&mouse));
    bench.computer.list_hangs(true);
    let lists = bench.computer.lists();
    let first = bench.tells_all("devices_changed");
    until("it lists", || bench.computer.lists() == lists + 1);
    let second = bench.tells_all("devices_changed");
    bench.settled();
    bench.computer.list_hangs(false);
    assert!(bench.answer(first)["result"].is_object());
    assert!(bench.answer(second)["result"].is_object());
    assert_eq!(bench.computer.lists(), lists + 2);
}

#[test]
fn a_list_that_fails_takes_no_device_away() {
    let mut bench = Bench::lit(&[keyboard([1, 3])]);
    bench.computer.list_fails(true);
    let id = bench.tells_all("devices_changed");
    assert_eq!(code(&bench.answer(id)), "failed");
    assert_eq!(bench.alive()["units"], 1);
    let id = bench.apply(U1, colors(2));
    assert!(bench.answer(id)["result"].is_object());
}

#[test]
fn only_the_families_that_hello_names_are_found() {
    let computer = Computer::new(&[keyboard([1, 3]), Toy::plug()]);
    let devices = computer.devices();
    let program = Program::without_makers(move || Ok(devices.clone()))
        .with_maker(razer_toys())
        .with_maker(Toy::default());
    let mut go = Go::with(program);
    go.say(HELLO.replace(r#"["razer"]"#, r#"["toy"]"#).as_bytes());
    assert_eq!(go.hears()["result"]["families"], json!(["razer", "toy"]));
    assert_eq!(go.hears()["data"]["key"], "toy");
    go.say(ping(2).as_bytes());
    assert_eq!(go.hears()["result"]["units"], 1);
}

#[test]
fn a_list_asks_only_for_the_numbers_of_the_families_in_hello() {
    let computer = Computer::new(&[keyboard([1, 3]), Toy::plug()]);
    let devices = computer.devices();
    let program = Program::without_makers(move || Ok(devices.clone()))
        .with_maker(razer_toys())
        .with_maker(Toy::default());
    let mut go = Go::with(program);
    go.say(HELLO.as_bytes());
    assert_eq!(go.hears()["result"]["families"], json!(["razer", "toy"]));
    assert_eq!(go.hears()["data"]["kind"], "keyboard");
    let wanted = [vec![MOUSE, KEYBOARD, READ_ONLY_MOUSE]];
    assert_eq!(computer.wanted(), wanted);
}

#[test]
fn a_family_with_a_wrong_file_is_named_and_finds_nothing() {
    let computer = Computer::new(&[keyboard([1, 3]), Toy::plug()]);
    let devices = computer.devices();
    let wrong = FamilyMaker::<Razer>::with(Models::made_up(&[("a file", "nonsense")]));
    let program = Program::without_makers(move || Ok(devices.clone())).with_maker(wrong);
    let mut go = Go::with(program);
    go.say(HELLO.as_bytes());
    go.hears();
    let text = go.hears()["data"]["text"].to_string();
    assert!(text.contains("no device of razer can be used"), "{text}");
    assert!(text.contains("a file"), "{text}");
    until("it lists", || computer.lists() == 1);
    go.say(ping(2).as_bytes());
    assert_eq!(go.hears()["result"]["units"], 0);
    assert_eq!(computer.wanted(), [vec![]]);
}

#[test]
fn a_family_with_a_wrong_file_hides_no_device_of_another() {
    let computer = Computer::new(&[Toy::plug()]);
    let devices = computer.devices();
    let wrong = FamilyMaker::<Razer>::with(Models::made_up(&[("a file", "nonsense")]));
    let program = Program::without_makers(move || Ok(devices.clone()))
        .with_maker(wrong)
        .with_maker(Toy::default());
    let mut go = Go::with(program);
    go.say(
        HELLO
            .replace(r#"["razer"]"#, r#"["razer","toy"]"#)
            .as_bytes(),
    );
    go.hears();
    let text = go.hears()["data"]["text"].to_string();
    assert!(text.contains("no device of razer can be used"), "{text}");
    assert_eq!(go.hears()["data"]["key"], "toy");
    go.say(ping(2).as_bytes());
    assert_eq!(go.hears()["result"]["units"], 1);
}
#[test]
fn every_status_after_a_press_too_many_is_that_of_its_device() {
    let mut bench = Bench::new(&[Toy::plug()]);
    bench.found();
    bench.uses(U1);
    bench.ready("u1", None);
    bench.apply(U1, colors(7));
    let ready = bench.ready("u1", Some(7));
    let first = ready["n"].as_u64().unwrap() + 1;
    let most = u64::try_from(PRESSES).unwrap();
    for at in 0..=most + 2 {
        bench.toy.press(5, at % 2 == 0);
    }
    let press = |line: &Value| line["event"] == "press";
    for n in first..first + most {
        assert_eq!(bench.wait_for("press", press)["n"], n);
    }
    let status = bench.wait_for("event", |line| line["event"] == "status");
    assert_eq!(status["n"], first + most + 1);
    assert_eq!(status["data"], ready["data"]);
    bench.settled();
    bench.later(Duration::from_secs(1));
    bench.toy.press(5, true);
    let next = bench.wait_for("event", |line| {
        line["event"].is_string() && line["event"] != "log"
    });
    assert_eq!(
        (&next["event"], &next["n"]),
        (&json!("press"), &json!(first + most + 4))
    );
}

#[test]
fn a_press_of_a_use_that_is_over_or_paused_is_not_said() {
    let mut bench = Bench::new(&[Toy::plug()]);
    bench.found();
    bench.uses(U1);
    let ready = bench.ready("u1", None);
    let id = bench.tells("pause", U1);
    bench.answer(id);
    bench.toy.press(5, true);
    let id = bench.tells("resume", U1);
    bench.answer(id);
    let again = bench.ready("u1", None);
    let between = again["n"].as_u64().unwrap() - ready["n"].as_u64().unwrap();
    assert_eq!(between, 3, "paused, opening and ready");
}
