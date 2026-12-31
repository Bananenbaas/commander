// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod bench;

use bench::{Bench, packets_in, sent, yes};
use family::{Brand, Models};
use family_nzxt::Nzxt;
use sim::Pretend;
use sim::nzxt::{FAN, NOTHING, SMALL, TOYS, controller, fan_report, small};
use tester::{Parts, Tested, start};

const PRINTED: &str = include_str!("../../family-nzxt/fixtures/packets.txt");
const QUESTIONS: usize = 2;
const NOTHING_CHANGED: &str = "The test didn't change anything on your devices.";
const CAM_AGAIN: &str = "Start NZXT CAM again now. It may also control your pump and fans.";

fn nzxt() -> Vec<Tested> {
    vec![Tested::of(Models::<Nzxt>::made_up(TOYS))]
}

fn bench(device: &Pretend) -> Bench {
    let mut bench = Bench::with(device);
    bench.more = nzxt;
    bench
}

fn printed(device: &str, what: &str, channels: &[u8]) -> Vec<Vec<u8>> {
    let is_one = |name: &str| channels.iter().any(|one| name == format!("channel {one}"));
    let lines = PRINTED
        .lines()
        .map(|line| line.split('|').collect::<Vec<_>>());
    let ours = lines.filter(|line| line[0] == device && line[1] == what);
    let ours = ours.filter(|line| what == "read" || is_one(line[2]));
    let packets = ours.map(|line| {
        let pair = |at| u8::from_str_radix(&line[4][at..at + 2], 16).expect("hex");
        let mut bytes: Vec<u8> = (0..line[4].len()).step_by(2).map(pair).collect();
        bytes.resize(64, 0);
        bytes
    });
    packets.collect()
}

#[test]
fn a_test_sends_the_packets_of_the_go_code_to_every_channel_with_something_on_it() {
    let device = small([FAN, NOTHING, FAN]);
    let bench = bench(&device);
    assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
    let all = [
        printed("1e71:2012", "read", &[]),
        printed("1e71:2012", "color", &[1, 3]),
    ];
    assert_eq!(sent(&device), all.concat());
    assert_eq!(
        packets_in(&bench.report(), " sent output report "),
        all.concat()
    );
    let (screen, report) = (bench.screen(), bench.report());
    assert!(
        screen.contains("1. NZXT Toy Small Controller (1e71:ff01): colors"),
        "{screen}"
    );
    for text in [&screen, &report] {
        assert!(text.contains("The test skips channel 2: nothing is connected to it."));
        assert!(text.contains("NZXT CAM should bring your old lighting back."));
        assert!(text.contains(CAM_AGAIN) && !text.contains(NOTHING_CHANGED));
        assert!(
            !text.contains("Synapse") && !text.contains("Unplugging"),
            "{text}"
        );
    }
    for line in [
        "Read: firmware version\n",
        "Version 1.5.0\n",
        "Read: what is connected\n",
        "Connected: channel 1: 17; channel 2: nothing; channel 3: 17\n",
        " Step 1 of 12: channel 1 turns red.\n",
        " Step 12 of 12: channel 3 turns off.\n",
        "  channel 1: The right colors: red, green, blue, off\n",
        "  channel 2: nothing is connected to it\n",
        "  channel 3: The right colors: red, green, blue, off\n",
    ] {
        assert!(report.contains(line), "{line} in {report}");
    }
}

#[test]
fn the_report_has_crosses_in_place_of_the_chip_number() {
    let bench = bench(&small([FAN; 3]));
    bench.test(|_, screen| yes(screen));
    let report = bench.report();
    let crosses = "xx ".repeat(12);
    assert!(report.contains(&format!(
        " read input report 11 01 {crosses}00 00 00 01 05 + "
    )));
    assert!(report.contains(&format!(" read input report 21 03 {crosses}03 17 ")));
    for hidden in ["4d 41 44", "MADE", "made-up"] {
        assert!(!report.contains(hidden), "{hidden} in {report}");
    }
    assert_eq!(Nzxt::private(&fan_report()).len(), 12);
}

#[test]
fn a_controller_that_gets_no_color_changes_nothing_and_still_needs_cam_again() {
    for device in [small([NOTHING; 3]), controller(SMALL, [1, 6, 0], &[FAN; 3])] {
        let bench = bench(&device);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 0);
        assert_eq!(device.sent().len(), QUESTIONS);
        let screen = bench.screen();
        assert!(
            screen.contains(NOTHING_CHANGED) && screen.contains(CAM_AGAIN),
            "{screen}"
        );
        assert!(bench.is_let_go());
    }
}

#[test]
fn cam_has_to_be_closed_before_anything_is_sent() {
    let device = small([FAN; 3]);
    let bench = bench(&device);
    let computer = bench.computer.clone();
    computer.starts("NZXT CAM.exe");
    let same = device.clone();
    let mut asked = false;
    bench.test(move |_, screen| {
        if screen.contains("Still running: NZXT CAM.") {
            assert_eq!(same.sent().len(), 0);
            computer.ends("NZXT CAM.exe");
            asked = true;
        }
        yes(screen).filter(|_| !asked || same.sent().len() <= QUESTIONS)
    });
    assert!(bench.screen().contains("Still running: NZXT CAM."));
    assert!(device.sent().len() >= QUESTIONS);
}

#[test]
fn a_dry_run_prints_the_packets_of_every_channel_with_a_zone() {
    let mut out = Vec::new();
    let never = || -> Parts { panic!("a dry run asked for the real computer") };
    assert_eq!(start(nzxt(), &["--dry-run".into()], &mut out, never), 0);
    let text = String::from_utf8(out).expect("text");
    let expected = [
        printed("1e71:2012", "read", &[]),
        printed("1e71:2012", "color", &[1, 2, 3]),
        printed("1e71:201f", "read", &[]),
        printed("1e71:201f", "color", &[1, 2, 3]),
    ];
    let packets = packets_in(&text, "  packet: output report, 64 bytes: ");
    assert_eq!(packets, expected.concat());
}
