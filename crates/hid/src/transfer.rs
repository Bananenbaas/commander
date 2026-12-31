// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::{Instant, SystemTime};

use crate::border::{Ended, Failure, Handle, Transfer, Waited};
use crate::line::Course;
use crate::{SendError, Stop};

#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Handed {
    pub at: Option<SystemTime>,
    pub went_out: bool,
}

pub fn run(
    handle: &mut dyn Handle,
    transfer: Transfer,
    until: Instant,
    course: Course,
    stop: &Stop,
    handed: &mut Handed,
) -> Result<Vec<u8>, SendError> {
    let may_stop = course == Course::MayStop;
    let (ends_at_the_deadline, ends_at_a_stop) = match transfer {
        Transfer::Input { .. } => (true, may_stop),
        Transfer::Output(_) => (may_stop, false),
        Transfer::FeatureOut(_) | Transfer::FeatureIn { .. } => (false, false),
    };
    let deadline = ends_at_the_deadline.then_some(until);
    let started = stop.start(course, || {
        handed.at = Some(SystemTime::now());
        handle.start(transfer)
    })?;
    let mut running = started.map_err(failed)?;
    handed.went_out = true;
    let why = loop {
        match ended(running.wait(deadline), stop) {
            Some(Ended::Done(bytes)) => return Ok(bytes),
            Some(Ended::Failed(failure)) => return Err(failed(failure)),
            Some(Ended::Canceled) => return Err(failed(Failure::CutOff)),
            None if ends_at_a_stop && stop.is_stopped() => break SendError::Stopped,
            None if deadline.is_some_and(|until| Instant::now() >= until) => {
                break SendError::NoAnswer;
            }
            None => {}
        }
    };
    running.cancel();
    loop {
        match ended(running.wait(None), stop) {
            Some(Ended::Done(bytes)) => return Ok(bytes),
            Some(Ended::Failed(failure)) => return Err(failed(failure)),
            Some(Ended::Canceled) => return Err(why),
            None => {}
        }
    }
}

fn ended(waited: Waited, stop: &Stop) -> Option<Ended> {
    let (ended, cant_wait) = match waited {
        Waited::Ended(ended) => (Some(ended), None),
        Waited::NotYet => (None, None),
        Waited::CantWait(why) => (None, Some(why)),
    };
    stop.tell_cant_wait(cant_wait);
    ended
}

fn failed(failure: Failure) -> SendError {
    if failure == Failure::NoAnswer {
        SendError::NoAnswer
    } else {
        SendError::Failed(failure)
    }
}
