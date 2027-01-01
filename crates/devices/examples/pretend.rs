// SPDX-License-Identifier: GPL-2.0-or-later

use std::env;
use std::fs;
use std::io::{self, BufRead, BufReader, Read};
use std::sync::{Arc, Mutex, PoisonError};
use std::thread;
use std::time::{Duration, Instant};

use devices::{Ended, FamilyMaker, Program, run};
use family::Models;
use family_nzxt::Nzxt;
use family_razer::Razer;
use sim::nzxt::{FAN, NOTHING, large, reply};
use sim::razer::{answered, keyboard, mouse, read_only_mouse};
use sim::{Computer, Fault, Pretend, overflows};

const SYNAPSE: &str = "RazerAppEngine.exe";
const CAM: &str = "NZXT CAM.exe";
const LOOKS_EVERY: Duration = Duration::from_millis(50);

type Channels = Arc<Mutex<[[u8; 6]; 6]>>;

#[derive(Clone)]
struct Stage {
    computer: Computer,
    keyboard: Pretend,
    mouse: Pretend,
    read_only_mouse: Pretend,
    controller: Pretend,
    channels: Channels,
    later: Arc<Mutex<Duration>>,
}

struct Script<R> {
    from: R,
    line: Vec<u8>,
    at: usize,
    stage: Stage,
}

fn show(name: &str, packet: &[u8]) {
    let bytes: Vec<String> = packet.iter().map(|byte| format!("{byte:02x}")).collect();
    eprintln!("sent {name} {}", bytes.join(" "));
}

struct PanicsAgain;

impl Drop for PanicsAgain {
    fn drop(&mut self) {
        panic!("a second one");
    }
}

fn shows_what_is_sent(device: &Pretend, name: &'static str, firmware: [u8; 2]) {
    device.answers(move |packet| {
        show(name, packet);
        answered(packet, firmware)
    });
}

fn a_controller() -> (Pretend, Channels) {
    let start = [FAN, FAN, FAN, NOTHING, NOTHING, NOTHING];
    let (device, channels) = (large(start), Channels::new(start.into()));
    let has = channels.clone();
    device.replies(move |packet| {
        show("controller", packet);
        let channels = has.lock().unwrap_or_else(PoisonError::into_inner);
        reply(packet, [1, 7, 0], &*channels).into_iter().collect()
    });
    (device, channels)
}

impl Stage {
    fn new() -> Self {
        let (keyboard, mouse) = (keyboard([1, 3]), mouse([1, 2]));
        let read_only_mouse = read_only_mouse();
        shows_what_is_sent(&keyboard, "keyboard", [1, 3]);
        shows_what_is_sent(&mouse, "mouse", [1, 2]);
        shows_what_is_sent(&read_only_mouse, "read_only_mouse", [1, 2]);
        let (controller, channels) = a_controller();
        let all = [&keyboard, &mouse, &read_only_mouse, &controller].map(Pretend::clone);
        all.iter().for_each(Pretend::unplug);
        Self {
            computer: Computer::new(&all),
            keyboard,
            mouse,
            read_only_mouse,
            controller,
            channels,
            later: Arc::default(),
        }
    }

    fn software(&self, name: &str) -> Result<&'static str, String> {
        self.device(name)?;
        Ok(if name == "controller" { CAM } else { SYNAPSE })
    }

    fn connect(&self, numbers: &[&str], what: [u8; 6]) -> Result<(), String> {
        let mut channels = self.channels.lock().unwrap_or_else(PoisonError::into_inner);
        for number in numbers {
            let at = number.parse::<usize>().ok().and_then(|n| n.checked_sub(1));
            let channel = at.and_then(|at| channels.get_mut(at));
            *channel.ok_or_else(|| format!("no channel is called {number}"))? = what;
        }
        drop(channels);
        self.controller.unplug();
        self.controller.plug_in();
        Ok(())
    }

    fn device(&self, name: &str) -> Result<&Pretend, String> {
        match name {
            "keyboard" => Ok(&self.keyboard),
            "mouse" => Ok(&self.mouse),
            "read_only_mouse" => Ok(&self.read_only_mouse),
            "controller" => Ok(&self.controller),
            _ => Err(format!("no device is called {name}")),
        }
    }

    fn now(&self) -> Instant {
        Instant::now() + *self.later.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn happens(&self, words: &str) -> Result<(), String> {
        let words: Vec<&str> = words.split_whitespace().collect();
        match words.as_slice() {
            ["plugged_in", name] => self.device(name)?.plug_in(),
            ["unplugged", name] => self.device(name)?.unplug(),
            ["hangs", name] => {
                let device = self.device(name)?;
                device.fault_at(device.steps(), Fault::CancelNeverEnds);
            }
            ["overflows", name] => self.device(name)?.answers(|_| vec![overflows(0)]),
            ["panics_twice", name] => self.device(name)?.answers(|_| {
                let _again = PanicsAgain;
                panic!("a first one");
            }),
            ["list_overflows", name] => {
                self.computer.list_overflows_at(self.device(name)?.usb());
            }
            ["goes_on", name] => self.device(name)?.let_go(),
            ["maker_software_starts"] => self.computer.starts(SYNAPSE),
            ["maker_software_ends"] => self.computer.ends(SYNAPSE),
            ["maker_software_starts", name] => self.computer.starts(self.software(name)?),
            ["maker_software_ends", name] => self.computer.ends(self.software(name)?),
            ["lights_connected", numbers @ .., last] => {
                self.connect(&[numbers, &[last]].concat(), FAN)?;
            }
            ["lights_disconnected", numbers @ .., last] => {
                self.connect(&[numbers, &[last]].concat(), NOTHING)?;
            }
            ["later", seconds] => {
                let seconds = seconds.parse().map_err(|_| "later has no seconds")?;
                let mut later = self.later.lock().unwrap_or_else(PoisonError::into_inner);
                *later += Duration::from_secs(seconds);
            }
            _ => return Err(format!("nothing is called {}", words.join(" "))),
        }
        Ok(())
    }
}

impl<R: BufRead> Read for Script<R> {
    fn read(&mut self, into: &mut [u8]) -> io::Result<usize> {
        while self.at == self.line.len() {
            self.line.clear();
            self.at = 0;
            if self.from.read_until(b'\n', &mut self.line)? == 0 {
                return Ok(0);
            }
            if let Some(words) = self.line.strip_prefix(b"pretend ") {
                let words = String::from_utf8_lossy(words);
                self.stage.happens(&words).map_err(io::Error::other)?;
                self.line.clear();
            }
        }
        let rest = self.line.get(self.at..).unwrap_or_default();
        let count = rest.len().min(into.len());
        for (to, from) in into.iter_mut().zip(rest) {
            *to = *from;
        }
        self.at += count;
        Ok(count)
    }
}

#[allow(clippy::disallowed_methods)]
fn follows(stage: &Stage, file: &str) {
    let mut read = 0;
    loop {
        let text = fs::read(file).unwrap_or_default();
        while let Some(line) = text.get(read..).and_then(|rest| {
            let end = rest.iter().position(|&byte| byte == b'\n')?;
            rest.get(..end)
        }) {
            read += line.len() + 1;
            let words = String::from_utf8_lossy(line);
            if !words.trim().is_empty()
                && let Err(why) = stage.happens(&words)
            {
                eprintln!("{why}");
            }
        }
        thread::sleep(LOOKS_EVERY);
    }
}

fn main() -> Result<(), String> {
    hid::says_what_it_worked_on();
    let stage = Stage::new();
    let (devices, clock) = (stage.computer.devices(), stage.clone());
    let mut program = Program::new(move || Ok(devices.clone()))
        .with_maker(FamilyMaker::<Razer>::with(Models::made_up(
            sim::razer::TOYS,
        )))
        .with_maker(FamilyMaker::<Nzxt>::with(Models::made_up(sim::nzxt::TOYS)))
        .with_clock(move || clock.now());
    let mut arguments = env::args().skip(1);
    while let Some(argument) = arguments.next() {
        match argument.as_str() {
            "--echo" => program = program.with_echo(),
            "--follow" => {
                let file = arguments.next().ok_or("--follow has no file")?;
                let stage = stage.clone();
                thread::spawn(move || follows(&stage, &file));
            }
            name => stage.device(name)?.plug_in(),
        }
    }
    let script = Script {
        from: BufReader::new(io::stdin()),
        line: Vec::new(),
        at: 0,
        stage,
    };
    match run(program, script, io::stdout()) {
        Ended::Stopped | Ended::Closed => Ok(()),
        Ended::TooLong => Err("a line without an end came in".into()),
        Ended::Failed(why) => Err(why),
    }
}
