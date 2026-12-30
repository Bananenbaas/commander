// SPDX-License-Identifier: GPL-2.0-or-later

use crate::{Cell, Family, Model, Support, Zone};

#[derive(Clone, Debug)]
pub struct Rights<F: Family> {
    groups: Vec<F::Group>,
    zones: Vec<Zone>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum NotTried {
    NotListed,
    OnlyReads,
    Stored,
}

impl<F: Family> Rights<F> {
    pub fn of(model: &Model<F>, firmware: Option<&str>) -> Self {
        let d = model.description();
        let changes = match (d.support, firmware) {
            (Support::Listed, _) | (_, None) => false,
            (Support::Reported, Some(firmware)) => d.firmware.iter().any(|f| f == firmware),
            (Support::Tested, Some(_)) => true,
        };
        let groups = d.groups.iter().copied();
        Self {
            groups: groups.filter(|&g| changes || F::only_reads(g)).collect(),
            zones: d.zones.clone(),
        }
    }

    pub fn try_out(model: &Model<F>, group: F::Group) -> Result<Self, NotTried> {
        let d = model.description();
        if d.support != Support::Listed {
            return Err(NotTried::NotListed);
        }
        if F::only_reads(group) {
            return Err(NotTried::OnlyReads);
        }
        if F::is_stored(group) {
            return Err(NotTried::Stored);
        }
        let mut rights = Self::of(model, None);
        rights.groups.push(group);
        Ok(rights)
    }

    pub fn allow(&self, group: F::Group, cells: &[Cell]) -> bool {
        let in_a_zone = |cell: &Cell| self.zones.iter().any(|zone| zone.holds(*cell));
        self.groups.contains(&group) && cells.iter().all(in_a_zone)
    }

    pub fn only_read(&self) -> bool {
        self.groups.iter().all(|&group| F::only_reads(group))
    }
}
