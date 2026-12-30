// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use wire::{
    Answer, Call, Code, Count, Event, Fail, Level, Log, Message, NotWritten, Nothing, Order,
    Report, Side, Subject, Unit, Use, Within, limits,
};

fn log(text: String) -> Message {
    let level = Level::Info;
    Message::Event(Event {
        subject: Subject::Program,
        report: Report::Log(Log { level, text }),
    })
}

fn of() -> Use {
    Use {
        unit: Unit::new(3).unwrap(),
        r#gen: Count::new(2).unwrap(),
    }
}

#[test]
fn a_message_of_the_longest_length_is_written_and_a_longer_one_is_not() {
    let empty = log(String::new()).write().unwrap().len() - 1;
    let longest = "a".repeat(limits::LINE - empty);
    let line = log(longest.clone()).write().unwrap();
    assert_eq!(line.len(), limits::LINE + 1);
    assert!(wire::read(&line[..limits::LINE], Side::Rust).is_ok());
    let too_long = log(longest + "a").write();
    assert_eq!(too_long.err(), Some(NotWritten::TooLong));
}

#[test]
fn one_message_is_one_line() {
    let line = log("one\ntwo\r\nthree".into()).write().unwrap();
    assert_eq!(line.iter().filter(|b| **b == b'\n').count(), 1);
}

#[test]
fn a_message_about_the_wrong_thing_is_not_written() {
    let call = |of, order| {
        let (id, within) = (Count::new(1).unwrap(), Within::new(1000).unwrap());
        let call = Call {
            id,
            of,
            within,
            order,
        };
        Message::Call(call).write()
    };
    assert!(call(None, Order::Ping(Nothing {})).is_ok());
    assert!(call(Some(of()), Order::Use(Nothing {})).is_ok());
    for wrong in [
        call(Some(of()), Order::Ping(Nothing {})),
        call(None, Order::Use(Nothing {})),
    ] {
        assert_eq!(wrong.err(), Some(NotWritten::AboutSomethingElse));
    }
    let press = Message::Event(Event {
        subject: Subject::Unit(of().unit, Count::new(1).unwrap()),
        report: Report::Log(Log {
            level: Level::Info,
            text: String::new(),
        }),
    });
    assert_eq!(press.write().err(), Some(NotWritten::AboutSomethingElse));
}

#[test]
fn answers_are_written_with_their_number() {
    let id = Count::new(12);
    let done = Answer::to(id, &Nothing {});
    assert_eq!(
        Message::Answer(done).write().unwrap(),
        b"{\"id\":12,\"result\":{}}\n"
    );
    let fail = Fail::new(Code::Held, "razerappengine");
    let answer = Answer {
        id,
        result: Err(fail),
    };
    assert_eq!(
        Message::Answer(answer).write().unwrap(),
        b"{\"id\":12,\"error\":{\"code\":\"held\",\"detail\":\"razerappengine\"}}\n"
    );
}

#[test]
fn a_long_detail_is_cut_between_two_letters() {
    let fail = Fail::new(Code::Failed, &"é".repeat(1000));
    assert!(fail.detail.len() <= 300);
    assert!(fail.detail.starts_with("éé"));
}
