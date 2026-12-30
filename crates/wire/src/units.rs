// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;
use std::time::Instant;

use crate::numbers::{Count, Unit, Use};
use crate::{Code, Pace, limits};

#[derive(Debug, Default)]
pub struct Units {
    last: u32,
    all: BTreeMap<Unit, Known>,
}

#[derive(Debug)]
struct Known {
    newest: Option<Count>,
    n: u64,
    open: usize,
    presses: Pace,
}

impl Units {
    pub fn new() -> Self {
        Self::default()
    }

    pub fn count(&self) -> usize {
        self.all.len()
    }

    pub fn has(&self, unit: Unit) -> bool {
        self.all.contains_key(&unit)
    }

    pub fn add(&mut self) -> Option<Unit> {
        if self.all.len() >= limits::UNITS {
            return None;
        }
        self.last = self.last.checked_add(1)?;
        let unit = Unit::new(self.last)?;
        let known = Known {
            newest: None,
            n: 0,
            open: 0,
            presses: Pace::new(limits::PRESSES),
        };
        self.all.insert(unit, known);
        Some(unit)
    }

    pub fn remove(&mut self, unit: Unit) {
        self.all.remove(&unit);
    }

    pub fn take(&mut self, of: Use) -> Result<(), Code> {
        let known = self.all.get_mut(&of.unit).ok_or(Code::NotConnected)?;
        if known.newest >= Some(of.r#gen) {
            return Err(Code::NotAllowed);
        }
        known.newest = Some(of.r#gen);
        Ok(())
    }

    pub fn start(&mut self, of: Use) -> Result<(), Code> {
        let known = self.all.get_mut(&of.unit).ok_or(Code::NotConnected)?;
        if known.newest != Some(of.r#gen) {
            return Err(Code::NotAllowed);
        }
        if known.open >= limits::OPEN_CALLS {
            return Err(Code::Busy);
        }
        known.open += 1;
        Ok(())
    }

    pub fn end(&mut self, unit: Unit) {
        if let Some(known) = self.all.get_mut(&unit) {
            known.open = known.open.saturating_sub(1);
        }
    }

    pub fn number(&mut self, unit: Unit) -> Option<Count> {
        let known = self.all.get_mut(&unit)?;
        known.n += 1;
        Count::new(known.n)
    }

    pub fn press(&mut self, unit: Unit, now: Instant) -> Option<Count> {
        let sent = self.all.get_mut(&unit)?.presses.lets(now);
        self.number(unit).filter(|_| sent)
    }
}
