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
    sent: Option<Packet>,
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
        checks.forget();
        Self {
            checks,
            line,
            watch,
            sent: None,
        }
    }

    pub fn unlock(self, firmware: &G::Firmware) -> Opened<G> {
        let (line, watch, sent) = (self.line, self.watch, self.sent);
        match self.checks.unlock(firmware.as_ref()) {
            Unlocked::ReadOnly(checks) => Opened::ReadOnly(Port {
                checks,
                line,
                watch,
                sent,
            }),
            Unlocked::ReadWrite(checks) => Opened::ReadWrite(Port {
                checks,
                line,
                watch,
                sent,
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
            sent: self.sent,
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
        let free = self.free();
        let asked = free.and_then(|()| self.ask_on(packet, Course::MayStop));
        self.or_forget(asked)
    }

    pub fn hear_again(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.hear_again_on(packet, Course::MayStop)
    }

    pub fn look(&mut self) -> Result<(), SendError> {
        self.checks.forget();
        self.line.still_there()?;
        self.free()
    }

    fn free(&mut self) -> Result<(), SendError> {
        self.line.nothing_sent();
        self.watch.free().map_err(SendError::InUse)
    }

    fn or_forget<T, E>(&self, done: Result<T, E>) -> Result<T, E> {
        done.inspect_err(|_| self.checks.forget())
    }

    fn ask_on(&mut self, packet: &Packet, course: Course) -> Result<Answer, SendError> {
        let cleared = self.checks.question(packet).map_err(SendError::Refused)?;
        self.hears_what_is_old(cleared.packet(), course)?;
        let cleared = self.checks.question(packet).map_err(SendError::Refused)?;
        self.goes_out(cleared.packet(), course)?;
        let heard = self.line.hear(cleared.packet(), course);
        self.hears(heard)
    }

    fn hear_again_on(&mut self, packet: &Packet, course: Course) -> Result<Answer, SendError> {
        let heard = self.line.hear_again(packet, course);
        let heard = self.hears(heard);
        self.or_forget(heard)
    }

    fn hears_what_is_old(&mut self, next: &Packet, course: Course) -> Result<(), SendError> {
        for report in self.line.ready_to_hear(next, course)? {
            self.checks.came_in(None, &report);
        }
        Ok(())
    }

    fn goes_out(&mut self, packet: &Packet, course: Course) -> Result<(), SendError> {
        self.sent = Some(packet.clone());
        self.line.send(packet, course)
    }

    fn hears(&self, report: Result<Vec<u8>, SendError>) -> Result<Answer, SendError> {
        let report = report?;
        self.checks.came_in(self.sent.as_ref(), &report);
        Ok(Answer(report))
    }
}

impl<G: Gate> Port<G, ReadWrite> {
    pub fn send(&mut self, packet: &Packet) -> Result<(), SendError> {
        let free = self.free();
        let sent = free.and_then(|()| self.send_on(packet, Course::MayStop));
        self.or_forget(sent)
    }

    fn send_on(&mut self, packet: &Packet, course: Course) -> Result<(), SendError> {
        let cleared = self.checks.change(packet).map_err(SendError::Refused)?;
        self.goes_out(cleared.packet(), course)
    }

    pub fn series<T, E: From<SendError>>(
        &mut self,
        name: &'static str,
        course: Course,
        work: impl FnOnce(&mut Series<'_, G>) -> Result<T, E>,
    ) -> Result<T, Unfinished<E>> {
        let may_start = self.line.go_on(Course::MayStop).and_then(|()| self.free());
        let may_start = self.or_forget(may_start);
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
        let free = self.free();
        let asked = free.and_then(|()| self.port.ask_on(packet, self.course));
        self.port.or_forget(asked)
    }

    pub fn send(&mut self, packet: &Packet) -> Result<(), SendError> {
        let free = self.free();
        let sent = free.and_then(|()| self.port.send_on(packet, self.course));
        self.port.or_forget(sent)?;
        self.changes += 1;
        Ok(())
    }

    pub fn send_for_answer(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        let free = self.free();
        let heard = free.and_then(|()| self.send_and_hear(packet));
        self.port.or_forget(heard)
    }

    fn send_and_hear(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        let (port, course) = (&mut *self.port, self.course);
        let cleared = port.checks.change(packet).map_err(SendError::Refused)?;
        port.hears_what_is_old(cleared.packet(), course)?;
        let cleared = port.checks.change(packet).map_err(SendError::Refused)?;
        port.goes_out(cleared.packet(), course)?;
        self.changes += 1;
        let heard = port.line.hear(cleared.packet(), course);
        port.hears(heard)
    }

    pub fn hear_again(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.port.hear_again_on(packet, self.course)
    }
}
