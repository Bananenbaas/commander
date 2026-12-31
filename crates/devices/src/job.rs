// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::atomic::{AtomicUsize, Ordering};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::{Duration, Instant};

use hid::{Connection, Spot};
use model::UsbId;
use wire::{Answer, Code, Fail, Message, Outcome, Saved, Use, Wanted};

use crate::desk::Asked;
use crate::maker::{Halt, Plugged, Values};
use crate::program::Ended;

pub const LONGEST_WRITE: Duration = Duration::from_secs(180);
const LEAST_TOLD_OF_A_WRITE: Duration = Duration::from_secs(3);

pub enum Do {
    Say(Message),
    Claim,
    List(Vec<UsbId>),
    Start(Start),
    Job(u64, Job, Turn),
    End(u64),
    Echo(Use),
    AskEcho,
    Leave,
    Quit(Ended),
}

pub struct Start {
    pub number: u64,
    pub spot: Spot,
    pub of: Use,
    pub connection: Connection,
    pub plugged: Arc<dyn Plugged>,
    pub beats: Arc<AtomicUsize>,
}

pub enum Job {
    Open(Option<Wanted>),
    Show(Wanted),
    Look,
    Save(Wanted, wire::Count),
}

#[derive(Debug)]
pub struct Done {
    pub result: Result<Option<Outcome>, Halt>,
    pub values: Values,
}

#[derive(Debug)]
pub struct Over {
    pub closed: bool,
    pub broke: Option<String>,
}

#[derive(Clone, Default)]
pub struct Turn(Arc<Mutex<Stage>>);

#[derive(Clone, Copy, Default)]
enum Stage {
    #[default]
    Waits,
    Begun(Instant),
    CalledOff,
}

impl Turn {
    fn stage(&self) -> MutexGuard<'_, Stage> {
        self.0.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub fn begins(&self, clock: impl FnOnce() -> Instant) -> bool {
        let mut stage = self.stage();
        let begins = matches!(*stage, Stage::Waits);
        if begins {
            *stage = Stage::Begun(clock());
        }
        begins
    }

    pub fn is_called_off(&self) -> bool {
        let mut stage = self.stage();
        if matches!(*stage, Stage::Waits) {
            *stage = Stage::CalledOff;
        }
        matches!(*stage, Stage::CalledOff)
    }

    pub fn is_given_up(&self) {
        *self.stage() = Stage::CalledOff;
    }

    pub fn begun_at(&self) -> Option<Instant> {
        match *self.stage() {
            Stage::Begun(at) => Some(at),
            Stage::Waits | Stage::CalledOff => None,
        }
    }
}

pub struct Worker {
    pub number: u64,
    pub spot: Spot,
    pub ended_at: Option<Instant>,
    doing: Option<Doing>,
    beats: Arc<AtomicUsize>,
    silence: Duration,
}

struct Doing {
    turn: Turn,
    saves: Option<Saving>,
    heard_at: Instant,
    beats: usize,
}

pub struct Saving {
    pub asked: Asked,
    pub wanted: Wanted,
    pub takes: Duration,
}

impl Worker {
    pub fn new(start: &Start) -> Self {
        Self {
            number: start.number,
            spot: start.spot.clone(),
            doing: None,
            ended_at: None,
            beats: start.beats.clone(),
            silence: start.plugged.silence(),
        }
    }

    pub fn is_idle(&self) -> bool {
        self.doing.is_none() && self.ended_at.is_none()
    }

    pub fn is_at_work(&self) -> bool {
        self.doing.is_some() && self.ended_at.is_none()
    }

    pub fn writes(&self) -> bool {
        self.writes_since().is_some()
    }

    pub fn saves(&self) -> Option<&Wanted> {
        let saves = self.doing.as_ref().and_then(|doing| doing.saves.as_ref());
        saves.map(|saving| &saving.wanted)
    }

    fn writes_since(&self) -> Option<Instant> {
        let saves = self.doing.as_ref().filter(|doing| doing.saves.is_some());
        saves.and_then(|doing| doing.turn.begun_at())
    }

    pub fn critical(&self, now: Instant) -> Duration {
        let doing = self.doing.as_ref();
        let Some(saving) = doing.and_then(|doing| doing.saves.as_ref()) else {
            return Duration::ZERO;
        };
        self.writes_since().map_or(saving.takes, |since| {
            let took = now.saturating_duration_since(since);
            saving.takes.saturating_sub(took).max(LEAST_TOLD_OF_A_WRITE)
        })
    }

    pub fn does(&mut self, job: Job, saves: Option<Saving>, now: Instant) -> Do {
        let turn = Turn::default();
        self.doing = Some(Doing {
            turn: turn.clone(),
            saves,
            heard_at: now,
            beats: self.beats.load(Ordering::SeqCst),
        });
        Do::Job(self.number, job, turn)
    }

    pub fn end(&mut self, now: Instant) -> (Do, Option<Saving>) {
        self.ended_at.get_or_insert(now);
        let never = self.doing.take_if(|doing| doing.turn.is_called_off());
        (Do::End(self.number), never.and_then(|doing| doing.saves))
    }

    pub fn calls_off_in_time(&mut self, now: Instant) -> Option<Saving> {
        let late = self.doing.take_if(|doing| {
            let late = |saving: &Saving| now >= saving.asked.due;
            doing.saves.as_ref().is_some_and(late) && doing.turn.is_called_off()
        });
        late.and_then(|doing| doing.saves)
    }

    pub fn finishes(&mut self, done: &Done) -> Option<(Answer, Option<Wanted>)> {
        let saving = self.doing.take()?.saves?;
        let id = Some(saving.asked.id);
        Some(match &done.result {
            Ok(outcome) => {
                let outcome = outcome.unwrap_or(Outcome::Unknown);
                let stored = outcome == Outcome::Stored;
                let answer = Answer::to(id, &Saved { outcome });
                (answer, stored.then_some(saving.wanted))
            }
            Err(halt) => {
                let result = Err(Fail::new(Code::Failed, &halt.why));
                (Answer { id, result }, None)
            }
        })
    }

    pub fn breaks_off(&mut self) -> Option<Answer> {
        let writes = self.writes();
        let saving = self.doing.as_mut()?.saves.take_if(|_| writes)?;
        self.doing.as_ref()?.turn.is_given_up();
        let outcome = Outcome::Unknown;
        Some(Answer::to(Some(saving.asked.id), &Saved { outcome }))
    }

    pub fn breaks_off_in_time(&mut self, now: Instant) -> Option<Answer> {
        let since = self.writes_since()?;
        let late = now.saturating_duration_since(since) >= LONGEST_WRITE;
        if late { self.breaks_off() } else { None }
    }

    pub fn is_quiet(&mut self, now: Instant) -> bool {
        let (beats, writes) = (self.beats.load(Ordering::SeqCst), self.writes());
        let Some(doing) = &mut self.doing else {
            return false;
        };
        if doing.beats != beats {
            doing.beats = beats;
            doing.heard_at = now;
        }
        !writes && now.saturating_duration_since(doing.heard_at) >= self.silence
    }
}
