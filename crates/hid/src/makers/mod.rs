// SPDX-License-Identifier: GPL-2.0-or-later

mod logitech;
#[cfg(test)]
mod logitech_tests;
mod nzxt;
mod razer;

use std::fmt::Debug;

use crate::{Kind, Packet, Program};

const MAKERS: &[&Maker] = &[&logitech::LOGITECH, &nzxt::NZXT, &razer::RAZER];

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Effect {
    Asks,
    Changes,
}

pub(crate) trait Rule: Debug + Send {
    fn finish(&mut self, packet: &Packet) -> Option<(Packet, Effect)>;

    fn came_in(&mut self, sent: Option<&Packet>, report: &[u8]);

    fn forget(&mut self);
}

struct Maker {
    vendor: u16,
    rule: fn(slot: Option<u8>) -> Box<dyn Rule>,
    programs: &'static [(&'static str, Program)],
}

#[derive(Debug)]
struct Forms(&'static [Form]);

#[derive(Debug)]
struct Form {
    kind: Kind,
    length: usize,
    start: &'static [u8],
    command_at: usize,
    asks: &'static [&'static [u8]],
    changes: &'static [&'static [u8]],
}

fn maker(vendor: u16) -> Option<&'static Maker> {
    MAKERS.iter().copied().find(|maker| maker.vendor == vendor)
}

#[cfg(any(windows, test))]
pub(crate) fn is_known(vendor: u16) -> bool {
    maker(vendor).is_some()
}

pub(crate) fn rule(vendor: u16, slot: Option<u8>) -> Box<dyn Rule> {
    let maker = maker(vendor);
    maker.map_or_else(|| Forms::rule(&[], slot), |maker| (maker.rule)(slot))
}

pub fn of_the_maker(software: &str) -> Option<&'static Program> {
    let mut all = MAKERS.iter().flat_map(|maker| maker.programs);
    let found = all.find(|(word, _)| *word == software);
    found.map(|(_, program)| program)
}

impl Forms {
    fn rule(forms: &'static [Form], slot: Option<u8>) -> Box<dyn Rule> {
        Box::new(Self(if slot.is_none() { forms } else { &[] }))
    }
}

impl Rule for Forms {
    fn finish(&mut self, packet: &Packet) -> Option<(Packet, Effect)> {
        if packet.name().is_some() {
            return None;
        }
        let effect = self.0.iter().find_map(|form| form.effect(packet))?;
        Some((packet.clone(), effect))
    }

    fn came_in(&mut self, _sent: Option<&Packet>, _report: &[u8]) {}

    fn forget(&mut self) {}
}

impl Form {
    fn effect(&self, packet: &Packet) -> Option<Effect> {
        let bytes = packet.bytes();
        if packet.kind() != self.kind
            || bytes.len() != self.length
            || !bytes.starts_with(self.start)
        {
            return None;
        }
        let command = bytes.get(self.command_at..)?;
        let on = |list: &[&[u8]]| list.iter().any(|start| command.starts_with(start));
        if on(self.asks) {
            Some(Effect::Asks)
        } else if on(self.changes) {
            Some(Effect::Changes)
        } else {
            None
        }
    }
}

#[cfg(test)]
fn effect(vendor: u16, packet: &Packet) -> Option<Effect> {
    let finished = rule(vendor, None).finish(packet);
    finished.map(|(finished, effect)| {
        assert_eq!(finished, *packet);
        effect
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    fn of_the_forms() -> Vec<Packet> {
        let forms = [nzxt::FORMS, razer::FORMS].into_iter().flatten();
        let starts = forms.flat_map(|form| {
            let commands = form.asks.iter().chain(form.changes);
            commands.map(|command| {
                let mut bytes = form.start.to_vec();
                bytes.resize(form.command_at, 0);
                bytes.extend(*command);
                bytes.resize(form.length, 0);
                Packet::new(form.kind, bytes)
            })
        });
        starts.collect()
    }

    #[test]
    fn a_vendor_and_a_software_are_there_once() {
        for (at, maker) in MAKERS.iter().enumerate() {
            for other in &MAKERS[..at] {
                assert_ne!(maker.vendor, other.vendor);
            }
        }
        let words = MAKERS.iter().flat_map(|maker| maker.programs);
        let mut words: Vec<&str> = words.map(|(word, _)| *word).collect();
        let count = words.len();
        words.sort_unstable();
        words.dedup();
        assert_eq!(words.len(), count);
    }

    #[test]
    fn a_vendor_that_is_not_on_the_list_is_unknown_and_has_nothing_open() {
        let listed = |vendor: u16| MAKERS.iter().any(|maker| maker.vendor == vendor);
        let mut packets = of_the_forms();
        let root = [&[0x11, 0, 0, 0, 0, 1][..], &[0; 14]].concat();
        packets.push(Packet::named(0, Kind::Output, root));
        for vendor in 0..=u16::MAX {
            assert_eq!(is_known(vendor), listed(vendor));
            let mut rule = rule(vendor, None);
            let open = packets.iter().any(|packet| rule.finish(packet).is_some());
            assert_eq!(open, listed(vendor), "{vendor:04x}");
        }
    }

    #[test]
    fn a_form_is_only_open_without_a_name_and_without_a_slot() {
        for vendor in [0x1532, 0x1e71] {
            let mut open = 0;
            for packet in of_the_forms() {
                open += usize::from(rule(vendor, None).finish(&packet).is_some());
                assert_eq!(rule(vendor, Some(1)).finish(&packet), None);
                let named = Packet::named(0, packet.kind(), packet.bytes().to_vec());
                assert_eq!(rule(vendor, None).finish(&named), None);
            }
            assert!(open >= 5, "{vendor:04x}");
        }
    }

    #[test]
    fn what_comes_in_and_what_is_forgotten_changes_nothing_for_a_form() {
        for vendor in [0x1532, 0x1e71] {
            let mut used = rule(vendor, None);
            for packet in of_the_forms() {
                let fresh = rule(vendor, None).finish(&packet);
                used.came_in(Some(&packet), packet.bytes());
                used.came_in(None, &[0x11, 0xff, 0x00, 0x05]);
                assert_eq!(used.finish(&packet), fresh);
                used.forget();
                assert_eq!(used.finish(&packet), fresh);
            }
        }
    }

    #[test]
    fn a_software_nobody_wrote_down_has_no_program() {
        assert_eq!(of_the_maker("razer"), None);
        assert_eq!(of_the_maker(""), None);
    }
}
