// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::VecDeque;
use std::time::{Duration, Instant};

pub const PROTOCOL: u32 = 1;
pub const LINE: usize = 64 * 1024;
pub const END: usize = 1024 * 1024;
pub const NUMBER: u64 = (1 << 53) - 1;
pub const UNITS: usize = 256;
pub const OPEN_CALLS: usize = 4;
pub const PRESSES: usize = 200;
pub const LOGS: usize = 20;
pub const PIECE: usize = 32 * 1024;
pub const PIECES: u8 = 64;
pub const WITHIN: u32 = 180_000;
pub const DEPTH: usize = 100;

const SECOND: Duration = Duration::from_secs(1);

#[derive(Clone, Debug)]
pub struct Pace {
    most: usize,
    last: VecDeque<Instant>,
}

impl Pace {
    pub fn new(most: usize) -> Self {
        Self {
            most,
            last: VecDeque::new(),
        }
    }

    pub fn lets(&mut self, now: Instant) -> bool {
        while let Some(first) = self.last.front() {
            if now.saturating_duration_since(*first) < SECOND {
                break;
            }
            self.last.pop_front();
        }
        let more = self.last.len() < self.most;
        if more {
            self.last.push_back(now);
        }
        more
    }
}
