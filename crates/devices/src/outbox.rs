// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::Write;
use std::sync::mpsc::{Receiver, Sender, channel};
use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::{Duration, Instant};

use wire::{Answer, Code, Fail, Message, NotWritten};

const FEW: usize = 1024;
const MOST_BYTES: usize = 16 * 1024 * 1024;
const UNREAD: Duration = Duration::from_secs(15);

#[derive(Clone)]
pub struct Outbox {
    to: Sender<Vec<u8>>,
    queue: Queue,
    unread: Duration,
    pub heard: Heard,
}

pub struct ToWrite {
    from: Receiver<Vec<u8>>,
    queue: Queue,
}

#[derive(Clone)]
struct Queue(Arc<Mutex<Waiting>>);

struct Waiting {
    lines: usize,
    bytes: usize,
    read_at: Instant,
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

impl Queue {
    fn waiting(&self) -> MutexGuard<'_, Waiting> {
        self.0.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn takes(&self, bytes: usize, unread: Duration) -> Result<(), String> {
        let mut waiting = self.waiting();
        if waiting.lines == 0 {
            waiting.read_at = Instant::now();
        }
        let since = waiting.read_at.elapsed();
        let (lines, all) = (waiting.lines, waiting.bytes + bytes);
        if all > MOST_BYTES || lines >= FEW && since >= unread {
            let since = since.as_secs();
            return Err(format!(
                "{lines} messages wait, and nobody read for {since} s"
            ));
        }
        (waiting.lines, waiting.bytes) = (lines + 1, all);
        Ok(())
    }

    fn is_read(&self, bytes: usize) {
        let mut waiting = self.waiting();
        waiting.lines = waiting.lines.saturating_sub(1);
        waiting.bytes = waiting.bytes.saturating_sub(bytes);
        waiting.read_at = Instant::now();
    }
}

impl Outbox {
    pub fn new() -> (Self, ToWrite) {
        Self::with_patience(UNREAD)
    }

    fn with_patience(unread: Duration) -> (Self, ToWrite) {
        let (to, from) = channel();
        let queue = Queue(Arc::new(Mutex::new(Waiting {
            lines: 0,
            bytes: 0,
            read_at: Instant::now(),
        })));
        let outbox = Self {
            to,
            queue: queue.clone(),
            unread,
            heard: Heard::default(),
        };
        (outbox, ToWrite { from, queue })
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
        self.queue.takes(line.len(), self.unread)?;
        let sent = self.to.send(line);
        sent.map_err(|_| "the writer is gone".into())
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

impl ToWrite {
    pub fn write_all(&self, mut to: impl Write) -> Result<(), String> {
        for line in &self.from {
            let written = to.write_all(&line).and_then(|()| to.flush());
            written.map_err(|why| format!("nobody reads anymore: {why}"))?;
            self.queue.is_read(line.len());
        }
        Ok(())
    }
}

#[cfg(test)]
mod tests {
    use std::io;

    use wire::Thread;

    use super::*;
    use crate::program::fault;

    const HOUR: Duration = Duration::from_secs(3600);

    struct Reads(usize);

    impl Write for Reads {
        fn write(&mut self, bytes: &[u8]) -> io::Result<usize> {
            self.0 = self.0.checked_sub(1).ok_or(io::ErrorKind::BrokenPipe)?;
            Ok(bytes.len())
        }

        fn flush(&mut self) -> io::Result<()> {
            Ok(())
        }
    }

    fn says(out: &Outbox) -> Result<(), String> {
        out.send(&fault(Thread::Router, &"a".repeat(200)))
    }

    #[test]
    fn many_messages_may_wait_until_nobody_read_for_a_while() {
        let (out, _lines) = Outbox::with_patience(HOUR);
        assert_eq!((0..5 * FEW).try_for_each(|_| says(&out)), Ok(()));
        let (out, _lines) = Outbox::with_patience(Duration::ZERO);
        assert_eq!((0..FEW).try_for_each(|_| says(&out)), Ok(()));
        let why = says(&out).unwrap_err();
        assert!(why.contains("1024 messages wait"), "{why}");
        assert!(!out.heard.lets(|| true));
    }

    #[test]
    fn a_message_that_was_read_does_not_wait_anymore() {
        let (out, lines) = Outbox::with_patience(Duration::ZERO);
        assert_eq!((0..FEW).try_for_each(|_| says(&out)), Ok(()));
        assert!(lines.write_all(Reads(10)).is_err());
        assert_eq!((0..10).try_for_each(|_| says(&out)), Ok(()));
        assert!(says(&out).is_err());
    }

    #[test]
    fn what_waits_never_takes_more_than_its_room() {
        let (out, lines) = Outbox::with_patience(HOUR);
        while says(&out).is_ok() {}
        drop(out);
        let bytes: usize = lines.from.iter().map(|line| line.len()).sum();
        assert!((MOST_BYTES - 1000..=MOST_BYTES).contains(&bytes), "{bytes}");
    }
}
