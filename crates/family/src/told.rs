// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::Range;
use std::sync::Arc;
use std::time::SystemTime;

use hid::{Handed, Packet, SendError};

const SHOWN_OF_A_WRONG_ANSWER: usize = 9;

pub type Tell<W> = Arc<dyn Fn(News<W>) + Send + Sync>;

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum News<W> {
    MayChange,
    Exchange(Exchange<W>),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Exchange<W> {
    pub packet: Packet,
    pub sent_at: SystemTime,
    pub ended_at: SystemTime,
    pub went_out: bool,
    pub heard: Result<Heard<W>, SendError>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Heard<W> {
    Nothing,
    Answer(Vec<u8>),
    Wrong {
        why: W,
        start: Vec<u8>,
        length: usize,
    },
}

pub(crate) struct Sent<'a, W> {
    pub tell: &'a Tell<W>,
    pub packet: &'a Packet,
    pub handed: Handed,
    pub private: Range<usize>,
}

impl<W: Copy> Sent<'_, W> {
    pub fn failed(&self, error: &SendError) {
        self.told(Err(error.clone()));
    }

    pub fn answered(&self, answer: &[u8], wrong: Option<&W>) {
        let shown = answer.iter().enumerate();
        let shown = shown.map(|(at, byte)| if self.private.contains(&at) { 0 } else { *byte });
        self.told(Ok(match wrong {
            Some(&why) => Heard::Wrong {
                why,
                start: shown.take(SHOWN_OF_A_WRONG_ANSWER).collect(),
                length: answer.len(),
            },
            None => Heard::Answer(shown.collect()),
        }));
    }

    pub fn told(&self, heard: Result<Heard<W>, SendError>) {
        if let Some(sent_at) = self.handed.at {
            (self.tell)(News::Exchange(Exchange {
                packet: self.packet.clone(),
                sent_at,
                ended_at: SystemTime::now(),
                went_out: self.handed.went_out,
                heard,
            }));
        }
    }
}
