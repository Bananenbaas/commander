// SPDX-License-Identifier: GPL-2.0-or-later

use super::{Form, Maker};
use crate::{Kind, Program};

pub(super) const RAZER: Maker = Maker {
    vendor: 0x1532,
    forms: &[Form {
        kind: Kind::Feature,
        length: 91,
        start: &[0x00],
        command_at: 7,
        asks: &[
            &[0x00, 0x81],
            &[0x00, 0x84],
            &[0x00, 0x85],
            &[0x00, 0x86],
            &[0x00, 0xc0],
            &[0x03, 0x83],
            &[0x04, 0x85],
            &[0x04, 0x86],
            &[0x07, 0x80],
            &[0x07, 0x81],
            &[0x07, 0x83],
            &[0x07, 0x84],
            &[0x0f, 0x84],
        ],
        changes: &[&[0x0f, 0x02, 0x00, 0x00, 0x08], &[0x0f, 0x03, 0x00, 0x00]],
    }],
    programs: &[(
        "razer-synapse",
        Program {
            name: "Razer Synapse",
            exact: &[
                "razersynapse",
                "razersynapse3",
                "rzsynapse",
                "razerappengine",
            ],
            starts: &[],
            stays: false,
        },
    )],
};
#[cfg(test)]
mod tests {
    use super::*;
    use crate::Packet;
    use crate::makers::{Effect, effect, is_known, of_the_maker};

    const RAZER: u16 = 0x1532;

    fn razer(start: &[u8]) -> Packet {
        let mut bytes = vec![0; 7];
        bytes.extend(start);
        bytes.resize(91, 0);
        Packet::new(Kind::Feature, bytes)
    }

    fn open(vendor: u16) -> Vec<(u8, u8, Effect)> {
        (0..=255)
            .flat_map(|class| (0..=255).map(move |command| (class, command)))
            .filter_map(|(class, command)| {
                let packet = razer(&[class, command, 0, 0, 8]);
                effect(vendor, &packet).map(|effect| (class, command, effect))
            })
            .collect()
    }

    #[test]
    fn thirteen_questions_and_two_changes_are_open_for_razer() {
        let asks = [
            (0x00, 0x81),
            (0x00, 0x84),
            (0x00, 0x85),
            (0x00, 0x86),
            (0x00, 0xc0),
            (0x03, 0x83),
            (0x04, 0x85),
            (0x04, 0x86),
            (0x07, 0x80),
            (0x07, 0x81),
            (0x07, 0x83),
            (0x07, 0x84),
            (0x0f, 0x84),
        ]
        .map(|(class, command)| (class, command, Effect::Asks));
        let changes = [(0x0f, 0x02, Effect::Changes), (0x0f, 0x03, Effect::Changes)];
        let mut all = [asks.to_vec(), changes.to_vec()].concat();
        all.sort_by_key(|&(class, command, _)| (class, command));
        assert_eq!(open(RAZER), all);
    }

    #[test]
    fn a_change_that_the_device_stores_is_closed() {
        for start in [
            [0x0f, 0x02, 0x01, 0x00, 0x08],
            [0x0f, 0x03, 0x01, 0x00, 0x00],
        ] {
            assert_eq!(effect(RAZER, &razer(&start)), None);
        }
    }

    #[test]
    fn an_effect_other_than_the_sent_colors_is_closed() {
        for number in (0..=255).filter(|&number| number != 8) {
            assert_eq!(effect(RAZER, &razer(&[0x0f, 0x02, 0, 0, number])), None);
        }
    }

    #[test]
    fn a_maker_without_a_list_has_nothing_open() {
        for vendor in (0..=u16::MAX).filter(|&vendor| vendor != RAZER) {
            assert_eq!(effect(vendor, &razer(&[0x00, 0x81])), None);
        }
    }

    #[test]
    fn only_a_maker_with_a_list_is_known() {
        let known: Vec<u16> = (0..=u16::MAX).filter(|&vendor| is_known(vendor)).collect();
        assert_eq!(known, [RAZER]);
    }

    #[test]
    fn the_kind_the_length_and_the_report_number_count() {
        let good = razer(&[0x00, 0x81]);
        assert_eq!(effect(RAZER, &good), Some(Effect::Asks));
        let bytes = good.bytes().to_vec();
        let mut numbered = bytes.clone();
        numbered[0] = 1;
        for packet in [
            Packet::new(Kind::Output, bytes.clone()),
            Packet::new(Kind::Feature, bytes[..90].to_vec()),
            Packet::new(Kind::Feature, [bytes, vec![0]].concat()),
            Packet::new(Kind::Feature, Vec::new()),
            Packet::new(Kind::Feature, numbered),
        ] {
            assert_eq!(effect(RAZER, &packet), None, "{packet:?}");
        }
    }

    #[test]
    fn synapse_is_known_by_four_names_and_not_by_its_services() {
        for (file, counts) in [
            ("RazerSynapse.exe", true),
            ("razer synapse.EXE", true),
            ("RazerSynapse3", true),
            ("RzSynapse.exe", true),
            ("RazerAppEngine.exe", true),
            ("RazerSynapseService.exe", false),
            ("Razer Synapse Service Process.exe", false),
            ("Razer Central Service.exe", false),
            ("Razer Central.exe", false),
            ("explorer.exe", false),
            ("", false),
        ] {
            let running = [file.to_string()];
            let synapse = *of_the_maker("razer-synapse").unwrap();
            let found = Program::running(&running, &[synapse]);
            assert_eq!(!found.is_empty(), counts, "{file}");
        }
    }
}
