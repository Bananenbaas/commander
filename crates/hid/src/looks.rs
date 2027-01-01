// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError};

use crate::border::Failure;
use crate::works_on;

pub(crate) type Seen = Result<Arc<[String]>, Failure>;

type Look = dyn Fn() -> Result<Vec<String>, Failure> + Send + Sync;

pub(crate) struct Looks {
    look: Box<Look>,
    state: Mutex<State>,
    changed: Condvar,
}

#[derive(Default)]
struct State {
    begun: u64,
    goes_on: bool,
    last: Option<(u64, Seen)>,
}

struct OneLook<'a> {
    looks: &'a Looks,
    number: u64,
    seen: Option<Seen>,
}

impl Looks {
    pub(crate) fn new(
        look: impl Fn() -> Result<Vec<String>, Failure> + Send + Sync + 'static,
    ) -> Self {
        Self {
            look: Box::new(look),
            state: Mutex::default(),
            changed: Condvar::new(),
        }
    }

    pub(crate) fn programs(&self) -> Seen {
        let mut state = self.state();
        let next = state.begun + 1;
        loop {
            if let Some((number, seen)) = &state.last
                && *number >= next
            {
                return seen.clone();
            }
            if !state.goes_on {
                break;
            }
            let waited = self.changed.wait(state);
            state = waited.unwrap_or_else(PoisonError::into_inner);
        }
        state.begun += 1;
        state.goes_on = true;
        let mut one = OneLook {
            looks: self,
            number: state.begun,
            seen: None,
        };
        drop(state);
        let seen: Seen = works_on(None, || (self.look)()).map(Into::into);
        one.seen = Some(seen.clone());
        seen
    }

    fn state(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

impl Drop for OneLook<'_> {
    fn drop(&mut self) {
        let mut state = self.looks.state();
        state.goes_on = false;
        if let Some(seen) = self.seen.take() {
            state.last = Some((self.number, seen));
        }
        drop(state);
        self.looks.changed.notify_all();
    }
}

#[cfg(test)]
mod tests {
    use std::panic::{AssertUnwindSafe, catch_unwind};
    use std::sync::atomic::{AtomicUsize, Ordering::SeqCst};

    use super::*;

    #[test]
    fn a_look_that_breaks_keeps_nobody_waiting() {
        let count = AtomicUsize::new(0);
        let looks = Looks::new(move || match count.fetch_add(1, SeqCst) {
            0 => panic!("a test"),
            1 => Err(Failure::NotAllowed),
            _ => Ok(vec!["one.exe".into()]),
        });
        assert!(catch_unwind(AssertUnwindSafe(|| looks.programs())).is_err());
        assert_eq!(looks.programs(), Err(Failure::NotAllowed));
        assert_eq!(looks.programs(), Ok(["one.exe".to_string()].into()));
    }
}
