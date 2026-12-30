// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;
use std::sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError, Weak};
use std::time::{Duration, Instant};

use crate::SendError;
use crate::border::{Course, Failure, Waker};

#[derive(Clone, Default)]
pub struct Stop(Arc<Inner>);

#[derive(Default)]
struct Inner {
    state: Mutex<State>,
    changed: Condvar,
}

#[derive(Default)]
struct State {
    stopped: bool,
    gave_up: bool,
    cant_wait: Option<Failure>,
    wakers: Vec<Weak<Waker>>,
}

impl Stop {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn stop(&self) {
        let wakers = {
            let mut state = self.state();
            state.stopped = true;
            std::mem::take(&mut state.wakers)
        };
        self.0.changed.notify_all();
        for waker in wakers.iter().filter_map(Weak::upgrade) {
            waker();
        }
    }

    pub fn is_stopped(&self) -> bool {
        self.state().stopped
    }

    pub fn give_up(&self) {
        self.state().gave_up = true;
    }

    pub fn gave_up(&self) -> bool {
        self.state().gave_up
    }

    pub fn cant_wait(&self) -> Option<Failure> {
        self.state().cant_wait
    }

    pub(crate) fn may_go(&self, course: Course) -> Result<(), SendError> {
        self.state().may_go(course)
    }

    pub(crate) fn start<T>(
        &self,
        course: Course,
        start: impl FnOnce() -> T,
    ) -> Result<T, SendError> {
        if course == Course::ToTheEnd {
            return Ok(start());
        }
        let state = self.state();
        state.may_go(course)?;
        Ok(start())
    }

    pub(crate) fn tell_cant_wait(&self, why: Option<Failure>) {
        self.state().cant_wait = why;
    }

    pub(crate) fn wakes(&self, waker: &Arc<Waker>) {
        let mut state = self.state();
        state.wakers.retain(|waker| waker.strong_count() > 0);
        state.wakers.push(Arc::downgrade(waker));
    }

    pub(crate) fn pause(&self, length: Duration, course: Course) {
        let start = Instant::now();
        let mut state = self.state();
        while course == Course::ToTheEnd || !state.stopped {
            let left = length.saturating_sub(start.elapsed());
            if left.is_zero() {
                return;
            }
            let waited = self.0.changed.wait_timeout(state, left);
            state = waited.unwrap_or_else(PoisonError::into_inner).0;
        }
    }

    fn state(&self) -> MutexGuard<'_, State> {
        self.0.state.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

impl State {
    fn may_go(&self, course: Course) -> Result<(), SendError> {
        match course {
            Course::MayStop if self.stopped => Err(SendError::Stopped),
            Course::MayStop if self.gave_up => Err(SendError::TooLate),
            Course::MayStop | Course::ToTheEnd => Ok(()),
        }
    }
}

impl fmt::Debug for Stop {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_tuple("Stop").field(&self.is_stopped()).finish()
    }
}
