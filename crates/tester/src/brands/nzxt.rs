// SPDX-License-Identifier: GPL-2.0-or-later

use family_nzxt::{Nzxt, Question, Reading, Wrong};
use model::Shape;

use super::Tried;
use crate::bytes::hex;
use crate::text;

impl Tried for Nzxt {
    const START_AGAIN: Option<&'static str> =
        Some("Start NZXT CAM again now. It may also control your pump and fans.");

    fn question_name(question: Question) -> String {
        match question {
            Question::Firmware => "firmware version".into(),
            Question::Connected { .. } => "what is connected".into(),
        }
    }

    fn fact(_: Question, reading: &Reading) -> String {
        match reading {
            Reading::Firmware(firmware) => format!("Version {firmware}"),
            Reading::Connected(channels) => {
                let one = |(number, codes)| format!("channel {number}: {}", accessories(codes));
                let channels = (1..).zip(channels).map(one);
                format!("Connected: {}", channels.collect::<Vec<_>>().join("; "))
            }
        }
    }

    fn wrong(no: Wrong) -> String {
        match no {
            Wrong::AnotherReport => text::ANOTHER_COMMAND.into(),
            Wrong::Length => text::WRONG_LENGTH.into(),
            Wrong::Channels(count) => format!("it names {count} channels"),
        }
    }

    fn is_said(_: Wrong) -> bool {
        false
    }

    fn is_refusal(_: Wrong) -> bool {
        false
    }

    fn way_back(_: Shape) -> String {
        "Your lights stay as they are now. The test never sent a command that saves colors.\nNZXT CAM should bring your old lighting back.".into()
    }
}

fn accessories(codes: &[u8; 6]) -> String {
    let known: Vec<u8> = codes.iter().copied().filter(|&code| code != 0).collect();
    if known.is_empty() {
        "nothing".into()
    } else {
        hex(&known)
    }
}
