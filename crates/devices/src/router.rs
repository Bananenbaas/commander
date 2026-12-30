// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::ControlFlow::{self, Break, Continue};
use std::sync::Arc;
use std::sync::mpsc::{Receiver, SyncSender, sync_channel};
use std::time::{Duration, Instant};

use wire::{
    Alive, Answer, Call, Code, Count, Event, Fail, Fault, Hello, Level, Log, Message, Nothing,
    Order, Pace, Refused, Report, Subject, Thread, Units, Use, Welcome, limits,
};

use crate::alone::{Held, NotAlone};
use crate::echo::echo;
use crate::outbox::Outbox;
use crate::program::{Ended, Program, fault};
use crate::threads::{caught, start};

const FAMILIES: &[&str] = &["razer"];
const ASKED: usize = 16;

pub enum Incoming {
    Line(Result<Message, Refused>, Instant),
    TooLong,
    Claimed(Result<Held, NotAlone>),
    Device(Use, Report),
    Fault(Thread, Option<Use>, String),
    End(Ended),
}

enum Stage {
    Waiting,
    Starting(Count, Level),
    Ready(Level, #[allow(dead_code)] Held),
}

pub struct Router {
    program: Program,
    to_self: SyncSender<Incoming>,
    out: Outbox,
    stage: Stage,
    logs: Pace,
    left_out: usize,
    units: Units,
    echo: Option<SyncSender<()>>,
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
            echo: None,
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
        let (claim, to) = (Arc::clone(&self.program.claim), self.to_self.clone());
        let claiming = move || {
            let claimed = caught(|| claim()).unwrap_or_else(|why| Err(NotAlone::Failed(why)));
            let _ = to.send(Incoming::Claimed(claimed));
        };
        match start("claim", claiming, drop) {
            Ok(()) => Continue(()),
            Err(why) => self.claimed(Err(NotAlone::Failed(why))),
        }
    }

    fn claimed(&mut self, claimed: Result<Held, NotAlone>) -> Next {
        let Stage::Starting(id, level) = self.stage else {
            return Continue(());
        };
        let held = match claimed {
            Ok(held) => held,
            Err(why) => {
                self.stage = Stage::Waiting;
                let fail = match why {
                    NotAlone::OtherCopy => Fail::new(Code::OtherCopy, "another copy is running"),
                    NotAlone::Failed(why) => Fail::new(Code::Failed, &why),
                };
                return self.fail(Some(id), fail);
            }
        };
        self.stage = Stage::Ready(level, held);
        let welcome = Welcome {
            protocol: limits::PROTOCOL,
            version: self.program.version.into(),
            families: FAMILIES.iter().map(ToString::to_string).collect(),
        };
        self.answer(Answer::to(Some(id), &welcome))?;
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
            return Continue(());
        }
        let n = if let Report::Press(_) = report {
            self.units.press(of.unit, (self.program.clock)())
        } else {
            self.units.number(of.unit)
        };
        let Some(n) = n else {
            let text = format!("a press of {} too many was left out", of.unit);
            return self.log(Level::Warning, &text);
        };
        let subject = Subject::Use(of, n);
        self.send(&Message::Event(Event { subject, report }))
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
    use super::*;

    #[test]
    fn a_panic_in_the_thread_of_a_device_is_a_fault_and_the_program_goes_on() {
        let (to_self, _inbox) = sync_channel(1);
        let (out, lines) = Outbox::new();
        let mut router = Router::new(Program::new(), to_self, out);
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
        let mut router = Router::new(Program::new(), to_self, out);
        router.stage = Stage::Ready(Level::Debug, Box::new(()));
        let unit = router.units.add().unwrap();
        let r#gen = Count::new(1).unwrap();
        router.units.remove(unit);
        let gone = Report::Gone(Nothing {});
        let late = Incoming::Device(Use { unit, r#gen }, gone);
        assert_eq!(router.step(late), Continue(()));
        assert!(lines.try_recv().is_err());
    }
}
