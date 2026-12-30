// SPDX-License-Identifier: GPL-2.0-or-later

use std::mem::ManuallyDrop;
use std::sync::Arc;
use std::time::{Duration, Instant};

use crate::border::{Failure, Handle, Reports, Transfer, Waker, run};
use crate::lease::Owner;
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
    owner: Option<Arc<Owner>>,
    reports: Reports,
    pace: Pace,
    stop: Stop,
    _waker: Arc<Waker>,
}

impl Line {
    pub fn new(handle: Box<dyn Handle>, reports: Reports, pace: Pace, stop: &Stop) -> Self {
        let waker = handle.waker();
        stop.wakes(&waker);
        Self {
            handle: Some(handle),
            owner: None,
            reports,
            pace,
            stop: stop.clone(),
            _waker: waker,
        }
    }

    pub(crate) fn keep_taken(&mut self, owner: &Arc<Owner>) {
        self.owner = Some(owner.clone());
    }

    pub fn ask(&mut self, packet: &Packet, course: Course) -> Result<Vec<u8>, SendError> {
        self.may_go(packet, course)?;
        let answer = match packet.kind() {
            Kind::Feature => Transfer::FeatureIn {
                number: packet.bytes().first().copied().unwrap_or(0),
                length: self.reports.feature.into(),
            },
            Kind::Output => {
                if self.reports.input == 0 {
                    return Err(SendError::OtherLength);
                }
                self.forget_old_inputs(course)?;
                self.input()
            }
        };
        self.send(packet, course)?;
        self.go_on(course)?;
        self.transfer(answer, course)
    }

    pub fn send(&mut self, packet: &Packet, course: Course) -> Result<(), SendError> {
        self.may_go(packet, course)?;
        let bytes = packet.bytes().to_vec();
        let transfer = match packet.kind() {
            Kind::Feature => Transfer::FeatureOut(bytes),
            Kind::Output => Transfer::Output(bytes),
        };
        let gone_out = self.transfer(transfer, course)?;
        self.stop.pause(self.pace.pause, course);
        if gone_out.len() == packet.bytes().len() {
            Ok(())
        } else {
            Err(SendError::CutShort)
        }
    }

    pub(crate) fn go_on(&self, course: Course) -> Result<(), SendError> {
        if course == Course::MayStop && self.stop.is_stopped() {
            return Err(SendError::Stopped);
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
        self.go_on(course)
    }

    fn forget_old_inputs(&mut self, course: Course) -> Result<(), SendError> {
        for _ in 0..MOST_OLD_INPUTS {
            let read = self.input();
            match self.run(read, Instant::now(), course) {
                Ok(_) => {}
                Err(SendError::NoAnswer) => return Ok(()),
                Err(other) => return Err(other),
            }
        }
        Ok(())
    }

    fn input(&self) -> Transfer {
        Transfer::Input {
            length: self.reports.input.into(),
        }
    }

    fn transfer(&mut self, transfer: Transfer, course: Course) -> Result<Vec<u8>, SendError> {
        self.run(transfer, Instant::now() + self.pace.within, course)
    }

    fn run(
        &mut self,
        transfer: Transfer,
        until: Instant,
        course: Course,
    ) -> Result<Vec<u8>, SendError> {
        let Some(handle) = &mut self.handle else {
            return Err(SendError::Failed(Failure::Gone));
        };
        run(&mut **handle, transfer, until, course, &self.stop)
    }
}

impl Drop for Line {
    fn drop(&mut self) {
        let owner = ManuallyDrop::new(self.owner.take());
        let closed = self.handle.take().map_or(Ok(()), Handle::close);
        if closed.is_ok() {
            drop(ManuallyDrop::into_inner(owner));
        }
    }
}
