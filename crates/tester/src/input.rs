// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::BufRead;
use std::sync::mpsc::{Receiver, channel};
use std::thread;
use std::time::Instant;

use hid::Stop;

#[derive(Clone, Debug)]
pub struct Line {
    pub text: String,
    pub at: Instant,
}

pub trait Input {
    fn next(&mut self) -> Option<Line>;
}

pub struct Typed(Receiver<Line>);

pub(crate) fn is_stop(text: &str) -> bool {
    text.trim().eq_ignore_ascii_case("stop")
}

impl Typed {
    pub fn from(mut lines: impl BufRead + Send + 'static, stop: &Stop) -> Self {
        let (tell, told) = channel();
        let stop = stop.clone();
        thread::spawn(move || {
            let mut bytes = Vec::new();
            while lines
                .read_until(b'\n', &mut bytes)
                .is_ok_and(|read| read > 0)
            {
                let text = String::from_utf8_lossy(&bytes).trim().to_string();
                bytes.clear();
                if is_stop(&text) {
                    stop.stop();
                }
                let at = Instant::now();
                if tell.send(Line { text, at }).is_err() {
                    return;
                }
            }
            stop.stop();
        });
        Self(told)
    }
}

impl Input for Typed {
    fn next(&mut self) -> Option<Line> {
        self.0.recv().ok()
    }
}

#[cfg(test)]
mod tests {
    use std::io::{self, BufReader, Cursor, Read};

    use super::*;

    #[test]
    fn the_lines_come_one_by_one_until_the_end() {
        let stop = Stop::new();
        let mut typed = Typed::from(Cursor::new(b"1\r\n\n a \xff b\nlast"), &stop);
        let lines: Vec<String> = std::iter::from_fn(|| typed.next())
            .map(|line| line.text)
            .collect();
        assert_eq!(lines, ["1", "", "a \u{fffd} b", "last"]);
        assert!(stop.is_stopped());
    }

    struct Breaks(Cursor<&'static str>);

    impl Read for Breaks {
        fn read(&mut self, into: &mut [u8]) -> io::Result<usize> {
            match self.0.read(into)? {
                0 => Err(io::ErrorKind::BrokenPipe.into()),
                read => Ok(read),
            }
        }
    }

    #[test]
    fn an_input_that_fails_is_a_stop_too() {
        let stop = Stop::new();
        let mut typed = Typed::from(BufReader::new(Breaks(Cursor::new("1\n"))), &stop);
        assert_eq!(typed.next().map(|line| line.text), Some("1".into()));
        assert!(typed.next().is_none());
        assert!(stop.is_stopped());
    }

    #[test]
    fn stop_counts_before_anybody_asks_for_the_line() {
        let stop = Stop::new();
        let mut typed = Typed::from(Cursor::new("  StoP \n"), &stop);
        assert!(typed.next().is_some_and(|line| is_stop(&line.text)));
        assert!(stop.is_stopped());
        assert!(typed.next().is_none());
    }
}
