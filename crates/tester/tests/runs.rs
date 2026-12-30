// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod bench;

use std::time::Duration;

use bench::{Bench, packets_in, printed, sent, side_by_side, yes};
use hid::Setting;
use sim::razer::{KEYBOARD, MOUSE, answer, answered, keyboard, mouse};
use sim::{Computer, Fault, Pretend};

const COLORS: usize = 4;
const QUESTIONS: usize = 5;
const FIRST_COLOR: usize = 2;

fn answers(number: usize, screen: &str, special: &[(usize, &str)]) -> Option<String> {
    let found = special.iter().find(|(at, _)| *at == number);
    found.map_or_else(|| yes(screen), |(_, answer)| Some(answer.to_string()))
}

fn say(special: &'static [(usize, &str)]) -> impl FnMut(usize, &str) -> Option<String> + Send {
    move |number, screen| answers(number, screen, special)
}

fn colors(device: &Pretend) -> usize {
    sent(device)
        .iter()
        .filter(|p| p[7..9] == [0x0f, 0x02])
        .count()
}

#[test]
fn a_keyboard_goes_through_its_four_colors() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    let ended = bench.test(|_, screen| yes(screen));
    assert_eq!(ended.code, 0, "{}", bench.screen());
    let expected = [printed("1532:0287", "read"), printed("1532:0287", "color")];
    assert_eq!(sent(&keyboard), expected.concat());
    let screen = bench.screen();
    for line in [
        "1. Razer BlackWidow V4 (1532:0287): colors",
        "Up to 4 steps, about 2 minutes. Each step shows one color.",
        "Step 1 of 4: the key lighting turns red. Press Enter to continue, or type stop and press Enter.",
        "Step 4 of 4: the key lighting turns off. Press Enter to continue, or type stop and press Enter.",
        "What did you see on the key lighting?",
        "This test is for one device. It reads information from the device. On some devices, it then changes the colors, one part at a time, and asks what you see.",
        "The test never sends a command that saves anything on the device.",
        "  Change the color of the key lighting: red, green, blue, off",
        "The test is done.",
    ] {
        assert!(screen.lines().any(|l| l == line), "{line}\n\n{screen}");
    }
    assert!(bench.is_let_go());
}

#[test]
fn every_color_is_asked_for_before_it_is_sent() {
    side_by_side(0..COLORS, |at| {
        let keyboard = keyboard([1, 3]);
        let bench = Bench::with(&keyboard);
        let device = keyboard.clone();
        let mut asked = 0;
        bench.test(move |_, screen| {
            if screen.contains("Step ") {
                assert_eq!(colors(&device), asked);
                asked += 1;
                if asked == at + 1 {
                    return Some("stop".into());
                }
            }
            yes(screen)
        });
        assert_eq!(colors(&keyboard), at);
    });
}

#[test]
fn a_stop_at_every_question_ends_the_test_and_lets_the_device_go() {
    let questions = Bench::with(&keyboard([1, 3]))
        .test(|_, screen| yes(screen))
        .questions;
    assert!(questions > COLORS + 3, "{questions}");
    for word in ["stop", " STOP "] {
        side_by_side(0..questions - 1, |at| {
            let keyboard = keyboard([1, 3]);
            let bench = Bench::with(&keyboard);
            let device = keyboard.clone();
            let (tell, told) = std::sync::mpsc::channel();
            let ended = bench.test(move |number, screen| {
                if number == at {
                    tell.send(device.steps()).expect("a listener");
                    return Some(word.into());
                }
                yes(screen)
            });
            assert_eq!(ended.code, 1);
            assert_eq!(
                told.recv(),
                Ok(keyboard.steps()),
                "sent after a stop at {at}"
            );
            let report = bench.report();
            assert!(report.contains("You stopped the test."), "{at}: {report}");
            assert!(report.ends_with("End of the report.\n"), "{at}");
            assert!(bench.is_let_go());
        });
    }
}

#[test]
fn an_input_that_closes_is_a_stop() {
    for at in 0..6 {
        let bench = Bench::with(&keyboard([1, 3]));
        let ended = bench.test(move |number, screen| (number < at).then(|| yes(screen))?);
        assert_eq!((ended.code, ended.questions), (1, at + 1));
        assert!(bench.report().contains("You stopped the test."));
    }
}

#[test]
fn a_mouse_is_only_read() {
    let mouse = mouse();
    let bench = Bench::with(&mouse);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert_eq!(sent(&mouse), printed("1532:0099", "read"));
    let screen = bench.screen();
    assert!(screen.contains("1. Razer Basilisk V3 (1532:0099): read only"));
    assert!(screen.contains("The test didn't change anything on your devices."));
    let report = bench.report();
    assert!(report.contains("Version 1.2\n"));
    assert!(report.contains("DPI 1800 by 1800\n"));
    assert!(report.contains("DPI steps: 5, using step 2\n"));
    assert!(report.contains("The device says: failed\n"));
}

#[test]
fn a_keyboard_with_another_firmware_is_only_read() {
    let keyboard = keyboard([1, 5]);
    let bench = Bench::with(&keyboard);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert_eq!(sent(&keyboard), printed("1532:0287", "read"));
    assert!(bench.screen().contains(
        "The test only changes the Razer BlackWidow V4's colors if it has firmware version 1.3. \
         Yours has version 1.5, so no colors will change."
    ));
}

#[test]
fn the_report_starts_with_the_result_and_has_every_byte() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    bench.test(|_, screen| yes(screen));
    let report = bench.report();
    let start = "Summary\nRazer BlackWidow V4 (1532:0287)\n  the key lighting: the colors were right\n\nCommander tester ";
    assert!(report.starts_with(start), "{report}");
    assert!(report.ends_with("\n\nEnd of the report.\n"));
    let out = packets_in(&report, " sent feature report ");
    assert_eq!(out, sent(&keyboard));
    let back = packets_in(&report, " read feature report ");
    let expected: Vec<Vec<u8>> = out[..QUESTIONS]
        .iter()
        .map(|question| answered(question, [1, 3]))
        .collect();
    assert_eq!(back, expected);
    assert!(report.contains("  the key lighting: The right colors: red, green, blue, off\n"));
}

#[test]
fn other_answers_are_written_down() {
    let question = FIRST_COLOR + COLORS + 2;
    for (typed, result, short) in [
        ("2", "Other colors: pink", "pink"),
        (
            "3",
            "Only some of the lights changed: pink",
            "Only some of the lights changed: pink",
        ),
        ("4 P", "Nothing (photo taken)", "nothing lit up"),
        ("5", "Something else: pink", "Something else: pink"),
    ] {
        let bench = Bench::with(&keyboard([1, 3]));
        bench.test(move |number, screen| {
            if number == question {
                return Some(typed.into());
            }
            if number == question + 1 && typed.len() == 1 {
                return Some("pink".into());
            }
            yes(screen)
        });
        let report = bench.report();
        assert!(
            report.contains(&format!("  the key lighting: {result}\n")),
            "{report}"
        );
        assert!(
            report.contains(&format!("  the key lighting: {short}\n")),
            "{report}"
        );
    }
}

#[test]
fn the_colors_can_be_seen_again() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    let question = FIRST_COLOR + COLORS + 2;
    bench.test(move |number, screen| {
        if number == question {
            return Some("r".into());
        }
        yes(screen)
    });
    assert_eq!(colors(&keyboard), 2 * COLORS);
}

#[test]
fn a_part_that_stays_dark_is_not_tried_further() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    bench.test(say(&[(FIRST_COLOR + 1, "n")]));
    assert_eq!(colors(&keyboard), 1);
    assert!(
        bench
            .report()
            .contains("  the key lighting: nothing lit up\n")
    );
}

#[test]
fn names_and_paths_that_are_typed_stay_out_of_the_report() {
    let bench = Bench::with(&keyboard([1, 3]));
    let question = FIRST_COLOR + COLORS + 2;
    bench.test(move |number, screen| {
        if number == question {
            return Some("5".into());
        }
        if number == question + 1 {
            return Some(r"jDoe saw C:\Users\jdoe on jdoe-pc, \\?\hid#vid_1532 and jdoes".into());
        }
        yes(screen)
    });
    let report = bench.report();
    assert!(
        report.contains(
            "Something else: (name left out) saw (device path left out) on (name left out), \
         (device path left out) and jdoes\n"
        ),
        "{report}"
    );
}

#[test]
fn the_answer_to_another_program_stays_out_of_the_report() {
    let keyboard = keyboard([1, 3]);
    keyboard.answers(|question| {
        let mut serial = question.to_vec();
        serial[8] = 0x82;
        answer(&serial, 2, b"PM1234H56789")
    });
    let bench = Bench::with(&keyboard);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    let report = bench.report();
    assert!(report.contains("Not the expected answer: it belongs to another command. It has 91 bytes and starts with 00 02 ff 00 00 00 02 00 82.\n"), "{report}");
    assert!(!report.contains("50 4d 31"));
    assert!(!report.contains("PM1234H56789"));
    assert_eq!(sent(&keyboard).len(), 1);
}

#[test]
fn a_program_that_uses_the_lights_holds_the_test_until_it_is_closed() {
    for (file, name) in [
        ("commander.exe", "Commander"),
        ("Commander-Windows-amd64.exe", "Commander"),
        ("commander-devices-0.4.0.exe", "Commander"),
        (
            "commander-devicetest.exe",
            "Commander device test (commander-devicetest)",
        ),
        ("OpenRGB.exe", "OpenRGB"),
    ] {
        let keyboard = keyboard([1, 3]);
        let bench = Bench::with(&keyboard);
        bench.computer.starts(file);
        let (computer, device) = (bench.computer.clone(), keyboard.clone());
        let ended = bench.test(move |number, screen| {
            if number == 1 {
                assert_eq!(device.steps(), 0);
                computer.ends(file);
            }
            yes(screen)
        });
        assert_eq!(ended.code, 0);
        let line = format!(
            "Still running: {name}. Close it, and also quit it from the system tray. Then press Enter."
        );
        assert_eq!(bench.screen().matches(&line).count(), 2, "{file}");
    }
}

#[test]
fn another_copy_of_the_test_does_not_count_as_commander() {
    let bench = Bench::with(&keyboard([1, 3]));
    bench.computer.starts("commander-tester.exe");
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert!(!bench.screen().contains("Still running"));
}

#[test]
fn another_copy_that_has_the_devices_holds_the_test() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    let mut other = Some(
        bench
            .computer
            .start_a_program("the only copy")
            .expect("free"),
    );
    let device = keyboard.clone();
    let ended = bench.test(move |number, screen| {
        if number == 1 {
            assert_eq!(device.steps(), 0);
            drop(other.take());
        }
        yes(screen)
    });
    assert!(other_copy(&bench) == 2 && ended.code == 0);
}

fn other_copy(bench: &Bench) -> usize {
    let line = "Another copy of this test or part of Commander is still using your devices. Close it. Then press Enter.";
    bench.screen().matches(line).count()
}

#[test]
fn a_program_that_starts_halfway_holds_the_next_step() {
    let files = ["RazerAppEngine.exe", "commander.exe", "SignalRgb.exe"];
    side_by_side(files, |file| {
        let keyboard = keyboard([1, 3]);
        let bench = Bench::with(&keyboard);
        let (computer, device) = (bench.computer.clone(), keyboard.clone());
        let at = FIRST_COLOR + 2;
        let mut steps = 0;
        let ended = bench.test(move |number, screen| {
            if number == at {
                steps = device.steps();
                computer.starts(file);
            }
            if number == at + 1 {
                assert!(screen.contains("Still running: "), "{screen}");
                assert_eq!(device.steps(), steps);
                assert_eq!(device.open_handles(), 0);
            }
            if number == at + 2 {
                computer.ends(file);
            }
            yes(screen)
        });
        assert_eq!(ended.code, 0);
        assert_eq!(colors(&keyboard), 1 + COLORS);
        let reads = sent(&keyboard).iter().filter(|p| p[8] >= 0x80).count();
        assert_eq!(reads, QUESTIONS + 1);
    });
}

#[test]
fn programs_that_cannot_be_listed_hold_the_test() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    bench.computer.hides_its_programs();
    let ended = bench.test(say(&[(2, "stop")]));
    assert_eq!((ended.code, keyboard.steps()), (1, 0));
    assert!(
        bench
            .screen()
            .contains("The test couldn't check which programs are running")
    );
}

#[test]
fn dynamic_lighting_holds_the_test_until_it_is_off() {
    let keyboard = keyboard([1, 3]);
    keyboard.has_lamps();
    let bench = Bench::with(&keyboard);
    bench.computer.sets_lighting(None, Setting::On);
    let (computer, device) = (bench.computer.clone(), keyboard.clone());
    let ended = bench.test(move |number, screen| {
        if number == FIRST_COLOR {
            assert!(
                screen.contains("Dynamic Lighting in Windows is on for the Razer BlackWidow V4.")
            );
            assert_eq!(device.steps(), 0);
        }
        if number == FIRST_COLOR + 1 {
            computer.sets_lighting(Some(KEYBOARD), Setting::Off);
        }
        yes(screen)
    });
    assert_eq!(ended.code, 0);
    assert_eq!(colors(&keyboard), COLORS);
    let report = bench.report();
    let line = "Dynamic Lighting in Windows: on for all devices, not set for this one\n";
    assert!(report.contains(line), "{report}");
}

#[test]
fn a_part_that_cannot_be_read_holds_the_test_until_it_can() {
    let keyboard = keyboard([1, 3]);
    keyboard.hides_its_lamps();
    let bench = Bench::with(&keyboard);
    let (computer, device) = (bench.computer.clone(), keyboard.clone());
    let ended = bench.test(move |number, screen| {
        if number == FIRST_COLOR || number == FIRST_COLOR + 1 {
            assert!(screen.contains(
                "The test couldn't check whether Dynamic Lighting is on in Windows, so nothing \
                 is sent. Press Enter to try again."
            ));
            assert_eq!(device.steps(), 0);
        }
        if number == FIRST_COLOR + 1 {
            device.has_lamps();
            computer.sets_lighting(None, Setting::Off);
        }
        yes(screen)
    });
    assert_eq!((ended.code, colors(&keyboard)), (0, COLORS));
    let line = "Dynamic Lighting in Windows: couldn't be checked (part of the device couldn't be \
                read)\n";
    assert!(bench.report().contains(line));
}

#[test]
fn dynamic_lighting_that_is_not_set_holds_the_test_once() {
    let keyboard = keyboard([1, 3]);
    keyboard.has_lamps();
    let bench = Bench::with(&keyboard);
    let device = keyboard.clone();
    let ended = bench.test(move |number, screen| {
        if number == FIRST_COLOR {
            assert_eq!(device.steps(), 0);
        }
        yes(screen)
    });
    assert_eq!(ended.code, 0);
    let screen = bench.screen();
    let line = "Dynamic Lighting in Windows may be on for the Razer BlackWidow V4.";
    assert_eq!(screen.matches(line).count(), 1);
    let looked = "The tester was asked to look in Windows Settings and went on.";
    assert!(bench.report().contains(looked));
}

#[test]
fn a_device_that_is_unplugged_at_any_step_can_come_back() {
    side_by_side(0..2 * QUESTIONS + 9 * COLORS, |step| {
        let keyboard = keyboard([1, 3]);
        keyboard.fault_at(step, Fault::Unplugged);
        let bench = Bench::with(&keyboard);
        let device = keyboard.clone();
        let ended = bench.test(move |_, screen| {
            if screen.contains("isn't connected anymore") {
                device.plug_in();
            }
            yes(screen)
        });
        assert_eq!(ended.code, 0, "{step}");
        assert!(
            bench
                .report()
                .contains("  the key lighting: the colors were right\n")
        );
        assert_eq!(bench.screen().matches("isn't connected anymore").count(), 1);
    });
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
fn a_device_that_does_not_come_back_is_told_about() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(2 * QUESTIONS + 1, Fault::CancelNeverEnds);
    keyboard.cant_wait();
    let mut bench = Bench::with(&keyboard);
    bench.patience = Duration::from_millis(100);
    let (screen, device) = (bench.screen.clone(), keyboard.clone());
    std::thread::spawn(move || {
        while !bench::text(&screen).contains("hasn't answered for") {
            std::thread::yield_now();
        }
        device.let_go();
    });
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert_eq!(colors(&keyboard), COLORS);
    let report = bench.report();
    assert!(report.contains("Cause: Windows error 6\n"), "{report}");
}

#[test]
fn nothing_is_sent_without_a_report() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::with(&keyboard);
    bench.no_report = true;
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 1);
    assert_eq!(keyboard.steps(), 0);
    assert!(
        bench
            .screen()
            .contains("The test can't save its report in this folder.")
    );
}

#[test]
fn nothing_more_is_sent_once_the_report_is_full() {
    let lines = {
        let bench = Bench::with(&keyboard([1, 3]));
        bench.test(|_, screen| yes(screen));
        bench.report().lines().count()
    };
    side_by_side((0..lines - 4).step_by(3), |full| {
        let keyboard = keyboard([1, 3]);
        let mut bench = Bench::with(&keyboard);
        bench.full_after = Some(full);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 1, "{full}");
        let screen = bench.screen();
        assert!(screen.contains("isn't complete. Cause: "), "{full}");
        let ends_early = "The test can't save its report anymore, so it ends here.";
        assert_eq!(screen.contains(ends_early), full < lines - 15, "{full}");
        let kept = bench.report().matches(" sent feature report ").count();
        assert!(sent(&keyboard).len() <= kept + 2, "{full}");
        assert!(bench.is_let_go());
    });
}

#[test]
fn a_computer_without_a_known_device_ends_the_test() {
    let mut other = KEYBOARD;
    other.product = 0x0001;
    let other = Pretend::new(other, 3, hid::Reports::default());
    for (computer, line) in [
        (
            Computer::new(&[]),
            "This test doesn't work with any of your connected devices. It works with these: Razer Basilisk V3, Razer BlackWidow V4.",
        ),
        (
            Computer::new(&[other]),
            "This test doesn't work with any of your connected devices.",
        ),
    ] {
        let mut bench = Bench::with(&mouse());
        bench.computer = computer;
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 1);
        assert!(bench.screen().contains(line));
    }
}

#[test]
fn one_of_two_devices_is_chosen() {
    let (mouse, keyboard) = (mouse(), keyboard([1, 3]));
    let mut bench = Bench::with(&mouse);
    bench.computer = Computer::new(&[keyboard.clone(), mouse.clone()]);
    let ended = bench.test(say(&[(0, "x"), (1, "3"), (2, "0"), (3, "2")]));
    assert_eq!(ended.code, 0);
    assert_eq!(mouse.steps(), 0);
    assert_eq!(colors(&keyboard), COLORS);
    assert!(
        bench
            .screen()
            .contains("Type a number from 1 to 2 and press Enter.")
    );
}

#[test]
fn two_of_the_same_device_hold_the_test() {
    let (one, two) = (keyboard([1, 3]), keyboard([1, 3]));
    let mut bench = Bench::with(&one);
    bench.computer = Computer::new(&[one.clone(), two.clone()]);
    let ended = bench.test(move |_, screen| {
        if screen.contains("Two devices named Razer BlackWidow V4 are connected. Unplug one of them. Then press Enter.") {
            two.unplug();
        }
        yes(screen)
    });
    assert_eq!((ended.code, colors(&one)), (0, COLORS));
}

#[test]
fn no_question_is_answered_by_what_was_typed_before_it() {
    assert_ne!(MOUSE, KEYBOARD);
    let bench = Bench::with(&keyboard([1, 3]));
    bench.test(|_, screen| yes(screen));
    assert!(!bench.screen().contains("Watch the lights for 2 seconds"));
}

#[test]
fn a_system_without_a_side_of_its_own_ends_the_test_at_once() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::with(&keyboard);
    bench.not_windows = true;
    let ended = bench.test(|_, screen| yes(screen));
    assert_eq!((ended.code, ended.questions), (1, 0));
    assert_eq!((keyboard.steps(), bench.report()), (0, String::new()));
    let line = "The Commander tester only runs on Windows. To see its steps here, use --dry-run.";
    assert!(bench.screen().contains(line));
}
