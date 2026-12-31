// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Instant;

use wire::{Code, Fail, State};

use super::{Asked, Before, Desk, Out};

impl Desk {
    pub fn release(&mut self, asked: Asked, now: Instant) {
        self.until_closed.push(asked);
        self.leave(now);
    }

    pub fn leave(&mut self, now: Instant) {
        if !self.leaving {
            self.leaving = true;
            self.becomes(State::Stopping, Vec::new());
            self.puts_down(now, &Fail::new(Code::Stopping, "the device is let go"));
        }
        self.settles();
    }

    pub fn pause(&mut self, asked: Asked, now: Instant) {
        if self.leaving {
            let fail = self.not_now();
            return self.fail(asked, fail);
        }
        self.until_closed.push(asked);
        if !self.paused {
            self.paused = true;
            self.becomes(State::Paused, Vec::new());
            self.puts_down(now, &Fail::new(Code::NotAllowed, "the device is paused"));
        }
        self.settles();
    }

    pub fn is_unplugged(&mut self, now: Instant) {
        let gone = Fail::new(Code::NotConnected, "the device was unplugged");
        self.puts_down(now, &gone);
        for asked in std::mem::take(&mut self.until_closed) {
            self.fail(asked, gone.clone());
        }
    }

    pub(super) fn puts_down(&mut self, now: Instant, fail: &Fail) {
        self.closes(now);
        self.fail_all(fail);
    }

    pub(super) fn is_not_open(&mut self) {
        self.open = false;
        self.has = None;
        self.showing = None;
        if let Some(older) = self.applying.take() {
            if self.applies.is_some() {
                self.done(older);
            } else {
                self.applies = Some(older);
            }
        }
    }

    pub(super) fn closes(&mut self, now: Instant) {
        self.is_not_open();
        if let Some(worker) = &mut self.worker {
            let (end, never) = worker.end(now);
            self.out.push(Out::Do(end));
            if let Some(never) = never {
                self.saves.push_front(never);
            }
        }
    }

    pub(super) fn settles(&mut self) {
        if self.worker.is_some() || self.before == Before::NotOver {
            return;
        }
        let closed = self.before == Before::Closed;
        if self.leaving {
            let state = if closed {
                State::Closed
            } else {
                State::StillStopping
            };
            self.becomes(state, Vec::new());
        }
        self.tells();
        for asked in std::mem::take(&mut self.until_closed) {
            if closed {
                self.done(asked);
            } else {
                self.fail(asked, Fail::new(Code::Failed, "the device can't be closed"));
            }
        }
    }

    pub fn is_over(&mut self, broke: Option<&str>, before: Before, now: Instant) {
        self.before = before;
        let worker = self.worker.take();
        if let (Some(why), Some(worker)) = (broke, worker) {
            self.broke(why, worker, now);
        }
        self.never_opens_again(now);
        self.settles();
    }

    fn never_opens_again(&mut self, now: Instant) {
        let never = self.before == Before::NeverClosed;
        if never && !(self.leaving || self.paused || self.failed) {
            self.is_not_open();
            self.starts_anew(now);
            self.tells();
            let fail = self.not_now();
            self.fail_all(&fail);
        }
    }

    pub fn old_one_is_over(&mut self, before: Before, now: Instant) {
        self.before = before;
        self.never_opens_again(now);
        self.settles();
    }
}
