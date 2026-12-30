// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, VecDeque};
use std::sync::Arc;
use std::sync::mpsc::{Receiver, RecvTimeoutError, Sender, SyncSender, channel, sync_channel};
use std::time::Duration;

use hid::Devices;
use wire::{Thread as Name, Use};

use crate::alone::{NotAlone, Take, claim};
use crate::echo::echo;
use crate::job::{Do, Start};
use crate::outbox::Outbox;
use crate::program::{Clock, Ended, Program};
use crate::router::{Incoming, Router};
use crate::threads::{caught, start};
use crate::worker::Thread;
use crate::writes::Writes;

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
    leaves: bool,
}

impl Hands {
    pub fn new(
        program: Program,
        to_self: SyncSender<Incoming>,
        out: Outbox,
        writes: Writes,
    ) -> Self {
        let now = (program.clock)();
        Self {
            take: program.take.clone(),
            clock: program.clock.clone(),
            tick: program.tick,
            router: Router::new(program, writes, now),
            to_self,
            out,
            devices: None,
            threads: BTreeMap::new(),
            happened: VecDeque::new(),
            claiming: None,
            echo: None,
            leaves: false,
        }
    }

    pub fn run(mut self, inbox: &Receiver<Incoming>) -> Ended {
        loop {
            let rest = if self.router.waits() {
                self.tick / 10
            } else {
                self.tick
            };
            let mut next = match inbox.recv_timeout(rest) {
                Ok(incoming) => Some(incoming),
                Err(RecvTimeoutError::Timeout) => None,
                Err(RecvTimeoutError::Disconnected) => return Ended::Closed,
            };
            loop {
                if let Some(ended) = self.happens(next) {
                    return ended;
                }
                next = self.happened.pop_front();
                if next.is_none() {
                    break;
                }
            }
        }
    }

    fn happens(&mut self, what: Option<Incoming>) -> Option<Ended> {
        if let Some(Incoming::Claimed(Ok(devices))) = &what {
            self.devices = Some(devices.clone());
        }
        if let Some(Incoming::Over(number, _)) = &what {
            self.threads.remove(number);
        }
        let now = (self.clock)();
        for one in self.router.happens(what, now) {
            if let Some(ended) = self.does(one) {
                return Some(ended);
            }
        }
        None
    }

    fn does(&mut self, one: Do) -> Option<Ended> {
        match one {
            Do::Say(message) => {
                if let Err(why) = self.out.send(&message)
                    && !self.leaves
                {
                    return Some(Ended::Failed(why));
                }
            }
            Do::Claim => self.claims(),
            Do::List => self.lists(),
            Do::Start(with) => self.starts(with),
            Do::Job(number, job) => {
                if let Some(thread) = self.threads.get_mut(&number) {
                    thread.does(job);
                }
            }
            Do::End(number) => {
                if let Some(thread) = self.threads.get_mut(&number) {
                    thread.end();
                }
            }
            Do::GiveUp(number) => {
                if let Some(thread) = self.threads.get(&number) {
                    thread.give_up();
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
                self.leaves = true;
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
        match Thread::start(with, devices, &self.to_self) {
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
