// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, VecDeque};
use std::sync::Arc;
use std::sync::mpsc::{Receiver, RecvTimeoutError, Sender, SyncSender, channel, sync_channel};
use std::time::{Duration, Instant};

use hid::Devices;
use wire::{Answer, Code, Count, Fail, Message, Outcome, Saved, Thread as Name, Use};

use crate::alone::{NotAlone, Take, claim};
use crate::echo::echo;
use crate::job::{Do, Done, LONGEST_WRITE, Start};
use crate::outbox::Outbox;
use crate::program::{Clock, Ended, Program, fault};
use crate::router::{Incoming, Router};
use crate::threads::{caught, start};
use crate::worker::Thread;

const ASKED: usize = 16;

pub struct Hands {
    router: Router,
    take: Arc<Take>,
    clock: Arc<Clock>,
    tick: Duration,
    to_self: SyncSender<Incoming>,
    out: Outbox,
    devices: Option<Devices>,
    threads: BTreeMap<u64, Thread>,
    happened: VecDeque<Incoming>,
    claiming: Option<Sender<()>>,
    echo: Option<SyncSender<()>>,
    leaves_since: Option<Instant>,
}

impl Hands {
    pub fn new(program: Program, to_self: SyncSender<Incoming>, out: Outbox) -> Self {
        Self {
            take: program.take.clone(),
            clock: program.clock.clone(),
            tick: program.tick,
            router: Router::new(program),
            to_self,
            out,
            devices: None,
            threads: BTreeMap::new(),
            happened: VecDeque::new(),
            claiming: None,
            echo: None,
            leaves_since: None,
        }
    }

    pub fn run(mut self, inbox: &Receiver<Incoming>) -> Ended {
        loop {
            let rest = if self.router.waits() {
                self.tick / 10
            } else {
                self.tick
            };
            match inbox.recv_timeout(rest) {
                Ok(incoming) => self.happened.push_back(incoming),
                Err(RecvTimeoutError::Timeout) => {}
                Err(RecvTimeoutError::Disconnected) => return Ended::Closed,
            }
            loop {
                let next = self.happened.pop_front();
                match caught(|| self.happens(next)) {
                    Ok(None) => {}
                    Ok(Some(ended)) => return ended,
                    Err(why) => return self.breaks_down(inbox, why),
                }
                if self.happened.is_empty() {
                    break;
                }
            }
        }
    }

    fn breaks_down(&mut self, inbox: &Receiver<Incoming>, why: String) -> Ended {
        let _ = self.out.send(&fault(Name::Router, &why));
        self.threads.values_mut().for_each(Thread::end);
        let since = *self.leaves_since.get_or_insert_with(Instant::now);
        while self.threads.values().any(|one| one.writes().is_some()) {
            let left = LONGEST_WRITE.saturating_sub(since.elapsed());
            match inbox.recv_timeout(left) {
                Ok(Incoming::Done(number, done)) => self.tells_of_a_write(number, &done),
                Ok(Incoming::Over(number, _)) => {
                    let unknown = self.threads.remove(&number).and_then(|one| one.writes());
                    self.says(unknown, Ok(Outcome::Unknown));
                }
                Ok(_) => {}
                Err(_) => break,
            }
        }
        for thread in std::mem::take(&mut self.threads).values() {
            self.says(thread.writes(), Ok(Outcome::Unknown));
        }
        Ended::Failed(why)
    }

    fn tells_of_a_write(&mut self, number: u64, done: &Done) {
        let Some(thread) = self.threads.get_mut(&number) else {
            return;
        };
        let id = thread.writes();
        thread.is_done();
        let outcome = done.result.as_ref().map_err(|halt| halt.why.as_str());
        self.says(
            id,
            outcome.map(|outcome| outcome.unwrap_or(Outcome::Unknown)),
        );
    }

    fn says(&self, id: Option<Count>, outcome: Result<Outcome, &str>) {
        if id.is_none() {
            return;
        }
        let answer = match outcome {
            Ok(outcome) => Answer::to(id, &Saved { outcome }),
            Err(why) => Answer {
                id,
                result: Err(Fail::new(Code::Failed, why)),
            },
        };
        let _ = self.out.send(&Message::Answer(answer));
    }

    fn happens(&mut self, what: Option<Incoming>) -> Option<Ended> {
        let now = (self.clock)();
        match &what {
            Some(Incoming::Claimed(Ok(devices))) => self.devices = Some(devices.clone()),
            Some(Incoming::Done(number, _)) => {
                if let Some(thread) = self.threads.get_mut(number) {
                    thread.is_done();
                }
            }
            Some(Incoming::Over(number, _)) => drop(self.threads.remove(number)),
            Some(_) | None => {}
        }
        let todo = self.router.happens(what, now);
        todo.into_iter().find_map(|one| self.does(one))
    }

    fn does(&mut self, one: Do) -> Option<Ended> {
        match one {
            Do::Say(message) => {
                if let Err(why) = self.out.send(&message)
                    && self.leaves_since.is_none()
                {
                    self.leaves_since = Some(Instant::now());
                    let failed = Incoming::End(Ended::Failed(why));
                    self.happened.push_front(failed);
                }
            }
            Do::Claim => self.claims(),
            Do::List => self.lists(),
            Do::Start(with) => self.starts(with),
            Do::Job(number, job, turn) => {
                if let Some(thread) = self.threads.get_mut(&number) {
                    thread.does(job, turn);
                }
            }
            Do::End(number) => {
                if let Some(thread) = self.threads.get_mut(&number) {
                    thread.end();
                }
            }
            Do::Echo(of) => self.starts_an_echo(of),
            Do::AskEcho => {
                if let Some(echo) = &self.echo
                    && echo.try_send(()).is_err()
                {
                    self.happened.push_back(Incoming::NoPress);
                }
            }
            Do::Leave => {
                self.leaves_since.get_or_insert_with(Instant::now);
                self.claiming = None;
            }
            Do::Quit(ended) => return Some(ended),
        }
        None
    }

    fn claims(&mut self) {
        let (alive, over) = channel();
        self.claiming = Some(alive);
        let (take, clock) = (self.take.clone(), self.clock.clone());
        let (to, rest) = (self.to_self.clone(), self.tick / 10);
        let claiming = move || {
            let claimed = caught(|| claim(&*take, &*clock, rest, &over));
            let claimed = claimed.unwrap_or_else(|why| Err(NotAlone::Failed(why)));
            let _ = to.send(Incoming::Claimed(claimed));
        };
        if let Err(why) = start("claim", claiming, drop) {
            let failed = Incoming::Claimed(Err(NotAlone::Failed(why)));
            self.happened.push_back(failed);
        }
    }

    fn lists(&mut self) {
        let Some(devices) = self.devices.clone() else {
            return;
        };
        let (to, breaks) = (self.to_self.clone(), self.to_self.clone());
        let list = move || {
            let listed = devices.list().map_err(|why| format!("{why:?}"));
            drop(devices);
            let _ = to.send(Incoming::Listed(listed));
        };
        let started = start("list", list, move |why| {
            let _ = breaks.send(Incoming::Listed(Err(why)));
        });
        if let Err(why) = started {
            self.happened.push_back(Incoming::Listed(Err(why)));
        }
    }

    fn starts(&mut self, with: Start) {
        let Some(devices) = self.devices.clone() else {
            return;
        };
        let number = with.number;
        match Thread::start(with, devices, self.clock.clone(), &self.to_self) {
            Ok(thread) => drop(self.threads.insert(number, thread)),
            Err(why) => self.happened.push_back(Incoming::NotStarted(number, why)),
        }
    }

    fn starts_an_echo(&mut self, of: Use) {
        let (ask, asked) = sync_channel(ASKED);
        self.echo = Some(ask);
        let (to, breaks) = (self.to_self.clone(), self.to_self.clone());
        let failed = move |why| {
            let _ = breaks.send(Incoming::Fault(Name::Device, why));
        };
        if let Err(why) = start("echo", move || echo(of, &asked, &to), failed) {
            self.happened.push_back(Incoming::Fault(Name::Device, why));
        }
    }
}
