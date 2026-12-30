// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError};
use std::time::Duration;

#[derive(Clone, Default)]
pub struct Writes(Arc<Shared>);

#[derive(Default)]
struct Shared {
    count: Mutex<usize>,
    changed: Condvar,
}

pub struct Writing(Writes);

impl Writes {
    pub fn begin(&self) -> Writing {
        *self.count() += 1;
        Writing(self.clone())
    }

    pub fn wait_for_the_end(&self, most: Duration) -> bool {
        let count = self.count();
        let waited = self
            .0
            .changed
            .wait_timeout_while(count, most, |count| *count > 0);
        *waited.unwrap_or_else(PoisonError::into_inner).0 == 0
    }

    fn count(&self) -> MutexGuard<'_, usize> {
        self.0.count.lock().unwrap_or_else(PoisonError::into_inner)
    }
}

impl Drop for Writing {
    fn drop(&mut self) {
        *self.0.count() -= 1;
        self.0.0.changed.notify_all();
    }
}

#[cfg(test)]
mod tests {
    use std::thread;

    use super::*;

    #[test]
    fn the_wait_ends_with_the_last_write_or_with_its_time() {
        let writes = Writes::default();
        assert!(writes.wait_for_the_end(Duration::ZERO));
        let (one, two) = (writes.begin(), writes.begin());
        drop(one);
        assert!(!writes.wait_for_the_end(Duration::from_millis(1)));
        let thread = thread::spawn(move || drop(two));
        assert!(writes.wait_for_the_end(Duration::from_secs(10)));
        thread.join().unwrap();
    }

    #[test]
    fn a_write_that_panics_is_over_too() {
        let writes = Writes::default();
        let writing = writes.begin();
        let broke = crate::threads::caught(move || {
            let _writing = writing;
            panic!("it broke");
        });
        assert!(broke.is_err());
        assert!(writes.wait_for_the_end(Duration::ZERO));
    }
}
