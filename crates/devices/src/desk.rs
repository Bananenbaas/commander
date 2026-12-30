// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::VecDeque;
use std::sync::Arc;
use std::time::{Duration, Instant};

use wire::{
    Answer, Code, Count, Fail, Fault, Nothing, Reason, Report, State, Status, Thread, Use, Wanted,
};

use crate::job::{Do, Done, Job, Saving, Worker};
use crate::maker::{Halt, Plugged, Until, Values, What};

const QUIET: Duration = Duration::from_secs(1);
const LOOK_EVERY: Duration = Duration::from_secs(2);
const LAST_TRY: Duration = Duration::from_secs(30);
const TRIES: [Duration; 3] = [LOOK_EVERY, Duration::from_secs(10), LAST_TRY];
const FAULTS_WITHIN: Duration = Duration::from_secs(600);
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
    saves: VecDeque<Saving>,
    until_closed: Vec<Asked>,
    asleep: bool,
    paused: bool,
    leaving: bool,
    before: Before,
    rests: Option<Until>,
    failed: bool,
    look_at: Instant,
    tried_at: Instant,
    tries: usize,
    broke_at: Option<Instant>,
}

#[derive(Clone, Copy, Debug)]
pub struct Asked {
    pub id: Count,
    pub due: Instant,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Before {
    Closed,
    NotOver,
    NeverClosed,
}

pub enum Out {
    Say(Report),
    Answer(Answer),
    Note(String),
    List,
    Do(Do),
}

impl Desk {
    pub fn new(
        of: Use,
        plugged: &Arc<dyn Plugged>,
        before: Before,
        asleep: bool,
        now: Instant,
    ) -> Self {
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
            saves: VecDeque::new(),
            until_closed: Vec::new(),
            asleep,
            paused: false,
            leaving: false,
            before,
            rests: None,
            failed: false,
            look_at: now,
            tried_at: now,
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
        let free = self.worker.is_none() && self.before == Before::Closed;
        free && self.wants_to_work() && now >= self.look_at
    }

    fn wants_to_work(&self) -> bool {
        let away = self.asleep || self.paused || self.leaving;
        !(away || self.failed || self.is_lost || self.rests.is_some())
    }

    pub fn critical(&self, now: Instant) -> Duration {
        let running = self.worker.as_ref().map(|worker| worker.critical(now));
        let waiting = self.saves.iter().map(|saving| saving.takes);
        running.unwrap_or_default() + waiting.sum()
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
        let Some(takes) = self.plugged.save_takes() else {
            let why = "nothing can be stored in this device";
            return self.fail(asked, Fail::new(Code::NotAllowed, why));
        };
        if let Err(fail) = self.fits(&wanted) {
            return self.fail(asked, fail);
        }
        if self.open && self.wants_to_work() {
            self.saves.push_back(Saving {
                asked,
                wanted,
                takes,
            });
        } else {
            let fail = self.not_now();
            self.fail(asked, fail);
        }
    }

    fn fits(&self, wanted: &Wanted) -> Result<(), Fail> {
        self.plugged.takes(wanted)?;
        let known = self.saves.back().map(|saving| &saving.wanted);
        let known = known.or(self.worker.as_ref().and_then(Worker::saves));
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
        self.settles();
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
        self.settles();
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
            self.closes(now);
            self.goes_on(now);
        }
    }

    pub fn is_listed(&mut self, changed: bool, asked: bool, now: Instant) {
        if changed {
            self.tries = 0;
        } else if !asked {
            return;
        }
        let tired = self.rests == Some(Until::LookedAgain);
        if changed || self.open {
            self.look_at = now;
        } else if tired {
            self.look_at = now.max(self.tried_at + LAST_TRY);
        }
        if tired {
            self.rests = None;
        }
    }

    pub fn is_there_twice(&mut self, twice: bool, now: Instant) {
        let refused = self.state == State::Refused && self.reasons == [Reason::TwoAlike {}];
        if twice && !refused && self.wants_to_work() {
            self.closes(now);
            let what = What::Refused(vec![Reason::TwoAlike {}], Until::LookedAgain);
            let why = "a second one was plugged in".into();
            self.halts(Halt { what, why }, now);
        } else if !twice && refused && !self.asleep && !self.failed {
            self.starts_anew(now);
        }
    }

    pub fn is_unplugged(&mut self, now: Instant) {
        let gone = Fail::new(Code::NotConnected, "the device was unplugged");
        self.puts_down(now, &gone);
        for asked in std::mem::take(&mut self.until_closed) {
            self.fail(asked, gone.clone());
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
        self.showing = None;
        if let Some(older) = self.applying.take() {
            if self.applies.is_some() {
                self.done(older);
            } else {
                self.applies = Some(older);
            }
        }
    }

    fn closes(&mut self, now: Instant) {
        self.is_not_open();
        if let Some(worker) = &mut self.worker {
            let (end, never) = worker.end(now);
            self.out.push(Out::Do(end));
            if let Some(never) = never {
                self.saves.push_front(never);
            }
        }
    }

    fn settles(&mut self) {
        if self.worker.is_some() || self.before == Before::NotOver {
            return;
        }
        let closed = self.before == Before::Closed;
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
        let ended = worker.ended_at.is_some();
        let mut stored = None;
        if let Some((answer, wrote)) = worker.finishes(&done) {
            self.out.push(Out::Answer(answer));
            stored = wrote;
        }
        self.values = done.values;
        let rev = stored.as_ref().map(|stored| stored.rev);
        if let Some(stored) = stored {
            let newer = |wanted: &mut Wanted| wanted.rev > stored.rev;
            self.wanted = self.wanted.take_if(newer).or(Some(stored));
        }
        if ended {
            return;
        }
        if let Err(halt) = done.result {
            return self.halts(halt, now);
        }
        self.open = true;
        self.tries = 0;
        self.look_at = now + LOOK_EVERY;
        self.has = rev.or(self.showing.take()).or(self.has);
        self.becomes(State::Ready, Vec::new());
        self.tells();
        let has = self.has_the_wanted();
        let shown = [self.applying.take(), self.applies.take_if(|_| has)];
        for asked in shown.into_iter().flatten() {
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

    pub fn is_over(&mut self, broke: Option<&str>, before: Before, now: Instant) {
        self.before = before;
        let worker = self.worker.take();
        if let (Some(why), Some(worker)) = (broke, worker) {
            self.broke(why, worker, now);
        }
        self.settles();
    }

    fn broke(&mut self, why: &str, mut worker: Worker, now: Instant) {
        let detail = why.chars().take(MOST_DETAIL).collect();
        let thread = Thread::Device;
        let fault = Fault { thread, detail };
        self.out.push(Out::Say(Report::Fault(fault)));
        self.said = None;
        let wrote = worker.breaks_off();
        let again = self.broke_at.replace(now);
        let again = again.is_some_and(|at| now.saturating_duration_since(at) < FAULTS_WITHIN);
        self.failed |= wrote.is_some() || again;
        self.out.extend(wrote.map(Out::Answer));
        let (_, never) = worker.end(now);
        self.saves.extend(never);
        self.is_not_open();
        self.fail_all(&Fail::new(Code::Failed, why));
        if !self.leaving {
            self.goes_on(now);
        }
    }

    pub fn old_one_is_over(&mut self, before: Before) {
        self.before = before;
        self.settles();
    }

    pub fn turn(&mut self, now: Instant) {
        self.minds_the_time(now);
        self.gives_work(now);
        self.tells();
    }

    fn minds_the_time(&mut self, now: Instant) {
        let waits_since = match &mut self.worker {
            None => Some(self.look_at),
            Some(worker) => {
                self.saves.extend(worker.calls_off_in_time(now));
                let wrote = worker.breaks_off_in_time(now);
                let late = wrote.is_some() || worker.is_quiet(now);
                let since = worker.ended_at.filter(|_| !worker.writes());
                self.out.extend(wrote.map(Out::Answer));
                if late && since.is_none() {
                    self.closes(now);
                    let what = What::Stopped;
                    let why = "it takes too long".into();
                    self.halts(Halt { what, why }, now);
                }
                since
            }
        };
        let is_quiet = |since: Instant| now.saturating_duration_since(since) >= QUIET;
        let late = self.state == State::Opening && self.wants_to_work();
        if late && waits_since.is_some_and(is_quiet) {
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
        saves.retain(|saving| {
            let in_time = now < saving.asked.due;
            if !in_time {
                let why = "the device was at work for too long";
                self.fail(saving.asked, Fail::new(Code::TooLate, why));
            }
            in_time
        });
        self.saves = saves;
    }

    fn gives_work(&mut self, now: Instant) {
        let works = self.wants_to_work();
        let shows = !self.has_the_wanted() && self.wanted.is_some();
        let Some(worker) = self
            .worker
            .as_mut()
            .filter(|worker| works && worker.is_idle())
        else {
            return;
        };
        let due = now >= self.look_at;
        let (job, saves) = if !self.open {
            if !due {
                return;
            }
            self.tried_at = now;
            let wanted = self.wanted.clone().filter(|_| self.saves.is_empty());
            (Job::Open(wanted), None)
        } else if let Some(saving) = self.saves.pop_front() {
            (
                Job::Save(saving.wanted.clone(), saving.asked.id),
                Some(saving),
            )
        } else if let Some(wanted) = self.wanted.clone().filter(|_| shows) {
            (Job::Show(wanted), None)
        } else if due {
            (Job::Look, None)
        } else {
            return;
        };
        if let Job::Open(Some(wanted)) | Job::Show(wanted) = &job {
            self.showing = Some(wanted.rev);
            self.applying = self.applies.take();
        }
        self.out.push(Out::Do(worker.does(job, saves, now)));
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

    fn fail(&mut self, asked: Asked, fail: Fail) {
        self.out.push(Out::Answer(Answer {
            id: Some(asked.id),
            result: Err(fail),
        }));
    }

    fn fail_all(&mut self, fail: &Fail) {
        let applies = [self.applying.take(), self.applies.take()];
        let saves = std::mem::take(&mut self.saves).into_iter();
        let saves = saves.map(|saving| saving.asked);
        for asked in applies.into_iter().flatten().chain(saves) {
            self.fail(asked, fail.clone());
        }
    }
}
