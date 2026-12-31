// SPDX-License-Identifier: GPL-2.0-or-later

mod razer;

use crate::{Kind, Packet, Program};

const MAKERS: &[&Maker] = &[&razer::RAZER];

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Effect {
    Asks,
    Changes,
}

struct Maker {
    vendor: u16,
    forms: &'static [Form],
    programs: &'static [(&'static str, Program)],
}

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

pub(crate) fn is_known(vendor: u16) -> bool {
    maker(vendor).is_some()
}

pub(crate) fn effect(vendor: u16, packet: &Packet) -> Option<Effect> {
    let forms = maker(vendor)?.forms;
    forms.iter().find_map(|form| form.effect(packet))
}

pub fn of_the_maker(software: &str) -> Option<&'static Program> {
    let mut all = MAKERS.iter().flat_map(|maker| maker.programs);
    let found = all.find(|(word, _)| *word == software);
    found.map(|(_, program)| program)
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
mod tests {
    use super::*;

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
    fn a_software_nobody_wrote_down_has_no_program() {
        assert_eq!(of_the_maker("razer"), None);
        assert_eq!(of_the_maker(""), None);
    }
}
