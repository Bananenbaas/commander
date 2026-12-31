// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod bench;

use bench::{Bench, packets_in, printed, sent, yes};
use family_razer::packet::{Color, questions};
use family_razer::{Group, Look, Models, packets_of};
use model::Support;
use sim::razer::{TOYS, keyboard, mouse};
use tester::{Parts, Tested, start};

const MOUSE: &str = "1532:0099";
const KEYBOARD: &str = "1532:0287";

fn dry_run(models: &Models) -> (u8, String) {
    let mut out = Vec::new();
    let never = || -> Parts { panic!("a dry run asked for the real computer") };
    let code = start(
        vec![Tested::of(Ok(models.clone()))],
        &["--dry-run".into()],
        &mut out,
        never,
    );
    (code, String::from_utf8_lossy(&out).into_owned())
}

fn toys() -> Models {
    Models::made_up(TOYS).expect("good toys")
}

fn packets(text: &str) -> Vec<Vec<u8>> {
    packets_in(text, "  packet: feature report, 91 bytes: ")
}

fn shades() -> [Look; 4] {
    let one = |red, green, blue| Look::One {
        color: Color { red, green, blue },
        brightness: 100,
    };
    [one(255, 0, 0), one(0, 255, 0), one(0, 0, 255), Look::Off]
}

#[test]
fn a_dry_run_prints_the_packets_of_the_go_code_and_asks_for_no_device() {
    let (code, text) = dry_run(&toys());
    assert_eq!(code, 0, "{text}");
    let expected = [
        printed(MOUSE, "read"),
        printed(MOUSE, "color"),
        printed(KEYBOARD, "read"),
        printed(KEYBOARD, "color"),
        printed(MOUSE, "read"),
    ];
    assert_eq!(packets(&text), expected.concat());
    let only = "The test only reads information from the ";
    assert_eq!(text.matches(only).count(), 1);
    assert!(text.contains(&format!("{only}Razer Toy Read-Only Mouse.")));
}

#[test]
fn a_dry_run_of_the_real_models_has_what_their_files_give() {
    let real = Models::built_in().expect("good files");
    let (code, text) = dry_run(&real);
    assert_eq!(code, 0, "{text}");
    let mut expected = Vec::new();
    for model in real.descriptions() {
        let asked = questions(model.variant.questions).into_iter();
        expected.extend(asked.map(|(_, packet)| packet));
        let zones = model.zones.iter();
        let gets = model.support == Support::Listed || model.groups.contains(&Group::ColorFrame);
        for zone in zones.filter(|_| gets) {
            for look in shades() {
                expected.extend(packets_of(&model, &[(&zone.id, look)]).expect("a part"));
            }
        }
        let name = format!("the {} {}. No colors will change.", model.maker, model.name);
        assert_eq!(text.contains(&name), !gets, "{name}");
    }
    let expected: Vec<Vec<u8>> = expected.iter().map(|p| p.bytes().to_vec()).collect();
    assert_eq!(packets(&text), expected);
}

#[test]
fn a_test_sends_what_the_dry_run_printed() {
    let (_, text) = dry_run(&toys());
    let printed = packets(&text);
    let mouse_ends = printed.len() - 8 - 41;
    for (device, printed) in [
        (mouse([1, 2]), &printed[..mouse_ends]),
        (keyboard([1, 3]), &printed[mouse_ends..mouse_ends + 41]),
    ] {
        let bench = Bench::with(&device);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        assert_eq!(sent(&device), printed);
    }
}

#[test]
fn another_argument_starts_nothing() {
    for arguments in [&["--dry"][..], &["--dry-run", "x"], &["-h"], &[""]] {
        let arguments: Vec<String> = arguments.iter().map(|a| a.to_string()).collect();
        let mut out = Vec::new();
        let never = || -> Parts { panic!("{arguments:?} asked for the real computer") };
        assert_eq!(
            start(vec![Tested::of(Ok(toys()))], &arguments, &mut out, never),
            2
        );
        assert!(String::from_utf8_lossy(&out).starts_with("Usage: commander-tester"));
    }
}
