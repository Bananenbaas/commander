// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, BTreeSet};
use std::sync::Arc;
use std::time::{Duration, Instant};

use hid::{Connection, Devices, Listed, Spot};
use model::UsbId;
use wire::{
    Alive, Answer, Call, Code, Count, Event, Fail, Hello, Level, Log, Message, Nothing, Order,
    Pace, Press, Refused, Report, State, Status, Subject, Thread, Unit, Units, Use, WITHIN,
    Welcome, limits,
};

use crate::alone::NotAlone;
use crate::desk::{Asked, Desk};
use crate::job::{Do, Done, Over, Worker};
use crate::lister::{Late, List};
use crate::maker::{Maker, Plugged};
use crate::program::{Ended, Program, fault};

const ASLEEP: Duration = Duration::from_secs(10);
const GOODBYE: Duration = Duration::from_millis(800);

pub enum Incoming {
    Line(Result<Message, Refused>, Instant),
    TooLong,
    Claimed(Result<Devices, NotAlone>),
    Listed(Result<List, String>),
    ListedLate(Late),
    Press(Use, Press),
    NoPress,
    NotStarted(u64, String),
    Done(u64, Done),
    Over(u64, Over),
    Fault(Thread, String),
    End(Ended),
}

pub(crate) enum Stage {
    Waiting,
    Starting(Count),
    Ready,
    Ending {
        with: Ended,
        call: Option<Count>,
        due: Instant,
    },
}

pub(crate) struct Place {
    pub spot: Spot,
    pub connection: Connection,
    pub plugged: Arc<dyn Plugged>,
    pub desk: Option<Desk>,
}

pub struct Router {
    version: &'static str,
    echoes: bool,
    known: Vec<Arc<dyn Maker>>,
    pub(crate) now: Instant,
    pub(crate) todo: Vec<Do>,
    pub(crate) stage: Stage,
    pub(crate) level: Level,
    pub(crate) has_devices: bool,
    pub(crate) makers: Vec<Arc<dyn Maker>>,
    pub(crate) units: Units,
    pub(crate) places: BTreeMap<Unit, Place>,
    pub(crate) orphans: Vec<Worker>,
    pub(crate) workers: u64,
    pub(crate) calls: BTreeMap<Count, Option<Unit>>,
    pub(crate) never_closed: BTreeSet<Spot>,
    pub(crate) listing: Option<Vec<Asked>>,
    pub(crate) list_next: Option<Vec<Asked>>,
    pub(crate) listed_at: Option<Instant>,
    pub(crate) last_list: BTreeMap<Spot, Vec<Listed>>,
    pub(crate) skip: Vec<String>,
    pub(crate) unknown: Vec<UsbId>,
    pub(crate) asked_late: BTreeSet<UsbId>,
    pub(crate) lost: BTreeMap<Spot, (Connection, Instant)>,
    pub(crate) sleeping: Vec<Asked>,
    pub(crate) asleep: bool,
    turned_at: Option<Instant>,
    pub(crate) woke_at: Option<Instant>,
    logs: Pace,
    left_out: usize,
    crowded: BTreeSet<Unit>,
}

impl Router {
    pub fn new(program: Program) -> Self {
        Self {
            version: program.version,
            echoes: program.echo,
            known: program.makers,
            now: Instant::now(),
            todo: Vec::new(),
            stage: Stage::Waiting,
            level: Level::Error,
            has_devices: false,
            makers: Vec::new(),
            units: Units::new(),
            places: BTreeMap::new(),
            orphans: Vec::new(),
            workers: 0,
            calls: BTreeMap::new(),
            never_closed: BTreeSet::new(),
            listing: None,
            list_next: None,
            listed_at: None,
            last_list: BTreeMap::new(),
            skip: Vec::new(),
            unknown: Vec::new(),
            asked_late: BTreeSet::new(),
            lost: BTreeMap::new(),
            sleeping: Vec::new(),
            asleep: false,
            turned_at: None,
            woke_at: None,
            logs: Pace::new(limits::LOGS),
            left_out: 0,
            crowded: BTreeSet::new(),
        }
    }

    pub(crate) fn all_workers(&self) -> impl Iterator<Item = &Worker> {
        let desks = self.places.values().filter_map(|place| place.desk.as_ref());
        let theirs = desks.filter_map(|desk| desk.worker.as_ref());
        theirs.chain(&self.orphans)
    }

    pub fn waits(&self) -> bool {
        let calls = !self.calls.is_empty() || matches!(self.stage, Stage::Ending { .. });
        calls || self.list_next.is_some() || self.all_workers().any(|worker| !worker.is_idle())
    }

    pub fn happens(&mut self, what: Option<Incoming>, now: Instant) -> Vec<Do> {
        self.now = now;
        if let Some(what) = what {
            self.step(what);
        }
        self.turn();
        std::mem::take(&mut self.todo)
    }

    fn step(&mut self, incoming: Incoming) {
        match incoming {
            Incoming::Line(line, at) => self.line(line, at),
            Incoming::TooLong => self.too_long(limits::LINE),
            Incoming::Claimed(claimed) => self.claimed(claimed),
            Incoming::Listed(listed) => self.listed(listed),
            Incoming::ListedLate(late) => self.listed_late(late),
            Incoming::Press(of, press) => self.press(of, press),
            Incoming::NoPress => self.log(Level::Warning, "a ping got no press"),
            Incoming::NotStarted(number, why) => self.not_started(number, why),
            Incoming::Done(number, done) => self.did(number, done),
            Incoming::Over(number, over) => self.is_over(number, &over),
            Incoming::Fault(thread, why) => {
                self.send(fault(thread, &why));
                self.end(Ended::Failed(why), None, GOODBYE);
            }
            Incoming::End(Ended::TooLong) => {
                self.too_long(limits::END);
                self.end(Ended::TooLong, None, GOODBYE);
            }
            Incoming::End(ended) => self.end(ended, None, GOODBYE),
        }
    }

    fn line(&mut self, line: Result<Message, Refused>, at: Instant) {
        let id = match &line {
            Ok(Message::Call(call)) => Some(call.id),
            Err(wrong) if !wrong.is_error => wrong.id,
            Ok(Message::Answer(_) | Message::Event(_)) | Err(_) => None,
        };
        if id.is_some_and(|id| self.calls.contains_key(&id)) {
            let fail = Fail::new(Code::BadArgs, "a call with this id is still open");
            let result = Err(fail);
            return self.send(Message::Answer(Answer { id, result }));
        }
        match line {
            Ok(Message::Call(call)) => self.call(call, at),
            Ok(Message::Answer(answer)) => self.answered(&answer),
            Ok(Message::Event(_)) => {}
            Err(wrong) if wrong.is_error => {
                self.log(Level::Warning, "an error from Commander can't be read");
            }
            Err(wrong) => self.fail(wrong.id, wrong.fail),
        }
    }

    fn turn(&mut self) {
        let now = self.now;
        let before = self.turned_at.replace(now).unwrap_or(now);
        let slept = now.saturating_duration_since(before) >= ASLEEP;
        if slept && matches!(self.stage, Stage::Ready) {
            self.log(Level::Info, "the PC was asleep, or this program was");
            self.wakes();
        }
        self.forgets_a_loss();
        self.minds_the_calls();
        self.minds_the_old_ones();
        let units: Vec<Unit> = self.places.keys().copied().collect();
        for unit in units {
            self.turns(unit);
        }
        self.sleeps();
        self.starts_a_list();
        self.ends();
    }

    fn turns(&mut self, unit: Unit) {
        self.starts_a_worker(unit);
        let desk = self.places.get_mut(&unit);
        if let Some(desk) = desk.and_then(|place| place.desk.as_mut()) {
            desk.turn(self.now);
        }
        self.sends(unit);
    }

    fn ends(&mut self) {
        let Stage::Ending { due, .. } = &self.stage else {
            return;
        };
        let late = self.now >= *due;
        let writes = self.all_workers().any(Worker::writes);
        let works = self.all_workers().next().is_some() || self.listing.is_some();
        if writes || works && !late {
            return;
        }
        let stage = std::mem::replace(&mut self.stage, Stage::Waiting);
        let Stage::Ending { with, call, .. } = stage else {
            return;
        };
        let left: Vec<Count> = self.calls.keys().copied().collect();
        for id in left.into_iter().filter(|id| Some(*id) != call) {
            self.fail(Some(id), Fail::new(Code::Stopping, "the program ends"));
        }
        if let Some(id) = call {
            self.done(id);
        }
        self.todo.push(Do::Quit(with));
    }

    fn end(&mut self, with: Ended, call: Option<Count>, within: Duration) {
        if let Stage::Starting(hello) = self.stage {
            self.fail(Some(hello), Fail::new(Code::Stopping, "a stop came first"));
        }
        if let Stage::Ending { .. } = self.stage {
            if let Some(id) = call {
                self.done(id);
            }
            return;
        }
        let due = self.now + within;
        self.stage = Stage::Ending { with, call, due };
        self.todo.push(Do::Leave);
        let now = self.now;
        self.each_desk(|desk| desk.leave(now));
        let lists = [
            self.list_next.take(),
            self.listing.as_mut().map(std::mem::take),
        ];
        for asked in lists.into_iter().flatten().flatten() {
            self.fail(
                Some(asked.id),
                Fail::new(Code::Stopping, "the program ends"),
            );
        }
    }

    fn call(&mut self, call: Call, at: Instant) {
        let within = Duration::from_millis(call.within.get().into());
        let part = within * 4 / 5;
        if let Order::Stop(_) = call.order {
            self.calls.insert(call.id, None);
            return self.end(Ended::Stopped, Some(call.id), part);
        }
        let waited = self.now.saturating_duration_since(at);
        if waited >= within {
            let detail = format!("{} waited {} ms", call.order.name(), waited.as_millis());
            return self.fail(Some(call.id), Fail::new(Code::TooLate, &detail));
        }
        match (&self.stage, &call.order) {
            (Stage::Waiting, Order::Hello(hello)) => self.hello(call.id, hello),
            (_, Order::Hello(_)) => self.not_allowed(&call, "there was a hello already"),
            (Stage::Waiting | Stage::Starting(_), _) => {
                self.not_allowed(&call, "hello comes first");
            }
            (_, Order::Ping(_)) => self.ping(call.id),
            (Stage::Ending { .. }, _) => {
                self.fail(Some(call.id), Fail::new(Code::Stopping, "the program ends"));
            }
            (Stage::Ready, _) => {
                let (id, due) = (call.id, at + part);
                self.about_devices(call, Asked { id, due });
            }
        }
    }

    fn hello(&mut self, id: Count, hello: &Hello) {
        let known = |family: &String| self.known.iter().find(|m| m.name() == family);
        let mut makers = Vec::new();
        for family in &hello.families {
            let Some(maker) = known(family) else {
                let detail = format!("no family {family}");
                return self.fail(Some(id), Fail::new(Code::BadArgs, &detail));
            };
            makers.push(maker.clone());
        }
        self.makers = makers;
        self.level = hello.log;
        self.skip.clone_from(&hello.skip);
        self.calls.insert(id, None);
        self.stage = Stage::Starting(id);
        self.todo.push(Do::Claim);
    }

    fn claimed(&mut self, claimed: Result<Devices, NotAlone>) {
        let Stage::Starting(id) = self.stage else {
            return;
        };
        let without = match claimed {
            Ok(_) => {
                self.has_devices = true;
                None
            }
            Err(NotAlone::NoDevices(why)) => Some(why),
            Err(NotAlone::OtherCopy) => {
                self.stage = Stage::Waiting;
                let fail = Fail::new(Code::OtherCopy, "another copy is running");
                return self.fail(Some(id), fail);
            }
            Err(NotAlone::Failed(why)) => {
                self.stage = Stage::Waiting;
                return self.fail(Some(id), Fail::new(Code::Failed, &why));
            }
        };
        self.stage = Stage::Ready;
        let families = self.known.iter();
        let welcome = Welcome {
            protocol: limits::PROTOCOL,
            version: self.version.into(),
            families: families.map(|maker| maker.name().into()).collect(),
        };
        self.answer(Answer::to(Some(id), &welcome));
        if let Some(why) = without {
            self.log(Level::Warning, &why);
        }
        if self.echoes {
            self.start_echo();
        } else {
            self.lists(None);
        }
    }

    fn start_echo(&mut self) {
        if let (Some(unit), Some(r#gen)) = (self.units.add(), Count::new(1)) {
            self.todo.push(Do::Echo(Use { unit, r#gen }));
        }
    }

    fn ping(&mut self, id: Count) {
        if self.echoes {
            self.todo.push(Do::AskEcho);
        }
        let now = self.now;
        let desks = self.places.values().filter_map(|place| place.desk.as_ref());
        let theirs = desks.map(|desk| desk.critical(now));
        let old = self.orphans.iter().map(|worker| worker.critical(now));
        let critical = theirs.chain(old).max();
        let critical = critical.unwrap_or_default().as_millis();
        let alive = Alive {
            units: self.units.count(),
            critical_ms: u32::try_from(critical).unwrap_or(WITHIN).min(WITHIN),
        };
        self.answer(Answer::to(Some(id), &alive));
    }

    fn answered(&mut self, answer: &Answer) {
        let text = match (&answer.id, &answer.result) {
            (Some(id), _) => format!("an answer to call {}, which nobody made", id.get()),
            (None, Err(fail)) => format!("Commander refused a line: {fail}"),
            (None, Ok(_)) => return,
        };
        self.log(Level::Warning, &text);
    }

    fn press(&mut self, of: Use, press: Press) {
        let desk = self.places.get(&of.unit).and_then(|p| p.desk.as_ref());
        let hears = desk.is_some_and(|desk| desk.of == of && desk.is_ready());
        if !hears && !self.echoes {
            return;
        }
        if let Some(n) = self.units.press(of.unit, self.now) {
            self.crowded.remove(&of.unit);
            return self.event(of, n, Report::Press(press));
        }
        if self.crowded.insert(of.unit)
            && let Some(n) = self.units.number(of.unit)
        {
            let status = self.status(of);
            self.event(of, n, Report::Status(status));
        }
        let text = format!("a press of {} too many was left out", of.unit);
        self.log(Level::Warning, &text);
    }

    fn status(&self, of: Use) -> Status {
        let desk = self.places.get(&of.unit).and_then(|p| p.desk.as_ref());
        let said = desk.and_then(Desk::said);
        said.unwrap_or(Status {
            state: State::Opening,
            reasons: Vec::new(),
            rev: None,
            firmware: None,
            parts: Vec::new(),
        })
    }

    pub(crate) fn event(&mut self, of: Use, n: Count, report: Report) {
        let subject = Subject::Use(of, n);
        self.send(Message::Event(Event { subject, report }));
    }

    pub(crate) fn not_allowed(&mut self, call: &Call, why: &str) {
        let detail = format!("{}: {why}", call.order.name());
        self.fail(Some(call.id), Fail::new(Code::NotAllowed, &detail));
    }

    fn too_long(&mut self, limit: usize) {
        let detail = format!("a line of more than {limit} bytes");
        self.fail(None, Fail::new(Code::BadArgs, &detail));
    }

    pub(crate) fn answer(&mut self, answer: Answer) {
        let of = answer.id.and_then(|id| self.calls.remove(&id));
        if let Some(Some(unit)) = of {
            self.units.end(unit);
        }
        self.send(Message::Answer(answer));
    }

    pub(crate) fn done(&mut self, id: Count) {
        self.answer(Answer::to(Some(id), &Nothing {}));
    }

    pub(crate) fn fail(&mut self, id: Option<Count>, fail: Fail) {
        let result = Err(fail);
        self.answer(Answer { id, result });
    }

    pub(crate) fn log(&mut self, level: Level, text: &str) {
        if !matches!(self.stage, Stage::Ready | Stage::Ending { .. }) || level > self.level {
            return;
        }
        if !self.logs.lets(self.now) {
            self.left_out += 1;
            return;
        }
        let text = match std::mem::take(&mut self.left_out) {
            0 => text.to_string(),
            left => format!("{text} ({left} lines before this one were left out)"),
        };
        self.send(Message::Event(Event {
            subject: Subject::Program,
            report: Report::Log(Log { level, text }),
        }));
    }

    pub(crate) fn send(&mut self, message: Message) {
        self.todo.push(Do::Say(message));
    }
}
