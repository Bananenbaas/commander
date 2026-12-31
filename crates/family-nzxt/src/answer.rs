// SPDX-License-Identifier: GPL-2.0-or-later

use crate::Question;

const CODES: usize = 6;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Reading {
    Firmware(String),
    Connected(Vec<[u8; CODES]>),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Wrong {
    AnotherReport,
    Length,
    Channels(u8),
}

pub fn read(question: Question, answer: &[u8]) -> Result<Reading, Wrong> {
    let start = match question {
        Question::Firmware => [0x11, 0x01],
        Question::Connected { .. } => [0x21, 0x03],
    };
    if !answer.starts_with(&start) {
        return Err(Wrong::AnotherReport);
    }
    let answer: &[u8; 64] = answer.try_into().map_err(|_| Wrong::Length)?;
    match question {
        Question::Firmware => {
            let [.., major, minor, patch] = answer.first_chunk::<20>().ok_or(Wrong::Length)?;
            Ok(Reading::Firmware(format!("{major}.{minor}.{patch}")))
        }
        Question::Connected { channels } => {
            let (head, codes) = answer.split_first_chunk::<15>().ok_or(Wrong::Length)?;
            let [.., count] = head;
            if *count != channels {
                return Err(Wrong::Channels(*count));
            }
            let (each, _) = codes.as_chunks::<CODES>();
            let each = each.iter().take(channels.into());
            Ok(Reading::Connected(each.copied().collect()))
        }
    }
}
