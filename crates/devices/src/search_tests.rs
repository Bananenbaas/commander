// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::{BTreeMap, BTreeSet};
use std::time::{Duration, Instant};

use hid::Listed;
use model::UsbId;
use wire::{
    Alive, Answer, CallName, Code, Count, Event, Message, Report, State, Status, Subject, Unit, Use,
};

use crate::NotAlone;
use crate::job::{Do, Job};
use crate::outbox::Heard;
use crate::program::{Ended, Program};
use crate::router::{Incoming, Router};
use crate::world_tests::{Chance, Hand, Pads, Pc, SAVE, USBS};

pub const LONGEST: Duration = Duration::from_secs(180);
const GOODBYE: Duration = Duration::from_millis(800);
const WAITS: [Duration; 4] = [
    Duration::ZERO,
    Duration::from_secs(2),
    Duration::from_secs(10),
    Duration::from_secs(30),
];

pub type Check = Result<(), String>;
pub type Seen = ([bool; 2], [u64; 2], [bool; 2]);
type List = Option<(Vec<Listed>, BTreeMap<UsbId, Seen>, Vec<UsbId>)>;

pub struct Slow {
    pub listed: Vec<Listed>,
    pub seen: Seen,
    pub again: bool,
}

macro_rules! holds {
    ($what:expr, $($why:tt)+) => {
        if !$what {
            return Err(format!($($why)+));
        }
    };
}
pub(crate) use holds;

pub struct Asked {
    pub name: CallName,
    pub of: Option<Use>,
    pub rev: Option<Count>,
    pub until: Instant,
}

pub struct Write {
    pub usb: UsbId,
    pub since: Instant,
    pub over: bool,
    pub stored: bool,
    pub told: bool,
}

pub struct Known {
    pub usb: UsbId,
    pub copy: usize,
    pub n: u64,
    pub r#gen: u64,
    pub used: bool,
    pub leaves: bool,
    pub paused: bool,
    pub said: Option<Status>,
    pub rev: Option<Count>,
    pub wanted: Option<Count>,
    pub kept: Option<Count>,
    pub no_to: Option<Count>,
    pub tried_at: Option<Instant>,
    pub tries: usize,
    pub was_held: bool,
    pub asked_again: bool,
    pub twice: bool,
    pub only_read: bool,
    pub nobody_since: Instant,
}

#[derive(Default)]
pub struct Go {
    told: Option<Instant>,
    by: u64,
    saves: BTreeMap<u64, Instant>,
    asked: BTreeSet<u64>,
    hears: Vec<(Instant, u64, Duration)>,
    pub asks_at: Option<Instant>,
}

impl Go {
    pub fn sends_a_save(&mut self, id: u64, until: Instant) {
        self.saves.insert(id, until);
    }

    pub fn asks(&mut self, id: u64) {
        self.asked.insert(id);
    }

    pub fn next(&self) -> Option<Instant> {
        let hears = self.hears.iter().map(|(at, ..)| *at);
        hears.chain(self.asks_at).min()
    }

    pub fn hears(&mut self, now: Instant) {
        self.hears.sort_unstable();
        for (_, id, critical) in self.hears.extract_if(.., |(at, ..)| *at <= now) {
            let until = now + critical;
            if id > self.by {
                (self.by, self.told) = (id, Some(until));
                self.saves.retain(|save, _| *save > id);
            } else {
                self.told = self.told.max(Some(until));
            }
        }
    }

    pub fn slept(&mut self, now: Instant) {
        self.hears.clear();
        self.told = Some(now + Duration::from_secs(3));
        self.asks_at = Some(now);
    }

    fn lets_it_end(&self, now: Instant) -> bool {
        let saves = self.saves.values().copied();
        saves
            .chain(self.told)
            .max()
            .is_none_or(|until| now >= until)
    }
}

pub struct Search {
    pub router: Router,
    pub now: Instant,
    pub chance: Chance,
    pub pc: Pc,
    pub hands: BTreeMap<u64, Hand>,
    pub listing: Option<List>,
    pub list_hangs: bool,
    pub slow: BTreeMap<UsbId, Slow>,
    pub last_list: BTreeMap<UsbId, Seen>,
    pub claims: bool,
    pub ready: bool,
    pub calls: BTreeMap<u64, Asked>,
    pub refused: BTreeSet<u64>,
    pub failed: BTreeMap<u64, Code>,
    pub units: BTreeMap<Unit, Known>,
    pub writes: BTreeMap<Count, Write>,
    pub id: u64,
    pub r#gen: u64,
    pub rev: u64,
    pub asleep: bool,
    pub ending: Option<Instant>,
    pub over: bool,
    pub steps: usize,
    pub said: Option<Vec<String>>,
    pub in_a_hurry: bool,
    pub calm: bool,
    pub lost: BTreeMap<UsbId, (usize, Instant)>,
    pub only_time: bool,
    pub not_started: Vec<u64>,
    pub go: Go,
    pub same_id: Option<u64>,
    pub nobody_reads: bool,
    pub heard: Heard,
}

pub fn count(number: u64) -> Count {
    Count::new(number).unwrap()
}

impl Search {
    pub fn new(chance: Chance, told: bool) -> Self {
        let now = Instant::now();
        let program = Program::new(|| Err(NotAlone::OtherCopy)).with_maker(Pads);
        let mut search = Self {
            router: Router::new(program),
            now,
            chance,
            pc: Pc::new(false),
            hands: BTreeMap::new(),
            listing: None,
            list_hangs: false,
            slow: BTreeMap::new(),
            last_list: BTreeMap::new(),
            claims: false,
            ready: false,
            calls: BTreeMap::new(),
            refused: BTreeSet::new(),
            failed: BTreeMap::new(),
            units: BTreeMap::new(),
            writes: BTreeMap::new(),
            id: 0,
            r#gen: 0,
            rev: 0,
            asleep: false,
            ending: None,
            over: false,
            steps: 0,
            said: told.then(Vec::new),
            in_a_hurry: false,
            calm: false,
            lost: BTreeMap::new(),
            only_time: false,
            not_started: Vec::new(),
            go: Go::default(),
            same_id: None,
            nobody_reads: false,
            heard: Heard::default(),
        };
        search.pc = Pc::new(search.chance.once_in(2));
        search.pc.trouble = [0, 4, 20, 100][search.chance.at(4)];
        search.in_a_hurry = search.chance.once_in(4);
        search.calm = search.chance.once_in(8);
        if search.calm {
            search.pc.trouble = 1 + search.chance.below(3);
        }
        search
    }

    pub fn tells(&mut self, text: impl FnOnce() -> String) {
        if let Some(said) = &mut self.said {
            said.push(text());
        }
    }

    pub fn happens(&mut self, what: Option<Incoming>) -> Check {
        self.steps += 1;
        self.only_time = what.is_none() && self.only_time;
        self.does_all(what)?;
        while let Some(number) = self.not_started.pop() {
            self.tells(|| format!("-> thread {number} can't be started"));
            let failed = Incoming::NotStarted(number, "a test".into());
            self.does_all(Some(failed))?;
        }
        self.only_time = false;
        holds!(
            self.same_id.is_none(),
            "a second call with an id gets no answer"
        );
        self.keeps_the_rules()
    }

    fn does_all(&mut self, what: Option<Incoming>) -> Check {
        let mut fails = false;
        for one in self.router.happens(what, self.now) {
            if matches!(one, Do::Say(_)) && std::mem::take(&mut self.nobody_reads) {
                self.tells(|| "-- this can't be said, nor what comes after it".into());
                (self.ending, fails) = (self.ending.or(Some(self.now + GOODBYE)), true);
                self.heard.is_over();
            }
            self.does(one)?;
            if fails {
                self.threads_begin()?;
            }
        }
        if fails && !self.over {
            let why = Ended::Failed("nobody reads".into());
            return self.does_all(Some(Incoming::End(why)));
        }
        Ok(())
    }

    fn does(&mut self, one: Do) -> Check {
        holds!(!self.over, "something is done after the end");
        match one {
            Do::Say(message) => {
                self.tells(|| format!("<- {message:?}"));
                return self.hears(message);
            }
            Do::Claim => self.claims = true,
            Do::List(wanted) => {
                holds!(self.listing.is_none(), "two lists at once");
                holds!(wanted == USBS, "a list of other devices");
                self.listing = Some(None);
            }
            Do::Start(start) => {
                let same = self.hands.values().any(|hand| hand.spot == start.spot);
                holds!(!same, "two threads for one device");
                if self.pc.trouble > 0 && self.chance.once_in(50) {
                    self.not_started.push(start.number);
                } else {
                    self.hands
                        .insert(start.number, Hand::new(&start, &self.heard));
                }
            }
            Do::Job(number, _, _) if self.not_started.contains(&number) => {}
            Do::Job(number, job, turn) => {
                if matches!(job, Job::Open(_)) {
                    self.tells(|| format!("-- thread {number} has to open"));
                    self.tries(number)?;
                }
                let hand = self.hands.get_mut(&number).ok_or("a job for nobody")?;
                hand.thread.does(job, turn);
            }
            Do::End(number) => {
                self.tells(|| format!("-- end of thread {number}"));
                let late = self.only_time;
                let now = self.now;
                if let Some(known) = self.known(number) {
                    known.tries += usize::from(late);
                    known.nobody_since = now;
                }
                if let Some(hand) = self.hands.get_mut(&number) {
                    hand.thread.end();
                    hand.ended = true;
                }
            }
            Do::Echo(_) | Do::AskEcho | Do::Leave => {}
            Do::Quit(_) => self.quits()?,
        }
        Ok(())
    }

    pub fn known(&mut self, number: u64) -> Option<&mut Known> {
        let of = self.hands.get(&number)?.of;
        let known = self.units.get_mut(&of.unit)?;
        (known.r#gen == of.r#gen.get()).then_some(known)
    }

    fn tries(&mut self, number: u64) -> Check {
        let now = self.now;
        let known = self
            .known(number)
            .ok_or("a device that is gone is opened")?;
        if let Some(at) = known.tried_at {
            let waited = now.saturating_duration_since(at);
            let tries = known.tries + usize::from(known.was_held);
            let may = match WAITS.get(tries) {
                Some(wait) => waited >= *wait,
                None => known.asked_again && waited >= WAITS[3],
            };
            holds!(may, "try {tries} comes {waited:?} after the last one");
        }
        known.was_held = false;
        known.tried_at = Some(now);
        known.asked_again = false;
        Ok(())
    }

    pub fn starts_anew(&mut self, unit: Option<Unit>) {
        for (known, one) in &mut self.units {
            if unit.is_none_or(|unit| unit == *known) {
                (one.tries, one.tried_at) = (0, None);
            }
        }
    }

    fn quits(&mut self) -> Check {
        self.over = true;
        let due = self.ending.ok_or("it ends and nobody asked")?;
        let writes = self.writes.values().filter(|write| !write.over);
        let cut = writes
            .into_iter()
            .any(|write| self.now < write.since + LONGEST);
        holds!(!cut, "the program ends in the middle of a write");
        let left = !self.hands.is_empty() && self.now < due;
        holds!(
            !left,
            "the program ends with an open device before its time"
        );
        let asked: Vec<&u64> = self.calls.keys().collect();
        holds!(asked.is_empty(), "no answer to {asked:?} at the end");
        Ok(())
    }

    fn keeps_the_rules(&mut self) -> Check {
        let running = self.writes.values().filter(|write| !write.over);
        let runs = running
            .into_iter()
            .any(|write| self.now < write.since + LONGEST);
        let cut = runs && self.ending.is_none() && self.go.lets_it_end(self.now);
        holds!(!cut, "Go may end the program in the middle of a write");
        let mut write_until = None;
        for write in self.writes.values().filter(|write| !write.told) {
            write_until = write_until.max(Some(write.since + LONGEST));
        }
        if let Some(due) = self.ending.filter(|_| !self.over) {
            let until = write_until.map_or(due, |until| until.max(due));
            holds!(self.now < until, "the program doesn't end in time");
        }
        for (id, asked) in &self.calls {
            let write = asked.rev.and_then(|rev| self.writes.get(&rev));
            let write = write.filter(|_| asked.name == CallName::Save);
            let until = write.map_or(asked.until, |write| write.since + LONGEST);
            let name = asked.name;
            holds!(self.now < until, "{name} {id} gets no answer in its time");
        }
        let most = 4 * self.units.len() + 12;
        let waiting = self.calls.len();
        holds!(waiting <= most, "{waiting} calls wait");
        for (unit, known) in &self.units {
            let ready = known.said.as_ref().filter(|s| s.state == State::Ready);
            let Some(status) = ready.filter(|_| known.used && !self.over) else {
                continue;
            };
            let hand = self.hands.values().find(|hand| hand.usb == known.usb);
            let hand = hand.ok_or_else(|| format!("{unit} is ready without a thread"))?;
            let open = !hand.ended;
            holds!(open, "{unit} is ready on a session that was given up");
            holds!(status.rev == hand.told, "{unit} has another rev");
            holds!(!known.twice, "{unit} is ready while there are two");
        }
        self.rests_only_when_it_tried()?;
        self.changes_nothing_on_unknown_firmware()?;
        self.says_what_can_not_open()
    }

    fn hears(&mut self, message: Message) -> Check {
        match message {
            Message::Answer(answer) => self.is_answered(answer),
            Message::Event(Event { subject, report }) => match (subject, report) {
                (Subject::Unit(unit, n), Report::Found(found)) => {
                    let usb = USBS.iter().find(|usb| usb.product.to_string() == found.key);
                    let usb = *usb.unwrap();
                    holds!(n.get() == 1, "found has number {n:?}");
                    let lost = self.lost.get(&usb);
                    let rested = lost.is_none_or(|(_, at)| self.now >= *at + WAITS[1]);
                    holds!(rested, "a device that was lost is found again too soon");
                    let known = Known {
                        usb,
                        copy: usize::from(!self.last_list[&usb].0[0]),
                        n: 1,
                        r#gen: 0,
                        used: false,
                        leaves: false,
                        paused: false,
                        said: None,
                        rev: None,
                        wanted: None,
                        kept: None,
                        no_to: None,
                        tried_at: None,
                        tries: 0,
                        was_held: false,
                        asked_again: false,
                        twice: false,
                        only_read: false,
                        nobody_since: self.now,
                    };
                    let same = self.units.values().any(|known| known.usb == usb);
                    holds!(!same, "a device is found twice");
                    self.units.insert(unit, known);
                    Ok(())
                }
                (Subject::Unit(unit, _), Report::Gone(_)) => {
                    let known = self.units.remove(&unit);
                    known.map(drop).ok_or_else(|| format!("{unit} was gone"))
                }
                (Subject::Use(of, n), report) => self.says(of, n, report),
                _ => Ok(()),
            },
            Message::Call(call) => Err(format!("a call: {call:?}")),
        }
    }

    fn says(&mut self, of: Use, n: Count, report: Report) -> Check {
        let known = self.units.get_mut(&of.unit).ok_or("an event of nobody")?;
        known.n += 1;
        holds!(n.get() == known.n, "an event has number {n:?}");
        holds!(of.r#gen.get() == known.r#gen, "an event of an older use");
        let usb = known.usb;
        if let Report::Press(_) = report {
            let ready = known.said.as_ref().is_some_and(|s| s.state == State::Ready);
            holds!(ready, "a press of a device that isn't ready");
        }
        let Report::Status(status) = report else {
            return Ok(());
        };
        let ready = status.state == State::Ready;
        holds!(ready || status.rev.is_none(), "rev in {}", status.state);
        let up = status.rev.is_none() || status.rev >= known.rev;
        holds!(up, "rev goes down");
        known.rev = known.rev.max(status.rev);
        if status.state == State::Closed {
            (known.used, known.leaves) = (false, false);
        }
        if ready {
            let away = known.paused || known.leaves || self.asleep;
            holds!(!away, "{} is ready while it is let go", of.unit);
            let hand = self.hands.values().find(|hand| hand.usb == usb);
            let hand = hand.ok_or("ready without a thread")?;
            let open = hand.open.is_some() || hand.done.is_some();
            holds!(open, "{} is ready and not open", of.unit);
            (known.tries, known.tried_at) = (0, None);
        }
        if status.state == State::Opening {
            known.nobody_since = self.now;
        }
        known.said = Some(status);
        Ok(())
    }

    fn is_closed(&self, usb: UsbId) -> bool {
        let hands = self.hands.values().any(|hand| hand.usb == usb);
        !hands && self.pc.thing(usb).left_open == 0
    }

    fn is_answered(&mut self, answer: Answer) -> Check {
        let Some(id) = answer.id.map(Count::get) else {
            return Ok(());
        };
        if let Err(fail) = &answer.result
            && self.same_id.take_if(|same| *same == id).is_some()
        {
            holds!(
                fail.code == Code::BadArgs,
                "a call with an open id is {}",
                fail.code
            );
            return Ok(());
        }
        let asked = self.calls.remove(&id);
        let asked = asked.ok_or_else(|| format!("a second answer to {id}"))?;
        let (name, worked) = (asked.name, answer.result.is_ok());
        if let Err(fail) = &answer.result {
            self.failed.insert(id, fail.code);
            let undone = [
                Code::Busy,
                Code::BadArgs,
                Code::NotConnected,
                Code::Stopping,
                Code::TooLate,
                Code::NotAllowed,
            ];
            if undone.contains(&fail.code) {
                self.refused.insert(id);
            }
        }
        let usb = asked.of.and_then(|of| self.units.get(&of.unit));
        let usb = usb.map(|known| known.usb);
        self.keeps_nothing_for_unknown_firmware(id, &asked, answer.result.as_ref().err())?;
        if name == CallName::Save {
            self.go.saves.remove(&id);
            let write = asked.rev.and_then(|rev| self.writes.get(&rev));
            let runs = write.is_some_and(|w| !w.over && self.now < w.since + LONGEST);
            holds!(!runs, "save {id} is answered in the middle of its write");
            let stored = answer
                .result
                .as_ref()
                .is_ok_and(|text| text.get().contains("stored"));
            let really = write.is_some_and(|write| write.stored);
            holds!(!stored || really, "save {id} was never stored");
        }
        let known = asked.of.and_then(|of| self.units.get(&of.unit));
        if let Some(known) = known.filter(|_| name == CallName::Apply) {
            let hand = self.hands.values().find(|hand| hand.usb == known.usb);
            let has = hand.is_some_and(|hand| !hand.ended && hand.told == asked.rev);
            let ready = known.said.as_ref().is_some_and(|s| s.state == State::Ready);
            let same = self
                .calls
                .values()
                .any(|other| other.name == name && other.of == asked.of && other.rev == asked.rev);
            if worked {
                let older = known.wanted > asked.rev;
                holds!(has || older || same, "apply {id} is done and not shown");
            } else if !self.refused.contains(&id) || self.now >= asked.until {
                holds!(!has || !ready, "apply {id} is shown and not done");
            }
        }
        if worked && [CallName::Release, CallName::Pause].contains(&name) {
            let closed = usb.is_none_or(|usb| self.is_closed(usb));
            holds!(closed, "{name} {id} is done and a handle is open");
        }
        if worked && name == CallName::Sleep {
            let closed = USBS.iter().all(|usb| self.is_closed(*usb));
            holds!(closed, "sleep {id} is done and a handle is open");
        }
        if worked && name == CallName::Ping {
            let alive: Alive = answer.read().unwrap();
            if self.go.asked.remove(&id) {
                let late = [0, 0, 300, 900, 1000][self.chance.at(5)];
                let critical = Duration::from_millis(alive.critical_ms.into());
                let at = self.now + Duration::from_millis(late);
                self.go.hears.push((at, id, critical));
            }
            return self.counts(alive);
        }
        Ok(())
    }

    fn counts(&self, alive: Alive) -> Check {
        let mut needs: BTreeMap<UsbId, Duration> = BTreeMap::new();
        for write in self.writes.values().filter(|write| !write.over) {
            let took = self.now.saturating_duration_since(write.since);
            if took < LONGEST {
                *needs.entry(write.usb).or_default() +=
                    SAVE.saturating_sub(took).max(Duration::from_secs(2));
            }
        }
        for asked in self.calls.values() {
            let begun = asked.rev.is_some_and(|rev| self.writes.contains_key(&rev));
            let known = asked.of.and_then(|of| self.units.get(&of.unit));
            if asked.name == CallName::Save && !begun {
                let known = known.ok_or("a save waits for a device that is gone")?;
                *needs.entry(known.usb).or_default() += SAVE;
            }
        }
        let needs = needs.into_values().max().unwrap_or_default();
        let (says, needs) = (u128::from(alive.critical_ms), needs.as_millis());
        let enough = says + 1 >= needs.min(180_000);
        holds!(enough, "critical_ms is {says} and the writes need {needs}");
        Ok(())
    }
}
