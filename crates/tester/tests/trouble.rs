// SPDX-License-Identifier: GPL-2.0-or-later

mod bench;

use std::time::Duration;

use bench::{Bench, COLORS, QUESTIONS, colors, sent, yes};
use sim::Fault;
use sim::razer::keyboard;

const WAY_BACK: &str = "To get your old lighting back, unplug the keyboard and plug it in again";
const NOTHING_CHANGED: &str = "The test didn't change anything on your devices.";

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
            "The Razer BlackWidow V4 hasn't answered for 0 seconds, so the test won't send \
             anything more. Unplug it. If nothing happens then, you can close this window. The \
             report is saved up to this point.\n",
            "The Razer BlackWidow V4 didn't answer as expected, so the test skips this device.\n",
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
    for fault in [Fault::Busy, Fault::NoAnswer] {
        let first = 2 * QUESTIONS + 4;
        let keyboard = keyboard([1, 3]);
        keyboard.fault_at(first, fault);
        let bench = Bench::with(&keyboard);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        assert!(bench.screen().contains(
            "didn't accept that color. The test will connect to it again and start this part over."
        ));
        assert!(
            bench
                .report()
                .contains("  the key lighting: the colors were right\n")
        );

        let keyboard = sim::razer::keyboard([1, 3]);
        keyboard.fault_at(first, fault);
        keyboard.fault_at(first + 3, fault);
        let bench = Bench::with(&keyboard);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        let report = bench.report();
        assert!(
            report.contains("  the key lighting: the device didn't accept the color\n"),
            "{report}"
        );
        assert_eq!(colors(&keyboard), 0);
    }
}

#[test]
fn a_wrong_answer_at_any_question_ends_the_test_without_a_color() {
    for fault in [
        Fault::NoAnswer,
        Fault::ShortAnswer,
        Fault::ChangedAnswer,
        Fault::OldAnswer,
    ] {
        for question in 0..QUESTIONS {
            let keyboard = keyboard([1, 3]);
            keyboard.fault_at(2 * question + 1, fault);
            let bench = Bench::with(&keyboard);
            assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
            assert_eq!(sent(&keyboard).len(), question + 1, "{fault:?}");
            let screen = bench.screen();
            assert!(screen.contains(
                "The Razer BlackWidow V4 didn't answer as expected, so the test skips this device."
            ));
            let report = bench.report();
            assert!(
                report.contains("  Skipped because the answer was unexpected: the key lighting.\n"),
                "{report}"
            );
        }
    }
}
