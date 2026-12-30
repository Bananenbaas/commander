// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};
use std::time::{Duration, Instant};

use model::UsbId;
use wire::{Message, Outcome, Use, Wanted};

use crate::maker::{Halt, Plugged, Values};
use crate::program::Ended;
use crate::writes::Writing;

pub enum Do {
    Say(Message),
    Claim,
    List,
    Start(Start),
    Job(u64, Job),
    End(u64),
    GiveUp(u64),
    Echo(Use),
    AskEcho,
    Leave,
    Quit(Ended),
}

pub struct Start {
    pub number: u64,
    pub usb: UsbId,
    pub of: Use,
    pub plugged: Arc<dyn Plugged>,
    pub beats: Arc<AtomicUsize>,
}

pub enum Job {
    Open(Option<Wanted>),
    Show(Wanted),
    Look,
    Save(Wanted, Writing),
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

pub struct Worker {
    pub number: u64,
    pub usb: UsbId,
    pub doing: Option<Doing>,
    pub ended_at: Option<Instant>,
    beats: Arc<AtomicUsize>,
}

pub struct Doing {
    pub saves: bool,
    pub since: Instant,
    pub late: bool,
    heard_at: Instant,
    beats: usize,
}

impl Worker {
    pub fn new(start: &Start) -> Self {
        Self {
            number: start.number,
            usb: start.usb,
            doing: None,
            ended_at: None,
            beats: start.beats.clone(),
        }
    }

    pub fn is_idle(&self) -> bool {
        self.doing.is_none() && self.ended_at.is_none()
    }

    pub fn saves(&self) -> bool {
        self.doing.as_ref().is_some_and(|doing| doing.saves)
    }

    pub fn does(&mut self, job: Job, now: Instant) -> Do {
        self.doing = Some(Doing {
            saves: matches!(job, Job::Save(..)),
            since: now,
            late: false,
            heard_at: now,
            beats: self.beats.load(Ordering::SeqCst),
        });
        Do::Job(self.number, job)
    }

    pub fn end(&mut self, now: Instant) -> Do {
        self.ended_at.get_or_insert(now);
        Do::End(self.number)
    }

    pub fn gets_late(&mut self, now: Instant, most: Duration) -> bool {
        let beats = self.beats.load(Ordering::SeqCst);
        let Some(doing) = &mut self.doing else {
            return false;
        };
        if doing.beats != beats {
            doing.beats = beats;
            doing.heard_at = now;
        }
        let quiet = now.saturating_duration_since(doing.heard_at) >= most;
        if doing.saves || doing.late || !quiet {
            return false;
        }
        doing.late = true;
        true
    }
}
