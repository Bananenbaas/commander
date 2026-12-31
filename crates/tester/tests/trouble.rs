// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod bench;

use std::time::{Duration, Instant};

use bench::{Bench, COLORS, QUESTIONS, colors, sent, yes};
use hid::{Failure, Stop};
use sim::razer::{answered, keyboard, read_only_mouse};
use sim::{Early, Fault, Pretend, Until};

const WAY_BACK: &str = "To get your old lighting back, start Razer Synapse when the test is done. \
                        Unplugging the keyboard and plugging it in again may also work.";
const NOTHING_CHANGED: &str = "The test didn't change anything on your devices.";

fn questions(device: &Pretend) -> usize {
    sent(device).iter().filter(|p| p[8] >= 0x80).count()
}

#[test]
fn nothing_more_is_sent_to_a_device_that_answered_too_late() {
    let first_color = 2 * QUESTIONS + 2;
    for (step, packets) in [
        (0, 1),
        (1, 1),
        (2 * QUESTIONS - 1, QUESTIONS),
        (first_color - 2, QUESTIONS + 1),
        (first_color + 6, QUESTIONS + 9),
    ] {
        let keyboard = keyboard([1, 3]);
        keyboard.fault_at(step, Fault::CancelNeverEnds);
        keyboard.cant_wait();
        let mut bench = Bench::with(&keyboard);
        bench.patience = Duration::from_millis(200);
        let (screen, device) = (bench.screen.clone(), keyboard.clone());
        let lets_go = std::thread::spawn(move || {
            while !bench::text(&screen).contains("hasn't answered for") {
                std::thread::yield_now();
            }
            device.let_go();
        });
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        lets_go.join().expect("the warning");
        assert_eq!(sent(&keyboard).len(), packets, "{step}");
        let screen = bench.screen();
        for line in [
            "The Razer Toy Keyboard hasn't answered for 0 seconds, so the test won't send \
             anything more. Unplug it. If nothing happens then, you can close this window. The \
             report is saved up to this point.\n",
            "The Razer Toy Keyboard didn't answer as expected, so the test skips this device.\n",
        ] {
            assert_eq!(screen.matches(line).count(), 1, "{step} {screen}");
        }
        let report = bench.report();
        assert!(report.contains("Cause: Windows error 6\n"));
        assert!(report.contains("Cause: no answer in time\n"));
        let changed = packets > QUESTIONS;
        assert_eq!(report.contains(WAY_BACK), changed, "{step}");
        assert_eq!(report.contains(NOTHING_CHANGED), !changed, "{step}");
        assert!(bench.is_let_go());
    }
}

#[test]
fn an_answer_that_comes_after_the_deadline_lets_nothing_more_out() {
    let keyboard = keyboard([1, 3]);
    keyboard.answers(|question| {
        let start = Instant::now();
        while start.elapsed() < Duration::from_millis(1100) {
            std::thread::park_timeout(Duration::from_millis(100));
        }
        answered(question, [1, 3])
    });
    let mut bench = Bench::with(&keyboard);
    bench.patience = Duration::from_millis(800);
    bench.tick = Duration::from_millis(700);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert_eq!(sent(&keyboard).len(), 1);
    assert_eq!(bench.screen().matches("hasn't answered for").count(), 1);
    let report = bench.report();
    assert!(report.contains("Version 1.3\n"), "{report}");
    assert!(report.contains("Cause: no answer in time\n"));
}

fn hangs_at_a_color(full_after: Option<usize>) -> (Bench, String) {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(2 * QUESTIONS + 1, Fault::CancelNeverEnds);
    let mut bench = Bench::with(&keyboard);
    bench.patience = Duration::from_millis(200);
    bench.full_after = full_after;
    let screen = bench.screen.clone();
    let lets_go = std::thread::spawn(move || {
        while !bench::text(&screen).contains("hasn't answered for") {
            std::thread::yield_now();
        }
        let start = Instant::now();
        let mut shown = String::new();
        while !shown.contains(WAY_BACK) && start.elapsed() < Duration::from_secs(5) {
            shown = bench::text(&screen);
        }
        keyboard.let_go();
        shown
    });
    bench.test(|_, screen| yes(screen));
    let shown = lets_go.join().expect("the warning");
    (bench, shown)
}

#[test]
fn a_color_that_hangs_tells_the_way_back_and_what_is_saved_at_once() {
    const SAVED: &str = "The report is saved up to this point.";
    let (bench, shown) = hangs_at_a_color(None);
    assert!(shown.contains(WAY_BACK), "{shown}");
    assert!(shown.contains(SAVED), "{shown}");
    let report = bench.report();
    let mut lines = report.lines();
    let until_then = lines.position(|line| line.contains("hasn't answered for"));
    let (_, shown) = hangs_at_a_color(until_then);
    assert!(shown.contains(WAY_BACK), "{shown}");
    assert!(!shown.contains(SAVED), "{shown}");
    assert!(shown.contains("isn't complete. Cause: "), "{shown}");
}

#[test]
fn a_part_is_started_from_its_first_color_packet() {
    for row in [1, 4] {
        let keyboard = keyboard([1, 3]);
        let stop = Stop::new();
        let (stops, mut rows) = (stop.clone(), 0);
        keyboard.answers(move |question| {
            rows += usize::from(question[8] < 0x80);
            if rows == row {
                stops.stop();
            }
            answered(question, [1, 3])
        });
        let bench = Bench::with(&keyboard);
        bench.test_and_stop(|_, screen| yes(screen), stop);
        assert_eq!(sent(&keyboard).len(), QUESTIONS + row);
        let report = bench.report();
        let started = "  the key lighting: started, but not finished\n";
        assert_eq!(report.matches(started).count(), 2, "{report}");
        assert!(!report.contains("Skipped because"), "{report}");
    }
}

#[test]
fn a_packet_that_was_refused_at_once_is_not_called_sent() {
    for (step, tried) in [(0, 1), (1, 0), (2 * QUESTIONS + 1, 1)] {
        let keyboard = keyboard([1, 3]);
        keyboard.fault_at(step, Fault::Fails(Failure::Code(87)));
        let bench = Bench::with(&keyboard);
        bench.test(|_, screen| yes(screen));
        let report = bench.report();
        let count = |words| report.matches(words).count();
        assert_eq!(count(" sent feature report "), sent(&keyboard).len());
        assert_eq!(count(" tried to send feature report "), tried, "{report}");
        assert_eq!(count(" (failed: Windows error 87)\n"), 1, "{report}");
    }
}

#[test]
fn a_part_without_a_color_packet_that_went_out_is_not_started() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(2 * QUESTIONS, Fault::Unplugged);
    let bench = Bench::with(&keyboard);
    bench.test(|_, screen| {
        let gone = screen.contains("isn't connected anymore");
        gone.then(|| "stop".into()).or_else(|| yes(screen))
    });
    assert!(bench.report().contains("  the key lighting: not tested\n"));
}

#[test]
fn a_mouse_that_stops_answering_is_partly_read() {
    for (step, result) in [(1, "not read"), (3, "partly read"), (15, "partly read")] {
        let mouse = read_only_mouse();
        mouse.fault_at(step, Fault::NoAnswer);
        let bench = Bench::with(&mouse);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        let report = bench.report();
        let line = format!("Razer Toy Read-Only Mouse (1532:ff03): {result}\n");
        assert!(report.contains(&line), "{step}");
        assert!(
            report.contains(&format!("(1532:ff03)\n  {result}\n")),
            "{step}"
        );
    }
}

#[test]
fn a_slow_disk_is_no_device_that_does_not_answer() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::with(&keyboard);
    bench.slow_report = Duration::from_millis(40);
    bench.patience = Duration::from_millis(250);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert_eq!(colors(&keyboard), COLORS);
    assert!(!bench.screen().contains("hasn't answered for"));
}
#[test]
fn a_color_that_is_not_taken_is_tried_once_more() {
    let first = 2 * QUESTIONS + 4;
    for (faults, frames, result) in [
        (&[first][..], COLORS, "the colors were right"),
        (&[first, first + 7], 0, "the device didn't accept the color"),
    ] {
        let keyboard = keyboard([1, 3]);
        for step in faults {
            keyboard.fault_at(*step, Fault::Fails(Failure::Refused));
        }
        let bench = Bench::with(&keyboard);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        let again = "The Razer Toy Keyboard didn't accept that color. The test will connect to \
                     it again and start this part over.\n";
        assert_eq!(bench.screen().matches(again).count(), 1);
        assert_eq!(
            bench.report().matches("Cause: refused\n").count(),
            faults.len()
        );
        let report = bench.report();
        assert!(report.contains(&format!("  the key lighting: {result}\n")));
        assert!(report.contains(WAY_BACK));
        assert_eq!(colors(&keyboard), frames);
        assert_eq!(questions(&keyboard), QUESTIONS + 1);
        assert!(
            bench
                .screen()
                .contains("The Razer Toy Keyboard test is done.\n")
        );
    }
}

#[test]
fn a_color_that_could_not_be_sent_is_not_tried_again() {
    for (fault, cause) in [
        (Fault::NoAnswer, "no answer"),
        (Fault::Busy, "busy"),
        (Fault::Fails(Failure::NotAllowed), "not allowed"),
        (Fault::Fails(Failure::Code(87)), "Windows error 87"),
    ] {
        for packet in [0, 4, 8] {
            let keyboard = keyboard([1, 3]);
            keyboard.fault_at(2 * QUESTIONS + packet, fault);
            let bench = Bench::with(&keyboard);
            assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
            assert_eq!(keyboard.steps(), 2 * QUESTIONS + packet + 1, "{cause}");
            let line = format!(
                "The test couldn't send that color to the Razer Toy Keyboard, so it skips this \
                 part. Cause: {cause}\n"
            );
            assert_eq!(bench.screen().matches(&line).count(), 1, "{cause}");
            let report = bench.report();
            let result = format!("  the key lighting: the color couldn't be sent ({cause})\n");
            assert_eq!(report.matches(&result).count(), 2, "{report}");
            assert!(report.contains(WAY_BACK));
        }
    }
}

#[test]
fn a_device_that_was_unplugged_did_not_refuse_the_color() {
    for failure in [Failure::Refused, Failure::Code(31)] {
        let keyboard = keyboard([1, 3]);
        keyboard.fault_at(2 * QUESTIONS + 4, Fault::UnpluggedAs(failure));
        let bench = Bench::with(&keyboard);
        let device = keyboard.clone();
        let ended = bench.test(move |_, screen| {
            if screen.contains("isn't connected anymore") {
                device.plug_in();
            }
            yes(screen)
        });
        assert_eq!((ended.code, colors(&keyboard)), (0, COLORS));
        assert!(!bench.screen().contains("that color"), "{failure:?}");
    }
}

#[test]
fn a_stop_during_the_last_packet_of_a_color_still_tells_the_way_back() {
    let keyboard = keyboard([1, 3]);
    let stop = Stop::new();
    let stops = stop.clone();
    keyboard.answers(move |question| {
        if question[7..9] == [0x0f, 0x02] {
            stops.stop();
        }
        answered(question, [1, 3])
    });
    let bench = Bench::with(&keyboard);
    assert_eq!(bench.test_and_stop(|_, screen| yes(screen), stop).code, 1);
    assert_eq!(colors(&keyboard), 1);
    let report = bench.report();
    assert!(report.contains(WAY_BACK));
    assert!(!report.contains(NOTHING_CHANGED));
    assert!(report.contains("  the key lighting: started, but not finished\n"));
}

#[test]
fn a_device_that_comes_back_with_another_firmware_keeps_its_results() {
    let keyboard = keyboard([1, 3]);
    let second_color = 2 * QUESTIONS + 9;
    keyboard.fault_at(second_color, Fault::Unplugged);
    let bench = Bench::with(&keyboard);
    let device = keyboard.clone();
    bench.test(move |_, screen| {
        if screen.contains("isn't connected anymore") {
            device.answers(|question| answered(question, [1, 5]));
            device.plug_in();
        }
        yes(screen)
    });
    assert_eq!(colors(&keyboard), 1);
    let report = bench.report();
    assert!(report.contains(WAY_BACK));
    assert!(report.contains("  the key lighting: started, but not finished\n"));
}
#[test]
fn a_wrong_answer_at_any_question_ends_the_test_without_a_color() {
    for fault in [
        Some(Fault::NoAnswer),
        Some(Fault::ShortAnswer),
        Some(Fault::ChangedAnswer),
        None,
    ] {
        for question in 0..QUESTIONS {
            let keyboard = keyboard([1, 3]);
            match fault {
                Some(fault) => keyboard.fault_at(2 * question + 1, fault),
                None => keyboard.late_at(question, Until::Never, Early::AnswerBefore),
            }
            let bench = Bench::with(&keyboard);
            assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
            assert_eq!(sent(&keyboard).len(), question + 1, "{fault:?}");
            let screen = bench.screen();
            assert!(screen.contains(
                "The Razer Toy Keyboard didn't answer as expected, so the test skips this device."
            ));
            let report = bench.report();
            assert!(
                report.contains("  Skipped because the answer was unexpected: the key lighting.\n"),
                "{report}"
            );
        }
    }
}
