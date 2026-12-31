// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::{Read, Write};
use std::sync::Arc;
use std::sync::mpsc::{SyncSender, channel, sync_channel};
use std::time::{Duration, Instant};

use family::{Brand, Models};
use family_nzxt::Nzxt;
use family_razer::Razer;
use hid::Devices;
use wire::{End, Event, Fault, Line, Lines, Message, Report, Side, Subject, Thread};

use crate::alone::{NotAlone, Take};
use crate::family::FamilyMaker;
use crate::hands::Hands;
use crate::lister::LIST_WITHIN;
use crate::maker::Maker;
use crate::outbox::{self, Outbox};
use crate::router::Incoming;
use crate::threads::start;

const WAITING: usize = 16;
const LAST_WORDS: Duration = Duration::from_secs(1);

const TICK: Duration = Duration::from_secs(1);

pub type Clock = dyn Fn() -> Instant + Send + Sync;

pub struct Program {
    pub(crate) version: &'static str,
    pub(crate) take: Arc<Take>,
    pub(crate) clock: Arc<Clock>,
    pub(crate) tick: Duration,
    pub(crate) list_within: Duration,
    pub(crate) echo: bool,
    pub(crate) makers: Vec<Arc<dyn Maker>>,
}

#[derive(Debug, Eq, PartialEq)]
pub enum Ended {
    Stopped,
    Closed,
    TooLong,
    Failed(String),
}

impl Program {
    pub fn new(take: impl Fn() -> Result<Devices, NotAlone> + Send + Sync + 'static) -> Self {
        Self {
            makers: vec![maker_of::<Nzxt>(), maker_of::<Razer>()],
            ..Self::without_makers(take)
        }
    }

    pub fn without_makers(
        take: impl Fn() -> Result<Devices, NotAlone> + Send + Sync + 'static,
    ) -> Self {
        Self {
            version: option_env!("COMMANDER_DEVICES_VERSION").unwrap_or("dev"),
            take: Arc::new(take),
            clock: Arc::new(Instant::now),
            tick: TICK,
            list_within: LIST_WITHIN,
            echo: false,
            makers: Vec::new(),
        }
    }

    pub fn families(&self) -> Vec<&'static str> {
        self.makers.iter().map(|maker| maker.name()).collect()
    }

    pub fn with_echo(self) -> Self {
        Self { echo: true, ..self }
    }

    pub fn with_maker(mut self, maker: impl Maker + 'static) -> Self {
        let maker: Arc<dyn Maker> = Arc::new(maker);
        let mut known = self.makers.iter_mut();
        match known.find(|known| known.name() == maker.name()) {
            Some(known) => *known = maker,
            None => self.makers.push(maker),
        }
        self
    }

    pub fn with_tick(self, tick: Duration) -> Self {
        Self { tick, ..self }
    }

    pub fn with_list_within(self, list_within: Duration) -> Self {
        Self {
            list_within,
            ..self
        }
    }

    pub fn with_clock(self, clock: impl Fn() -> Instant + Send + Sync + 'static) -> Self {
        let clock = Arc::new(clock);
        Self { clock, ..self }
    }
}

fn maker_of<F: Brand>() -> Arc<dyn Maker> {
    Arc::new(FamilyMaker::<F>::with(Models::built_in()))
}

pub fn run(
    program: Program,
    input: impl Read + Send + 'static,
    output: impl Write + Send + 'static,
) -> Ended {
    let (to_router, inbox) = sync_channel(WAITING);
    let (out, lines) = Outbox::new();
    let (written, all_written) = channel::<()>();

    let (ends, breaks) = (to_router.clone(), to_router.clone());
    let (heard, last_heard) = (out.heard.clone(), out.heard.clone());
    let writer = start(
        "writer",
        move || {
            let _written = written;
            if let Err(why) = outbox::write_all(&lines, output) {
                heard.is_over();
                let _ = ends.send(Incoming::End(Ended::Failed(why)));
            }
        },
        move |why| {
            last_heard.is_over();
            let _ = breaks.send(Incoming::End(Ended::Failed(why)));
        },
    );
    let (lines_to, breaks) = (to_router.clone(), to_router.clone());
    let clock = Arc::clone(&program.clock);
    let reader = start(
        "reader",
        move || read_all(input, &*clock, &lines_to),
        move |why| {
            let _ = breaks.send(Incoming::Fault(Thread::Reader, why));
        },
    );
    if let Err(why) = writer.and(reader) {
        return Ended::Failed(why);
    }

    let hands = Hands::new(program, to_router, out);
    let ended = hands.run(&inbox);
    drop(inbox);
    let _ = all_written.recv_timeout(LAST_WORDS);
    ended
}

pub fn fault(thread: Thread, detail: &str) -> Message {
    let detail = detail.chars().take(300).collect();
    Message::Event(Event {
        subject: Subject::Program,
        report: Report::Fault(Fault { thread, detail }),
    })
}

fn read_all(input: impl Read, clock: &Clock, to: &SyncSender<Incoming>) {
    let mut lines = Lines::new(input);
    loop {
        let incoming = match lines.next() {
            Ok(Line::Whole(line)) => Incoming::Line(wire::read(line, Side::Go), clock()),
            Ok(Line::TooLong) => Incoming::TooLong,
            Err(End::Closed | End::Cut) => Incoming::End(Ended::Closed),
            Err(End::TooLong) => Incoming::End(Ended::TooLong),
            Err(End::Failed(why)) => Incoming::End(Ended::Failed(format!("reading failed: {why}"))),
        };
        let last = matches!(incoming, Incoming::End(_));
        if to.send(incoming).is_err() || last {
            return;
        }
    }
}
