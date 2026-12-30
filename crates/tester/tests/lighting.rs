// SPDX-License-Identifier: GPL-2.0-or-later

mod bench;

use bench::{Bench, COLORS, FIRST_COLOR, colors, yes};
use hid::Setting;
use sim::razer::{KEYBOARD, keyboard};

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
