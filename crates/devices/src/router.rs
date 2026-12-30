// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, BTreeSet};
use std::ops::ControlFlow::{self, Break, Continue};
use std::sync::Arc;
use std::sync::mpsc::{Receiver, RecvTimeoutError, Sender, SyncSender, channel, sync_channel};
use std::time::{Duration, Instant};

use hid::Devices;
use model::UsbId;
use wire::{
    Alive, Answer, Call, Code, Count, Event, Fail, Hello, Level, Log, Message, Nothing, Order,
    Pace, Press, Refused, Report, State, Status, Subject, Thread, Unit, Units, Use, WITHIN,
    Welcome, limits,
};

use crate::alone::{NotAlone, claim};
use crate::desk::{Asked, Desk};
use crate::echo::echo;
use crate::maker::{Maker, Plugged};
use crate::outbox::Outbox;
use crate::program::{Ended, Program, fault};
use crate::threads::{caught, start};
use crate::worker::{Done, Worker};
use crate::writes::Writes;

const ASKED: usize = 16;
const ASLEEP: Duration = Duration::from_secs(10);
const GOODBYE: Duration = Duration::from_millis(800);

pub enum Incoming {
    Line(Result<Message, Refused>, Instant),
    TooLong,
    Claimed(Result<Devices, NotAlone>),
    Listed(Result<Vec<UsbId>, String>),
    Press(Use, Press),
    Done(u64, Done),
    Over(u64),
    Broke(u64, String),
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
    pub usb: UsbId,
    pub plugged: Arc<dyn Plugged>,
    pub desk: Option<Desk>,
}

pub struct Router {
    pub(crate) program: Program,
    pub(crate) to_self: SyncSender<Incoming>,
    pub(crate) stage: Stage,
    pub(crate) level: Level,
    pub(crate) devices: Option<Devices>,
    pub(crate) makers: Vec<Arc<dyn Maker>>,
    pub(crate) units: Units,
    pub(crate) places: BTreeMap<Unit, Place>,
    pub(crate) orphans: Vec<Worker>,
    pub(crate) workers: u64,
    pub(crate) calls: BTreeMap<Count, Option<Unit>>,
    pub(crate) listing: Option<Vec<Asked>>,
    pub(crate) list_again: Option<Vec<Asked>>,
    pub(crate) lost: BTreeMap<UsbId, Instant>,
    pub(crate) sleeping: Vec<Asked>,
    pub(crate) asleep: bool,
    pub(crate) turned_at: Instant,
    pub(crate) woke_at: Option<Instant>,
    out: Outbox,
    writes: Writes,
    logs: Pace,
    left_out: usize,
    crowded: BTreeSet<Unit>,
    echo: Option<SyncSender<()>>,
    claiming: Option<Sender<()>>,
}

pub(crate) type Next = ControlFlow<Ended>;

impl Router {
    pub fn new(
        program: Program,
        to_self: SyncSender<Incoming>,
        out: Outbox,
        writes: Writes,
    ) -> Self {
        let now = (program.clock)();
        Self {
            program,
            to_self,
            stage: Stage::Waiting,
            level: Level::Error,
            devices: None,
            makers: Vec::new(),
            units: Units::new(),
            places: BTreeMap::new(),
            orphans: Vec::new(),
            workers: 0,
            calls: BTreeMap::new(),
            listing: None,
            list_again: None,
            lost: BTreeMap::new(),
            sleeping: Vec::new(),
            asleep: false,
            turned_at: now,
            woke_at: None,
            out,
            writes,
            logs: Pace::new(limits::LOGS),
            left_out: 0,
            crowded: BTreeSet::new(),
            echo: None,
            claiming: None,
        }
    }

    pub fn run(mut self, inbox: &Receiver<Incoming>) -> Ended {
        loop {
            let next = match inbox.recv_timeout(self.rest()) {
                Ok(incoming) => self.step(incoming),
                Err(RecvTimeoutError::Timeout) => Continue(()),
                Err(RecvTimeoutError::Disconnected) => Break(Ended::Closed),
            };
            let next = if next.is_continue() {
                self.turn()
            } else {
                next
            };
            if let Break(ended) = next {
                return ended;
            }
        }
    }

    fn rest(&self) -> Duration {
        let works = |place: &Place| {
            let desk = place.desk.as_ref();
            let worker = desk.and_then(|desk| desk.worker.as_ref());
            worker.is_some_and(|worker| !worker.is_idle())
        };
        let waits = !self.calls.is_empty() || matches!(self.stage, Stage::Ending { .. });
        if waits || self.places.values().any(works) {
            self.program.tick / 10
        } else {
            self.program.tick
        }
    }

    pub(crate) fn now(&self) -> Instant {
        (self.program.clock)()
    }

    fn step(&mut self, incoming: Incoming) -> Next {
        match incoming {
            Incoming::Line(Ok(Message::Call(call)), at) => self.call(call, at),
            Incoming::Line(Ok(Message::Answer(answer)), _) => self.answered(&answer),
            Incoming::Line(Ok(Message::Event(_)), _) => Continue(()),
            Incoming::Line(Err(wrong), _) if wrong.is_error => {
                self.log(Level::Warning, "an error from Commander can't be read")
            }
            Incoming::Line(Err(wrong), _) => self.fail(wrong.id, wrong.fail),
            Incoming::TooLong => self.too_long(limits::LINE),
            Incoming::Claimed(claimed) => self.claimed(claimed),
            Incoming::Listed(listed) => self.listed(listed),
            Incoming::Press(of, press) => self.press(of, press),
            Incoming::Done(number, done) => self.did(number, done),
            Incoming::Over(number) => self.is_over(number),
            Incoming::Broke(number, why) => self.broke(number, &why),
            Incoming::Fault(thread, why) => {
                self.send(&fault(thread, &why))?;
                Break(Ended::Failed(why))
            }
            Incoming::End(Ended::TooLong) => {
                self.too_long(limits::END)?;
                self.end(Ended::TooLong, None, GOODBYE)
            }
            Incoming::End(ended) => self.end(ended, None, GOODBYE),
        }
    }

    fn turn(&mut self) -> Next {
        let now = self.now();
        let slept = now.saturating_duration_since(self.turned_at) >= ASLEEP;
        self.turned_at = now;
        if slept && matches!(self.stage, Stage::Ready) {
            self.log(Level::Info, "the PC was asleep, or this program was")?;
            self.wakes(now)?;
        }
        self.lists_again(now)?;
        self.minds_the_calls(now)?;
        let units: Vec<Unit> = self.places.keys().copied().collect();
        for unit in units {
            self.turns(unit, now)?;
        }
        self.sleeps(now)?;
        self.ends(now)
    }

    fn turns(&mut self, unit: Unit, now: Instant) -> Next {
        self.starts_a_worker(unit, now)?;
        let writes = &self.writes;
        let desk = self.places.get_mut(&unit);
        if let Some(desk) = desk.and_then(|place| place.desk.as_mut()) {
            desk.turn(now, writes);
        }
        self.sends(unit)
    }

    fn ends(&mut self, now: Instant) -> Next {
        let Stage::Ending { due, .. } = &self.stage else {
            return Continue(());
        };
        let late = now >= *due;
        let mut workers = self.places.values().filter_map(|place| {
            let desk = place.desk.as_ref()?;
            desk.worker.as_ref()
        });
        let writes = workers.clone().any(Worker::saves);
        let works = workers.next().is_some() || !self.orphans.is_empty();
        let works = works || self.listing.is_some();
        if writes || works && !late {
            return Continue(());
        }
        let left: Vec<Count> = self.calls.keys().copied().collect();
        for id in left {
            self.fail(Some(id), Fail::new(Code::Stopping, "the program ends"))?;
        }
        let stage = std::mem::replace(&mut self.stage, Stage::Waiting);
        let Stage::Ending { with, call, .. } = stage else {
            return Continue(());
        };
        if let Some(id) = call {
            self.answer(Answer::to(Some(id), &Nothing {}))?;
        }
        Break(with)
    }

    fn end(&mut self, with: Ended, call: Option<Count>, within: Duration) -> Next {
        if let Stage::Starting(hello) = self.stage {
            self.fail(Some(hello), Fail::new(Code::Stopping, "a stop came first"))?;
        }
        if let Stage::Ending { .. } = self.stage {
            return match call {
                Some(id) => self.answer(Answer::to(Some(id), &Nothing {})),
                None => Continue(()),
            };
        }
        let now = self.now();
        let due = now + within;
        self.stage = Stage::Ending { with, call, due };
        self.claiming = None;
        let units: Vec<Unit> = self.places.keys().copied().collect();
        for unit in units {
            let desk = self.places.get_mut(&unit);
            if let Some(desk) = desk.and_then(|place| place.desk.as_mut()) {
                desk.leave(now);
            }
            self.sends(unit)?;
        }
        Continue(())
    }

    fn call(&mut self, call: Call, at: Instant) -> Next {
        let within = Duration::from_millis(call.within.get().into());
        let part = within * 4 / 5;
        if let Order::Stop(_) = call.order {
            return self.end(Ended::Stopped, Some(call.id), part);
        }
        let waited = self.now().saturating_duration_since(at);
        if waited >= within {
            let detail = format!("{} waited {} ms", call.order.name(), waited.as_millis());
            return self.fail(Some(call.id), Fail::new(Code::TooLate, &detail));
        }
        match (&self.stage, &call.order) {
            (Stage::Waiting, Order::Hello(hello)) => self.hello(call.id, hello),
            (_, Order::Hello(_)) => self.not_allowed(&call, "there was a hello already"),
            (Stage::Waiting | Stage::Starting(_), _) => {
                self.not_allowed(&call, "hello comes first")
            }
            (_, Order::Ping(_)) => self.ping(call.id),
            (Stage::Ending { .. }, _) => {
                self.fail(Some(call.id), Fail::new(Code::Stopping, "the program ends"))
            }
            (Stage::Ready, _) => {
                let (id, due) = (call.id, at + part);
                self.about_devices(call, Asked { id, due })
            }
        }
    }

    fn hello(&mut self, id: Count, hello: &Hello) -> Next {
        let known = |family: &String| self.program.makers.iter().find(|m| m.name() == family);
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
        self.stage = Stage::Starting(id);
        let (alive, over) = channel();
        self.claiming = Some(alive);
        let (take, to) = (Arc::clone(&self.program.take), self.to_self.clone());
        let (clock, rest) = (Arc::clone(&self.program.clock), self.program.tick / 10);
        let claiming = move || {
            let claimed = caught(|| claim(&*take, &*clock, rest, &over));
            let claimed = claimed.unwrap_or_else(|why| Err(NotAlone::Failed(why)));
            let _ = to.send(Incoming::Claimed(claimed));
        };
        match start("claim", claiming, drop) {
            Ok(()) => Continue(()),
            Err(why) => self.claimed(Err(NotAlone::Failed(why))),
        }
    }

    fn claimed(&mut self, claimed: Result<Devices, NotAlone>) -> Next {
        let Stage::Starting(id) = self.stage else {
            return Continue(());
        };
        let without = match claimed {
            Ok(devices) => {
                self.devices = Some(devices);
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
        let families = self.program.makers.iter();
        let welcome = Welcome {
            protocol: limits::PROTOCOL,
            version: self.program.version.into(),
            families: families.map(|maker| maker.name().into()).collect(),
        };
        self.answer(Answer::to(Some(id), &welcome))?;
        if let Some(why) = without {
            self.log(Level::Warning, &why)?;
        }
        if self.program.echo {
            self.start_echo()
        } else {
            self.lists(None)
        }
    }

    fn start_echo(&mut self) -> Next {
        let (Some(unit), Some(r#gen)) = (self.units.add(), Count::new(1)) else {
            return Continue(());
        };
        let of = Use { unit, r#gen };
        let (ask, asked) = sync_channel(ASKED);
        self.echo = Some(ask);
        let (to, breaks) = (self.to_self.clone(), self.to_self.clone());
        let started = start(
            "echo",
            move || echo(of, &asked, &to),
            move |why| {
                let _ = breaks.send(Incoming::Fault(Thread::Device, why));
            },
        );
        started.map_or_else(|why| Break(Ended::Failed(why)), Continue)
    }

    fn ping(&mut self, id: Count) -> Next {
        if let Some(echo) = &self.echo
            && echo.try_send(()).is_err()
        {
            self.log(Level::Warning, "a ping got no press")?;
        }
        let now = self.now();
        let desks = self.places.values().filter_map(|place| place.desk.as_ref());
        let critical = desks.map(|desk| desk.critical(now)).max();
        let critical = critical.unwrap_or_default().as_millis();
        let alive = Alive {
            units: self.units.count(),
            critical_ms: u32::try_from(critical).unwrap_or(WITHIN).min(WITHIN),
        };
        self.answer(Answer::to(Some(id), &alive))
    }

    fn answered(&mut self, answer: &Answer) -> Next {
        let text = match (&answer.id, &answer.result) {
            (Some(id), _) => format!("an answer to call {}, which nobody made", id.get()),
            (None, Err(fail)) => format!("Commander refused a line: {fail}"),
            (None, Ok(_)) => return Continue(()),
        };
        self.log(Level::Warning, &text)
    }

    fn press(&mut self, of: Use, press: Press) -> Next {
        let desk = self.places.get(&of.unit).and_then(|p| p.desk.as_ref());
        let hears = desk.is_some_and(|desk| desk.of == of && desk.is_ready());
        if !hears && self.echo.is_none() {
            return Continue(());
        }
        let now = self.now();
        if let Some(n) = self.units.press(of.unit, now) {
            self.crowded.remove(&of.unit);
            return self.event(of, n, Report::Press(press));
        }
        if self.crowded.insert(of.unit)
            && let Some(n) = self.units.number(of.unit)
        {
            let status = self.status(of);
            self.event(of, n, Report::Status(status))?;
        }
        let text = format!("a press of {} too many was left out", of.unit);
        self.log(Level::Warning, &text)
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

    pub(crate) fn event(&mut self, of: Use, n: Count, report: Report) -> Next {
        let subject = Subject::Use(of, n);
        self.send(&Message::Event(Event { subject, report }))
    }

    pub(crate) fn not_allowed(&mut self, call: &Call, why: &str) -> Next {
        let detail = format!("{}: {why}", call.order.name());
        self.fail(Some(call.id), Fail::new(Code::NotAllowed, &detail))
    }

    fn too_long(&mut self, limit: usize) -> Next {
        let detail = format!("a line of more than {limit} bytes");
        self.fail(None, Fail::new(Code::BadArgs, &detail))
    }

    pub(crate) fn answer(&mut self, answer: Answer) -> Next {
        let of = answer.id.and_then(|id| self.calls.remove(&id));
        if let Some(Some(unit)) = of {
            self.units.end(unit);
        }
        self.send(&Message::Answer(answer))
    }

    pub(crate) fn fail(&mut self, id: Option<Count>, fail: Fail) -> Next {
        let result = Err(fail);
        self.answer(Answer { id, result })
    }

    pub(crate) fn log(&mut self, level: Level, text: &str) -> Next {
        if !matches!(self.stage, Stage::Ready | Stage::Ending { .. }) || level > self.level {
            return Continue(());
        }
        let now = self.now();
        if !self.logs.lets(now) {
            self.left_out += 1;
            return Continue(());
        }
        let text = match std::mem::take(&mut self.left_out) {
            0 => text.to_string(),
            left => format!("{text} ({left} lines before this one were left out)"),
        };
        self.send(&Message::Event(Event {
            subject: Subject::Program,
            report: Report::Log(Log { level, text }),
        }))
    }

    pub(crate) fn send(&mut self, message: &Message) -> Next {
        match self.out.send(message) {
            Err(why) if !matches!(self.stage, Stage::Ending { .. }) => Break(Ended::Failed(why)),
            Ok(()) | Err(_) => Continue(()),
        }
    }
}
