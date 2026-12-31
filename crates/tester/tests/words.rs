// SPDX-License-Identifier: GPL-2.0-or-later

mod bench;

use bench::{Bench, yes};
use sim::razer::{KEYBOARD, keyboard};

#[test]
fn a_device_that_windows_shows_differently_is_skipped() {
    let keyboard = keyboard([1, 3]);
    let mut reports = keyboard.reports();
    reports.feature = 90;
    keyboard.opens_as(Some((KEYBOARD, reports)));
    let bench = Bench::with(&keyboard);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    assert_eq!(keyboard.steps(), 0);
    assert!(bench.screen().contains(
        "Windows shows the Razer BlackWidow V4 differently than this test expects, so the test \
         skips this device."
    ));
    let report = bench.report();
    for line in [
        "  Skipped because Windows shows this device differently than the test expects: the key \
         lighting.\n",
        "Bytes are written in hexadecimal. \"+ 62 x 00\" means there are 62 more zero bytes at \
         the end of a packet. Times are in UTC.\n",
    ] {
        assert!(report.contains(line), "{line}\n{report}");
    }
}

#[test]
fn a_copy_that_cannot_be_looked_for_holds_the_test() {
    let keyboard = keyboard([1, 3]);
    let mut bench = Bench::with(&keyboard);
    bench.copy_unchecked = true;
    let stops = |at: usize, _: &str| Some(if at == 1 { "stop" } else { "" }.into());
    assert_eq!(bench.test(stops).code, 1);
    assert_eq!(keyboard.steps(), 0);
    let line = "The test couldn't check whether another copy is already running, so nothing is \
                sent. Press Enter to try again.";
    assert!(bench.screen().contains(line));
}
