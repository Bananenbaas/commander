// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Instant;

use hid::{
    Answer, Course, Failure, Lease, NotOpened, Opened, Packet, Port, ReadOnly, ReadWrite,
    SendError, Stop,
};
use model::{Description, NotTried, Zone};

use crate::told::Sent;
use crate::{Brand, Color, Look, Models, News, NoChecks, Tell};

const TRIES_WHEN_BUSY: usize = 5;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NoSession {
    Model(NoChecks),
    Device(NotOpened),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum NoTry {
    NoFirmware,
    Model(NotTried),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Trouble<W> {
    Send(SendError),
    Answer(W),
    NoPart(String),
}

pub type Answered<F> = (<F as Brand>::Question, Read<F>);

type Read<F> = Result<<F as Brand>::Reading, <F as Brand>::Wrong>;

pub type Parts<'a> = &'a [(&'a Zone, Color)];

#[derive(Clone, Debug)]
pub struct Firmware(String);

pub struct Session<F: Brand, M> {
    port: Port<F::Gate, M>,
    answers: Vec<Answered<F>>,
    over: Option<Trouble<F::Wrong>>,
    tell: Tell<F::Wrong>,
}

pub enum May<F: Brand> {
    Read(Session<F, ReadOnly>),
    Write(Session<F, ReadWrite>),
}

impl AsRef<str> for Firmware {
    fn as_ref(&self) -> &str {
        &self.0
    }
}

impl<W> From<SendError> for Trouble<W> {
    fn from(error: SendError) -> Self {
        Self::Send(error)
    }
}

impl<F: Brand> Session<F, ReadOnly> {
    pub fn open(
        models: &Models<F>,
        lease: &Lease,
        stop: &Stop,
        tell: Tell<F::Wrong>,
    ) -> Result<Self, NoSession> {
        let checks = models
            .checks(lease.spot().clone())
            .map_err(NoSession::Model)?;
        let port = lease.open(checks, F::PACE, stop);
        Ok(Self {
            port: port.map_err(NoSession::Device)?,
            answers: Vec::new(),
            over: None,
            tell,
        })
    }

    pub fn unlock(self) -> May<F> {
        let is_known = |(asked, _): (F::Question, Packet)| {
            let mut answers = self.answers.iter();
            answers.any(|(question, read)| *question == asked && read.is_ok())
        };
        let firmware = self.known_firmware();
        let Some(firmware) = firmware.filter(|_| self.needed().all(is_known)) else {
            return May::Read(self);
        };
        match self.port.unlock(&firmware) {
            Opened::ReadOnly(port) => May::Read(Self { port, ..self }),
            Opened::ReadWrite(port) => May::Write(Session {
                port,
                answers: self.answers,
                over: self.over,
                tell: self.tell,
            }),
        }
    }

    pub fn try_out(self, group: F::Group) -> Result<Session<F, ReadWrite>, NoTry> {
        let firmware = self.known_firmware().ok_or(NoTry::NoFirmware)?;
        let port = self.port.try_out(group, &firmware);
        Ok(Session {
            port: port.map_err(NoTry::Model)?,
            answers: self.answers,
            over: self.over,
            tell: self.tell,
        })
    }
}

impl<F: Brand, M> Session<F, M> {
    pub fn firmware(&mut self) -> Result<String, Trouble<F::Wrong>> {
        let first = self.questions().into_iter().next();
        let read = match first {
            Some((question, packet)) => self.ask(question, &packet)?,
            None => Err(F::NO_FIRMWARE),
        };
        let firmware = read.and_then(|reading| {
            let firmware = F::firmware(&reading).map(str::to_string);
            firmware.ok_or(F::NO_FIRMWARE)
        });
        firmware.map_err(|no| self.end(Trouble::Answer(no)))
    }

    pub fn begin(&mut self) -> Result<String, Trouble<F::Wrong>> {
        let firmware = self.firmware()?;
        for (question, packet) in self.needed() {
            let read = self.ask(question, &packet)?;
            read.map_err(|no| self.end(Trouble::Answer(no)))?;
        }
        Ok(firmware)
    }

    fn needed(&self) -> impl Iterator<Item = (F::Question, Packet)> + use<F, M> {
        let all = self.questions().into_iter();
        all.filter(|(question, _)| F::is_needed(*question))
    }

    pub fn connected(&self) -> Option<Vec<String>> {
        F::connected(self.port.model().description(), &self.answers)
    }

    pub fn information(&mut self) -> Result<(), Trouble<F::Wrong>> {
        self.firmware()?;
        for (question, packet) in self.questions() {
            let _reading = self.ask(question, &packet)?;
        }
        Ok(())
    }

    pub fn look(&mut self) -> Result<(), Trouble<F::Wrong>> {
        self.still_good()?;
        let there = self.port.look();
        there.map_err(|error| self.end(error.into()))
    }

    pub fn answers(&self) -> &[Answered<F>] {
        &self.answers
    }

    fn known_firmware(&self) -> Option<Firmware> {
        let mut readings = self
            .answers
            .iter()
            .filter_map(|(_, read)| read.as_ref().ok());
        let firmware = readings.find_map(F::firmware)?;
        Some(Firmware(firmware.to_string()))
    }

    fn variant(&self) -> F::Variant {
        self.port.model().description().variant
    }

    fn questions(&self) -> Vec<(F::Question, Packet)> {
        F::questions(self.variant())
    }

    fn end(&mut self, trouble: Trouble<F::Wrong>) -> Trouble<F::Wrong> {
        if matches!(trouble, Trouble::Send(SendError::InUse(_))) {
            return trouble;
        }
        self.over.get_or_insert(trouble).clone()
    }

    fn still_good(&self) -> Result<(), Trouble<F::Wrong>> {
        self.over.clone().map_or(Ok(()), Err)
    }

    fn ask(
        &mut self,
        question: F::Question,
        packet: &Packet,
    ) -> Result<Read<F>, Trouble<F::Wrong>> {
        self.still_good()?;
        if let Some((_, known)) = self.answers.iter().find(|(asked, _)| *asked == question) {
            return Ok(known.clone());
        }
        let mut tries = 0;
        let last = loop {
            tries += 1;
            match self.ask_once(question, packet) {
                Ok(reading) => {
                    self.answers.push((question, Ok(reading.clone())));
                    return Ok(Ok(reading));
                }
                Err(Trouble::Answer(no)) if F::may_end_in(question, no) => {
                    self.answers.push((question, Err(no)));
                    return Ok(Err(no));
                }
                Err(trouble) if is_busy::<F>(&trouble) && tries < TRIES_WHEN_BUSY => {}
                Err(trouble) => break trouble,
            }
        };
        let why = self.unless_in_use(last);
        Err(self.end(why))
    }

    fn unless_in_use(&mut self, trouble: Trouble<F::Wrong>) -> Trouble<F::Wrong> {
        let Trouble::Answer(wrong) = &trouble else {
            return trouble;
        };
        if F::is_no_answer_yet(*wrong)
            && let Err(in_use @ SendError::InUse(_)) = self.port.look()
        {
            return in_use.into();
        }
        trouble
    }

    fn ask_once(
        &mut self,
        question: F::Question,
        packet: &Packet,
    ) -> Result<F::Reading, Trouble<F::Wrong>> {
        let port = &mut self.port;
        let heard = port.ask(packet).and_then(|answer| {
            let read = |answer: &[u8]| F::read(question, packet, answer);
            patiently::<F, _>(answer, read, || port.hear_again(packet))
        });
        let sent = Sent {
            tell: &self.tell,
            packet,
            handed: self.port.handed(),
            private: F::private,
        };
        let (answer, read) = heard.inspect_err(|error| sent.failed(error))?;
        sent.answered(answer.bytes(), read.as_ref().err());
        read.map_err(Trouble::Answer)
    }
}

impl<F: Brand> Session<F, ReadWrite> {
    pub fn show(&mut self, parts: &[(&str, Look)]) -> Result<(), Trouble<F::Wrong>> {
        self.still_good()?;
        let is_answered = F::answers_after_a_color(self.variant());
        let there = self.connected();
        let model = self.port.model().description();
        let mut parts = named(model, parts)?;
        parts.retain(|(zone, _)| there.as_ref().is_none_or(|all| all.contains(&zone.id)));
        let packets = F::paint(model, &parts);
        if packets.is_empty() {
            return self.look();
        }
        let tell = &self.tell;
        let sent = self.port.series(
            "colors",
            Course::MayStop,
            |series| -> Result<(), Trouble<F::Wrong>> {
                tell(News::MayChange);
                for packet in &packets {
                    let done = if is_answered {
                        let taken = |answer: &[u8]| F::taken(packet, answer);
                        let first = series.send_for_answer(packet);
                        first
                            .and_then(|answer| {
                                patiently::<F, _>(answer, taken, || series.hear_again(packet))
                            })
                            .map(Some)
                    } else {
                        series.send(packet).map(|()| None)
                    };
                    let handed = series.handed();
                    let sent = Sent {
                        tell,
                        packet,
                        handed,
                        private: F::private,
                    };
                    match done.inspect_err(|error| sent.failed(error))? {
                        Some((answer, taken)) => accepted::<F>(&sent, &answer, taken)?,
                        None => sent.went_out(),
                    }
                }
                Ok(())
            },
        );
        sent.map_err(|unfinished| {
            let why = self.unless_in_use(unfinished.why);
            match unfinished.changes {
                0 => self.end(why),
                _ => self.over.get_or_insert(why).clone(),
            }
        })
    }
}

pub fn packets_of<F: Brand>(
    model: &Description<F>,
    parts: &[(&str, Look)],
) -> Result<Vec<Packet>, Trouble<F::Wrong>> {
    Ok(F::paint(model, &named(model, parts)?))
}

fn named<'a, F: Brand>(
    model: &'a Description<F>,
    parts: &[(&str, Look)],
) -> Result<Vec<(&'a Zone, Color)>, Trouble<F::Wrong>> {
    let mut named: Vec<(&Zone, Color)> = Vec::new();
    for (id, look) in parts {
        let found = model.zones.iter().find(|zone| zone.id == *id);
        let zone = found.ok_or_else(|| Trouble::NoPart(id.to_string()))?;
        named.push((zone, look.color()));
    }
    Ok(named)
}

fn patiently<F: Brand, T>(
    mut answer: Answer,
    read: impl Fn(&[u8]) -> Result<T, F::Wrong>,
    mut again: impl FnMut() -> Result<Answer, SendError>,
) -> Result<(Answer, Result<T, F::Wrong>), SendError> {
    let start = Instant::now();
    let mut last = false;
    loop {
        let heard = read(answer.bytes());
        let early = heard.as_ref().is_err_and(|no| F::is_no_answer_yet(*no));
        if last || !early {
            return Ok((answer, heard));
        }
        last = start.elapsed() + F::PACE.pause >= F::PATIENCE;
        answer = again()?;
    }
}

fn accepted<F: Brand>(
    sent: &Sent<F::Wrong>,
    answer: &Answer,
    taken: Result<(), F::Wrong>,
) -> Result<(), Trouble<F::Wrong>> {
    sent.answered(answer.bytes(), taken.as_ref().err());
    match taken {
        Err(no) if !(F::is_busy(no) && F::busy_is_taken()) => Err(Trouble::Answer(no)),
        Ok(()) | Err(_) => Ok(()),
    }
}

fn is_busy<F: Brand>(trouble: &Trouble<F::Wrong>) -> bool {
    match trouble {
        Trouble::Send(error) => *error == SendError::Failed(Failure::Busy),
        Trouble::Answer(no) => F::is_busy(*no),
        Trouble::NoPart(_) => false,
    }
}
