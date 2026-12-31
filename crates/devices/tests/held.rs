// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::sync::atomic::{AtomicUsize, Ordering::SeqCst};
use std::time::Duration;

use common::bench::{Bench, LISTS_APART, colors};
use common::{code, until};
use devices::SILENCE;
use family::Brand;
use family_razer::Razer;
use hid::{Failure, Setting};
use serde_json::json;
use sim::razer::{KEYBOARD, answered, keyboard};
use sim::{Fault, Pretend};

const U1: (&str, u64) = ("u1", 1);
const FRAME: usize = 9;
const SYNAPSE: &str = "RazerAppEngine.exe";
const LOOK: Duration = Duration::from_secs(2);
const HANGS: Duration = SILENCE
    .saturating_add(Razer::PACE.pause)
    .saturating_add(Razer::PACE.within);

fn one(keyboard: &Pretend) -> &[Pretend] {
    std::slice::from_ref(keyboard)
}

#[test]
fn a_device_beside_synapse_is_held_and_lit_with_the_last_settings_when_it_ends() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::new(one(&keyboard));
    bench.computer.starts(SYNAPSE);
    bench.found();
    bench.uses(U1);
    let held = bench.state("u1", "held");
    let synapse = json!([{"reason": "maker_software", "name": "Razer Synapse"}]);
    assert_eq!(held["data"]["reasons"], synapse);
    for rev in [1, 2] {
        let id = bench.apply(U1, colors(rev));
        let answer = bench.answer(id);
        assert_eq!(code(&answer), "held");
        assert_eq!(answer["error"]["detail"], "Razer Synapse");
    }
    let lists = bench.computer.lists();
    bench.later(5 * LOOK);
    assert_eq!(bench.computer.lists(), lists);
    assert_eq!((keyboard.steps(), keyboard.open_handles()), (0, 0));
    bench.computer.ends(SYNAPSE);
    bench.later(LOOK);
    bench.ready("u1", Some(2));
    assert_eq!(keyboard.sent().len(), 1 + FRAME);
}

#[test]
fn synapse_that_starts_later_gets_the_device_within_two_seconds() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    bench.later(3 * LOOK);
    let sent = keyboard.sent().len();
    assert_eq!(sent, 1 + FRAME);
    bench.computer.starts(SYNAPSE);
    bench.later(LOOK);
    let held = bench.state("u1", "held");
    assert!(held["data"]["rev"].is_null());
    assert_eq!(keyboard.open_handles(), 0);
    bench.later(5 * LOOK);
    assert_eq!(keyboard.sent().len(), sent);
    bench.computer.ends(SYNAPSE);
    bench.later(LOOK);
    bench.ready("u1", Some(1));
    assert_eq!(keyboard.sent().len(), 2 * sent);
}

#[test]
fn synapse_that_starts_halfway_a_frame_ends_it_and_the_frame_is_made_again() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let (computer, packets) = (bench.computer.clone(), AtomicUsize::new(0));
    keyboard.answers(move |question| {
        if packets.fetch_add(1, SeqCst) == 3 {
            computer.starts(SYNAPSE);
        }
        answered(question, [1, 3])
    });
    let sent = keyboard.sent().len();
    let id = bench.apply(U1, colors(2));
    bench.state("u1", "held");
    assert_eq!(code(&bench.answer(id)), "held");
    assert_eq!(keyboard.sent().len(), sent + 4);
    bench.computer.ends(SYNAPSE);
    bench.later(LOOK);
    bench.ready("u1", Some(2));
    assert_eq!(keyboard.sent().len(), sent + 4 + 1 + FRAME);
}

#[test]
fn windows_lighting_holds_the_device_also_when_nobody_set_it() {
    for setting in [Setting::On, Setting::NotSet] {
        let keyboard = keyboard([1, 3]);
        keyboard.has_lamps();
        let mut bench = Bench::new(one(&keyboard));
        bench.computer.sets_lighting(None, setting);
        bench.found();
        bench.uses(U1);
        let held = bench.state("u1", "held");
        assert_eq!(
            held["data"]["reasons"],
            json!([{"reason": "windows_lighting"}])
        );
        assert_eq!(keyboard.steps(), 0);
        bench.computer.sets_lighting(Some(KEYBOARD), Setting::Off);
        bench.later(LOOK);
        bench.ready("u1", None);
    }
}

#[test]
fn programs_that_cannot_be_listed_hold_the_device_without_a_reason() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::new(one(&keyboard));
    bench.computer.hides_its_programs();
    bench.found();
    bench.uses(U1);
    assert_eq!(bench.state("u1", "held")["data"]["reasons"], json!([]));
    assert_eq!(keyboard.steps(), 0);
}

#[test]
fn a_device_that_is_unplugged_at_any_step_is_gone_and_can_be_used_again() {
    let steps = 2 + FRAME;
    for step in 0..steps {
        let keyboard = keyboard([1, 3]);
        keyboard.fault_at(step, Fault::Unplugged);
        let mut bench = Bench::new(one(&keyboard));
        bench.found();
        bench.uses(U1);
        bench.apply(U1, colors(1));
        bench.gone("u1");
        until("it is let go", || bench.is_free(KEYBOARD));
        assert_eq!(keyboard.open_handles(), 0);
        assert_eq!(keyboard.steps(), step + 1);
        bench.later(LISTS_APART);
        let id = bench.tells_all("devices_changed");
        bench.answer(id);
        keyboard.plug_in();
        let id = bench.tells_all("devices_changed");
        assert_eq!(bench.found()["unit"], "u2");
        bench.answer(id);
        bench.uses(("u2", 2));
        bench.apply(("u2", 2), colors(1));
        bench.ready("u2", Some(1));
    }
}

#[test]
fn an_unplugged_device_that_windows_calls_something_else_is_gone_too() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(4, Fault::UnpluggedAs(Failure::Code(31)));
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    bench.apply(U1, colors(1));
    bench.state("u1", "silent");
    bench.later(LISTS_APART);
    bench.gone("u1");
}

#[test]
fn a_device_without_an_answer_is_tried_a_few_times_and_then_left_alone() {
    let keyboard = keyboard([1, 3]);
    (0..100).for_each(|step| keyboard.fault_at(step, Fault::NoAnswer));
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    bench.state("u1", "silent");
    let id = bench.apply(U1, colors(1));
    assert_eq!(code(&bench.answer(id)), "no_answer");
    assert_eq!(keyboard.steps(), 1);
    for (wait, steps) in [(1, 1), (1, 2), (9, 2), (1, 3), (29, 3), (1, 4), (60, 4)] {
        bench.later(Duration::from_secs(wait));
        assert_eq!(keyboard.steps(), steps, "after {wait} s more");
    }
    let id = bench.tells_all("devices_changed");
    bench.answer(id);
    bench.settled();
    assert_eq!(keyboard.steps(), 5);
}

#[test]
fn a_device_that_answers_again_is_lit() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(5, Fault::NoAnswer);
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    let id = bench.apply(U1, colors(1));
    bench.state("u1", "silent");
    assert_eq!(code(&bench.answer(id)), "no_answer");
    bench.later(LOOK);
    bench.ready("u1", Some(1));
}

#[test]
fn a_device_that_hangs_is_silent_and_the_others_go_on() {
    let (hangs, works) = (keyboard([1, 3]), common::toy::Toy::plug());
    let mouse = sim::razer::mouse([1, 2]);
    let mut bench = Bench::new(&[hangs.clone(), works, mouse]);
    for _ in 0..3 {
        bench.found();
    }
    let (toy, mouse, stuck) = (("u1", 1), ("u2", 2), ("u3", 3));
    for of in [toy, mouse, stuck] {
        bench.uses(of);
        bench.ready(of.0, None);
    }
    hangs.fault_at(5, Fault::CancelNeverEnds);
    let id = bench.apply(stuck, colors(1));
    until("it hangs", || hangs.steps() == 6);
    bench.settled();
    bench.later(HANGS);
    bench.state("u3", "silent");
    assert_eq!(code(&bench.answer(id)), "no_answer");
    for rev in 1..=5 {
        let id = bench.apply(toy, colors(rev));
        assert!(bench.answer(id)["result"].is_object());
        let start = std::time::Instant::now();
        assert_eq!(bench.alive()["units"], 3);
        assert!(start.elapsed() < Duration::from_secs(1));
    }
    let id = bench.tells("release", mouse);
    assert!(bench.answer(id)["result"].is_object());

    let id = bench.tells("release", stuck);
    bench.state("u3", "stopping");
    bench.later(Duration::from_secs(4));
    bench.state("u3", "still_stopping");
    assert_eq!(code(&bench.answer(id)), "no_answer");
    assert!(!bench.is_free(KEYBOARD));
    let again = bench.tells("use", ("u3", 4));
    assert_eq!(code(&bench.answer(again)), "busy");
    let id = bench.tells("release", stuck);
    hangs.let_go();
    bench.state("u3", "closed");
    assert!(bench.answer(id)["result"].is_object());
    assert!(bench.is_free(KEYBOARD));
    assert_eq!(hangs.steps(), 6);
}

#[test]
fn a_device_that_hung_and_lets_go_is_opened_again_after_a_while() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(5, Fault::CancelNeverEnds);
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    bench.apply(U1, colors(1));
    until("it hangs", || keyboard.steps() == 6);
    bench.settled();
    bench.later(HANGS);
    bench.state("u1", "silent");
    keyboard.let_go();
    until("it is closed", || keyboard.open_handles() == 0);
    assert_eq!(keyboard.steps(), 6);
    bench.settled();
    bench.later(LOOK);
    bench.ready("u1", Some(1));
}

#[test]
fn a_program_that_ends_does_not_wait_for_a_device_that_hangs() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(5, Fault::CancelNeverEnds);
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    let apply = bench.apply(U1, colors(1));
    until("it hangs", || keyboard.steps() == 6);
    let release = bench.tells("release", U1);
    let id = bench.call("stop", None, json!({"why": "quit"}));
    assert_eq!(code(&bench.answer(apply)), "stopping");
    bench.alive();
    bench.passes(Duration::from_secs(1));
    assert_eq!(code(&bench.answer(release)), "stopping");
    assert!(bench.answer(id)["result"].is_object());
    assert_eq!(bench.go.ended(), devices::Ended::Stopped);
    keyboard.let_go();
    until("the thread ends", || bench.is_free(KEYBOARD));
    assert_eq!(keyboard.steps(), 6);
}

#[test]
fn a_handle_that_cannot_be_closed_is_said_and_never_opened_twice() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    keyboard.fails_to_close();
    for _ in 0..2 {
        let id = bench.tells("release", U1);
        assert_eq!(code(&bench.answer(id)), "failed");
    }
    let id = bench.tells("use", ("u1", 2));
    assert_eq!(code(&bench.answer(id)), "busy");
    assert_eq!(keyboard.open_handles(), 1);
}

#[test]
fn two_alike_are_refused_until_one_is_gone() {
    let (keyboard, other) = (keyboard([1, 3]), keyboard([1, 3]));
    let mut bench = Bench::new(&[keyboard.clone(), other.clone()]);
    bench.found();
    bench.uses(U1);
    let refused = bench.state("u1", "refused");
    assert_eq!(refused["data"]["reasons"], json!([{"reason": "two_alike"}]));
    let id = bench.apply(U1, colors(1));
    assert_eq!(code(&bench.answer(id)), "refused");
    other.unplug();
    let id = bench.tells_all("devices_changed");
    bench.answer(id);
    bench.ready("u1", Some(1));
    assert_eq!(bench.alive()["units"], 1);
    assert_eq!(other.steps(), 0);
}

#[test]
fn a_second_one_that_is_plugged_in_stops_the_first_until_one_is_left() {
    let (keyboard, other) = (keyboard([1, 3]), keyboard([1, 3]));
    other.unplug();
    let mut bench = Bench::lit(&[keyboard.clone(), other.clone()]);
    let steps = keyboard.steps();
    other.plug_in();
    let id = bench.tells_all("devices_changed");
    let refused = bench.state("u1", "refused");
    assert_eq!(refused["data"]["reasons"], json!([{"reason": "two_alike"}]));
    bench.answer(id);
    let id = bench.apply(U1, colors(2));
    assert_eq!(code(&bench.answer(id)), "refused");
    bench.later(Duration::from_secs(60));
    assert_eq!((keyboard.steps(), other.steps()), (steps, 0));
    assert_eq!((keyboard.open_handles(), other.open_handles()), (0, 0));
    other.unplug();
    bench.tells_all("devices_changed");
    bench.ready("u1", Some(2));
    assert_eq!(other.steps(), 0);
}

#[test]
fn after_a_handle_that_cannot_be_closed_no_sleep_says_done() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    keyboard.fails_to_close();
    let id = bench.tells("pause", U1);
    assert_eq!(code(&bench.answer(id)), "failed");
    for unplugged in [false, true] {
        if unplugged {
            keyboard.unplug();
            bench.tells_all("devices_changed");
            bench.gone("u1");
        }
        let id = bench.tells_all("sleep");
        assert_eq!(code(&bench.answer(id)), "failed");
        bench.tells_all("wake");
    }
}

#[test]
fn quick_changes_give_a_device_without_an_answer_no_more_tries() {
    let keyboard = keyboard([1, 3]);
    (0..100).for_each(|step| keyboard.fault_at(step, Fault::NoAnswer));
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    bench.state("u1", "silent");
    for (seconds, steps) in [
        (1, 1),
        (3, 2),
        (12, 3),
        (32, 4),
        (22, 4),
        (4, 5),
        (25, 5),
        (4, 6),
    ] {
        for _ in 0..seconds {
            let id = bench.tells_all("devices_changed");
            bench.answer(id);
            bench.later(Duration::from_millis(750));
        }
        assert_eq!(keyboard.steps(), steps, "after {seconds} s more");
    }
}

#[test]
fn a_device_that_is_back_while_its_old_thread_hangs_waits_for_that_thread() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let steps = keyboard.steps();
    keyboard.fault_at(steps, Fault::CancelNeverEnds);
    bench.apply(U1, colors(2));
    until("it hangs", || keyboard.steps() == steps + 1);
    keyboard.unplug();
    bench.tells_all("devices_changed");
    bench.gone("u1");
    keyboard.plug_in();
    bench.tells_all("devices_changed");
    bench.found();
    bench.uses(("u2", 2));
    let id = bench.apply(("u2", 2), colors(1));
    bench.settled();
    bench.later(HANGS);
    bench.state("u2", "silent");
    assert_eq!(code(&bench.answer(id)), "no_answer");
    bench.later(Duration::from_secs(60));
    assert_eq!(keyboard.steps(), steps + 1);
    keyboard.let_go();
    bench.ready("u2", Some(1));
}

fn moves(from: &Pretend, to: &Pretend, bench: &mut Bench) {
    from.unplug();
    to.plug_in();
    let id = bench.tells_all("devices_changed");
    bench.gone("u1");
    assert_eq!(bench.found()["unit"], "u2");
    bench.answer(id);
}

#[test]
fn the_second_of_two_alike_never_gets_the_settings_of_the_first() {
    let (keyboard, other) = (keyboard([1, 3]), keyboard([1, 3]));
    other.unplug();
    let mut bench = Bench::lit(&[keyboard.clone(), other.clone()]);
    other.plug_in();
    let id = bench.tells_all("devices_changed");
    bench.state("u1", "refused");
    bench.answer(id);
    moves(&keyboard, &other, &mut bench);
    bench.later(Duration::from_secs(60));
    assert_eq!((other.steps(), other.open_handles()), (0, 0));
    bench.uses(("u2", 2));
    bench.ready("u2", None);
    assert_eq!(other.sent().len(), 1);
}

#[test]
fn a_paused_device_that_moves_is_another_one_and_nothing_is_remembered_of_it() {
    let (keyboard, other) = (keyboard([1, 3]), keyboard([1, 3]));
    other.unplug();
    let mut bench = Bench::lit(&[keyboard.clone(), other.clone()]);
    let id = bench.tells("pause", U1);
    bench.answer(id);
    moves(&keyboard, &other, &mut bench);
    let id = bench.tells("resume", U1);
    assert_eq!(code(&bench.answer(id)), "not_connected");
    bench.later(Duration::from_secs(5));
    assert_eq!(other.steps(), 0);
}

#[test]
fn a_firmware_nobody_tried_goes_away_with_the_device_it_is_of() {
    let (wrong, good) = (keyboard([9, 9]), keyboard([1, 3]));
    good.unplug();
    let mut bench = Bench::new(&[wrong.clone(), good.clone()]);
    bench.found();
    bench.uses(U1);
    let ready = bench.ready("u1", None);
    assert_eq!(ready["data"]["firmware"], "9.9");
    assert_eq!(ready["data"]["reasons"], json!([{"reason": "firmware"}]));
    moves(&wrong, &good, &mut bench);
    bench.uses(("u2", 2));
    let ready = bench.ready("u2", None);
    assert_eq!(ready["data"]["firmware"], "1.3");
    assert_eq!(ready["data"]["reasons"], json!([]));
    bench.apply(("u2", 2), colors(1));
    bench.ready("u2", Some(1));
}

fn comes_back_unseen_with(firmware: [u8; 2], keyboard: &Pretend, bench: &mut Bench) {
    bench.computer.starts(SYNAPSE);
    bench.later(LOOK);
    bench.state("u1", "held");
    keyboard.unplug();
    keyboard.answers(move |question| answered(question, firmware));
    keyboard.plug_in();
    let id = bench.tells_all("devices_changed");
    bench.answer(id);
    let id = bench.apply(U1, colors(2));
    bench.answer(id);
    bench.computer.ends(SYNAPSE);
    bench.later(LOOK);
}

#[test]
fn a_device_that_was_updated_out_of_sight_tells_its_new_firmware_and_gets_colors() {
    let keyboard = keyboard([9, 9]);
    let mut bench = Bench::new(one(&keyboard));
    bench.found();
    bench.uses(U1);
    assert_eq!(bench.ready("u1", None)["data"]["firmware"], "9.9");
    comes_back_unseen_with([1, 3], &keyboard, &mut bench);
    let ready = bench.ready("u1", None);
    assert_eq!(ready["data"]["firmware"], "1.3");
    assert_eq!(ready["data"]["reasons"], json!([]));
    assert_eq!(keyboard.sent().len(), 2);
    bench.apply(U1, colors(3));
    bench.ready("u1", Some(3));
    assert_eq!(keyboard.sent().len(), 2 + FRAME);
}

#[test]
fn a_device_that_was_updated_out_of_sight_to_firmware_nobody_tried_gets_no_colors() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::lit(one(&keyboard));
    let sent = keyboard.sent().len();
    comes_back_unseen_with([9, 9], &keyboard, &mut bench);
    let ready = bench.ready("u1", None);
    assert_eq!(ready["data"]["firmware"], "9.9");
    assert_eq!(ready["data"]["reasons"], json!([{"reason": "firmware"}]));
    let id = bench.apply(U1, colors(3));
    assert_eq!(code(&bench.answer(id)), "not_allowed");
    assert_eq!(keyboard.sent().len(), sent + 1);
}

#[test]
fn a_device_that_takes_the_place_of_another_before_a_list_is_not_opened() {
    let (keyboard, other) = (keyboard([1, 3]), keyboard([1, 3]));
    other.unplug();
    let mut bench = Bench::lit(&[keyboard.clone(), other.clone()]);
    let id = bench.tells("pause", U1);
    bench.answer(id);
    bench.computer.list_hangs(true);
    let lists = bench.computer.lists();
    bench.tells_all("devices_changed");
    until("it lists", || bench.computer.lists() > lists);
    keyboard.unplug();
    other.plug_in();
    bench.tells("resume", U1);
    until("it wants to open", || bench.computer.lists() > lists + 1);
    bench.computer.list_hangs(false);
    bench.gone("u1");
    assert_eq!(bench.found()["unit"], "u2");
    assert_eq!((other.steps(), other.open_handles()), (0, 0));
}

#[test]
fn a_second_one_with_other_collections_stops_the_first_too() {
    let keyboard = keyboard([1, 3]);
    let other = Pretend::new(KEYBOARD, 3, hid::Reports::default());
    other.unplug();
    let mut bench = Bench::lit(&[keyboard.clone(), other.clone()]);
    let steps = keyboard.steps();
    other.plug_in();
    let id = bench.tells_all("devices_changed");
    let refused = bench.state("u1", "refused");
    assert_eq!(refused["data"]["reasons"], json!([{"reason": "two_alike"}]));
    bench.answer(id);
    bench.apply(U1, colors(2));
    bench.later(Duration::from_secs(60));
    assert_eq!((keyboard.steps(), keyboard.open_handles()), (steps, 0));
}
