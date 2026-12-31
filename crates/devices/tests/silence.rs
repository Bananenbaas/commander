// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::thread;
use std::time::Duration;

use common::bench::Bench;
use common::toy::Toy;
use common::{Go, razer_toys, until};
use devices::{FamilyMaker, Program};
use family::{Brand, Models};
use family_nzxt::Nzxt;
use family_razer::Razer;
use model::UsbId;
use serde_json::json;
use sim::{Computer, Pretend};

const U1: (&str, u64) = ("u1", 1);
const ALMOST_TOO_LONG: Duration = Duration::from_millis(800);
const A_SLOW_LOOK: Duration = Duration::from_millis(400);

fn hangs_while_it_opens(silence: Option<Duration>) -> Bench {
    let mut bench = Bench::new(&[Toy::plug()]);
    if let Some(silence) = silence {
        bench.toy.may_be_silent(silence);
    }
    bench.found();
    bench.toy.hangs_in("open");
    bench.uses(U1);
    until("it opens", || bench.toy.did() == ["open"]);
    bench
}

fn says_nothing_for(bench: &mut Bench, time: Duration) {
    bench.later(time);
    let id = bench.tells_all("ping");
    loop {
        let line = bench.go.hears();
        if line["id"] == id {
            return;
        }
        assert_ne!(line["data"]["state"], "silent", "{line}");
    }
}

fn slow_one(family: &str) -> (Pretend, UsbId, &'static str, Duration) {
    match family {
        "razer" => {
            let mouse = sim::razer::mouse([1, 2]);
            (mouse, sim::razer::MOUSE, "logo", Razer::PACE.within)
        }
        "nzxt" => {
            let channels = [sim::nzxt::FAN, sim::nzxt::NOTHING, sim::nzxt::NOTHING];
            let small = sim::nzxt::small(channels);
            (small, sim::nzxt::SMALL, "channel-1", Nzxt::PACE.within)
        }
        _ => panic!("a slow device of {family} has to be here too"),
    }
}

fn is_never_silent(family: &'static str, slow_beside: bool) {
    let (device, usb, zone, within) = slow_one(family);
    assert!(ALMOST_TOO_LONG < within);
    device.transfers_take(ALMOST_TOO_LONG);
    let computer = Computer::new(std::slice::from_ref(&device));
    if slow_beside {
        computer.list_takes_at(usb, ALMOST_TOO_LONG);
        computer.programs_take(A_SLOW_LOOK);
    }
    let devices = computer.devices();
    let program = Program::without_makers(move || Ok(devices.clone()))
        .with_maker(razer_toys())
        .with_maker(FamilyMaker::<Nzxt>::with(Models::made_up(sim::nzxt::TOYS)));
    let mut go = Go::with(program);
    let hello = json!({"protocol": 1, "log": "error", "families": [family]});
    let hello = json!({"id": 1, "call": "hello", "within": 15_000, "args": hello});
    go.say(hello.to_string().as_bytes());
    while go.hears()["event"] != "found" {}
    let of = |id: u64, call: &str, within: u32, args| {
        let line = json!({"id": id, "call": call, "within": within, "args": args});
        let mut line = line;
        (line["unit"], line["gen"]) = (json!("u1"), json!(1));
        line.to_string()
    };
    go.say(of(2, "use", 2000, json!({})).as_bytes());
    let zones = json!([{"id": zone, "effect": "color", "colors": ["#ff0000"]}]);
    let red = json!({"rev": 1, "parts": [{"part": "lighting", "zones": zones}]});
    let mut asked = false;
    loop {
        let line = go.hears();
        let state = &line["data"]["state"];
        assert_ne!(state, "silent", "{family} is healthy: {line}");
        if state == "ready" && !asked {
            asked = true;
            go.say(of(3, "apply", 60_000, red.clone()).as_bytes());
        }
        if line["id"] == 3 {
            assert!(line["result"].is_object(), "{line}");
            return;
        }
    }
}

fn no_family_is_ever_silent(slow_beside: bool) {
    let known = Program::new(|| Ok(Computer::with(&[]))).families();
    thread::scope(|scope| {
        for family in known {
            scope.spawn(move || is_never_silent(family, slow_beside));
        }
    });
}

#[test]
fn a_healthy_device_that_takes_almost_all_its_time_is_never_silent() {
    no_family_is_ever_silent(false);
}

#[test]
fn a_healthy_device_is_never_silent_when_the_list_and_the_looks_are_slow_too() {
    no_family_is_ever_silent(true);
}

#[test]
fn a_device_counts_as_silent_after_a_second_or_after_the_time_its_maker_gives() {
    for (silence, waits, more) in [(None, 900, 200), (Some(Duration::from_secs(4)), 3500, 700)] {
        let mut bench = hangs_while_it_opens(silence);
        says_nothing_for(&mut bench, Duration::from_millis(waits));
        bench.later(Duration::from_millis(more));
        bench.state("u1", "silent");
        bench.toy.goes_on();
    }
}

#[test]
fn a_device_that_waits_for_its_own_last_transfer_is_silent_only_after_that_same_time() {
    let mut bench = hangs_while_it_opens(Some(Duration::from_secs(4)));
    bench.tells("pause", U1);
    let id = bench.tells("resume", U1);
    bench.answer(id);
    says_nothing_for(&mut bench, Duration::from_millis(3500));
    bench.later(Duration::from_millis(700));
    bench.state("u1", "silent");
    bench.toy.goes_on();
}
