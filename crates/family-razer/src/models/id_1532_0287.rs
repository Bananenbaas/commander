// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Collection, Description, Shape, Software, Support, UsbId};

use super::zone;
use crate::{Frame, Group, QuestionList, Razer, Variant};

pub(super) fn description() -> Description<Razer> {
    Description {
        id: "razer-blackwidow-v4".into(),
        maker: "Razer".into(),
        name: "BlackWidow V4".into(),
        shape: Shape::Keyboard,
        software: Software::RazerSynapse,
        support: Support::Reported,
        usb: vec![UsbId {
            vendor: 0x1532,
            product: 0x0287,
        }],
        firmware: vec!["1.3".into()],
        evidence: "docs/devices/razer/1532-0287.md".into(),
        variant: Variant {
            questions: QuestionList::BlackWidowV4,
            frame: Frame::EightRowsOf23,
            answer_after_color: false,
        },
        groups: vec![Group::Information, Group::ColorFrame],
        collections: vec![Collection {
            interface: 3,
            usages: vec![(0x0001, 0x0000), (0x000c, 0x0001)],
            feature: 91,
            numbered: false,
        }],
        zones: vec![zone("keys", "Keys", (0, 5), (0, 22))],
    }
}
