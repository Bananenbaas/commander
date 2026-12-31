// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::{Duration, Instant};

use super::{Effect, Maker, Rule};
use crate::{Kind, Packet, Program};

const LONG: u8 = 0x11;
const LENGTH: usize = 20;
const HEAD: usize = 4;
const ON_A_CABLE: u8 = 0xff;
const ONLY_SLOT: u8 = 1;
const ERRORS: [u8; 2] = [0x8f, 0xff];
const COUNTS_FOR: Duration = Duration::from_secs(2);

pub(super) const ROOT: u16 = 0x0000;
pub(super) const LIST: u16 = 0x0001;
pub(super) const FIRMWARE: u16 = 0x0003;
pub(super) const BATTERY: u16 = 0x1004;
const ROOT_PLACE: u8 = 0;
const LIST_PLACE: u8 = 1;
const LAST_PART: u8 = 2;

const TO_FIND: [(u16, u8); 3] = [(LIST, 5), (FIRMWARE, 4), (BATTERY, 3)];
const TO_CHECK: u8 = 6;
const TO_ASK: u8 = 5;
const OURS: [u8; 4] = [3, 4, 5, 6];

pub(super) const LOGITECH: Maker = Maker {
    vendor: 0x046d,
    rule: |slot| Box::new(Hidpp::at(slot)),
    programs: &[(
        "g-hub",
        Program {
            name: "G HUB",
            exact: &["lghub", "lghub_agent"],
            starts: &[],
            stays: false,
        },
    )],
};

#[derive(Debug)]
pub(super) struct Hidpp {
    pub(super) address: Option<u8>,
    pub(super) asked: Option<Asked>,
    pub(super) heard_at: Option<Instant>,
    pub(super) knows_the_list: bool,
    pub(super) given: Option<Given>,
    pub(super) proven: Vec<Given>,
}

#[derive(Clone, Copy, Debug)]
pub(super) enum Asked {
    WhereIs(u16),
    WhatIsAt(Given),
    Value,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(super) struct Given {
    pub(super) feature: u16,
    pub(super) place: u8,
    pub(super) kind: u8,
    pub(super) version: u8,
}

struct Head {
    place: u8,
    number: u8,
    first: u8,
    asked: Asked,
}

impl Hidpp {
    pub(super) fn at(slot: Option<u8>) -> Self {
        Self {
            address: match slot {
                None => Some(ON_A_CABLE),
                Some(ONLY_SLOT) => Some(ONLY_SLOT),
                Some(_) => None,
            },
            asked: None,
            heard_at: None,
            knows_the_list: false,
            given: None,
            proven: Vec::new(),
        }
    }

    fn opens(&self, name: u16, function: u8, parameters: &[u8]) -> Option<Head> {
        let [first, second, rest @ ..] = parameters else {
            return None;
        };
        if rest.iter().any(|&byte| byte != 0) {
            return None;
        }
        match (name, function, *first, *second) {
            (ROOT, 0, first, second) => {
                let feature = u16::from_be_bytes([first, second]);
                let (_, number) = *TO_FIND.iter().find(|(one, _)| *one == feature)?;
                Some(Head {
                    place: ROOT_PLACE,
                    number,
                    first,
                    asked: Asked::WhereIs(feature),
                })
            }
            (LIST, 1, 0, 0) => {
                let given = self.given.filter(|_| self.knows_the_list)?;
                Some(Head {
                    place: LIST_PLACE,
                    number: TO_CHECK,
                    first: given.place,
                    asked: Asked::WhatIsAt(given),
                })
            }
            (FIRMWARE, 1, first @ 0..=LAST_PART, 0) | (BATTERY, 1, first @ 0, 0) => {
                let proven = self.proven.iter().find(|one| one.feature == name)?;
                Some(Head {
                    place: proven.place,
                    number: TO_ASK,
                    first,
                    asked: Asked::Value,
                })
            }
            _ => None,
        }
    }

    fn hears(&mut self, asked: Asked, answer: &[u8]) {
        let [one, two, three, four, ..] = *answer else {
            return self.forget();
        };
        match asked {
            Asked::WhereIs(LIST) if one == LIST_PLACE => self.knows_the_list = true,
            Asked::WhereIs(LIST) => self.forget(),
            Asked::WhereIs(feature) => {
                self.proven.retain(|known| known.feature != feature);
                self.given = (one != 0).then_some(Given {
                    feature,
                    place: one,
                    kind: two,
                    version: three,
                });
            }
            Asked::WhatIsAt(given) => {
                let feature = u16::from_be_bytes([one, two]);
                if (feature, three, four) == (given.feature, given.kind, given.version) {
                    self.proven.push(given);
                    self.given = None;
                } else {
                    self.forget();
                }
            }
            Asked::Value => {}
        }
    }
}

impl Rule for Hidpp {
    fn finish(&mut self, packet: &Packet) -> Option<(Packet, Effect)> {
        let (name, address) = (packet.name()?, self.address?);
        let mut bytes = packet.bytes().to_vec();
        if packet.kind() != Kind::Output || bytes.len() != LENGTH {
            return None;
        }
        let [LONG, to @ 0, place @ 0, function, parameters @ ..] = bytes.as_mut_slice() else {
            return None;
        };
        if *function & 0x0f != 0 {
            return None;
        }
        if self.heard_at.is_none_or(|at| at.elapsed() >= COUNTS_FOR) {
            self.forget();
        }
        let head = self.opens(name, *function >> 4, parameters)?;
        (*to, *place) = (address, head.place);
        *function |= head.number;
        *parameters.first_mut()? = head.first;
        self.asked = Some(head.asked);
        let packet = Packet::named(name, Kind::Output, bytes);
        Some((packet, Effect::Asks))
    }

    fn came_in(&mut self, sent: Option<&Packet>, report: &[u8]) {
        let head = |bytes: &[u8]| bytes.first_chunk::<HEAD>().copied();
        let is_it = |sent: &Packet| report.len() == LENGTH && head(sent.bytes()) == head(report);
        let asked = self.asked.take_if(|_| sent.is_some_and(is_it));
        if let Some(asked) = asked {
            self.heard_at = Some(Instant::now());
            self.hears(asked, report.get(HEAD..).unwrap_or_default());
        } else if OURS.map(Some).contains(&number(report)) {
            self.forget();
        }
    }

    fn forget(&mut self) {
        self.asked = None;
        self.knows_the_list = false;
        self.given = None;
        self.proven.clear();
    }
}

fn number(report: &[u8]) -> Option<u8> {
    let at = match report.get(2) {
        Some(place) if ERRORS.contains(place) => 4,
        _ => 3,
    };
    report.get(at).map(|byte| byte & 0x0f)
}
