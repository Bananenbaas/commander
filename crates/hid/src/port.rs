// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::Arc;

use crate::border::{Course, Failure, Line, Listed, System};
use crate::find::find;
use crate::line::Pace;
use crate::{Checks, Gate, Packet, ReadOnly, ReadWrite, Refused, Stop, Unlocked};

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum NotOpened {
    AnotherDevice,
    NotConnected,
    TwoAlike,
    CannotBeRead,
    OtherShape,
    Failed(Failure),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum SendError {
    Refused(Refused),
    OtherLength,
    Stopped,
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

#[derive(Clone)]
pub struct Devices {
    system: Arc<dyn System>,
}

impl Devices {
    pub(crate) fn on(system: Arc<dyn System>) -> Self {
        Self { system }
    }

    pub fn list(&self) -> Result<Vec<Listed>, Failure> {
        self.system.list()
    }

    pub fn open<G: Gate>(
        &self,
        checks: Checks<G, ReadOnly>,
        pace: Pace,
        stop: &Stop,
    ) -> Result<Port<G, ReadOnly>, NotOpened> {
        let listed = self.system.list().map_err(NotOpened::Failed)?;
        let (place, reports) = find(&listed, checks.usb(), checks.collections())?;
        let handle = self.system.open(place).map_err(NotOpened::Failed)?;
        let line = Line::new(handle, reports.clone(), pace, stop);
        Ok(Port { checks, line })
    }
}

impl<G: Gate> Port<G, ReadOnly> {
    pub fn unlock(self, firmware: &str) -> Opened<G> {
        let line = self.line;
        match self.checks.unlock(firmware) {
            Unlocked::ReadOnly(checks) => Opened::ReadOnly(Port { checks, line }),
            Unlocked::ReadWrite(checks) => Opened::ReadWrite(Port { checks, line }),
        }
    }
}

impl<G: Gate, M> Port<G, M> {
    pub fn ask(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.ask_on(packet, Course::MayStop)
    }

    fn ask_on(&mut self, packet: &Packet, course: Course) -> Result<Answer, SendError> {
        let cleared = self.checks.question(packet).map_err(SendError::Refused)?;
        self.line.ask(cleared.packet(), course).map(Answer)
    }
}

impl<G: Gate> Port<G, ReadWrite> {
    pub fn send(&mut self, packet: &Packet) -> Result<(), SendError> {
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
        let may_start = self.line.go_on(Course::MayStop);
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
    pub fn ask(&mut self, packet: &Packet) -> Result<Answer, SendError> {
        self.port.ask_on(packet, self.course)
    }

    pub fn send(&mut self, packet: &Packet) -> Result<(), SendError> {
        self.port.send_on(packet, self.course)?;
        self.changes += 1;
        Ok(())
    }
}
