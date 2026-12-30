// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::VecDeque;
use std::sync::Arc;
use std::time::{Duration, Instant};

use wire::{
    Answer, Code, Count, Fail, Fault, Nothing, Outcome, Reason, Report, Saved, State, Status,
    Thread, Use, Wanted,
};

use crate::job::{Do, Done, Job, Worker};
use crate::maker::{Halt, Plugged, Until, Values, What};
use crate::writes::Writes;

const QUIET: Duration = Duration::from_secs(1);
const LOOK_EVERY: Duration = Duration::from_secs(2);
const TRIES: [Duration; 3] = [LOOK_EVERY, Duration::from_secs(10), Duration::from_secs(30)];
const FAULTS_WITHIN: Duration = Duration::from_secs(600);
const LAST_OF_A_WRITE: Duration = Duration::from_secs(1);
const MOST_DETAIL: usize = 300;

pub struct Desk {
    pub of: Use,
    pub out: Vec<Out>,
    pub worker: Option<Worker>,
    pub is_lost: bool,
    plugged: Arc<dyn Plugged>,
    state: State,
    reasons: Vec<Reason>,
    values: Values,
    said: Option<Status>,
    says_again: bool,
    open: bool,
    has: Option<Count>,
    wanted: Option<Wanted>,
    showing: Option<Count>,
    applying: Option<Asked>,
    applies: Option<Asked>,
    saving: Option<(Asked, Wanted)>,
    saves: VecDeque<(Asked, Wanted)>,
    until_closed: Vec<Asked>,
    asleep: bool,
    paused: bool,
    leaving: bool,
    stuck: bool,
    rests: Option<Until>,
    failed: bool,
    look_at: Instant,
    tries: usize,
    broke_at: Option<Instant>,
}

#[derive(Clone, Copy, Debug)]
pub struct Asked {
    pub id: Count,
    pub due: Instant,
}

pub enum Out {
    Say(Report),
    Answer(Answer),
    Note(String),
    List,
    Do(Do),
}

impl Desk {
    pub fn new(of: Use, plugged: &Arc<dyn Plugged>, asleep: bool, now: Instant) -> Self {
        Self {
            of,
            out: Vec::new(),
            worker: None,
            is_lost: false,
            plugged: plugged.clone(),
            state: State::Opening,
            reasons: Vec::new(),
            values: Values::default(),
            said: None,
            says_again: false,
            open: false,
            has: None,
            wanted: None,
            showing: None,
            applying: None,
            applies: None,
            saving: None,
            saves: VecDeque::new(),
            until_closed: Vec::new(),
            asleep,
            paused: false,
            leaving: false,
            stuck: false,
            rests: None,
            failed: false,
            look_at: now,
            tries: 0,
            broke_at: None,
        }
    }

    pub fn said(&self) -> Option<Status> {
        self.said.clone()
    }

    pub fn is_ready(&self) -> bool {
        self.state == State::Ready
    }

    pub fn is_closed(&self) -> bool {
        self.state == State::Closed
    }

    pub fn needs_a_worker(&self, now: Instant) -> bool {
        self.worker.is_none() && self.wants_to_work() && now >= self.look_at
    }

    fn wants_to_work(&self) -> bool {
        let away = self.asleep || self.paused || self.leaving;
        !(away || self.failed || self.is_lost || self.rests.is_some())
    }

    pub fn critical(&self, now: Instant) -> Duration {
        let takes = self.plugged.save_takes().unwrap_or_default();
        let doing = self
            .worker
            .as_ref()
            .and_then(|worker| worker.doing.as_ref());
        let running = doing.filter(|doing| doing.saves).map(|doing| {
            let took = now.saturating_duration_since(doing.since);
            takes.saturating_sub(took).max(LAST_OF_A_WRITE)
        });
        let waiting = u32::try_from(self.saves.len()).unwrap_or(u32::MAX);
        running.unwrap_or_default() + takes.saturating_mul(waiting)
    }

    pub fn apply(&mut self, asked: Asked, wanted: Wanted, now: Instant) {
        if let Err(fail) = self.fits(&wanted) {
            return self.fail(asked, fail);
        }
        let same = self.wanted.as_ref() == Some(&wanted);
        self.wanted = Some(wanted);
        if same && self.has_the_wanted() {
            return self.done(asked);
        }
        if self.rests == Some(Until::OtherSettings) {
            self.starts_anew(now);
        }
        let goes_on = matches!(self.state, State::Ready | State::Opening);
        if goes_on && self.wants_to_work() {
            if let Some(older) = self.applies.replace(asked) {
                self.done(older);
            }
        } else {
            let fail = self.not_now();
            self.fail(asked, fail);
        }
    }

    pub fn save(&mut self, asked: Asked, wanted: Wanted) {
        if self.plugged.save_takes().is_none() {
            let why = "nothing can be stored in this device";
            return self.fail(asked, Fail::new(Code::NotAllowed, why));
        }
        if let Err(fail) = self.fits(&wanted) {
            return self.fail(asked, fail);
        }
        if self.open && self.wants_to_work() {
            self.saves.push_back((asked, wanted));
        } else {
            let fail = self.not_now();
            self.fail(asked, fail);
        }
    }

    fn fits(&self, wanted: &Wanted) -> Result<(), Fail> {
        self.plugged.takes(wanted)?;
        let known = self.saves.back().map(|(_, wanted)| wanted);
        let known = known.or(self.saving.as_ref().map(|(_, wanted)| wanted));
        for known in known.into_iter().chain(&self.wanted) {
            let (new, last) = (wanted.rev.get(), known.rev.get());
            if new < last || new == last && known.parts != wanted.parts {
                let why = format!("settings {new} came after settings {last}");
                return Err(Fail::new(Code::BadArgs, &why));
            }
        }
        Ok(())
    }

    fn has_the_wanted(&self) -> bool {
        self.open && self.has == self.wanted.as_ref().map(|wanted| wanted.rev)
    }

    fn not_now(&self) -> Fail {
        let (code, why) = match self.state {
            _ if self.asleep => (Code::NotAllowed, "the PC sleeps"),
            State::Opening | State::Ready => (Code::Busy, "the device isn't open yet"),
            State::Held => (Code::Held, "another program has the device"),
            State::Silent => (Code::NoAnswer, "the device doesn't answer"),
            State::Refused => (Code::Refused, "the device can't be used this way"),
            State::Paused => (Code::NotAllowed, "the device is paused"),
            State::Failed => (Code::Failed, "the thread of the device failed"),
            State::Stopping | State::StillStopping | State::Closed => {
                (Code::Stopping, "the device is let go")
            }
        };
        let who = self.reasons.iter().find_map(|reason| match reason {
            Reason::MakerSoftware { name } => Some(name.as_str()),
            Reason::WindowsLighting {}
            | Reason::TwoAlike {}
            | Reason::Firmware {}
            | Reason::Shape {}
            | Reason::NotIdentified {} => None,
        });
        Fail::new(code, who.unwrap_or(why))
    }

    pub fn release(&mut self, asked: Asked, now: Instant) {
        self.until_closed.push(asked);
        self.leave(now);
    }

    pub fn leave(&mut self, now: Instant) {
        if !self.leaving {
            self.leaving = true;
            self.becomes(State::Stopping, Vec::new());
            self.puts_down(now, &Fail::new(Code::Stopping, "the device is let go"));
        }
        if self.worker.is_none() {
            self.settles(!self.stuck);
        }
    }

    pub fn pause(&mut self, asked: Asked, now: Instant) {
        if self.leaving {
            let fail = self.not_now();
            return self.fail(asked, fail);
        }
        self.until_closed.push(asked);
        if !self.paused {
            self.paused = true;
            self.becomes(State::Paused, Vec::new());
            self.puts_down(now, &Fail::new(Code::NotAllowed, "the device is paused"));
        }
        if self.worker.is_none() {
            self.settles(!self.stuck);
        }
    }

    pub fn resume(&mut self, asked: Asked, now: Instant) {
        if self.leaving {
            let fail = self.not_now();
            return self.fail(asked, fail);
        }
        self.done(asked);
        if self.paused {
            self.paused = false;
            self.goes_on(now);
        }
    }

    pub fn sleeps(&mut self, now: Instant) {
        self.asleep = true;
        if !self.leaving {
            self.puts_down(now, &Fail::new(Code::NotAllowed, "the PC goes to sleep"));
            self.goes_on(now);
        }
    }

    pub fn wakes(&mut self, afresh: bool, now: Instant) {
        self.asleep = false;
        self.says_again = true;
        if afresh && !self.leaving && !self.paused {
            self.applies = self.applies.take().or(self.applying.take());
            self.closes(now);
            self.goes_on(now);
        }
    }

    pub fn looks_again(&mut self, now: Instant) {
        self.tries = 0;
        self.look_at = now;
        if self.rests == Some(Until::LookedAgain) {
            self.rests = None;
        }
    }

    pub fn is_unplugged(&mut self, now: Instant) {
        let gone = Fail::new(Code::NotConnected, "the device was unplugged");
        self.puts_down(now, &gone);
        for asked in std::mem::take(&mut self.until_closed) {
            self.fail(asked, gone.clone());
        }
        if let Some((asked, _)) = self.saving.take() {
            self.fail(asked, gone);
        }
    }

    fn goes_on(&mut self, now: Instant) {
        if self.failed {
            self.becomes(State::Failed, Vec::new());
        } else if self.paused {
            self.becomes(State::Paused, Vec::new());
        } else {
            self.starts_anew(now);
        }
    }

    fn starts_anew(&mut self, now: Instant) {
        self.rests = None;
        self.tries = 0;
        self.look_at = now;
        self.becomes(State::Opening, Vec::new());
    }

    fn puts_down(&mut self, now: Instant, fail: &Fail) {
        self.closes(now);
        self.fail_all(fail);
    }

    fn is_not_open(&mut self) {
        self.open = false;
        self.has = None;
    }

    fn closes(&mut self, now: Instant) {
        self.is_not_open();
        if let Some(worker) = &mut self.worker {
            self.out.push(Out::Do(worker.end(now)));
        }
    }

    fn settles(&mut self, closed: bool) {
        self.stuck = !closed;
        if self.leaving {
            let state = if closed {
                State::Closed
            } else {
                State::StillStopping
            };
            self.becomes(state, Vec::new());
        }
        self.tells();
        for asked in std::mem::take(&mut self.until_closed) {
            if closed {
                self.done(asked);
            } else {
                self.fail(asked, Fail::new(Code::Failed, "the device can't be closed"));
            }
        }
    }

    pub fn hears(&mut self, done: Done, now: Instant) {
        let Some(worker) = &mut self.worker else {
            return;
        };
        worker.doing = None;
        let ended = worker.ended_at.is_some();
        let showed = self.showing.take();
        self.values = done.values;
        let saving = self.saving.take();
        let mut stored = None;
        let result = match (saving, done.result) {
            (Some((asked, wanted)), Ok(outcome)) => {
                let outcome = outcome.unwrap_or(Outcome::Unknown);
                self.saved(asked, outcome);
                stored = (outcome == Outcome::Stored).then_some(wanted);
                Ok(())
            }
            (Some((asked, _)), Err(halt)) => {
                self.fail(asked, Fail::new(Code::Failed, &halt.why));
                Err(halt)
            }
            (None, result) => result.map(|_| ()),
        };
        if ended {
            return;
        }
        if let Err(halt) = result {
            return self.halts(halt, now);
        }
        self.open = true;
        self.tries = 0;
        self.look_at = now + LOOK_EVERY;
        self.has = showed.or(self.has);
        if let Some(stored) = stored {
            self.has = Some(stored.rev);
            let newer = |wanted: &mut Wanted| wanted.rev > stored.rev;
            self.wanted = self.wanted.take_if(newer).or(Some(stored));
        }
        self.becomes(State::Ready, Vec::new());
        self.tells();
        if let Some(asked) = self.applying.take() {
            self.done(asked);
        }
    }

    pub fn halts(&mut self, halt: Halt, now: Instant) {
        let before = self.state;
        self.is_not_open();
        match halt.what {
            What::Lost => {
                self.is_lost = true;
                return;
            }
            What::Held(reasons) => {
                self.tries = 0;
                self.look_at = now + LOOK_EVERY;
                self.becomes(State::Held, reasons);
            }
            What::Refused(reasons, Until::LookedAgain) => {
                self.becomes(State::Refused, reasons);
                self.tries_later(now);
            }
            What::Refused(reasons, until) => {
                self.becomes(State::Refused, reasons);
                self.rests = Some(until);
            }
            What::Silent | What::Stopped => {
                self.becomes(State::Silent, Vec::new());
                self.tries_later(now);
                self.out.push(Out::List);
            }
        }
        if before != self.state {
            let state = self.state;
            self.out.push(Out::Note(format!("{state}: {}", halt.why)));
        }
        self.tells();
        let fail = self.not_now();
        self.fail_all(&fail);
    }

    fn tries_later(&mut self, now: Instant) {
        match TRIES.get(self.tries) {
            Some(wait) => {
                self.look_at = now + *wait;
                self.tries += 1;
            }
            None => self.rests = Some(Until::LookedAgain),
        }
    }

    pub fn broke(&mut self, why: &str, now: Instant) {
        let detail = why.chars().take(MOST_DETAIL).collect();
        let thread = Thread::Device;
        let fault = Fault { thread, detail };
        self.out.push(Out::Say(Report::Fault(fault)));
        self.said = None;
        self.worker = None;
        self.showing = None;
        self.is_not_open();
        let saving = self.saving.take();
        let wrote = saving.is_some();
        if let Some((asked, _)) = saving {
            self.saved(asked, Outcome::Unknown);
        }
        let again = self.broke_at.replace(now);
        let again = again.is_some_and(|at| now.saturating_duration_since(at) < FAULTS_WITHIN);
        self.failed |= wrote || again;
        self.fail_all(&Fail::new(Code::Failed, why));
        if !self.leaving {
            self.goes_on(now);
        }
    }

    pub fn is_over(&mut self, closed: bool) {
        self.worker = None;
        self.settles(closed);
    }

    pub fn turn(&mut self, now: Instant, writes: &Writes) {
        self.minds_the_time(now);
        self.gives_work(now, writes);
        self.tells();
    }

    fn minds_the_time(&mut self, now: Instant) {
        let is_quiet = |since: Instant| now.saturating_duration_since(since) >= QUIET;
        let late = match &mut self.worker {
            None => is_quiet(self.look_at),
            Some(worker) => match worker.ended_at {
                None => {
                    let late = worker.gets_late(now, QUIET);
                    let given_up = late.then(|| Out::Do(Do::GiveUp(worker.number)));
                    self.out.extend(given_up);
                    late
                }
                Some(at) => !worker.saves() && is_quiet(at),
            },
        };
        if late && self.wants_to_work() && self.state != State::Silent {
            self.is_not_open();
            self.becomes(State::Silent, Vec::new());
            self.tells();
            let fail = self.not_now();
            self.fail_all(&fail);
        }
        let mut waiting = std::mem::take(&mut self.until_closed);
        for asked in waiting.extract_if(.., |asked| now >= asked.due) {
            if self.leaving {
                self.becomes(State::StillStopping, Vec::new());
                self.tells();
            }
            let why = "the device isn't closed yet";
            self.fail(asked, Fail::new(Code::NoAnswer, why));
        }
        self.until_closed = waiting;
        let is_due = |asked: &mut Asked| now >= asked.due;
        let late = [self.applying.take_if(is_due), self.applies.take_if(is_due)];
        for asked in late.into_iter().flatten() {
            self.fail(asked, Fail::new(Code::Busy, "the device is still at work"));
        }
        let mut saves = std::mem::take(&mut self.saves);
        saves.retain(|(asked, _)| {
            let in_time = now < asked.due;
            if !in_time {
                let why = "another write took too long";
                self.fail(*asked, Fail::new(Code::TooLate, why));
            }
            in_time
        });
        self.saves = saves;
    }

    fn gives_work(&mut self, now: Instant, writes: &Writes) {
        let due = now >= self.look_at;
        let (open, works) = (self.open, self.wants_to_work());
        let shows = !self.has_the_wanted() && self.wanted.is_some();
        let Some(worker) = &mut self.worker else {
            return;
        };
        if !works || !worker.is_idle() {
            return;
        }
        if !open {
            if due {
                let open = worker.does(Job::Open(self.wanted.clone()), now);
                self.out.push(Out::Do(open));
                self.showing = self.wanted.as_ref().map(|wanted| wanted.rev);
                self.applying = self.applies.take();
            }
        } else if let Some((asked, wanted)) = self.saves.pop_front() {
            let save = worker.does(Job::Save(wanted.clone(), writes.begin()), now);
            self.out.push(Out::Do(save));
            self.saving = Some((asked, wanted));
        } else if let Some(wanted) = self.wanted.clone().filter(|_| shows) {
            self.showing = Some(wanted.rev);
            self.out.push(Out::Do(worker.does(Job::Show(wanted), now)));
            self.applying = self.applies.take();
        } else if due {
            self.out.push(Out::Do(worker.does(Job::Look, now)));
        }
    }

    fn tells(&mut self) {
        let status = Status {
            state: self.state,
            reasons: self.reasons.clone(),
            rev: self.has,
            firmware: self.values.firmware.clone(),
            parts: if self.open {
                self.values.parts.clone()
            } else {
                Vec::new()
            },
        };
        let again = std::mem::take(&mut self.says_again);
        if again || self.said.as_ref() != Some(&status) {
            self.said = Some(status.clone());
            self.out.push(Out::Say(Report::Status(status)));
        }
    }

    fn becomes(&mut self, state: State, reasons: Vec<Reason>) {
        self.state = state;
        self.reasons = reasons;
    }

    fn done(&mut self, asked: Asked) {
        let done = Answer::to(Some(asked.id), &Nothing {});
        self.out.push(Out::Answer(done));
    }

    fn saved(&mut self, asked: Asked, outcome: Outcome) {
        let saved = Answer::to(Some(asked.id), &Saved { outcome });
        self.out.push(Out::Answer(saved));
    }

    fn fail(&mut self, asked: Asked, fail: Fail) {
        self.out.push(Out::Answer(Answer {
            id: Some(asked.id),
            result: Err(fail),
        }));
    }

    fn fail_all(&mut self, fail: &Fail) {
        let applies = [self.applying.take(), self.applies.take()];
        let saves = std::mem::take(&mut self.saves).into_iter();
        let saves = saves.map(|(asked, _)| asked);
        for asked in applies.into_iter().flatten().chain(saves) {
            self.fail(asked, fail.clone());
        }
    }
}
