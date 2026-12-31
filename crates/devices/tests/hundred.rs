// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::collections::BTreeMap;
use std::io::{BufRead, BufReader, PipeReader, PipeWriter, Write, pipe};
use std::sync::mpsc::{Receiver, TryRecvError, channel};
use std::sync::{Arc, Mutex};
use std::thread;
use std::time::{Duration, Instant};

use common::{LONG, ended};
use devices::{Ended, FamilyMaker, Program, run};
use family_razer::{Models, Razer};
use model::UsbId;
use serde_json::{Value, json};
use sim::razer::{TOYS, answer, with_collection};
use sim::{Computer, Fault, Pretend};
use wire::limits::UNITS;

const DEVICES: usize = 100;
const ODD: usize = 57;
const EVERY: Duration = Duration::from_millis(250);
const EACH: Duration = Duration::from_micros(2500);
const NOBODY_READS_FOR: Duration = Duration::from_secs(3);
const HEALTHY_FOR: Duration = Duration::from_millis(500);
const TROUBLE_FOR: Duration = Duration::from_secs(3);
const SLOW: Duration = Duration::from_millis(900);
const COMES_OR_GOES: Duration = Duration::from_millis(300);
const FIRMWARE: [u8; 2] = [1, 2];
const A_LOOK: Duration = Duration::from_millis(4);

const MOST: Duration = Duration::from_millis(300);
const TOLD_WITHIN: Duration = Duration::from_secs(5);
const STOP_WITHIN: Duration = Duration::from_secs(1);

const _: () = assert!(DEVICES <= UNITS);

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
enum Trouble {
    Nothing,
    AWriteHangs,
    AReadHangs,
    Slow,
    ComesAndGoes,
    AnswersWrong,
}

struct Numbers {
    trouble: Trouble,
    waits: Vec<Duration>,
    not_done: usize,
    others_told: Vec<Value>,
    told: Option<(String, Duration)>,
    stop: Duration,
    ended: Duration,
    left_open: usize,
}

struct Hundred {
    to: PipeWriter,
    from: Receiver<(Instant, Value)>,
    reads: Arc<Mutex<()>>,
    ended: Receiver<Ended>,
    computer: Vec<Pretend>,
    units: Vec<Option<(String, u64)>>,
    of: BTreeMap<String, usize>,
    calls: BTreeMap<u64, usize>,
    wanted: BTreeMap<u64, (usize, Instant)>,
    ready: usize,
    last: u64,
    waits: Vec<Duration>,
    not_done: usize,
    others_told: Vec<Value>,
    trouble_since: Option<Instant>,
    told: Option<(String, Duration)>,
}

fn usb(at: usize) -> UsbId {
    UsbId {
        vendor: 0x1532,
        product: 0xff00 + u16::try_from(at).unwrap(),
    }
}

fn models() -> Models {
    let all: Vec<String> = (0..DEVICES)
        .map(|at| format!("\"1532:{:04x}\"", usb(at).product))
        .collect();
    let mouse = TOYS[0].1;
    let mouse = mouse.replace("\"1532:ff01\"", &all.join(", "));
    Models::made_up(&[("1532-ff00.toml", &mouse)]).unwrap()
}

fn lines(from: PipeReader, reads: Arc<Mutex<()>>) -> Receiver<(Instant, Value)> {
    let (to, lines) = channel();
    thread::spawn(move || {
        for line in BufReader::new(from).lines() {
            drop(reads.lock());
            let at = Instant::now();
            let line = serde_json::from_str(&line.unwrap()).unwrap();
            if to.send((at, line)).is_err() {
                return;
            }
        }
    });
    lines
}

impl Hundred {
    fn new() -> Self {
        let models = models();
        let collection = models.descriptions()[0].collections[0].clone();
        let mice = (0..DEVICES).map(|at| with_collection(usb(at), &collection, FIRMWARE));
        let mice: Vec<Pretend> = mice.map(Option::unwrap).collect();
        let computer = Computer::new(&mice);
        computer.programs_take(A_LOOK);
        let devices = computer.devices();
        let program = Program::without_makers(move || Ok(devices.clone()))
            .with_maker(FamilyMaker::<Razer>::with(Ok(models)));
        let (input, to) = pipe().unwrap();
        let (from, output) = pipe().unwrap();
        let reads = Arc::default();
        let mut all = Self {
            to,
            from: lines(from, Arc::clone(&reads)),
            reads,
            ended: ended(move || run(program, input, output)),
            computer: mice,
            units: vec![None; DEVICES],
            of: BTreeMap::new(),
            calls: BTreeMap::new(),
            wanted: BTreeMap::new(),
            ready: 0,
            last: 0,
            waits: Vec::new(),
            not_done: 0,
            others_told: Vec::new(),
            trouble_since: None,
            told: None,
        };
        let hello = json!({"protocol": 1, "log": "error", "families": ["razer"]});
        all.call("hello", None, 15_000, &hello);
        let start = Instant::now();
        while all.ready < DEVICES {
            assert!(start.elapsed() < LONG, "{} are ready", all.ready);
            all.hears_until(Instant::now() + EVERY);
        }
        all
    }

    fn call(&mut self, name: &str, at: Option<usize>, within: u32, args: &Value) -> u64 {
        self.last += 1;
        let mut line = json!({"id": self.last, "call": name, "within": within, "args": args});
        if let Some((unit, r#gen)) = at.and_then(|at| self.units[at].clone()) {
            line["unit"] = json!(unit);
            line["gen"] = json!(r#gen);
        }
        self.to.write_all(format!("{line}\n").as_bytes()).unwrap();
        self.last
    }

    fn color(&mut self, at: usize, due: Instant) {
        if self.units[at].is_none() {
            return;
        }
        let rev = self.last + 1;
        let color = format!("#{:06x}", rev & 0x00ff_ffff);
        let zone = json!({"id": "logo", "effect": "color", "colors": [color]});
        let args = json!({"rev": rev, "parts": [{"part": "lighting", "zones": [zone]}]});
        let id = self.call("apply", Some(at), 10_000, &args);
        self.calls.insert(id, at);
        self.wanted.insert(rev, (at, due));
    }

    fn hears_until(&mut self, until: Instant) {
        loop {
            let left = until.saturating_duration_since(Instant::now());
            let Ok((at, line)) = self.from.recv_timeout(left) else {
                return;
            };
            self.hears(at, &line);
        }
    }

    fn hears(&mut self, now: Instant, line: &Value) {
        if let Some(at) = line["id"].as_u64().and_then(|id| self.calls.remove(&id)) {
            self.not_done += usize::from(at != ODD && line["result"].is_null());
            return;
        }
        let Some(unit) = line["unit"].as_str() else {
            return;
        };
        if line["event"] == "found" {
            let number = line["data"]["usb"].as_str().unwrap();
            let number = u16::from_str_radix(&number[5..], 16).unwrap();
            let at = usize::from(number - 0xff00);
            self.of.insert(unit.into(), at);
            self.units[at] = Some((unit.into(), self.last + 1));
            self.call("use", Some(at), 2000, &json!({}));
            return;
        }
        let at = self.of[unit];
        if line["event"] == "gone" {
            self.units[at] = None;
        }
        if let Some(rev) = line["data"]["rev"].as_u64().filter(|_| at != ODD) {
            let shown = self.wanted.extract_if(..=rev, |_, (of, _)| *of == at);
            self.waits.extend(shown.map(|(_, (_, due))| now - due));
        }
        self.is_told(now, at, line);
    }

    fn is_told(&mut self, now: Instant, at: usize, line: &Value) {
        let state = line["data"]["state"].as_str().unwrap_or("gone");
        let Some(since) = self.trouble_since else {
            self.ready += usize::from(state == "ready" && line["data"]["rev"].is_null());
            return;
        };
        if at != ODD {
            if state != "ready" {
                self.others_told.push(line.clone());
            }
        } else if ["silent", "refused", "failed"].contains(&state) {
            let told = || (state.to_string(), now.saturating_duration_since(since));
            self.told.get_or_insert_with(told);
        }
    }

    fn begins(&mut self, trouble: Trouble) {
        let odd = self.computer[ODD].clone();
        let exchanges = odd.steps().next_multiple_of(2) + 2;
        match trouble {
            Trouble::Nothing | Trouble::ComesAndGoes => {}
            Trouble::AWriteHangs => odd.fault_at(exchanges, Fault::CancelNeverEnds),
            Trouble::AReadHangs => odd.fault_at(exchanges + 1, Fault::CancelNeverEnds),
            Trouble::Slow => odd.transfers_take(SLOW),
            Trouble::AnswersWrong => odd.answers(|question| {
                let mut wrong = answer(question, 2, &[]);
                wrong[88] ^= 1;
                wrong
            }),
        }
        self.trouble_since = Some(Instant::now());
        let hangs_at = match trouble {
            Trouble::AWriteHangs => exchanges,
            Trouble::AReadHangs => exchanges + 1,
            Trouble::Nothing | Trouble::Slow | Trouble::ComesAndGoes | Trouble::AnswersWrong => {
                return;
            }
        };
        while odd.steps() <= hangs_at {
            self.color(ODD, Instant::now());
            self.hears_until(Instant::now() + Duration::from_millis(5));
        }
        self.trouble_since = Some(Instant::now());
    }

    fn comes_or_goes(&mut self, there: bool) {
        if there {
            self.computer[ODD].plug_in();
        } else {
            self.computer[ODD].unplug();
        }
        self.call("devices_changed", None, 5000, &json!({}));
    }

    fn not_done_yet(&self) -> usize {
        let not_shown = self.wanted.values().filter(|(at, _)| *at != ODD);
        let unanswered = self.calls.values().filter(|at| **at != ODD);
        not_shown.count() + unanswered.count()
    }

    fn waits_until_all_is_done(&mut self) {
        let start = Instant::now();
        while self.not_done_yet() > 0 && start.elapsed() < 10 * MOST {
            self.hears_until(Instant::now() + EVERY / 10);
        }
    }

    fn colors_for(&mut self, time: Duration) {
        let mut due = Instant::now();
        let end = due + time;
        for at in (0..DEVICES).cycle() {
            self.hears_until(due);
            self.color(at, due);
            due += EACH;
            if due >= end {
                return;
            }
        }
    }
}

fn measured(trouble: Trouble) -> Numbers {
    let mut all = Hundred::new();
    let start = Instant::now();
    let (mut due, mut changes_at, mut there) = (start, start + HEALTHY_FOR, true);
    let is_told = [
        Trouble::AWriteHangs,
        Trouble::AReadHangs,
        Trouble::AnswersWrong,
    ];
    for at in (0..DEVICES).cycle() {
        all.hears_until(due);
        all.color(at, due);
        due += EACH;
        let now = Instant::now();
        if all.trouble_since.is_none() && now >= start + HEALTHY_FOR {
            all.begins(trouble);
        }
        if trouble == Trouble::ComesAndGoes && now >= changes_at {
            there = !there;
            all.comes_or_goes(there);
            changes_at += COMES_OR_GOES;
        }
        let waits = is_told.contains(&trouble) && all.told.is_none();
        let took = now.saturating_duration_since(start + HEALTHY_FOR);
        if took >= LONG || took >= TROUBLE_FOR && !waits {
            break;
        }
    }
    all.waits_until_all_is_done();
    let left = all.wanted.values().filter(|(at, _)| *at != ODD);
    let left: Vec<Duration> = left.map(|(_, due)| due.elapsed()).collect();
    let not_done = all.not_done + all.not_done_yet();
    let mut waits = [std::mem::take(&mut all.waits), left].concat();
    waits.sort_unstable();
    let stops = Instant::now();
    let id = all.call("stop", None, 1000, &json!({"why": "quit"}));
    let stop = loop {
        let (at, line) = all.from.recv_timeout(LONG).unwrap();
        if line["id"] == id {
            break at - stops;
        }
    };
    assert_eq!(all.ended.recv_timeout(LONG), Ok(Ended::Stopped));
    let ended = stops.elapsed();
    let mut others = all.computer.iter().enumerate();
    let left_open = others.by_ref().filter(|(at, _)| *at != ODD);
    let left_open = left_open.map(|(_, one)| one.open_handles()).sum();
    all.computer[ODD].let_go();
    Numbers {
        trouble,
        waits,
        not_done,
        others_told: all.others_told,
        told: all.told,
        stop,
        ended,
        left_open,
    }
}

impl Numbers {
    fn of(&self, percent: usize) -> Duration {
        self.waits[(self.waits.len() * percent).div_ceil(100) - 1]
    }

    fn text(&self) -> String {
        let told = self.told.as_ref();
        let told = told.map_or("nothing".into(), |(state, after)| {
            format!("{state} after {after:.2?}")
        });
        format!(
            "{:?}: {} requests to the others, P50 {:.1?}, P95 {:.1?}, P99 {:.1?}, longest {:.1?}; \
             told of the one: {told}; stop answered after {:.2?}, ended after {:.2?}",
            self.trouble,
            self.waits.len(),
            self.of(50),
            self.of(95),
            self.of(99),
            self.of(100),
            self.stop,
            self.ended,
        )
    }
}

fn holds_up_no_other(trouble: Trouble, state: Option<&str>) {
    let numbers = measured(trouble);
    let text = numbers.text();
    let least = (DEVICES - 1) * 10;
    assert!(numbers.waits.len() >= least, "{text}");
    assert!(numbers.of(100) < MOST, "{text}");
    assert_eq!(numbers.not_done, 0, "{text}");
    assert!(numbers.others_told.is_empty(), "{:?}", numbers.others_told);
    let told = numbers.told.as_ref();
    assert_eq!(told.map(|(state, _)| state.as_str()), state, "{text}");
    assert!(told.is_none_or(|(_, after)| *after < TOLD_WITHIN), "{text}");
    assert!(numbers.stop < STOP_WITHIN, "{text}");
    assert_eq!(numbers.left_open, 0, "{text}");
}

#[test]
fn a_hundred_devices_that_work_do_not_hold_up_each_other() {
    holds_up_no_other(Trouble::Nothing, None);
}

#[test]
fn a_device_that_hangs_in_a_write_holds_up_no_other() {
    holds_up_no_other(Trouble::AWriteHangs, Some("silent"));
}

#[test]
fn a_device_that_hangs_in_a_read_holds_up_no_other() {
    holds_up_no_other(Trouble::AReadHangs, Some("silent"));
}

#[test]
fn a_slow_device_holds_up_no_other() {
    holds_up_no_other(Trouble::Slow, None);
}

#[test]
fn a_device_that_keeps_coming_and_going_holds_up_no_other() {
    holds_up_no_other(Trouble::ComesAndGoes, None);
}

#[test]
fn a_device_that_answers_wrong_holds_up_no_other() {
    holds_up_no_other(Trouble::AnswersWrong, Some("refused"));
}

#[test]
fn a_hundred_devices_go_on_after_nobody_read_for_a_while() {
    let mut all = Hundred::new();
    all.trouble_since = Some(Instant::now());
    let reads = Arc::clone(&all.reads);
    let nobody_reads = reads.lock().unwrap();
    all.colors_for(NOBODY_READS_FOR);
    assert_eq!(all.ended.try_recv(), Err(TryRecvError::Empty));
    drop(nobody_reads);
    all.waits_until_all_is_done();
    all.waits.clear();
    all.colors_for(HEALTHY_FOR);
    all.waits_until_all_is_done();
    assert_eq!((all.not_done, all.not_done_yet()), (0, 0));
    assert!(all.others_told.is_empty(), "{:?}", all.others_told);
    let longest = all.waits.iter().max().unwrap();
    assert!(*longest < MOST, "{longest:?}");
}

#[test]
#[ignore = "it only prints the times"]
fn the_times_of_a_hundred_devices() {
    for trouble in [
        Trouble::Nothing,
        Trouble::AWriteHangs,
        Trouble::AReadHangs,
        Trouble::Slow,
        Trouble::ComesAndGoes,
        Trouble::AnswersWrong,
    ] {
        eprintln!("{}", measured(trouble).text());
    }
}
