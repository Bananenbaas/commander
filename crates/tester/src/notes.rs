// SPDX-License-Identifier: GPL-2.0-or-later

use family_razer::packet::questions;
use family_razer::{Exchange, Heard, Question, QuestionList, Reading, Wrong, read, taken};
use hid::{Failure, Listed, Packet, SendError};

use crate::bytes::hex;
use crate::clock::Moment;
use crate::text;

pub(crate) fn question(list: QuestionList, packet: &Packet) -> Option<Question> {
    let mut asked = questions(list).into_iter();
    asked.find(|(_, known)| known == packet).map(|(q, _)| q)
}

pub(crate) fn exchange(list: QuestionList, told: &Exchange) -> Vec<String> {
    let [clock, ended] = [told.sent_at, told.ended_at].map(|time| Moment::at(time).clock());
    let packet = &told.packet;
    let question = question(list, packet);
    let mut lines = Vec::new();
    lines.extend(question.map(|question| format!("Read: {}", text::question_name(question))));
    let sent = if told.went_out { "sent" } else { text::TRIED };
    let sent = format!("{clock} {sent} feature report {}", hex(packet.bytes()));
    match &told.heard {
        Err(error) => lines.push(format!("{sent} (failed: {})", send_error(error))),
        Ok(Heard::Nothing) => lines.push(sent),
        Ok(Heard::Answer(answer)) => {
            lines.push(sent);
            lines.push(format!("{ended} read feature report {}", hex(answer)));
            lines.push(fact(question, packet, answer));
        }
        Ok(Heard::Wrong { why, start, length }) => {
            let start: Vec<String> = start.iter().map(|byte| format!("{byte:02x}")).collect();
            let rest = text::starts_with(*length, &start.join(" "));
            let why_not = text::wrong(*why);
            lines.push(sent);
            if is_said(*why) {
                lines.push(format!("{}{why_not}", text::DEVICE_SAYS));
                lines.push(format!("The answer {rest}"));
            } else {
                lines.push(format!("{}{why_not}. It {rest}", text::NOT_EXPECTED));
            }
        }
    }
    lines
}

fn is_said(wrong: Wrong) -> bool {
    match wrong {
        Wrong::Length | Wrong::Size | Wrong::Checksum | Wrong::AnotherQuestion => false,
        Wrong::Busy | Wrong::Failed | Wrong::TimedOut | Wrong::NotSupported | Wrong::Status(_) => {
            true
        }
    }
}

fn fact(question: Option<Question>, packet: &Packet, answer: &[u8]) -> String {
    let says = |word: String| format!("{}{word}", text::DEVICE_SAYS);
    match question.map(|question| (question, read(question, packet, answer))) {
        Some((question, Ok(reading))) => self::reading(question, &reading),
        Some((_, Err(wrong))) => says(text::wrong(wrong)),
        None => says(taken(packet, answer).map_or_else(text::wrong, |()| "done".into())),
    }
}

fn reading(question: Question, reading: &Reading) -> String {
    match reading {
        Reading::Firmware(firmware) => format!("Version {firmware}"),
        Reading::Mode(first, second) => format!("Device mode {first:02x} {second:02x}"),
        Reading::Layout(layout) => format!("Keyboard layout {layout:02x}"),
        Reading::PollingRate {
            hertz: Some(hertz), ..
        } => format!("Polling rate {hertz} Hz"),
        Reading::PollingRate { code, hertz: None } => format!("Polling rate code {code:02x}"),
        Reading::Dpi { x, y } => format!("DPI {x} by {y}"),
        Reading::DpiSteps { active, count } => format!("DPI steps: {count}, using step {active}"),
        Reading::Brightness(level) => {
            let light = match question {
                Question::Brightness(light) => format!(" of {}", text::led(light)),
                Question::Firmware
                | Question::Mode
                | Question::Layout
                | Question::PollingRate
                | Question::FinePollingRate
                | Question::Dpi
                | Question::DpiSteps => String::new(),
            };
            format!("Stored brightness{light}: {level} of 255")
        }
    }
}

pub(crate) fn send_error(error: &SendError) -> String {
    match error {
        SendError::Refused(why) => format!("not sent, {why:?}"),
        SendError::OtherLength => "not sent, another length".into(),
        SendError::WaitTooLong => "not sent, the wait is too long".into(),
        SendError::TooManyInputs => "not sent, the device keeps sending".into(),
        SendError::Stopped => "stopped".into(),
        SendError::TooLate => "too late".into(),
        SendError::InUse(why) => format!("not sent, {why:?}"),
        SendError::NoAnswer => "no answer".into(),
        SendError::CutShort => "only part of it was sent".into(),
        SendError::Failed(failure) => self::failure(*failure),
    }
}

pub(crate) fn failure(failure: Failure) -> String {
    match failure {
        Failure::Gone => "not connected".into(),
        Failure::Busy => "busy".into(),
        Failure::NotAllowed => "not allowed".into(),
        Failure::Refused => "refused".into(),
        Failure::NoAnswer => "no answer".into(),
        Failure::CutOff => "cut off".into(),
        Failure::NotSupported => "not supported".into(),
        Failure::Unreadable => "part of the device couldn't be read".into(),
        Failure::Code(code) => format!("Windows error {code}"),
    }
}

pub(crate) fn collection(one: &Listed) -> Vec<String> {
    let interface = one.interface.map(|number| format!("interface {number}"));
    let number = one.number.map(|number| format!("collection {number}"));
    let place: Vec<String> = interface.into_iter().chain(number).collect();
    let start = |end: &str| match place.join(", ") {
        nowhere if nowhere.is_empty() => nowhere,
        place => place + end,
    };
    let Some(reports) = &one.reports else {
        return vec![format!("  {}couldn't be read", start(": "))];
    };
    let place = start(", ");
    let (page, usage) = reports.usage;
    let mut lines = vec![format!(
        "  {place}usage page {page:04x} usage {usage:04x}, input {}, output {}, feature {} bytes",
        reports.input, reports.output, reports.feature
    )];
    let numbers = reports.feature_numbers.iter();
    lines.extend(numbers.map(|number| format!("    feature report {number:02x}")));
    lines
}

#[cfg(test)]
mod tests {
    use std::time::{Duration, UNIX_EPOCH};

    use hid::Reports;
    use sim::razer::answer;

    use super::*;

    const LIST: QuestionList = QuestionList::BasiliskV3;

    fn told(at: usize, heard: impl FnOnce(&[u8]) -> Result<Heard, SendError>) -> Vec<String> {
        let packet = questions(LIST).remove(at).1;
        let heard = heard(packet.bytes());
        let sent_at = UNIX_EPOCH + Duration::from_millis(1_798_628_703_007);
        let exchange = Exchange {
            packet,
            sent_at,
            ended_at: sent_at + Duration::from_millis(12),
            went_out: true,
            heard,
        };
        super::exchange(LIST, &exchange)
    }

    #[test]
    fn a_question_has_its_name_its_bytes_and_what_they_mean() {
        let lines = told(4, |sent| Ok(Heard::Answer(answer(sent, 2, &[1, 2, 5]))));
        assert_eq!(lines[0], "Read: DPI steps");
        let sent = "11:05:03.007 sent feature report 00 00 ff 00 00 00 26 04 86 01 ";
        assert!(lines[1].starts_with(sent));
        assert!(lines[1].ends_with(" a5 + 1 x 00"));
        let read = "11:05:03.019 read feature report 00 02 ff 00 00 00 26 04 86 01 02 05 ";
        assert!(lines[2].starts_with(read));
        assert_eq!(lines[3], "DPI steps: 5, using step 2");
        assert_eq!(lines.len(), 4);
    }

    #[test]
    fn a_no_of_the_device_is_told_with_the_start_of_its_answer() {
        let no = Heard::Wrong {
            why: Wrong::Failed,
            start: vec![0, 3, 0xff],
            length: 91,
        };
        let lines = told(0, |_| Ok(no));
        assert!(lines[1].ends_with(" + 1 x 00"));
        let said = [
            "The device says: failed",
            "The answer has 91 bytes and starts with 00 03 ff.",
        ];
        assert_eq!(lines[2..], said);
    }

    #[test]
    fn a_failure_is_told_in_words() {
        let lines = told(0, |_| Err(SendError::Failed(Failure::Gone)));
        assert!(lines[1].ends_with(" + 1 x 00 (failed: not connected)"));
        let short = Heard::Wrong {
            why: Wrong::Length,
            start: vec![0, 2],
            length: 45,
        };
        let lines = told(0, |_| Ok(short));
        let expected =
            "Not the expected answer: its length is wrong. It has 45 bytes and starts with 00 02.";
        assert_eq!(lines[2], expected);
        let lines = told(0, |_| Err(SendError::CutShort));
        assert!(lines[1].ends_with(" (failed: only part of it was sent)"));
    }

    #[test]
    fn a_collection_is_listed_as_in_the_device_test() {
        let keyboard = sim::razer::keyboard([1, 3]);
        let list = sim::Computer::with(&[keyboard]).list().unwrap();
        let mut one = list[0].clone();
        let line = "  interface 3, usage page 0001 usage 0000, input 0, output 0, feature 91 bytes";
        assert_eq!(collection(&one), [line]);
        one.number = Some(2);
        one.reports = Some(Reports {
            feature_numbers: vec![5, 16],
            ..Reports::default()
        });
        assert_eq!(
            collection(&one)[1..],
            ["    feature report 05", "    feature report 10"]
        );
        one.reports = None;
        assert_eq!(
            collection(&one),
            ["  interface 3, collection 2: couldn't be read"]
        );
        one.number = None;
        assert_eq!(collection(&one), ["  interface 3: couldn't be read"]);
    }
}
