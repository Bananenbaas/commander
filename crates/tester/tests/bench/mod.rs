// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(dead_code, clippy::expect_used, clippy::indexing_slicing)]

use std::io::{self, Write};
use std::sync::{Arc, Mutex};
use std::time::{Duration, Instant};

use family_razer::Models;
use hid::{Devices, Failure, NotAlone, Stop};
use model::WrongFile;
use sim::razer::TOYS;
use sim::{Computer, Pretend};
use tester::{Input, Line, Paper, Parts, Pc, Tested, start};

pub const COLORS: usize = 4;
pub const QUESTIONS: usize = 5;
pub const FIRST_COLOR: usize = 2;

const PRINTED: &str = include_str!("../../../family-razer/fixtures/packets.txt");
const NAME: &str = "the only copy";
const AFTER_A_LOOK: Duration = Duration::from_secs(5);

pub type Shared<T> = Arc<Mutex<T>>;

#[derive(Clone)]
pub struct Bench {
    pub models: Result<Models, WrongFile>,
    pub more: fn() -> Vec<Tested>,
    pub computer: Computer,
    pub device: Pretend,
    pub screen: Shared<Vec<u8>>,
    pub report: Shared<String>,
    pub names: Vec<String>,
    pub no_report: bool,
    pub not_windows: bool,
    pub copy_unchecked: bool,
    pub full_after: Option<usize>,
    pub slow_report: Duration,
    pub sent_by_then: Shared<Vec<usize>>,
    pub screen_breaks_at: Option<&'static str>,
    pub patience: Duration,
    pub tick: Duration,
}

pub struct Ended {
    pub code: u8,
    pub questions: usize,
}

struct Screen {
    shown: Shared<Vec<u8>>,
    breaks_at: Option<&'static str>,
}

struct Memory {
    report: Shared<String>,
    left: Option<usize>,
    slow: Duration,
    device: Pretend,
    sent_by_then: Shared<Vec<usize>>,
}

struct Script<A> {
    answers: A,
    screen: Shared<Vec<u8>>,
    seen: usize,
    questions: Shared<usize>,
}

impl Bench {
    pub fn with(device: &Pretend) -> Self {
        Self {
            models: Models::made_up(TOYS),
            more: Vec::new,
            computer: Computer::new(std::slice::from_ref(device)),
            device: device.clone(),
            screen: Shared::default(),
            report: Shared::default(),
            names: vec!["jdoe".into(), "JDOE-PC".into()],
            no_report: false,
            not_windows: false,
            copy_unchecked: false,
            full_after: None,
            slow_report: Duration::ZERO,
            sent_by_then: Shared::default(),
            screen_breaks_at: None,
            patience: Duration::from_secs(20),
            tick: Duration::from_millis(5),
        }
    }

    pub fn test(
        &self,
        answers: impl FnMut(usize, &str) -> Option<String> + Send + 'static,
    ) -> Ended {
        self.test_and_stop(answers, Stop::new())
    }

    pub fn test_and_stop(
        &self,
        answers: impl FnMut(usize, &str) -> Option<String> + Send + 'static,
        stop: Stop,
    ) -> Ended {
        let questions = Shared::default();
        let input = Script {
            answers,
            screen: self.screen.clone(),
            seen: 0,
            questions: questions.clone(),
        };
        let code = self.test_with(input, stop);
        let questions = *questions.lock().expect("a number");
        Ended { code, questions }
    }

    pub fn test_with(&self, input: impl Input + 'static, stop: Stop) -> u8 {
        let parts = || Parts {
            pc: Box::new(self.clone()),
            input: Box::new(input),
            stop,
            patience: self.patience,
            tick: self.tick,
        };
        let mut screen = Screen {
            shown: self.screen.clone(),
            breaks_at: self.screen_breaks_at,
        };
        let mut brands = vec![Tested::of(self.models.clone())];
        brands.extend((self.more)());
        start(brands, &[], &mut screen, parts)
    }

    pub fn screen(&self) -> String {
        text(&self.screen)
    }

    pub fn report(&self) -> String {
        self.report.lock().expect("a report").clone()
    }

    pub fn is_let_go(&self) -> bool {
        self.device.open_handles() == 0
    }
}

pub fn side_by_side<T: Send>(all: impl IntoIterator<Item = T>, one: impl Fn(T) + Sync) {
    std::thread::scope(|scope| {
        for each in all {
            let one = &one;
            scope.spawn(move || one(each));
        }
    });
}

pub fn yes(screen: &str) -> Option<String> {
    let asked = screen.trim_end().lines().last().unwrap_or("");
    let answer = if asked.starts_with("Which device") || asked.starts_with("Type the number") {
        "1"
    } else {
        ""
    };
    Some(answer.into())
}

pub fn text(screen: &Shared<Vec<u8>>) -> String {
    String::from_utf8(screen.lock().expect("a screen").clone()).expect("text")
}

impl Pc for Bench {
    fn programs(&self) -> Result<Vec<String>, Failure> {
        if self.not_windows {
            return Err(Failure::NotSupported);
        }
        self.computer.running()
    }

    fn devices(&self) -> Result<Devices, NotAlone> {
        if self.copy_unchecked {
            return Err(NotAlone::Failed(Failure::Code(5)));
        }
        self.computer.start_a_program(NAME)
    }

    fn new_report(&self, name: &str) -> io::Result<Box<dyn Paper>> {
        assert!(name.starts_with("commander-tester-20") && name.ends_with(".txt"));
        if self.no_report {
            return Err(io::ErrorKind::PermissionDenied.into());
        }
        Ok(Box::new(Memory {
            report: self.report.clone(),
            left: self.full_after,
            slow: self.slow_report,
            device: self.device.clone(),
            sent_by_then: self.sent_by_then.clone(),
        }))
    }

    fn personal_names(&self) -> Vec<String> {
        self.names.clone()
    }
}

impl Paper for Memory {
    fn add(&mut self, text: &str) -> io::Result<()> {
        match &mut self.left {
            Some(0) => return Err(io::ErrorKind::StorageFull.into()),
            Some(left) => *left -= 1,
            None => {}
        }
        if !self.slow.is_zero() && text.contains(" sent feature report ") {
            std::thread::park_timeout(self.slow);
            let sent = self.device.sent().len();
            self.sent_by_then.lock().expect("a list").push(sent);
        }
        self.report.lock().expect("a report").push_str(text);
        Ok(())
    }
}

impl<A: FnMut(usize, &str) -> Option<String> + Send> Input for Script<A> {
    fn next(&mut self) -> Option<Line> {
        let number = {
            let mut questions = self.questions.lock().expect("a number");
            *questions += 1;
            *questions - 1
        };
        let screen = text(&self.screen);
        let new = screen[self.seen..].to_string();
        self.seen = screen.len();
        let text = (self.answers)(number, &new)?;
        Some(Line {
            text,
            at: Instant::now() + AFTER_A_LOOK,
        })
    }
}

impl Write for Screen {
    fn write(&mut self, bytes: &[u8]) -> io::Result<usize> {
        let mut shown = self.shown.lock().expect("a screen");
        shown.extend(bytes);
        let text = String::from_utf8_lossy(&shown);
        if self.breaks_at.is_some_and(|word| text.contains(word)) {
            return Err(io::ErrorKind::BrokenPipe.into());
        }
        Ok(bytes.len())
    }

    fn flush(&mut self) -> io::Result<()> {
        Ok(())
    }
}

pub fn printed(device: &str, what: &str) -> Vec<Vec<u8>> {
    let start = format!("{device}|{what}|");
    let lines = PRINTED.lines().filter(|line| line.starts_with(&start));
    let hex = lines.map(|line| line.rsplit('|').next().expect("bytes"));
    let packets: Vec<Vec<u8>> = hex.map(pairs).collect();
    assert!(!packets.is_empty(), "nothing printed for {start}");
    packets
}

fn pairs(hex: &str) -> Vec<u8> {
    let at = |at: usize| u8::from_str_radix(&hex[at..at + 2], 16).expect("hex");
    (0..hex.len()).step_by(2).map(at).collect()
}

pub fn packets_in(text: &str, before: &str) -> Vec<Vec<u8>> {
    let after = |line: &'_ str| line.split_once(before).map(|(_, hex)| written_out(hex));
    text.lines().filter_map(after).collect()
}

fn written_out(hex: &str) -> Vec<u8> {
    let mut bytes = Vec::new();
    for part in hex.split(" + ") {
        if let Some(count) = part.strip_suffix(" x 00") {
            bytes.resize(bytes.len() + count.parse::<usize>().expect("a count"), 0);
        } else {
            bytes.extend(part.split(' ').map(|pair| pairs(pair)[0]));
        }
    }
    bytes
}

pub fn sent(device: &Pretend) -> Vec<Vec<u8>> {
    let sent = device.sent();
    sent.iter().map(|packet| packet.bytes().to_vec()).collect()
}

pub fn colors(device: &Pretend) -> usize {
    sent(device)
        .iter()
        .filter(|p| p[7..9] == [0x0f, 0x02])
        .count()
}
