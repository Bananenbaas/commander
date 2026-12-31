// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Family, Model, NotTried};

use crate::border::{Course, Failure, Handed, Line};
use crate::watch::{InUse, Watch};
use crate::{Checks, Gate, Packet, ReadOnly, ReadWrite, Refused, Unlocked};

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NotOpened {
    AnotherDevice,
    AlreadyOpen,
    NotConnected,
    TwoAlike,
    CannotBeRead,
    OtherShape,
    UnknownSoftware,
    InUse(InUse),
    Failed(Failure),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum SendError {
    Refused(Refused),
    OtherLength,
    WaitTooLong,
    TooManyInputs,
    Stopped,
    TooLate,
    InUse(InUse),
    NoAnswer,
    CutShort,
    Failed(Failure),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Unfinished<E> {
    pub series: &'static str,
    pub changes: usize,
    pub why: E,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Answer(Vec<u8>);

impl Answer {
    pub fn bytes(&self) -> &[u8] {
        &self.0
    }
}

pub struct Port<G: Gate, M> {
    checks: Checks<G, M>,
    line: Line,
    watch: Watch,
}

pub enum Opened<G: Gate> {
    ReadOnly(Port<G, ReadOnly>),
    ReadWrite(Port<G, ReadWrite>),
}

pub struct Series<'a, G: Gate> {
    port: &'a mut Port<G, ReadWrite>,
    course: Course,
    changes: usize,
}

impl<G: Gate> Port<G, ReadOnly> {
    pub(crate) fn new(checks: Checks<G, ReadOnly>, line: Line, watch: Watch) -> Self {
        Self {
            checks,
            line,
            watch,
        }
    }

    pub fn unlock(self, firmware: &G::Firmware) -> Opened<G> {
        let (line, watch) = (self.line, self.watch);
        match self.checks.unlock(firmware.as_ref()) {
            Unlocked::ReadOnly(checks) => Opened::ReadOnly(Port::new(checks, line, watch)),
            Unlocked::ReadWrite(checks) => Opened::ReadWrite(Port {
                checks,
                line,
                watch,
            }),
        }
    }

    pub fn try_out(
        self,
        group: <G::Family as Family>::Group,
        _answered: &G::Firmware,
    ) -> Result<Port<G, ReadWrite>, NotTried> {
        let checks = self.checks.try_out(group)?;
        Ok(Port {
            checks,
            line: self.line,
            watch: self.watch,
        })
    }
}

impl<G: Gate, M> Port<G, M> {
    pub fn model(&self) -> &Model<G::Family> {
        self.checks.model()
    }

    pub fn handed(&self) -> Handed {
        self.line.handed()
    }

    pub fn ask(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.free()?;
        self.ask_on(packet, Course::MayStop)
    }

    pub fn hear_again(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.line.hear_again(packet, Course::MayStop).map(Answer)
    }

    pub fn look(&mut self) -> Result<(), SendError> {
        self.line.still_there()?;
        self.free()
    }

    fn free(&mut self) -> Result<(), SendError> {
        self.line.nothing_sent();
        self.watch.free().map_err(SendError::InUse)
    }

    fn ask_on(&mut self, packet: &Packet, course: Course) -> Result<Answer, SendError> {
        let cleared = self.checks.question(packet).map_err(SendError::Refused)?;
        self.line.ask(cleared.packet(), course).map(Answer)
    }
}

impl<G: Gate> Port<G, ReadWrite> {
    pub fn send(&mut self, packet: &Packet) -> Result<(), SendError> {
        self.free()?;
        self.send_on(packet, Course::MayStop)
    }

    fn send_on(&mut self, packet: &Packet, course: Course) -> Result<(), SendError> {
        let cleared = self.checks.change(packet).map_err(SendError::Refused)?;
        self.line.send(cleared.packet(), course)
    }

    pub fn series<T, E: From<SendError>>(
        &mut self,
        name: &'static str,
        course: Course,
        work: impl FnOnce(&mut Series<'_, G>) -> Result<T, E>,
    ) -> Result<T, Unfinished<E>> {
        let may_start = self.line.go_on(Course::MayStop).and_then(|()| self.free());
        let mut series = Series {
            port: self,
            course,
            changes: 0,
        };
        let done = match may_start {
            Ok(()) => work(&mut series),
            Err(stopped) => Err(stopped.into()),
        };
        done.map_err(|why| Unfinished {
            series: name,
            changes: series.changes,
            why,
        })
    }
}

impl<G: Gate> Series<'_, G> {
    pub fn handed(&self) -> Handed {
        self.port.handed()
    }

    fn free(&mut self) -> Result<(), SendError> {
        self.port.line.nothing_sent();
        match self.course {
            Course::MayStop => self.port.free(),
            Course::ToTheEnd => Ok(()),
        }
    }

    pub fn ask(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.free()?;
        self.port.ask_on(packet, self.course)
    }

    pub fn send(&mut self, packet: &Packet) -> Result<(), SendError> {
        self.free()?;
        self.port.send_on(packet, self.course)?;
        self.changes += 1;
        Ok(())
    }

    pub fn send_for_answer(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.free()?;
        let checks = &self.port.checks;
        let cleared = checks.change(packet).map_err(SendError::Refused)?;
        let line = &mut self.port.line;
        line.ready_to_hear(cleared.packet(), self.course)?;
        line.send(cleared.packet(), self.course)?;
        self.changes += 1;
        line.hear(cleared.packet(), self.course).map(Answer)
    }

    pub fn hear_again(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.port.line.hear_again(packet, self.course).map(Answer)
    }
}
