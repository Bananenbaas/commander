// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Instant;

use crate::border::{Ended, Failure, Handle, Transfer};
use crate::line::Course;
use crate::{SendError, Stop};

pub fn run(
    handle: &mut dyn Handle,
    transfer: Transfer,
    until: Instant,
    course: Course,
    stop: &Stop,
) -> Result<Vec<u8>, SendError> {
    let may_stop = course == Course::MayStop;
    let (ends_at_the_deadline, ends_at_a_stop) = match transfer {
        Transfer::Input { .. } => (true, may_stop),
        Transfer::Output(_) => (may_stop, false),
        Transfer::FeatureOut(_) | Transfer::FeatureIn { .. } => (false, false),
    };
    let deadline = ends_at_the_deadline.then_some(until);
    let mut running = handle.start(transfer).map_err(failed)?;
    let why = loop {
        match running.wait(deadline) {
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
        match running.wait(None) {
            Some(Ended::Done(bytes)) => return Ok(bytes),
            Some(Ended::Failed(failure)) => return Err(failed(failure)),
            Some(Ended::Canceled) => return Err(why),
            None => {}
        }
    }
}

fn failed(failure: Failure) -> SendError {
    if failure == Failure::NoAnswer {
        SendError::NoAnswer
    } else {
        SendError::Failed(failure)
    }
}
