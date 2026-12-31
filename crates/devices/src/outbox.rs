// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::Write;
use std::sync::mpsc::{Receiver, SyncSender, TrySendError, sync_channel};

use wire::{Answer, Code, Fail, Message, NotWritten};

const WAITING: usize = 1024;

#[derive(Clone)]
pub struct Outbox(SyncSender<Vec<u8>>);

impl Outbox {
    pub fn new() -> (Self, Receiver<Vec<u8>>) {
        let (to, from) = sync_channel(WAITING);
        (Self(to), from)
    }

    pub fn send(&self, message: &Message) -> Result<(), String> {
        let line = message.write().or_else(|why| shorter(message, why))?;
        self.0.try_send(line).map_err(|why| match why {
            TrySendError::Full(_) => format!("{WAITING} messages wait, and nobody reads them"),
            TrySendError::Disconnected(_) => "the writer is gone".into(),
        })
    }
}

fn shorter(message: &Message, why: NotWritten) -> Result<Vec<u8>, String> {
    let wrong = |why: NotWritten| format!("a message can't be written: {why:?}");
    let Message::Answer(answer) = message else {
        return Err(wrong(why));
    };
    let fail = Fail::new(Code::Failed, &wrong(why));
    let instead = Message::Answer(Answer {
        id: answer.id,
        result: Err(fail),
    });
    instead.write().map_err(wrong)
}

pub fn write_all(from: &Receiver<Vec<u8>>, mut to: impl Write) -> Result<(), String> {
    for line in from {
        let written = to.write_all(&line).and_then(|()| to.flush());
        written.map_err(|why| format!("nobody reads anymore: {why}"))?;
    }
    Ok(())
}
