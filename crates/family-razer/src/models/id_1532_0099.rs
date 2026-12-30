// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Collection, Description, Shape, Software, Support, UsbId};

use super::zone;
use crate::{Frame, Group, QuestionList, Razer, Variant};

pub(super) fn description() -> Description<Razer> {
    Description {
        id: "razer-basilisk-v3".into(),
        maker: "Razer".into(),
        name: "Basilisk V3".into(),
        shape: Shape::Mouse,
        software: Software::RazerSynapse,
        support: Support::Reported,
        usb: vec![UsbId {
            vendor: 0x1532,
            product: 0x0099,
        }],
        firmware: vec!["1.2".into()],
        evidence: "docs/devices/razer/1532-0099.md".into(),
        variant: Variant {
            questions: QuestionList::BasiliskV3,
            frame: Frame::OneRowOf11,
            answer_after_color: true,
        },
        groups: vec![Group::Information],
        collections: vec![Collection {
            interface: 3,
            usages: vec![(0x000c, 0x0001)],
            feature: 91,
            numbered: false,
        }],
        zones: vec![
            zone("logo", "Logo", (0, 0), (0, 0)),
            zone("wheel", "Scroll wheel", (0, 0), (1, 1)),
            zone("strip", "Light strip", (0, 0), (2, 10)),
        ],
    }
}
