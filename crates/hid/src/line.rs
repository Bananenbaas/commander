// SPDX-License-Identifier: GPL-2.0-or-later

use std::mem::ManuallyDrop;
use std::sync::Arc;
use std::time::{Duration, Instant};

use crate::border::{Failure, Handed, Handle, Reports, Transfer, Waker, run};
use crate::lease::{OnlyPort, Tells};
use crate::{Kind, Packet, SendError, Stop};

const MOST_OLD_INPUTS: usize = 64;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Course {
    MayStop,
    ToTheEnd,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Pace {
    pub pause: Duration,
    pub within: Duration,
}

pub struct Line {
    handle: Option<Box<dyn Handle>>,
    only: Option<OnlyPort>,
    reports: Reports,
    pace: Pace,
    stop: Stop,
    handed: Handed,
    tells: Option<Arc<Tells>>,
    _waker: Arc<Waker>,
}

impl Line {
    pub fn new(handle: Box<dyn Handle>, reports: Reports, pace: Pace, stop: &Stop) -> Self {
        let waker = handle.waker();
        stop.wakes(&waker);
        Self {
            handle: Some(handle),
            only: None,
            reports,
            pace,
            stop: stop.clone(),
            handed: Handed::default(),
            tells: None,
            _waker: waker,
        }
    }

    pub(crate) fn keep_taken(&mut self, only: OnlyPort) {
        self.only = Some(only);
    }

    pub(crate) fn tells_of_each_end(&mut self, tells: Option<Arc<Tells>>) {
        self.tells = tells;
    }

    pub(crate) fn nothing_sent(&mut self) {
        self.handed = Handed::default();
    }

    pub(crate) fn handed(&self) -> Handed {
        self.handed
    }

    pub fn ask(&mut self, packet: &Packet, course: Course) -> Result<Vec<u8>, SendError> {
        self.ready_to_hear(packet, course)?;
        self.send(packet, course)?;
        self.hear(packet, course)
    }

    pub(crate) fn ready_to_hear(
        &mut self,
        packet: &Packet,
        course: Course,
    ) -> Result<Vec<Vec<u8>>, SendError> {
        self.may_go(packet, course)?;
        match packet.kind() {
            Kind::Feature => Ok(Vec::new()),
            Kind::Output if self.reports.input == 0 => Err(SendError::OtherLength),
            Kind::Output => self.old_inputs(course),
        }
    }

    pub(crate) fn hear(&mut self, packet: &Packet, course: Course) -> Result<Vec<u8>, SendError> {
        self.go_on(course)?;
        let answer = match packet.kind() {
            Kind::Feature => Transfer::FeatureIn {
                number: packet.bytes().first().copied().unwrap_or(0),
                length: self.reports.feature.into(),
            },
            Kind::Output => self.input(),
        };
        self.transfer(answer, course, &mut Handed::default())
    }

    pub fn hear_again(&mut self, packet: &Packet, course: Course) -> Result<Vec<u8>, SendError> {
        match packet.kind() {
            Kind::Feature => self.stop.pause(self.pace.pause, course),
            Kind::Output => {}
        }
        self.hear(packet, course)
    }

    pub fn send(&mut self, packet: &Packet, course: Course) -> Result<(), SendError> {
        self.may_go(packet, course)?;
        let bytes = packet.bytes().to_vec();
        let transfer = match packet.kind() {
            Kind::Feature => Transfer::FeatureOut(bytes),
            Kind::Output => Transfer::Output(bytes),
        };
        let mut handed = Handed::default();
        let gone_out = self.transfer(transfer, course, &mut handed);
        self.handed = handed;
        let gone_out = gone_out?;
        self.stop.pause(self.pace.pause, course);
        if gone_out.len() == packet.bytes().len() {
            Ok(())
        } else {
            Err(SendError::CutShort)
        }
    }

    pub(crate) fn still_there(&self) -> Result<(), SendError> {
        let described = self.handle.as_ref().and_then(|handle| handle.describe());
        let gone = SendError::Failed(Failure::Gone);
        described.map_or(Err(gone), |_| Ok(()))
    }

    pub(crate) fn go_on(&self, course: Course) -> Result<(), SendError> {
        self.stop.may_go(course)
    }

    fn in_time(&self, course: Course) -> Result<(), SendError> {
        if course == Course::MayStop && self.stop.gave_up() {
            return Err(SendError::TooLate);
        }
        Ok(())
    }

    fn may_go(&self, packet: &Packet, course: Course) -> Result<(), SendError> {
        let length = match packet.kind() {
            Kind::Feature => self.reports.feature,
            Kind::Output => self.reports.output,
        };
        if length == 0 || packet.bytes().len() != usize::from(length) {
            return Err(SendError::OtherLength);
        }
        for wait in [self.pace.pause, self.pace.within] {
            ends(wait)?;
        }
        self.go_on(course)
    }

    fn old_inputs(&mut self, course: Course) -> Result<Vec<Vec<u8>>, SendError> {
        let mut old = Vec::new();
        for _ in 0..=MOST_OLD_INPUTS {
            let read = self.input();
            match self.run(read, Instant::now(), course, &mut Handed::default()) {
                Ok(report) => old.push(report),
                Err(SendError::NoAnswer) => return Ok(old),
                Err(other) => return Err(other),
            }
        }
        Err(SendError::TooManyInputs)
    }

    fn input(&self) -> Transfer {
        Transfer::Input {
            length: self.reports.input.into(),
        }
    }

    fn transfer(
        &mut self,
        transfer: Transfer,
        course: Course,
        handed: &mut Handed,
    ) -> Result<Vec<u8>, SendError> {
        self.run(transfer, ends(self.pace.within)?, course, handed)
    }

    fn run(
        &mut self,
        transfer: Transfer,
        until: Instant,
        course: Course,
        handed: &mut Handed,
    ) -> Result<Vec<u8>, SendError> {
        let Some(handle) = &mut self.handle else {
            return Err(SendError::Failed(Failure::Gone));
        };
        let moved = run(&mut **handle, transfer, until, course, &self.stop, handed);
        if let Some(tells) = &self.tells {
            tells();
        }
        let moved = moved?;
        self.in_time(course).map(|()| moved)
    }
}

fn ends(wait: Duration) -> Result<Instant, SendError> {
    let end = Instant::now().checked_add(wait);
    end.ok_or(SendError::WaitTooLong)
}

impl Drop for Line {
    fn drop(&mut self) {
        let only = ManuallyDrop::new(self.only.take());
        let closed = self.handle.take().map_or(Ok(()), Handle::close);
        if closed.is_ok() {
            drop(ManuallyDrop::into_inner(only));
        }
    }
}
