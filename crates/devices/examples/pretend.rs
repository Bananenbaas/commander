// SPDX-License-Identifier: GPL-2.0-or-later

use std::env;
use std::io::{self, BufRead, BufReader, Read};
use std::sync::{Arc, Mutex, PoisonError};
use std::time::{Duration, Instant};

use devices::{Ended, Program, RazerMaker, run};
use family_razer::Models;
use sim::razer::{TOYS, answered, keyboard, mouse, read_only_mouse};
use sim::{Computer, Fault, Pretend};

const SYNAPSE: &str = "RazerAppEngine.exe";

#[derive(Clone)]
struct Stage {
    computer: Computer,
    keyboard: Pretend,
    mouse: Pretend,
    read_only_mouse: Pretend,
    later: Arc<Mutex<Duration>>,
}

struct Script<R> {
    from: R,
    line: Vec<u8>,
    at: usize,
    stage: Stage,
}

fn shows_what_is_sent(device: &Pretend, name: &'static str, firmware: [u8; 2]) {
    device.answers(move |packet| {
        let bytes: Vec<String> = packet.iter().map(|byte| format!("{byte:02x}")).collect();
        eprintln!("sent {name} {}", bytes.join(" "));
        answered(packet, firmware)
    });
}

impl Stage {
    fn new() -> Self {
        let (keyboard, mouse) = (keyboard([1, 3]), mouse([1, 2]));
        let read_only_mouse = read_only_mouse();
        shows_what_is_sent(&keyboard, "keyboard", [1, 3]);
        shows_what_is_sent(&mouse, "mouse", [1, 2]);
        shows_what_is_sent(&read_only_mouse, "read_only_mouse", [1, 2]);
        let all = [keyboard.clone(), mouse.clone(), read_only_mouse.clone()];
        all.iter().for_each(Pretend::unplug);
        Self {
            computer: Computer::new(&all),
            keyboard,
            mouse,
            read_only_mouse,
            later: Arc::default(),
        }
    }

    fn device(&self, name: &str) -> Result<&Pretend, String> {
        match name {
            "keyboard" => Ok(&self.keyboard),
            "mouse" => Ok(&self.mouse),
            "read_only_mouse" => Ok(&self.read_only_mouse),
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
            ["goes_on", name] => self.device(name)?.let_go(),
            ["maker_software_starts"] => self.computer.starts(SYNAPSE),
            ["maker_software_ends"] => self.computer.ends(SYNAPSE),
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

fn main() -> Result<(), String> {
    let stage = Stage::new();
    let (devices, clock) = (stage.computer.devices(), stage.clone());
    let mut program = Program::new(move || Ok(devices.clone()))
        .with_maker(RazerMaker::with(Models::made_up(TOYS)))
        .with_clock(move || clock.now());
    for argument in env::args().skip(1) {
        if argument == "--echo" {
            program = program.with_echo();
        } else {
            stage.device(&argument)?.plug_in();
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
