// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;
use std::time::{Duration, Instant, SystemTime};

use hid::{
    Answer, Course, Failure, Handed, Lease, NotOpened, Opened, Pace, Packet, Port, ReadOnly,
    ReadWrite, SendError, Stop,
};
use model::{Description, NotTried, Zone};

use crate::packet::{self, Color};
use crate::{
    Group, Models, NoChecks, Question, Razer, RazerGate, Reading, Variant, Wrong, read, taken,
};

const TRIES_WHEN_BUSY: usize = 5;
const PATIENCE: Duration = Duration::from_millis(100);
const SHOWN_OF_A_WRONG_ANSWER: usize = 9;
const PACE: Pace = Pace {
    pause: packet::WAIT,
    within: Duration::from_secs(1),
};

pub type Tell = Arc<dyn Fn(News) + Send + Sync>;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum News {
    MayChange,
    Exchange(Exchange),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Exchange {
    pub packet: Packet,
    pub sent_at: SystemTime,
    pub ended_at: SystemTime,
    pub went_out: bool,
    pub heard: Result<Heard, SendError>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Heard {
    Nothing,
    Answer(Vec<u8>),
    Wrong {
        why: Wrong,
        start: Vec<u8>,
        length: usize,
    },
}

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
pub enum Trouble {
    Send(SendError),
    Answer(Wrong),
    NoPart(String),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Look {
    Off,
    One { color: Color, brightness: u8 },
}

pub type Answered = (Question, Result<Reading, Wrong>);

#[derive(Clone, Debug)]
pub struct Firmware(String);

pub struct Session<M> {
    port: Port<RazerGate, M>,
    answers: Vec<Answered>,
    over: Option<Trouble>,
    tell: Tell,
}

pub enum May {
    Read(Session<ReadOnly>),
    Write(Session<ReadWrite>),
}

impl AsRef<str> for Firmware {
    fn as_ref(&self) -> &str {
        &self.0
    }
}

impl From<SendError> for Trouble {
    fn from(error: SendError) -> Self {
        Self::Send(error)
    }
}

impl Look {
    fn color(self) -> Color {
        match self {
            Self::Off => Color::OFF,
            Self::One { color, brightness } => color.at(brightness),
        }
    }
}

impl Session<ReadOnly> {
    pub fn open(
        models: &Models,
        lease: &Lease,
        stop: &Stop,
        tell: Tell,
    ) -> Result<Self, NoSession> {
        let checks = models.checks(lease.usb()).map_err(NoSession::Model)?;
        let port = lease.open(checks, PACE, stop).map_err(NoSession::Device)?;
        Ok(Self {
            port,
            answers: Vec::new(),
            over: None,
            tell,
        })
    }

    pub fn unlock(self) -> May {
        let Some(firmware) = self.known_firmware() else {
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

    pub fn try_out(self, group: Group) -> Result<Session<ReadWrite>, NoTry> {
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

impl<M> Session<M> {
    pub fn firmware(&mut self) -> Result<String, Trouble> {
        let mut all = self.questions().into_iter();
        let first = all.find(|(question, _)| *question == Question::Firmware);
        let Some((question, packet)) = first else {
            return Err(self.end(Trouble::Answer(Wrong::NotSupported)));
        };
        match self.ask(question, &packet)? {
            Ok(Reading::Firmware(firmware)) => Ok(firmware),
            Ok(_) => Err(self.end(Trouble::Answer(Wrong::AnotherQuestion))),
            Err(no) => Err(self.end(Trouble::Answer(no))),
        }
    }

    pub fn information(&mut self) -> Result<(), Trouble> {
        self.firmware()?;
        for (question, packet) in self.questions() {
            let _reading = self.ask(question, &packet)?;
        }
        Ok(())
    }

    pub fn look(&mut self) -> Result<(), Trouble> {
        self.still_good()?;
        let there = self.port.look();
        there.map_err(|error| self.end(error.into()))
    }

    pub fn answers(&self) -> &[Answered] {
        &self.answers
    }

    fn known_firmware(&self) -> Option<Firmware> {
        self.answers.iter().find_map(|(_, reading)| match reading {
            Ok(Reading::Firmware(firmware)) => Some(Firmware(firmware.clone())),
            _ => None,
        })
    }

    fn variant(&self) -> Variant {
        self.port.model().description().variant
    }

    fn questions(&self) -> Vec<(Question, Packet)> {
        packet::questions(self.variant().questions)
    }

    fn end(&mut self, trouble: Trouble) -> Trouble {
        if matches!(trouble, Trouble::Send(SendError::InUse(_))) {
            return trouble;
        }
        self.over.get_or_insert(trouble).clone()
    }

    fn still_good(&self) -> Result<(), Trouble> {
        self.over.clone().map_or(Ok(()), Err)
    }

    fn ask(
        &mut self,
        question: Question,
        packet: &Packet,
    ) -> Result<Result<Reading, Wrong>, Trouble> {
        self.still_good()?;
        if let Some((_, known)) = self.answers.iter().find(|(asked, _)| *asked == question) {
            return Ok(known.clone());
        }
        let mut last = Trouble::Answer(Wrong::Busy);
        for _ in 0..TRIES_WHEN_BUSY {
            last = match self.ask_once(question, packet) {
                Ok(reading) => {
                    self.answers.push((question, Ok(reading.clone())));
                    return Ok(Ok(reading));
                }
                Err(Trouble::Answer(no)) if question.may_end_in(no) => {
                    self.answers.push((question, Err(no)));
                    return Ok(Err(no));
                }
                Err(trouble) => trouble,
            };
            if !is_busy(&last) {
                break;
            }
        }
        let why = self.unless_in_use(last);
        Err(self.end(why))
    }

    fn unless_in_use(&mut self, trouble: Trouble) -> Trouble {
        let Trouble::Answer(wrong) = trouble else {
            return trouble;
        };
        if wrong.is_no_answer_yet()
            && let Err(in_use @ SendError::InUse(_)) = self.port.look()
        {
            return in_use.into();
        }
        trouble
    }

    fn ask_once(&mut self, question: Question, packet: &Packet) -> Result<Reading, Trouble> {
        let port = &mut self.port;
        let heard = port.ask(packet).and_then(|answer| {
            let read = |answer: &[u8]| read(question, packet, answer);
            patiently(answer, read, || port.hear_again(packet))
        });
        let sent = Sent {
            tell: &self.tell,
            packet,
            handed: self.port.handed(),
        };
        let (answer, read) = heard.inspect_err(|error| sent.failed(error))?;
        sent.answered(answer.bytes(), read.as_ref().err());
        read.map_err(Trouble::Answer)
    }
}

impl Session<ReadWrite> {
    pub fn show(&mut self, parts: &[(&str, Look)]) -> Result<(), Trouble> {
        self.still_good()?;
        let variant = self.variant();
        let packets = packets_of(self.port.model().description(), parts)?;
        let tell = &self.tell;
        let sent = self
            .port
            .series("colors", Course::MayStop, |series| -> Result<(), Trouble> {
                tell(News::MayChange);
                for packet in &packets {
                    let done = if variant.answer_after_color {
                        let taken = |answer: &[u8]| taken(packet, answer);
                        let first = series.send_for_answer(packet);
                        first
                            .and_then(|answer| {
                                patiently(answer, taken, || series.hear_again(packet))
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
                    };
                    match done.inspect_err(|error| sent.failed(error))? {
                        Some((answer, taken)) => accepted(&sent, &answer, taken)?,
                        None => sent.told(Ok(Heard::Nothing)),
                    }
                }
                Ok(())
            });
        sent.map_err(|unfinished| {
            let why = self.unless_in_use(unfinished.why);
            match unfinished.changes {
                0 => self.end(why),
                _ => self.over.get_or_insert(why).clone(),
            }
        })
    }
}

pub fn packets_of(
    model: &Description<Razer>,
    parts: &[(&str, Look)],
) -> Result<Vec<Packet>, Trouble> {
    let mut named: Vec<(&Zone, Color)> = Vec::new();
    for (id, look) in parts {
        let found = model.zones.iter().find(|zone| zone.id == *id);
        let zone = found.ok_or_else(|| Trouble::NoPart(id.to_string()))?;
        named.push((zone, look.color()));
    }
    Ok(packet::paint(model.variant.frame, &named))
}

fn patiently<T>(
    mut answer: Answer,
    read: impl Fn(&[u8]) -> Result<T, Wrong>,
    mut again: impl FnMut() -> Result<Answer, SendError>,
) -> Result<(Answer, Result<T, Wrong>), SendError> {
    let start = Instant::now();
    let mut last = false;
    loop {
        let heard = read(answer.bytes());
        let early = heard.as_ref().is_err_and(|wrong| wrong.is_no_answer_yet());
        if last || !early {
            return Ok((answer, heard));
        }
        last = start.elapsed() + PACE.pause >= PATIENCE;
        answer = again()?;
    }
}

fn accepted(sent: &Sent, answer: &Answer, taken: Result<(), Wrong>) -> Result<(), Trouble> {
    sent.answered(answer.bytes(), taken.as_ref().err());
    match taken {
        Ok(()) | Err(Wrong::Busy) => Ok(()),
        Err(wrong) => Err(Trouble::Answer(wrong)),
    }
}

fn is_busy(trouble: &Trouble) -> bool {
    let busy = SendError::Failed(Failure::Busy);
    *trouble == Trouble::Answer(Wrong::Busy) || *trouble == Trouble::Send(busy)
}

struct Sent<'a> {
    tell: &'a Tell,
    packet: &'a Packet,
    handed: Handed,
}

impl Sent<'_> {
    fn failed(&self, error: &SendError) {
        self.told(Err(error.clone()));
    }

    fn answered(&self, answer: &[u8], wrong: Option<&Wrong>) {
        let start = answer.iter().take(SHOWN_OF_A_WRONG_ANSWER);
        self.told(Ok(match wrong {
            Some(&why) => Heard::Wrong {
                why,
                start: start.copied().collect(),
                length: answer.len(),
            },
            None => Heard::Answer(answer.to_vec()),
        }));
    }

    fn told(&self, heard: Result<Heard, SendError>) {
        if let Some(sent_at) = self.handed.at {
            (self.tell)(News::Exchange(Exchange {
                packet: self.packet.clone(),
                sent_at,
                ended_at: SystemTime::now(),
                went_out: self.handed.went_out,
                heard,
            }));
        }
    }
}
