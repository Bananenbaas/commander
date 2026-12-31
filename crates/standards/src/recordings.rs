// SPDX-License-Identifier: GPL-2.0-or-later

use hid::Kind;

use crate::tree::{self, File};

mod logitech;
mod razer;

const BESIDE: [&str; 2] = ["recordings/LICENSE-PERIHUB.txt", "recordings/README.md"];
const SOURCE: &str = "from: PeriHub, crates/perihub-core/tests/fixtures/transcripts/";
const DESCRIPTOR: &str = "descriptor: ";
const ASK_OUTPUT: &str = "ask output: ";
const HEARD: &str = "heard output: ";
const HIDDEN: &str = "xx";
const LEFT_OUT: &str = "left out: ";

#[derive(Debug)]
pub struct Recording {
    pub path: String,
    pub descriptors: Vec<Vec<u8>>,
    pub exchanges: Vec<Exchange>,
}

#[derive(Debug)]
pub struct Exchange {
    pub line: usize,
    pub kind: Kind,
    pub asked: Vec<u8>,
    pub heard: Vec<Vec<u8>>,
    pub got: Vec<u8>,
    pub hidden: Vec<usize>,
    pub means: String,
}

pub fn of_the_maker(maker: &str) -> Vec<Recording> {
    let start = format!("recordings/{maker}-");
    let files = tree::files_in("recordings");
    let its = files.iter().filter(|file| file.path.starts_with(&start));
    its.map(|file| read(file).unwrap()).collect()
}

struct Lines<'a> {
    path: &'a str,
    left: Vec<(usize, &'a str)>,
}

impl<'a> Lines<'a> {
    fn of(file: &'a File) -> Self {
        let all = (1..).zip(file.text.lines());
        let mut left: Vec<_> = all.filter(|(_, line)| !line.is_empty()).collect();
        left.reverse();
        Self {
            path: &file.path,
            left,
        }
    }

    fn wrong(&self, line: usize, what: &str) -> String {
        format!("{}, line {line}: {what}", self.path)
    }

    fn next<T>(
        &mut self,
        start: &str,
        read: impl FnOnce(&'a str) -> Option<T>,
    ) -> Result<T, String> {
        let end = || format!("{} ends too soon: there is no `{start}`", self.path);
        let (number, line) = self.left.pop().ok_or_else(end)?;
        let value = line.strip_prefix(start).and_then(read);
        value.ok_or_else(|| self.wrong(number, &format!("expected `{start}`, found `{line}`")))
    }

    fn start_with(&self, start: &str) -> bool {
        let next = self.left.last();
        next.is_some_and(|(_, line)| line.starts_with(start))
    }

    fn exactly(&mut self, line: &str) -> Result<(), String> {
        self.next(line, |rest| rest.is_empty().then_some(()))
    }
}

fn read(file: &File) -> Result<Recording, String> {
    let mut lines = Lines::of(file);
    lines.exactly("# SPDX-License-Identifier: MIT")?;
    lines.exactly("license text: recordings/LICENSE-PERIHUB.txt")?;
    lines.next(SOURCE, |name| name.strip_suffix(".json"))?;
    lines.next("commit: ", commit)?;
    let issue = lines.next("issue: ", number)?;
    lines.exactly("changed: written in this form; notes and expected values left out")?;
    let usb = lines.next("usb: ", |usb| usb.split_once(':'))?;
    let model = lines.next("model: ", Some)?;
    let events: usize = lines.next("events: ", number)?;
    let left_out = if lines.start_with(LEFT_OUT) {
        lines.next(LEFT_OUT, |many| number(many).filter(|&many| many > 0))?
    } else {
        0
    };
    let maker = model.split(' ').next().unwrap_or(model).to_lowercase();
    let path = format!("recordings/{maker}-{}-{}-{issue}.txt", usb.0, usb.1);
    if file.path != path {
        return Err(format!("{} should be {path}", file.path));
    }
    let mut read = Recording {
        path,
        descriptors: Vec::new(),
        exchanges: Vec::new(),
    };
    while let Some(&(line, text)) = lines.left.last() {
        if text.starts_with(DESCRIPTOR) {
            read.descriptors.push(lines.next(DESCRIPTOR, bytes)?);
            continue;
        }
        let (kind, ask, answered) = if text.starts_with(ASK_OUTPUT) {
            (Kind::Output, ASK_OUTPUT, "got output: ")
        } else {
            (Kind::Feature, "ask feature: ", "got feature: ")
        };
        let asked = lines.next(ask, bytes)?;
        let mut heard = Vec::new();
        while kind == Kind::Output && lines.start_with(HEARD) {
            heard.push(lines.next(HEARD, bytes)?);
        }
        let (got, hidden) = lines.next(answered, answer)?;
        read.exchanges.push(Exchange {
            line: line + 2 + heard.len(),
            kind,
            asked,
            heard,
            got,
            hidden,
            means: lines.next("means: ", |means| Some(means.to_string()))?,
        });
    }
    let events_of = |one: &Exchange| 2 + one.heard.len();
    let asked: usize = read.exchanges.iter().map(events_of).sum();
    let there = read.descriptors.len() + asked + left_out;
    if there != events {
        let path = read.path;
        return Err(format!("{path} has {there} events, and it says {events}"));
    }
    Ok(read)
}

fn commit(text: &str) -> Option<()> {
    is_hex(text, 40).then_some(())
}

fn is_hex(text: &str, length: usize) -> bool {
    let good = |c| matches!(c, '0'..='9' | 'a'..='f');
    text.len() == length && text.chars().all(good)
}

fn number(text: &str) -> Option<usize> {
    text.parse().ok()
}

fn bytes(text: &str) -> Option<Vec<u8>> {
    parts(text)?.into_iter().collect()
}

fn answer(text: &str) -> Option<(Vec<u8>, Vec<usize>)> {
    let all = parts(text)?;
    let hidden = (0..).zip(&all).filter(|(_, byte)| byte.is_none());
    let hidden = hidden.map(|(at, _)| at).collect();
    let bytes = all.into_iter().map(Option::unwrap_or_default);
    Some((bytes.collect(), hidden))
}

fn parts(text: &str) -> Option<Vec<Option<u8>>> {
    let mut all = Vec::new();
    for part in text.split(' ') {
        let (byte, times) = part.split_once('*').unwrap_or((part, "1"));
        let byte = if byte == HIDDEN {
            None
        } else {
            let byte = Some(byte).filter(|byte| is_hex(byte, 2))?;
            Some(u8::from_str_radix(byte, 16).ok()?)
        };
        let times = times.parse::<u8>().ok().filter(|&times| times > 0)?;
        all.extend(std::iter::repeat_n(byte, times.into()));
    }
    Some(all)
}

const PATH: &str = "recordings/maker-1234-00ab-7.txt";
const GOOD: &str = "\
# SPDX-License-Identifier: MIT
license text: recordings/LICENSE-PERIHUB.txt
from: PeriHub, crates/perihub-core/tests/fixtures/transcripts/maker-one.json
commit: 0123456789abcdef0123456789abcdef01234567
issue: 7
changed: written in this form; notes and expected values left out
usb: 1234:00ab
model: Maker One
events: 3

descriptor: 05 01 c0

ask feature: 00 1f*3 81
got feature: 00*2 ff
means: firmware 1.2
";

fn read_as(path: &str, text: &str) -> Result<Recording, String> {
    read(&File {
        path: path.into(),
        text: text.into(),
    })
}

#[test]
fn every_recording_has_the_form() {
    let files = tree::files_in("recordings");
    let (beside, recordings): (Vec<_>, Vec<_>) = files
        .iter()
        .partition(|file| BESIDE.contains(&file.path.as_str()));
    assert_eq!(beside.len(), BESIDE.len());
    let wrong: Vec<String> = recordings
        .into_iter()
        .filter_map(|file| read(file).err())
        .collect();
    assert_eq!(wrong, Vec::<String>::new());
}

#[test]
fn a_recording_is_read() {
    let read = read_as(PATH, GOOD).unwrap();
    assert_eq!(read.path, PATH);
    assert_eq!(read.descriptors, [[0x05, 0x01, 0xc0]]);
    let [one] = &read.exchanges[..] else {
        panic!("{:?}", read.exchanges);
    };
    assert_eq!(one.line, 15);
    assert_eq!(one.asked, [0x00, 0x1f, 0x1f, 0x1f, 0x81]);
    assert_eq!(one.got, [0x00, 0x00, 0xff]);
    assert_eq!(one.means, "firmware 1.2");
}

fn with_output(events: usize) -> String {
    let start = GOOD.replace("events: 3", &format!("events: {events}"));
    start
        + "
ask output: 11 05 00*2
heard output: 11 01 00 07
heard output: 11 02*3
got output: 11 05 xx*2
means: ?
"
}

#[test]
fn an_answer_in_an_output_report_is_read_with_what_came_before_it() {
    let read = read_as(PATH, &with_output(7)).unwrap();
    let [feature, output] = &read.exchanges[..] else {
        panic!("{:?}", read.exchanges);
    };
    assert_eq!((feature.kind, output.kind), (Kind::Feature, Kind::Output));
    assert_eq!((output.line, output.means.as_str()), (21, "?"));
    assert_eq!(output.asked, [0x11, 0x05, 0x00, 0x00]);
    let heard = [[0x11, 0x01, 0x00, 0x07], [0x11, 0x02, 0x02, 0x02]];
    assert_eq!(output.heard, heard);
    assert_eq!(output.got, [0x11, 0x05, 0x00, 0x00]);
    assert_eq!(output.hidden, [2, 3]);
    assert!(feature.heard.is_empty() && feature.hidden.is_empty());
}

#[test]
fn a_question_and_its_answer_are_of_one_kind_and_only_an_answer_hides_bytes() {
    let good = with_output(7);
    for (was, now, what) in [
        ("events: 7", "events: 6", "has 7 events"),
        ("got output", "got feature", "line 20"),
        ("got feature", "got output", "line 14"),
        ("got feature", "heard output: 01\ngot feature", "line 14"),
        ("ask output: 11", "ask output: xx", "line 17"),
        ("heard output: 11", "heard output: xx", "line 18"),
        ("ask output", "ask input", "line 17"),
        ("xx*2", "xx*0", "line 20"),
    ] {
        assert!(good.contains(was), "{was}");
        let wrong = read_as(PATH, &good.replacen(was, now, 1)).unwrap_err();
        assert!(wrong.contains(what), "{now}: {wrong}");
    }
}

#[test]
fn what_is_left_out_is_counted() {
    let with = |events: &str| GOOD.replace("events: 3", events);
    let read = read_as(PATH, &with("events: 7\nleft out: 4")).unwrap();
    assert_eq!(read.exchanges[0].line, 16);
    for (events, what) in [
        ("events: 7\nleft out: 3", "has 6 events"),
        ("events: 3\nleft out: 0", "line 10"),
        ("events: 7\nleft out: some", "line 10"),
        ("left out: 4\nevents: 7", "line 9"),
    ] {
        let wrong = read_as(PATH, &with(events)).unwrap_err();
        assert!(wrong.contains(what), "{events}: {wrong}");
    }
}

#[test]
fn a_recording_without_its_license_or_source_is_refused() {
    for (was, now, what) in [
        ("Identifier: MIT", "Identifier: GPL-2.0-or-later", "line 1"),
        ("LICENSE-PERIHUB.txt", "LICENSE.txt", "line 2"),
        ("from: PeriHub, ", "from: ", "line 3"),
        ("maker-one.json", "maker-one.txt", "line 3"),
        ("01234567\n", "0123456\n", "line 4"),
        ("commit: 0", "commit: G", "line 4"),
        ("issue: 7", "issue: seven", "line 5"),
        ("issue: 7", "issue: ", "line 5"),
        ("notes and expected values left out", "", "line 6"),
        ("usb: 1234:00ab\n", "", "line 7"),
    ] {
        assert_refused(was, now, what);
    }
}

#[test]
fn a_recording_with_a_missing_or_an_unknown_line_is_refused() {
    for (was, now, what) in [
        ("events: 3", "events: 4", "has 3 events"),
        ("events: 3", "events: many", "line 9"),
        (
            "model: Maker One",
            "model: Maker One\nnote: a home",
            "line 9",
        ),
        (
            "\n\ndescriptor",
            "\n\nnote: a home\n\ndescriptor",
            "line 11",
        ),
        ("got feature: 00*2 ff\n", "", "line 14"),
        ("means: firmware 1.2\n", "", "ends too soon"),
        ("means: firmware 1.2", "means:", "line 15"),
        ("05 01 c0", "05 1 c0", "line 11"),
        ("05 01 c0", "05 01 C0", "line 11"),
        ("05 01 c0", "05 01 xx", "line 11"),
        ("05 01 c0", "05 +1 c0", "line 11"),
        ("05 01 c0", "05  01", "line 11"),
        ("1f*3", "1f*0", "line 13"),
        ("1f*3", "1f*300", "line 13"),
    ] {
        assert_refused(was, now, what);
    }
}

fn assert_refused(was: &str, now: &str, what: &str) {
    assert!(GOOD.contains(was), "{was}");
    let wrong = read_as(PATH, &GOOD.replacen(was, now, 1)).unwrap_err();
    assert!(
        wrong.contains(what) && wrong.contains(PATH),
        "{now}: {wrong}"
    );
}

#[test]
fn the_name_of_a_recording_is_that_of_its_device_and_issue() {
    for path in [
        "recordings/maker-1234-00ab-8.txt",
        "recordings/maker-1234-00ac-7.txt",
        "recordings/other-1234-00ab-7.txt",
        "recordings/notes.txt",
    ] {
        let wrong = read_as(path, GOOD).unwrap_err();
        assert!(wrong.contains("maker-1234-00ab-7.txt"), "{wrong}");
    }
}
