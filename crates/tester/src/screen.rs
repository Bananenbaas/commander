// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::{self, Write};
use std::time::{Duration, Instant};

use hid::Stop;

use crate::hide;
use crate::input::{Input, Line, is_stop};
use crate::report::Report;
use crate::text;

const LOOK_FOR: Duration = Duration::from_secs(2);

#[derive(Clone, Debug, PartialEq, Eq)]
pub(crate) enum End {
    Stopped,
    NotSaved,
    NothingToTest,
    Failed(String),
}

fn show(out: &mut dyn Write, text: &str) -> io::Result<()> {
    writeln!(out, "{text}").and_then(|()| out.flush())
}

pub(crate) fn wait_to_close(out: &mut dyn Write, input: &mut dyn Input) {
    if show(out, text::CLOSE).is_ok() {
        let shown = Instant::now();
        while input.next().is_some_and(|line| line.at < shown) {}
    }
}

pub(crate) struct Talk<'a> {
    out: &'a mut dyn Write,
    input: Box<dyn Input>,
    names: Vec<String>,
    stop: Stop,
    report: Report,
    closed: bool,
}

impl<'a> Talk<'a> {
    pub(crate) fn new(
        out: &'a mut dyn Write,
        input: Box<dyn Input>,
        names: Vec<String>,
        stop: &Stop,
        report: Report,
    ) -> Self {
        Self {
            out,
            input,
            names,
            stop: stop.clone(),
            report,
            closed: false,
        }
    }

    pub(crate) fn say(&mut self, text: &str) {
        if show(self.out, text).is_err() {
            self.closed = true;
            self.stop.stop();
        }
    }

    pub(crate) fn note(&mut self, text: &str) {
        self.report.note(text);
        if self.report.failed().is_some() {
            self.stop.stop();
        }
    }

    pub(crate) fn both(&mut self, text: &str) {
        self.say(text);
        self.note(text);
    }

    pub(crate) fn report(&mut self) -> &mut Report {
        &mut self.report
    }

    pub(crate) fn still_good(&self) -> Result<(), End> {
        if self.report.failed().is_some() {
            Err(End::NotSaved)
        } else if self.stop.is_stopped() {
            Err(End::Stopped)
        } else {
            Ok(())
        }
    }

    fn line(&mut self, shown: Instant) -> Result<Line, End> {
        loop {
            self.still_good()?;
            let Some(line) = self.input.next() else {
                self.closed = true;
                self.stop.stop();
                return Err(End::Stopped);
            };
            if is_stop(&line.text) {
                self.stop.stop();
                return Err(End::Stopped);
            }
            if line.at >= shown {
                let text = line.text.trim().to_string();
                return Ok(Line { text, ..line });
            }
        }
    }

    pub(crate) fn enter(&mut self, text: &str) -> Result<(), End> {
        self.enter_or("", text, None).map(|_| ())
    }

    pub(crate) fn enter_or(
        &mut self,
        word: &str,
        text: &str,
        lit_since: Option<Instant>,
    ) -> Result<bool, End> {
        self.say(text);
        let shown = Instant::now();
        loop {
            let line = self.line(shown)?;
            if lit_since.is_some_and(|since| line.at < since + LOOK_FOR) {
                self.say(text::TOO_SOON);
            } else if line.text.is_empty() {
                return Ok(false);
            } else if line.text.eq_ignore_ascii_case(word) {
                return Ok(true);
            } else {
                self.say(text);
            }
        }
    }

    pub(crate) fn number(&mut self, first: &str, count: usize) -> Result<usize, End> {
        self.say(first);
        let shown = Instant::now();
        loop {
            let typed = self.line(shown)?.text;
            let number = typed.parse().ok();
            match number.filter(|number| (1..=count).contains(number)) {
                Some(number) => return Ok(number),
                None => self.say(&text::range(count)),
            }
        }
    }

    pub(crate) fn words(&mut self, text: &str) -> Result<String, End> {
        loop {
            self.say(text);
            let shown = Instant::now();
            let typed = self.line(shown)?.text;
            let kept = hide::typed(&typed, &self.names);
            if !kept.is_empty() {
                return Ok(kept);
            }
        }
    }

    pub(crate) fn answer(&mut self, text: &str) -> Result<String, End> {
        self.say(text);
        let shown = Instant::now();
        Ok(self.line(shown)?.text.to_lowercase())
    }

    pub(crate) fn wait_to_close(&mut self) {
        if !self.closed {
            wait_to_close(self.out, &mut *self.input);
        }
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::Paper;

    struct Script(Vec<(&'static str, Duration)>, Instant);

    impl Input for Script {
        fn next(&mut self) -> Option<Line> {
            let (text, after) = (!self.0.is_empty()).then(|| self.0.remove(0))?;
            Some(Line {
                text: text.into(),
                at: self.1 + after,
            })
        }
    }

    struct Nowhere;

    impl Paper for Nowhere {
        fn add(&mut self, _text: &str) -> io::Result<()> {
            Ok(())
        }
    }

    fn with<T>(
        lines: &[(&'static str, Duration)],
        work: impl FnOnce(&mut Talk, Instant) -> T,
    ) -> (T, String) {
        let mut out = Vec::new();
        let start = Instant::now() + Duration::from_secs(10);
        let input = Box::new(Script(lines.to_vec(), start));
        let report = Report::on(Box::new(Nowhere));
        let mut talk = Talk::new(&mut out, input, Vec::new(), &Stop::new(), report);
        let done = work(&mut talk, start);
        (done, String::from_utf8(out).unwrap())
    }

    const SOON: Duration = Duration::from_millis(1999);
    const LATER: Duration = Duration::from_millis(2000);

    #[test]
    fn a_light_has_to_be_looked_at_for_two_seconds() {
        let lines = [("", SOON), ("n", SOON), ("x", LATER), ("", LATER)];
        let (dark, said) = with(&lines, |talk, lit| talk.enter_or("n", "Red?", Some(lit)));
        assert_eq!(dark, Ok(false));
        let soon = text::TOO_SOON;
        assert_eq!(said, format!("Red?\n{soon}\n{soon}\nRed?\n"));
        let (dark, _) = with(&[("N", LATER)], |talk, lit| {
            talk.enter_or("n", "Red?", Some(lit))
        });
        assert_eq!(dark, Ok(true));
    }

    #[test]
    fn what_was_typed_before_the_question_counts_only_if_it_is_stop() {
        let mut out = Vec::new();
        let long_ago = Instant::now();
        for (first, expected) in [("1", Ok(2)), ("stop", Err(End::Stopped))] {
            let lines = vec![(first, Duration::ZERO), ("2", Duration::from_secs(60))];
            let input = Box::new(Script(lines, long_ago));
            let report = Report::on(Box::new(Nowhere));
            let mut talk = Talk::new(&mut out, input, Vec::new(), &Stop::new(), report);
            assert_eq!(talk.number("Which?", 3), expected);
        }
    }

    struct Slow(Vec<u8>);

    impl Write for Slow {
        fn write(&mut self, bytes: &[u8]) -> io::Result<usize> {
            let start = Instant::now();
            while start.elapsed() < Duration::from_millis(40) {
                std::thread::park_timeout(Duration::from_millis(40));
            }
            self.0.write(bytes)
        }

        fn flush(&mut self) -> io::Result<()> {
            Ok(())
        }
    }

    #[test]
    fn an_enter_does_not_count_while_the_question_is_still_being_written() {
        let now = Instant::now();
        let lines = vec![("1", Duration::from_millis(20)), ("2", LATER)];
        type Asks = fn(&mut Talk) -> Result<String, End>;
        let asks: [Asks; 3] = [
            |talk| talk.number("Which?", 3).map(|number| number.to_string()),
            |talk| talk.words("What?"),
            |talk| talk.answer("What?"),
        ];
        for ask in asks {
            let mut out = Slow(Vec::new());
            let input = Box::new(Script(lines.clone(), Instant::now()));
            let report = Report::on(Box::new(Nowhere));
            let mut talk = Talk::new(&mut out, input, Vec::new(), &Stop::new(), report);
            assert_eq!(ask(&mut talk), Ok("2".into()));
        }
        let lines = vec![("n", Duration::from_millis(20)), ("", LATER)];
        let mut out = Slow(Vec::new());
        let input = Box::new(Script(lines, Instant::now()));
        let report = Report::on(Box::new(Nowhere));
        let mut talk = Talk::new(&mut out, input, Vec::new(), &Stop::new(), report);
        assert_eq!(talk.enter_or("n", "Red?", None), Ok(false));
        assert!(now.elapsed() >= Duration::from_millis(40));
    }

    #[test]
    fn a_question_that_cannot_be_shown_is_a_stop() {
        struct Shut;

        impl Write for Shut {
            fn write(&mut self, _bytes: &[u8]) -> io::Result<usize> {
                Err(io::ErrorKind::BrokenPipe.into())
            }

            fn flush(&mut self) -> io::Result<()> {
                Ok(())
            }
        }

        let (mut out, stop) = (Shut, Stop::new());
        let input = Box::new(Script(vec![("", LATER); 9], Instant::now()));
        let report = Report::on(Box::new(Nowhere));
        let mut talk = Talk::new(&mut out, input, Vec::new(), &stop, report);
        assert_eq!(talk.enter("Red?"), Err(End::Stopped));
        assert!(stop.is_stopped());
    }

    #[test]
    fn only_a_number_on_the_list_is_taken() {
        let lines = ["0", "4", "-1", "a", "", "3"].map(|text| (text, LATER));
        let (number, said) = with(&lines, |talk, _| talk.number("Which?", 3));
        assert_eq!(number, Ok(3));
        assert_eq!(said.matches(&text::range(3)).count(), 5);
    }
}
