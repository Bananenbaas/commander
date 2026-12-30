// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::{self, BufRead, BufReader, Read};

use crate::limits;

const CHUNK: usize = 8 * 1024;

#[derive(Debug)]
pub struct Lines<R> {
    from: BufReader<R>,
    line: Vec<u8>,
    length: usize,
}

#[derive(Debug, Eq, PartialEq)]
pub enum Line<'a> {
    Whole(&'a [u8]),
    TooLong,
}

#[derive(Debug)]
pub enum End {
    Closed,
    Cut,
    TooLong,
    Failed(io::Error),
}

impl<R: Read> Lines<R> {
    pub fn new(from: R) -> Self {
        Self {
            from: BufReader::with_capacity(CHUNK, from),
            line: Vec::with_capacity(limits::LINE + 1),
            length: 0,
        }
    }

    #[allow(clippy::should_implement_trait)]
    pub fn next(&mut self) -> Result<Line<'_>, End> {
        loop {
            self.fill()?;
            if self.line.last() == Some(&b'\r') {
                self.line.pop();
                self.length -= 1;
            }
            if self.length > limits::LINE {
                return Ok(Line::TooLong);
            }
            if !self.line.trim_ascii().is_empty() {
                return Ok(Line::Whole(&self.line));
            }
        }
    }

    fn fill(&mut self) -> Result<(), End> {
        self.line.clear();
        self.length = 0;
        loop {
            let chunk = match self.from.fill_buf() {
                Ok([]) if self.length == 0 => return Err(End::Closed),
                Ok([]) => return Err(End::Cut),
                Ok(chunk) => chunk,
                Err(why) if why.kind() == io::ErrorKind::Interrupted => continue,
                Err(why) => return Err(End::Failed(why)),
            };
            let end = chunk.iter().position(|byte| *byte == b'\n');
            let more = end.unwrap_or(chunk.len());
            let room = (limits::LINE + 1).saturating_sub(self.line.len());
            self.line.extend(chunk.iter().take(more.min(room)));
            self.length += more;
            self.from.consume(more + usize::from(end.is_some()));
            if self.length > limits::END {
                return Err(End::TooLong);
            }
            if end.is_some() {
                return Ok(());
            }
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn a_line_never_takes_more_memory_than_its_limit() {
        let input = b"[".repeat(5 * limits::LINE);
        let mut lines = Lines::new(input.as_slice());
        assert!(matches!(lines.next(), Err(End::Cut)));
        assert_eq!(lines.line.len(), limits::LINE + 1);
        assert_eq!(lines.line.capacity(), limits::LINE + 1);
    }
}
