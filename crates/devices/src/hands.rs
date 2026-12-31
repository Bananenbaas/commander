// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, VecDeque};
use std::sync::Arc;
use std::sync::mpsc::{Receiver, RecvTimeoutError, Sender, SyncSender, channel, sync_channel};
use std::time::Duration;

use hid::Devices;
use model::UsbId;
use wire::{Answer, Code, Count, Fail, Message, Outcome, Saved, Thread as Name, Use};

use crate::alone::{NotAlone, Take, claim};
use crate::echo::echo;
use crate::job::{Do, Done, LONGEST_WRITE, Start};
use crate::lister::{Back, Lister};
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
    pub(crate) out: Outbox,
    devices: Option<Devices>,
    lister: Lister,
    pub(crate) threads: BTreeMap<u64, Thread>,
    happened: VecDeque<Incoming>,
    claiming: Option<Sender<()>>,
    echo: Option<SyncSender<()>>,
    nobody_hears: bool,
}

impl Hands {
    pub fn new(program: Program, to_self: SyncSender<Incoming>, out: Outbox) -> Self {
        Self {
            take: program.take.clone(),
            clock: program.clock.clone(),
            tick: program.tick,
            lister: Lister::new(program.list_within),
            router: Router::new(program),
            to_self,
            out,
            devices: None,
            threads: BTreeMap::new(),
            happened: VecDeque::new(),
            claiming: None,
            echo: None,
            nobody_hears: false,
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

    pub(crate) fn breaks_down(&mut self, inbox: &Receiver<Incoming>, why: String) -> Ended {
        let _ = self.out.send(&fault(Name::Router, &why));
        self.threads.values_mut().for_each(Thread::end);
        while let Some(left) = self.time_for_the_writes() {
            match inbox.recv_timeout(left) {
                Ok(Incoming::Done(number, done)) => self.tells_of_a_write(number, &done),
                Ok(Incoming::Over(number, _)) => {
                    let unknown = self.threads.remove(&number).and_then(|one| one.writes());
                    self.says(unknown, Ok(Outcome::Unknown));
                }
                Ok(_) | Err(RecvTimeoutError::Timeout) => {}
                Err(RecvTimeoutError::Disconnected) => break,
            }
        }
        for thread in std::mem::take(&mut self.threads).values() {
            self.says(thread.writes(), Ok(Outcome::Unknown));
        }
        Ended::Failed(why)
    }

    fn time_for_the_writes(&mut self) -> Option<Duration> {
        let mut least = None;
        let mut late = Vec::new();
        for thread in self.threads.values_mut() {
            let Some(since) = thread.writes_since() else {
                continue;
            };
            let left = LONGEST_WRITE.saturating_sub(since.elapsed());
            if left.is_zero() {
                late.push(thread.writes());
                thread.is_done();
            } else {
                least = Some(least.map_or(left, |least: Duration| least.min(left)));
            }
        }
        for id in late {
            self.says(id, Ok(Outcome::Unknown));
        }
        least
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
        if let Some(Incoming::Over(number, _)) = &what {
            self.threads.remove(number);
        }
        let now = (self.clock)();
        if let Some(Incoming::Claimed(Ok(devices))) = &what {
            self.devices = Some(devices.clone());
        }
        if let Some(Incoming::Done(number, _)) = &what
            && let Some(thread) = self.threads.get_mut(number)
        {
            thread.is_done();
        }
        let todo = self.router.happens(what, now);
        todo.into_iter().find_map(|one| self.does(one))
    }

    pub(crate) fn does(&mut self, one: Do) -> Option<Ended> {
        match one {
            Do::Say(message) => {
                if let Err(why) = self.out.send(&message)
                    && !std::mem::replace(&mut self.nobody_hears, true)
                {
                    let failed = Incoming::End(Ended::Failed(why));
                    self.happened.push_front(failed);
                }
            }
            Do::Claim => self.claims(),
            Do::List(wanted) => self.lists(wanted),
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
            Do::Leave => self.claiming = None,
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

    fn lists(&mut self, wanted: Vec<UsbId>) {
        let Some(devices) = self.devices.clone() else {
            return;
        };
        let (to, breaks) = (self.to_self.clone(), self.to_self.clone());
        let later = self.to_self.clone();
        let back: Back = Arc::new(move |late| {
            let _ = later.send(Incoming::ListedLate(late));
        });
        let lister = self.lister.clone();
        let list = move || {
            let listed = lister.list(&devices, &wanted, &back);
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
        let (clock, heard) = (self.clock.clone(), self.out.heard.clone());
        match Thread::start(with, devices, clock, &self.to_self, heard) {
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
