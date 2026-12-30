// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::Write;
use std::sync::mpsc::{Receiver, SyncSender, TrySendError, sync_channel};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};

use wire::{Answer, Code, Fail, Message, NotWritten};

const WAITING: usize = 1024;

#[derive(Clone)]
pub struct Outbox {
    to: SyncSender<Vec<u8>>,
    pub heard: Heard,
}

#[derive(Clone, Default)]
pub struct Heard(Arc<Mutex<bool>>);

impl Heard {
    fn nobody(&self) -> MutexGuard<'_, bool> {
        self.0.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub fn is_over(&self) {
        *self.nobody() = true;
    }

    pub fn lets(&self, begins: impl FnOnce() -> bool) -> bool {
        let nobody = self.nobody();
        !*nobody && begins()
    }
}

impl Outbox {
    pub fn new() -> (Self, Receiver<Vec<u8>>) {
        let (to, from) = sync_channel(WAITING);
        let heard = Heard::default();
        (Self { to, heard }, from)
    }

    pub fn send(&self, message: &Message) -> Result<(), String> {
        let sent = self.sends(message);
        if sent.is_err() {
            self.heard.is_over();
        }
        sent
    }

    fn sends(&self, message: &Message) -> Result<(), String> {
        let line = message.write().or_else(|why| shorter(message, why))?;
        self.to.try_send(line).map_err(|why| match why {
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
