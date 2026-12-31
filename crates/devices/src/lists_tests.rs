// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;

use hid::Listed;
use model::UsbId;
use wire::{Reason, Unit};

use crate::lister::{Late, List};
use crate::router::Incoming;
use crate::search_tests::{Check, Search, Seen, Slow, holds};
use crate::world_tests::USBS;

impl Search {
    pub fn lists(&mut self) -> Check {
        if self.claims {
            (self.claims, self.ready) = (false, true);
            let devices = self.pc.devices.clone();
            self.ready = self.ending.is_none();
            return self.happens(Some(Incoming::Claimed(Ok(devices))));
        }
        if self.pc.trouble > 0 && self.chance.once_in(self.pc.trouble) {
            self.list_hangs = !self.list_hangs;
        }
        if self.pc.trouble == 0 || self.chance.once_in(6) {
            self.a_slow_one_is_listed()?;
        }
        match self.listing.take().filter(|_| !self.over) {
            Some(None) => {
                let seen = self.pc.things.iter();
                let seen = seen.map(|one| (one.usb, (one.there, one.connection, one.hides)));
                let (all, seen) = (self.pc.list(), seen.collect());
                let left_out = self.leaves_out(&all, &seen);
                self.listing = Some(Some((all, seen, left_out)));
                Ok(())
            }
            Some(listed) if self.list_hangs => {
                self.listing = Some(listed);
                Ok(())
            }
            Some(Some((mut all, mut seen, unknown))) => {
                for usb in &unknown {
                    let before = self.last_list.get(usb).copied();
                    seen.insert(*usb, before.unwrap_or_default());
                    all.retain(|one| one.usb != *usb);
                }
                self.tells(|| format!("-> the list: {seen:?}, unknown {unknown:?}"));
                if self.pc.trouble > 0 && self.chance.once_in(20) {
                    return self.happens(Some(Incoming::Listed(Err("a test".into()))));
                }
                for (usb, now) in seen {
                    if unknown.contains(&usb) {
                        self.last_list.insert(usb, now);
                    } else {
                        self.sees(usb, now);
                    }
                }
                let kept = self.units.iter();
                let kept = kept.filter(|(_, known)| unknown.contains(&known.usb));
                let kept: Vec<Unit> = kept.map(|(unit, _)| *unit).collect();
                self.happens(Some(Incoming::Listed(Ok(List { all, unknown }))))?;
                let stay = kept.iter().all(|unit| self.units.contains_key(unit));
                holds!(stay, "a device that can't be listed is gone");
                self.has_only_what_is_listed()
            }
            None => Ok(()),
        }
    }

    fn leaves_out(&mut self, all: &[Listed], seen: &BTreeMap<UsbId, Seen>) -> Vec<UsbId> {
        self.slow.values_mut().for_each(|slow| slow.again = true);
        if self.pc.trouble > 0 && self.chance.once_in(10) {
            let usb = USBS[self.chance.at(USBS.len())];
            self.slow.entry(usb).or_insert_with(|| Slow {
                listed: all.iter().filter(|one| one.usb == usb).cloned().collect(),
                seen: seen[&usb],
                again: false,
            });
        }
        self.slow.keys().copied().collect()
    }

    fn a_slow_one_is_listed(&mut self) -> Check {
        let Some((usb, slow)) = self.slow.pop_first() else {
            return Ok(());
        };
        let Slow {
            listed,
            seen,
            again,
        } = slow;
        self.tells(|| format!("-> the slow one: {usb:?} {seen:?}, again {again}"));
        if self.pc.trouble > 0 && self.chance.once_in(20) {
            let listed = Err("a test".into());
            let late = Late { usb, listed, again };
            return self.happens(Some(Incoming::ListedLate(late)));
        }
        self.sees(usb, seen);
        let listed = Ok(listed);
        let late = Late { usb, listed, again };
        self.happens(Some(Incoming::ListedLate(late)))?;
        self.has_only_what_is_listed()
    }

    fn sees(&mut self, usb: UsbId, now: Seen) {
        let known = self.units.values_mut();
        for known in known.filter(|known| known.usb == usb) {
            let said = known.said.as_ref().map(|said| &said.reasons);
            let two = said.is_some_and(|said| said[..] == [Reason::TwoAlike {}]);
            if self.last_list.get(&usb) != Some(&now) || two {
                (known.tries, known.tried_at) = (0, None);
            }
            known.asked_again = true;
            known.twice = now.0 == [true, true];
        }
        self.lost
            .retain(|lost, (copy, _)| *lost != usb || now.0[*copy]);
        self.last_list.insert(usb, now);
    }
}
