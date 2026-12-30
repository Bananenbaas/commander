// SPDX-License-Identifier: GPL-2.0-or-later

mod bench;

use std::io::{self, BufReader, Read};
use std::time::Duration;

use bench::{Bench, QUESTIONS, Shared, colors, sent, text, yes};
use hid::Stop;
use sim::Pretend;
use sim::razer::keyboard;
use tester::Typed;

const ROWS: usize = 2;
const UNTIL_THE_COLOR: [(&str, &str); 3] = [
    ("Which device", "1\n"),
    ("Press Enter to begin.", "\n"),
    ("Step 1 of 4", "\n"),
];

struct ClosesHalfway {
    screen: Shared<Vec<u8>>,
    device: Pretend,
    next: usize,
    fails: bool,
}

fn rest() {
    std::thread::park_timeout(Duration::from_millis(20));
}

impl Read for ClosesHalfway {
    fn read(&mut self, into: &mut [u8]) -> io::Result<usize> {
        let Some((shown, typed)) = UNTIL_THE_COLOR.get(self.next) else {
            while self.device.sent().len() < QUESTIONS + ROWS {
                std::thread::yield_now();
            }
            return if self.fails {
                Err(io::ErrorKind::BrokenPipe.into())
            } else {
                Ok(0)
            };
        };
        while !text(&self.screen).contains(shown) {
            rest();
        }
        rest();
        self.next += 1;
        typed.as_bytes().read(into)
    }
}

#[test]
fn an_input_that_ends_halfway_a_color_stops_the_next_packet() {
    for fails in [false, true] {
        let keyboard = keyboard([1, 3]);
        let bench = Bench::with(&keyboard);
        let stop = Stop::new();
        let input = ClosesHalfway {
            screen: bench.screen.clone(),
            device: keyboard.clone(),
            next: 0,
            fails,
        };
        let typed = Typed::from(BufReader::new(input), &stop);
        assert_eq!(bench.test_with(typed, stop), 1);
        let rows = sent(&keyboard).len() - QUESTIONS;
        assert!((ROWS..ROWS + 3).contains(&rows), "{rows}");
        assert_eq!(colors(&keyboard), 0);
        let report = bench.report();
        assert!(report.contains("You stopped the test.\n"), "{report}");
        assert!(report.contains("To get your old lighting back, "));
        assert!(bench.is_let_go());
    }
}

#[test]
fn a_question_that_the_screen_did_not_show_is_not_answered() {
    for (word, packets) in [
        ("Which device", 0),
        ("Press Enter to begin.", 0),
        ("Step 1 of 4", QUESTIONS),
        ("If you see a red light", QUESTIONS + 9),
        ("Reading the", 0),
    ] {
        let keyboard = keyboard([1, 3]);
        let mut bench = Bench::with(&keyboard);
        bench.screen_breaks_at = Some(word);
        assert_eq!(bench.test(|_, screen| yes(screen)).code, 1, "{word}");
        assert_eq!(sent(&keyboard).len(), packets, "{word}");
        assert!(bench.report().contains("You stopped the test.\n"));
    }
}
