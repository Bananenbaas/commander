// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::indexing_slicing)]

mod bench;

use bench::{Bench, packets_in, printed, sent, yes};
use sim::razer::keyboard;
use tester::{Parts, start};

const MOUSE: &str = "1532:0099";
const KEYBOARD: &str = "1532:0287";

fn dry_run() -> (u8, String) {
    let mut out = Vec::new();
    let never = || -> Parts { panic!("a dry run asked for the real computer") };
    let code = start(&["--dry-run".into()], &mut out, never);
    (code, String::from_utf8_lossy(&out).into_owned())
}

fn packets(text: &str) -> Vec<Vec<u8>> {
    packets_in(text, "  packet: feature report, 91 bytes: ")
}

#[test]
fn a_dry_run_prints_the_packets_of_the_go_code_and_asks_for_no_device() {
    let (code, text) = dry_run();
    assert_eq!(code, 0, "{text}");
    let expected = [
        printed(MOUSE, "read"),
        printed(KEYBOARD, "read"),
        printed(KEYBOARD, "color"),
    ];
    assert_eq!(packets(&text), expected.concat());
    let all = expected.concat().len() + printed(MOUSE, "color").len();
    assert_eq!(all, 73);
}

#[test]
fn a_dry_run_shows_no_color_for_the_mouse() {
    let (_, text) = dry_run();
    let is_a_color = |packet: &&Vec<u8>| packet[6..9] == [0x26, 0x0f, 0x03];
    assert_eq!(
        printed(MOUSE, "color").iter().filter(is_a_color).count(),
        12
    );
    assert_eq!(packets(&text).iter().filter(is_a_color).count(), 0);
    assert!(text.contains("The test only reads information from the Razer Basilisk V3."));
}

#[test]
fn a_test_sends_what_the_dry_run_printed() {
    let keyboard = keyboard([1, 3]);
    let bench = Bench::with(&keyboard);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    let (_, text) = dry_run();
    assert_eq!(sent(&keyboard), packets(&text)[8..]);
}

#[test]
fn another_argument_starts_nothing() {
    for arguments in [&["--dry"][..], &["--dry-run", "x"], &["-h"], &[""]] {
        let arguments: Vec<String> = arguments.iter().map(|a| a.to_string()).collect();
        let mut out = Vec::new();
        let never = || -> Parts { panic!("{arguments:?} asked for the real computer") };
        assert_eq!(start(&arguments, &mut out, never), 2);
        assert!(String::from_utf8_lossy(&out).starts_with("Usage: commander-tester"));
    }
}
