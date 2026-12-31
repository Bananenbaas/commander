// SPDX-License-Identifier: GPL-2.0-or-later

use super::{Form, Forms, Maker};
use crate::{Kind, Program};

pub(super) const NZXT: Maker = Maker {
    vendor: 0x1e71,
    rule: |slot| Forms::rule(FORMS, slot),
    programs: &[(
        "nzxt-cam",
        Program {
            name: "NZXT CAM",
            exact: &["nzxtcam", "cam", "cam_helper"],
            starts: &[],
            stays: false,
        },
    )],
};

pub(super) const FORMS: &[Form] = &[Form {
    kind: Kind::Output,
    length: 64,
    start: &[],
    command_at: 0,
    asks: &[&[0x10, 0x01], &[0x20, 0x03]],
    changes: &[&[0x22, 0x10], &[0x22, 0x11], &[0x22, 0xa0]],
}];

#[cfg(test)]
mod tests {
    use crate::makers::{Effect, effect, of_the_maker};
    use crate::{Kind, Packet, Program};

    const NZXT: u16 = 0x1e71;

    fn packet(kind: Kind, start: [u8; 2], length: usize) -> Packet {
        let mut bytes = start.to_vec();
        bytes.resize(length, 0xff);
        Packet::new(kind, bytes)
    }

    fn open(kind: Kind, length: usize) -> Vec<(u8, u8, Effect)> {
        let all = (0..=0xffff_u16).map(u16::to_be_bytes);
        all.filter_map(|start| {
            let effect = effect(NZXT, &packet(kind, start, length))?;
            Some((start[0], start[1], effect))
        })
        .collect()
    }

    #[test]
    fn two_questions_and_three_packets_of_a_color_are_open_for_nzxt() {
        let open = open(Kind::Output, 64);
        let asks = [(0x10, 0x01, Effect::Asks), (0x20, 0x03, Effect::Asks)];
        let changes = [0x10, 0x11, 0xa0].map(|command| (0x22, command, Effect::Changes));
        assert_eq!(open, [&asks[..], &changes].concat());
    }

    #[test]
    fn nothing_is_open_as_another_kind_or_with_another_length() {
        assert_eq!(open(Kind::Feature, 64), []);
        for length in [2, 63, 65, 512] {
            assert_eq!(open(Kind::Output, length), [], "{length}");
        }
    }

    #[test]
    fn cam_is_known_by_three_names_and_not_by_its_service() {
        let cam = *of_the_maker("nzxt-cam").unwrap();
        for (file, counts) in [
            ("NZXT CAM.exe", true),
            ("CAM.exe", true),
            ("cam_helper.exe", true),
            ("camera.exe", false),
            ("CAMService.exe", false),
        ] {
            let found = Program::running(&[file.to_string()], &[cam]);
            assert_eq!(!found.is_empty(), counts, "{file}");
        }
    }
}
