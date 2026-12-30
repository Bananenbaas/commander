// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;
use std::ops::ControlFlow::{self, Break, Continue};
use std::sync::Arc;
use std::sync::mpsc::{Receiver, Sender, SyncSender, channel, sync_channel};
use std::time::{Duration, Instant};

use hid::Devices;
use wire::{
    Alive, Answer, Call, Code, Count, Event, Fail, Fault, Hello, Level, Log, Message, Nothing,
    Order, Pace, Refused, Report, State, Status, Subject, Thread, Unit, Units, Use, Welcome,
    limits,
};

use crate::alone::{NotAlone, claim};
use crate::echo::echo;
use crate::outbox::Outbox;
use crate::program::{Ended, Program, fault};
use crate::threads::{caught, start};

const FAMILIES: &[&str] = &["razer"];
const ASKED: usize = 16;

pub enum Incoming {
    Line(Result<Message, Refused>, Instant),
    TooLong,
    Claimed(Result<Devices, NotAlone>),
    Device(Use, Report),
    Fault(Thread, Option<Use>, String),
    End(Ended),
}

enum Stage {
    Waiting,
    Starting(Count, Level),
    Ready(Level, #[allow(dead_code)] Option<Devices>),
}

pub struct Router {
    program: Program,
    to_self: SyncSender<Incoming>,
    out: Outbox,
    stage: Stage,
    logs: Pace,
    left_out: usize,
    units: Units,
    said: BTreeMap<Unit, Said>,
    echo: Option<SyncSender<()>>,
    claiming: Option<Sender<()>>,
}

#[derive(Default)]
struct Said {
    status: Option<(Count, Status)>,
    crowded: bool,
}

type Next = ControlFlow<Ended>;

impl Router {
    pub fn new(program: Program, to_self: SyncSender<Incoming>, out: Outbox) -> Self {
        Self {
            program,
            to_self,
            out,
            stage: Stage::Waiting,
            logs: Pace::new(limits::LOGS),
            left_out: 0,
            units: Units::new(),
            said: BTreeMap::new(),
            echo: None,
            claiming: None,
        }
    }

    pub fn run(mut self, inbox: &Receiver<Incoming>) -> Ended {
        for incoming in inbox {
            if let Break(ended) = self.step(incoming) {
                return ended;
            }
        }
        Ended::Closed
    }

    fn step(&mut self, incoming: Incoming) -> Next {
        match incoming {
            Incoming::Line(Ok(Message::Call(call)), at) => self.call(&call, at),
            Incoming::Line(Ok(Message::Answer(answer)), _) => self.answered(&answer),
            Incoming::Line(Ok(Message::Event(_)), _) => Continue(()),
            Incoming::Line(Err(wrong), _) if wrong.is_error => {
                self.log(Level::Warning, "an error from Commander can't be read")
            }
            Incoming::Line(Err(wrong), _) => self.fail(wrong.id, wrong.fail),
            Incoming::TooLong => self.too_long(limits::LINE),
            Incoming::Claimed(claimed) => self.claimed(claimed),
            Incoming::Device(of, report) => self.report(of, report),
            Incoming::Fault(thread, of, why) => self.fault(thread, of, why),
            Incoming::End(Ended::TooLong) => {
                self.too_long(limits::END)?;
                Break(Ended::TooLong)
            }
            Incoming::End(ended) => Break(ended),
        }
    }

    fn call(&mut self, call: &Call, at: Instant) -> Next {
        if let Order::Stop(_) = call.order {
            if let Stage::Starting(hello, _) = self.stage {
                self.fail(Some(hello), Fail::new(Code::Stopping, "a stop came first"))?;
            }
            self.answer(Answer::to(Some(call.id), &Nothing {}))?;
            return Break(Ended::Stopped);
        }
        let waited = (self.program.clock)().saturating_duration_since(at);
        if waited >= Duration::from_millis(call.within.get().into()) {
            let detail = format!("{} waited {} ms", call.order.name(), waited.as_millis());
            return self.fail(Some(call.id), Fail::new(Code::TooLate, &detail));
        }
        if let Order::Hello(hello) = &call.order {
            return if let Stage::Waiting = self.stage {
                self.hello(call.id, hello)
            } else {
                self.not_allowed(call, "there was a hello already")
            };
        }
        if !matches!(self.stage, Stage::Ready(..)) {
            return self.not_allowed(call, "hello comes first");
        }
        if let Order::Ping(_) = call.order {
            return self.ping(call.id);
        }
        self.not_allowed(call, "this version has no devices")
    }

    fn hello(&mut self, id: Count, hello: &Hello) -> Next {
        let unknown = |family: &&String| !FAMILIES.contains(&family.as_str());
        if let Some(family) = hello.families.iter().find(unknown) {
            let detail = format!("no family {family}");
            return self.fail(Some(id), Fail::new(Code::BadArgs, &detail));
        }
        self.stage = Stage::Starting(id, hello.log);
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
        let Stage::Starting(id, level) = self.stage else {
            return Continue(());
        };
        let (devices, without) = match claimed {
            Ok(devices) => (Some(devices), None),
            Err(NotAlone::NoDevices(why)) => (None, Some(why)),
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
        self.stage = Stage::Ready(level, devices);
        let welcome = Welcome {
            protocol: limits::PROTOCOL,
            version: self.program.version.into(),
            families: FAMILIES.iter().map(ToString::to_string).collect(),
        };
        self.answer(Answer::to(Some(id), &welcome))?;
        if let Some(why) = without {
            self.log(Level::Warning, &why)?;
        }
        if self.program.echo {
            self.start_echo()
        } else {
            Continue(())
        }
    }

    fn start_echo(&mut self) -> Next {
        let (Some(unit), Some(r#gen)) = (self.units.add(), Count::new(1)) else {
            return Continue(());
        };
        let of = Use { unit, r#gen };
        if let Err(code) = self.units.take(of) {
            return Break(Ended::Failed(code.to_string()));
        }
        let (ask, asked) = sync_channel(ASKED);
        self.echo = Some(ask);
        let (to, breaks) = (self.to_self.clone(), self.to_self.clone());
        let started = start(
            "echo",
            move || echo(of, &asked, &to),
            move |why| {
                let _ = breaks.send(Incoming::Fault(Thread::Device, Some(of), why));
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
        let alive = Alive {
            units: self.units.count(),
            critical_ms: 0,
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

    fn report(&mut self, of: Use, report: Report) -> Next {
        if !self.units.has(of.unit) {
            self.said.remove(&of.unit);
            return Continue(());
        }
        let said = self.said.entry(of.unit).or_default();
        let newest = said.status.as_ref().map(|(r#gen, _)| *r#gen);
        if let Report::Press(_) = report {
            let n = self.units.press(of.unit, (self.program.clock)());
            let first = !std::mem::replace(&mut said.crowded, n.is_none());
            return match n {
                Some(n) => self.event(of, n, report),
                None => self.left_out(of, first),
            };
        }
        if let Report::Status(status) = &report
            && newest <= Some(of.r#gen)
        {
            said.status = Some((of.r#gen, status.clone()));
        }
        if let Report::Fault(_) = report
            && newest == Some(of.r#gen)
        {
            said.status = None;
        }
        match self.units.number(of.unit) {
            Some(n) => self.event(of, n, report),
            None => Continue(()),
        }
    }

    fn event(&self, of: Use, n: Count, report: Report) -> Next {
        let subject = Subject::Use(of, n);
        self.send(&Message::Event(Event { subject, report }))
    }

    fn left_out(&mut self, of: Use, first: bool) -> Next {
        if first && let Some(n) = self.units.number(of.unit) {
            let status = self.status(of);
            self.event(of, n, Report::Status(status))?;
        }
        let text = format!("a press of {} too many was left out", of.unit);
        self.log(Level::Warning, &text)
    }

    fn status(&self, of: Use) -> Status {
        let said = self.said.get(&of.unit).and_then(|said| said.status.clone());
        let same = said.filter(|(r#gen, _)| *r#gen == of.r#gen);
        same.map_or(
            Status {
                state: State::Opening,
                reasons: Vec::new(),
                rev: None,
                firmware: None,
                parts: Vec::new(),
            },
            |(_, status)| status,
        )
    }
    fn fault(&mut self, thread: Thread, of: Option<Use>, why: String) -> Next {
        if let Some(of) = of {
            let detail = why.chars().take(300).collect();
            return self.report(of, Report::Fault(Fault { thread, detail }));
        }
        self.send(&fault(thread, &why))?;
        Break(Ended::Failed(why))
    }

    fn not_allowed(&mut self, call: &Call, why: &str) -> Next {
        let detail = format!("{}: {why}", call.order.name());
        self.fail(Some(call.id), Fail::new(Code::NotAllowed, &detail))
    }

    fn too_long(&mut self, limit: usize) -> Next {
        let detail = format!("a line of more than {limit} bytes");
        self.fail(None, Fail::new(Code::BadArgs, &detail))
    }

    fn answer(&self, answer: Answer) -> Next {
        self.send(&Message::Answer(answer))
    }

    fn fail(&self, id: Option<Count>, fail: Fail) -> Next {
        let result = Err(fail);
        self.answer(Answer { id, result })
    }

    fn log(&mut self, level: Level, text: &str) -> Next {
        let Stage::Ready(wanted, _) = &self.stage else {
            return Continue(());
        };
        if level > *wanted {
            return Continue(());
        }
        if !self.logs.lets((self.program.clock)()) {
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

    fn send(&self, message: &Message) -> Next {
        let sent = self.out.send(message);
        sent.map_or_else(|why| Break(Ended::Failed(why)), Continue)
    }
}

#[cfg(test)]
mod tests {
    use std::sync::Mutex;

    use wire::{Control, Number, Press};

    use super::*;

    fn without_devices() -> Program {
        Program::new(|| Err(NotAlone::OtherCopy))
    }

    #[test]
    fn a_panic_in_the_thread_of_a_device_is_a_fault_and_the_program_goes_on() {
        let (to_self, _inbox) = sync_channel(1);
        let (out, lines) = Outbox::new();
        let mut router = Router::new(without_devices(), to_self, out);
        let unit = router.units.add().unwrap();
        let r#gen = Count::new(1).unwrap();
        let of = Use { unit, r#gen };
        let fault = || Incoming::Fault(Thread::Device, Some(of), "it broke".into());
        for n in 1..=2 {
            assert_eq!(router.step(fault()), Continue(()));
            let line = String::from_utf8(lines.try_recv().unwrap()).unwrap();
            let start = format!(r#"{{"event":"fault","unit":"u1","gen":1,"n":{n},"#);
            assert!(line.starts_with(&start), "{line}");
        }
        router.units.remove(unit);
        assert_eq!(router.step(fault()), Continue(()));
        assert!(lines.try_recv().is_err());
    }

    #[test]
    fn what_a_device_that_is_gone_still_says_is_not_called_a_press_too_many() {
        let (to_self, _inbox) = sync_channel(1);
        let (out, lines) = Outbox::new();
        let mut router = Router::new(without_devices(), to_self, out);
        router.stage = Stage::Ready(Level::Debug, None);
        let unit = router.units.add().unwrap();
        let r#gen = Count::new(1).unwrap();
        router.units.remove(unit);
        let gone = Report::Gone(Nothing {});
        let late = Incoming::Device(Use { unit, r#gen }, gone);
        assert_eq!(router.step(late), Continue(()));
        assert!(lines.try_recv().is_err());
    }

    struct Bench {
        router: Router,
        lines: Receiver<Vec<u8>>,
        now: Arc<Mutex<Instant>>,
        unit: Unit,
    }

    fn bench() -> Bench {
        let (to_self, _inbox) = sync_channel(1);
        let (out, lines) = Outbox::new();
        let now = Arc::new(Mutex::new(Instant::now()));
        let clock = Arc::clone(&now);
        let program = without_devices().with_clock(move || *clock.lock().unwrap());
        let mut router = Router::new(program, to_self, out);
        let unit = router.units.add().unwrap();
        Bench {
            router,
            lines,
            now,
            unit,
        }
    }

    impl Bench {
        fn says(&mut self, number: u64, report: Report) -> Vec<String> {
            let r#gen = Count::new(number).unwrap();
            let unit = self.unit;
            let device = Incoming::Device(Use { unit, r#gen }, report);
            assert_eq!(self.router.step(device), Continue(()));
            let text = |line: Vec<u8>| String::from_utf8(line).unwrap().trim_end().to_string();
            self.lines.try_iter().map(text).collect()
        }

        fn presses(&mut self, count: usize) {
            for at in 0..count {
                assert_eq!(self.says(1, press(at % 2 == 0)).len(), 1);
            }
        }

        fn later(&self) {
            *self.now.lock().unwrap() += Duration::from_secs(1);
        }
    }

    fn press(down: bool) -> Report {
        Report::Press(Press {
            control: Control::Key,
            index: 5,
            down,
            at: Number::new(1).unwrap(),
        })
    }

    fn status(state: State, firmware: &str) -> Report {
        Report::Status(Status {
            state,
            reasons: Vec::new(),
            rev: Count::new(7),
            firmware: Some(firmware.into()),
            parts: Vec::new(),
        })
    }

    fn status_line(r#gen: u64, n: u64, rest: &str) -> String {
        format!(
            r#"{{"event":"status","unit":"u1","gen":{gen},"n":{n},"data":{{"state":{rest},"parts":[]}}}}"#
        )
    }

    const READY: &str = r#""ready","reasons":[],"rev":7,"firmware":"1.2""#;
    const OPENING: &str = r#""opening","reasons":[]"#;

    #[test]
    fn a_press_too_many_is_followed_at_once_by_the_status_of_its_device() {
        let mut bench = bench();
        bench.says(1, status(State::Ready, "1.2"));
        bench.presses(limits::PRESSES);
        assert_eq!(bench.says(1, press(false)), [status_line(1, 203, READY)]);
        assert!(bench.says(1, press(true)).is_empty());
        assert!(bench.says(1, press(false)).is_empty());
        bench.later();
        let next = bench.says(1, press(true));
        assert!(next[0].contains(r#""n":206"#), "{next:?}");
        bench.presses(limits::PRESSES - 1);
        assert_eq!(bench.says(1, press(false)), [status_line(1, 407, READY)]);
    }

    #[test]
    fn a_press_too_many_of_a_device_without_a_status_says_that_it_opens() {
        let mut bench = bench();
        bench.presses(limits::PRESSES);
        assert_eq!(bench.says(1, press(false)), [status_line(1, 202, OPENING)]);
    }

    #[test]
    fn a_status_from_before_a_fault_or_of_another_use_is_not_said_again() {
        let mut bench = bench();
        bench.says(1, status(State::Ready, "1.2"));
        let thread = Thread::Device;
        let detail = String::new();
        bench.says(1, Report::Fault(Fault { thread, detail }));
        bench.presses(limits::PRESSES);
        assert_eq!(bench.says(1, press(false)), [status_line(1, 204, OPENING)]);
        bench.later();
        bench.says(2, status(State::Ready, "1.2"));
        bench.says(1, status(State::Closed, "1.1"));
        bench.presses(limits::PRESSES);
        assert_eq!(bench.says(2, press(false)), [status_line(2, 408, READY)]);
    }
}
