// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::{Arc, PoisonError};
use std::time::{Duration, Instant};

use hid::border::{Ended, Failure, Handle, Reports, Running, Transfer, Waited, Waker};
use model::UsbId;

use crate::pretend::{Going, Question, Shared};

const REST: Duration = Duration::from_millis(1);

pub(crate) struct Open {
    shared: Arc<Shared>,
    connection: usize,
    woken: Arc<AtomicBool>,
}

struct Transferring<'a> {
    open: &'a Open,
    going: Going,
    question: Option<Question>,
    from: Instant,
}

impl Open {
    pub(crate) fn new(shared: Arc<Shared>, connection: usize) -> Self {
        Self {
            shared,
            connection,
            woken: Arc::default(),
        }
    }
}

impl Handle for Open {
    fn start(&mut self, transfer: Transfer) -> Result<Box<dyn Running + '_>, Failure> {
        let (going, question) = self.shared.begin(self.connection, transfer)?;
        let from = Instant::now() + self.shared.state().transfers_take;
        Ok(Box::new(Transferring {
            open: self,
            going,
            question,
            from,
        }))
    }

    fn describe(&self) -> Option<(UsbId, Reports)> {
        self.shared.state().describe(self.connection)
    }

    fn waker(&self) -> Arc<Waker> {
        let (shared, woken) = (self.shared.clone(), self.woken.clone());
        Arc::new(move || {
            let state = shared.state();
            woken.store(true, Ordering::SeqCst);
            drop(state);
            shared.changed.notify_all();
        })
    }

    fn close(self: Box<Self>) -> Result<(), Failure> {
        let mut state = self.shared.state();
        while state.slow_to_close && !state.let_go {
            let waited = self.shared.changed.wait(state);
            state = waited.unwrap_or_else(PoisonError::into_inner);
        }
        if state.fails_to_close {
            return Err(Failure::Code(6));
        }
        state.open -= 1;
        Ok(())
    }
}

impl Running for Transferring<'_> {
    fn wait(&mut self, until: Option<Instant>) -> Waited {
        if let Some(question) = self.question.take() {
            self.open.shared.answer(&question);
        }
        let mut state = self.open.shared.state();
        loop {
            let is_there = Instant::now() >= self.from;
            match &self.going {
                Going::Ended(ended) if is_there => return Waited::Ended(ended.clone()),
                Going::UntilLetGo(bytes) if state.let_go => {
                    return Waited::Ended(Ended::Done(bytes.clone()));
                }
                Going::UntilInput => {
                    if let Some(ended) = state.input() {
                        return Waited::Ended(ended);
                    }
                }
                Going::Ended(_) | Going::UntilLetGo(_) | Going::UntilCanceled(_) => {}
            }
            if state.cant_wait {
                let changed = &self.open.shared.changed;
                let rested = changed.wait_timeout(state, REST);
                drop(rested.unwrap_or_else(PoisonError::into_inner));
                return Waited::CantWait(Failure::Code(6));
            }
            if self.open.woken.swap(false, Ordering::SeqCst) {
                return Waited::NotYet;
            }
            let changed = &self.open.shared.changed;
            let input = match self.going {
                Going::UntilInput => state.next_input_at(),
                Going::Ended(_) => Some(self.from),
                Going::UntilLetGo(_) | Going::UntilCanceled(_) => None,
            };
            let until = match (until, input) {
                (Some(until), Some(input)) => Some(until.min(input)),
                (until, input) => until.or(input),
            };
            state = match until.map(|until| until.saturating_duration_since(Instant::now())) {
                Some(left) if left.is_zero() => return Waited::NotYet,
                Some(left) => {
                    let waited = changed.wait_timeout(state, left);
                    waited.unwrap_or_else(PoisonError::into_inner).0
                }
                None => {
                    let waited = changed.wait(state);
                    waited.unwrap_or_else(PoisonError::into_inner)
                }
            };
        }
    }

    fn cancel(&mut self) {
        self.open.shared.state().cancels += 1;
        let going = std::mem::replace(&mut self.going, Going::UntilLetGo(Vec::new()));
        self.going = match going {
            Going::UntilCanceled(ended) => Going::Ended(ended),
            Going::UntilInput => Going::Ended(Ended::Canceled),
            Going::Ended(_) | Going::UntilLetGo(_) => going,
        };
    }
}
