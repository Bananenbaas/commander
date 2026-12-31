// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::expect_used, clippy::indexing_slicing)]

mod common;

use common::talk::{exchanges, writing};
use common::{BASILISK, Line, printed};
use family_razer::packet::questions;
use family_razer::{Heard, Light, Look, Question, QuestionList, Reading, Wrong, read, taken};
use hid::{Packet, Stop};
use sim::razer::{MOUSE, mouse};

const HEARD: &str = include_str!("../fixtures/heard.txt");

fn heard() -> Vec<(Packet, Vec<u8>)> {
    let sent = [printed(BASILISK, "read"), printed(BASILISK, "color")];
    let sent: Vec<Line> = sent.into_iter().flatten().collect();
    let lines: Vec<&str> = HEARD.lines().filter(|l| !l.starts_with('#')).collect();
    assert_eq!((lines.len(), sent.len()), (32, 32));
    let answer = |(line, sent): (&str, Line)| {
        let start = [sent.device, sent.what, sent.name, sent.color].join("|");
        let answer = line.strip_prefix(&start).expect("the same packet");
        (sent.packet, common::bytes(&answer[1..]))
    };
    lines.into_iter().zip(sent).map(answer).collect()
}

fn readings() -> Vec<(Question, Result<Reading, Wrong>)> {
    let brightness = |light, reading| (Question::Brightness(light), reading);
    vec![
        (Question::Firmware, Ok(Reading::Firmware("1.2".into()))),
        (Question::Mode, Ok(Reading::Mode(0, 0))),
        (
            Question::PollingRate,
            Ok(Reading::PollingRate {
                code: 1,
                hertz: Some(1000),
            }),
        ),
        (Question::Dpi, Ok(Reading::Dpi { x: 3200, y: 3200 })),
        (
            Question::DpiSteps,
            Ok(Reading::DpiSteps {
                active: 4,
                count: 5,
            }),
        ),
        brightness(Light::Strip, Err(Wrong::Failed)),
        brightness(Light::Wheel, Ok(Reading::Brightness(178))),
        brightness(Light::Logo, Ok(Reading::Brightness(178))),
    ]
}

#[test]
fn what_a_real_mouse_answered_is_read() {
    let asked = questions(QuestionList::BasiliskV3);
    for (((question, packet), (sent, answer)), known) in
        asked.into_iter().zip(heard()).zip(readings())
    {
        assert_eq!(packet, sent);
        assert_eq!((question, read(question, &sent, &answer)), known);
    }
}

#[test]
fn a_real_mouse_said_done_to_each_color_and_repeated_it() {
    for (sent, answer) in &heard()[8..] {
        assert_eq!(taken(sent, answer), Ok(()));
        let mut repeated = sent.bytes().to_vec();
        repeated[1] = 2;
        assert_eq!(answer, &repeated);
    }
}

#[test]
fn a_session_with_what_a_real_mouse_says_goes_well() {
    let mouse = mouse([9, 9]);
    let known = heard();
    mouse.answers(move |packet| {
        let mut all = known.iter();
        let found = all.find(|(sent, _)| sent.bytes() == packet);
        found.expect("a packet of the report").1.clone()
    });
    let (mut session, told) = writing(&mouse, MOUSE, &Stop::new());
    assert_eq!(session.information(), Ok(()));
    assert_eq!(session.answers(), readings());
    for part in ["logo", "wheel", "strip"] {
        for name in ["red", "green", "blue", "off"] {
            let look = Look::One {
                color: common::color(name),
                brightness: 100,
            };
            assert_eq!(session.show(&[(part, look)]), Ok(()), "{part} {name}");
        }
    }
    let sent: Vec<Packet> = heard().into_iter().map(|(sent, _)| sent).collect();
    assert_eq!(mouse.sent(), sent);
    let good = |heard: &Heard| matches!(heard, Heard::Answer(_));
    let answers = exchanges(&told);
    let good = answers
        .iter()
        .filter(|one| one.heard.as_ref().is_ok_and(good));
    assert_eq!(good.count(), 31);
}
