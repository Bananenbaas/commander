// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(
    clippy::expect_used,
    clippy::indexing_slicing,
    clippy::wildcard_enum_match_arm
)]

mod common;

use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering};

use common::talk::{RED, Told, devices, exchanges, is_sent, open, writing};
use common::{BASILISK, BLACKWIDOW, packets, printed, toys};
use family_razer::{Look, May, NoChecks, NoSession, Question, Reading, Session, Trouble, Wrong};
use hid::{Failure, InUse, NotOpened, Packet, SendError, Stop};
use model::UsbId;
use sim::razer::{
    KEYBOARD, MOUSE, READ_ONLY_MOUSE, answer, answered, keyboard, mouse, read_only_mouse,
};
use sim::{Computer, Fault, Pretend};

const TRIES: usize = 5;

fn gone() -> Trouble {
    Trouble::Send(SendError::Failed(Failure::Gone))
}

#[test]
fn the_first_question_is_who_the_device_is() {
    for (pretend, usb, firmware) in [
        (mouse([1, 2]), MOUSE, "1.2"),
        (keyboard([1, 3]), KEYBOARD, "1.3"),
    ] {
        let mut session = open(&pretend, usb);
        assert_eq!(pretend.steps(), 0);
        assert_eq!(session.firmware(), Ok(firmware.to_string()));
        assert_eq!(pretend.sent().len(), 1);
        assert_eq!(pretend.sent()[0].bytes()[7..9], [0x00, 0x81]);
    }
}

#[test]
fn the_questions_are_those_of_the_go_code_and_each_is_asked_once() {
    for (pretend, usb, device) in [
        (mouse([1, 2]), MOUSE, BASILISK),
        (keyboard([1, 3]), KEYBOARD, BLACKWIDOW),
    ] {
        let mut session = open(&pretend, usb);
        for _ in 0..2 {
            assert_eq!(session.information(), Ok(()));
            assert!(session.firmware().is_ok());
        }
        assert_eq!(pretend.sent(), packets(&printed(device, "read")));
        assert_eq!(session.answers().len(), pretend.sent().len());
    }
}

#[test]
fn a_no_of_the_device_is_an_answer_and_the_next_question_follows() {
    let mouse = mouse([1, 2]);
    let mut session = open(&mouse, MOUSE);
    session.information().expect("answers");
    let brightness: Vec<_> = session
        .answers()
        .iter()
        .filter(|(question, _)| matches!(question, Question::Brightness(_)))
        .map(|(_, reading)| reading.clone())
        .collect();
    let full = Ok(Reading::Brightness(255));
    assert_eq!(brightness, [Err(Wrong::Failed), full.clone(), full]);
}

#[test]
fn a_device_without_a_model_is_not_opened() {
    let other = UsbId {
        product: 0x0001,
        ..MOUSE
    };
    let lease = devices(&mouse([1, 2])).lease(other).expect("free");
    let refused = Session::open(&toys(), &lease, &Stop::new(), Arc::new(|_| {})).err();
    assert_eq!(refused, Some(NoSession::Model(NoChecks::NoModel)));
}

#[test]
fn a_device_that_is_not_there_is_not_opened() {
    let lease = devices(&mouse([1, 2])).lease(KEYBOARD).expect("free");
    let refused = Session::open(&toys(), &lease, &Stop::new(), Arc::new(|_| {})).err();
    assert_eq!(refused, Some(NoSession::Device(NotOpened::NotConnected)));
}

#[test]
fn a_fault_at_any_step_of_the_questions_ends_them_for_good() {
    let silent = Trouble::Send(SendError::NoAnswer);
    for (fault, at, trouble) in [
        (Fault::Unplugged, 0, gone()),
        (Fault::Unplugged, 1, gone()),
        (Fault::NoAnswer, 0, silent.clone()),
        (Fault::NoAnswer, 1, silent),
        (Fault::ShortAnswer, 1, Trouble::Answer(Wrong::Length)),
        (Fault::ChangedAnswer, 1, Trouble::Answer(Wrong::Checksum)),
    ] {
        for (usb, questions) in [(MOUSE, 8), (KEYBOARD, 5)] {
            for question in 0..questions {
                let pretend = device(usb);
                pretend.fault_at(2 * question + at, fault);
                let mut session = open(&pretend, usb);
                let ended = Err(trouble.clone());
                assert_eq!(session.information(), ended, "{fault:?} {question}");
                assert_eq!(session.answers().len(), question);
                let steps = pretend.steps();
                pretend.plug_in();
                assert_eq!(session.information(), ended);
                assert_eq!(session.firmware(), Err(trouble.clone()));
                assert_eq!(pretend.steps(), steps, "asked again after {fault:?}");
            }
        }
    }
}

fn device(usb: UsbId) -> Pretend {
    if usb == MOUSE {
        mouse([1, 2])
    } else {
        keyboard([1, 3])
    }
}
#[test]
fn an_old_answer_ends_the_questions() {
    for question in 1..8 {
        let mouse = mouse([1, 2]);
        mouse.fault_at(2 * question + 1, Fault::OldAnswer);
        let mut session = open(&mouse, MOUSE);
        let wrong = Trouble::Answer(Wrong::AnotherQuestion);
        assert_eq!(session.information(), Err(wrong), "{question}");
        assert_eq!(mouse.sent().len(), question + 1);
    }
}

#[test]
fn a_busy_device_is_asked_again_a_few_times() {
    for (busy, fine) in [(1, true), (TRIES - 1, true), (TRIES, false)] {
        let keyboard = keyboard([1, 3]);
        let mut left = busy;
        keyboard.answers(move |question| {
            if left > 0 {
                left -= 1;
                return answer(question, 1, &[]);
            }
            answered(question, [1, 3])
        });
        let mut session = open(&keyboard, KEYBOARD);
        let expected = if fine {
            Ok("1.3".to_string())
        } else {
            Err(Trouble::Answer(Wrong::Busy))
        };
        assert_eq!(session.firmware(), expected, "{busy}");
        assert_eq!(keyboard.sent().len(), TRIES.min(busy + 1));
    }
}

#[test]
fn a_device_that_windows_calls_busy_is_asked_again_too() {
    for (busy, fine) in [(1, true), (TRIES, false)] {
        let keyboard = keyboard([1, 3]);
        (0..busy).for_each(|step| keyboard.fault_at(step, Fault::Busy));
        let mut session = open(&keyboard, KEYBOARD);
        assert_eq!(session.firmware().is_ok(), fine, "{busy}");
        assert_eq!(keyboard.steps(), if fine { busy + 2 } else { TRIES });
    }
}

#[test]
fn a_device_that_does_not_say_who_it_is_is_asked_nothing_more() {
    let keyboard = keyboard([1, 3]);
    keyboard.answers(|question| answer(question, 5, &[]));
    let mut session = open(&keyboard, KEYBOARD);
    let no = Err(Trouble::Answer(Wrong::NotSupported));
    assert_eq!(session.information(), no);
    assert_eq!(keyboard.sent().len(), 1);
    assert!(matches!(session.unlock(), May::Read(_)));
}

#[test]
fn only_a_firmware_that_was_answered_here_unlocks_the_colors() {
    let unlocked = |firmware, asked: bool| {
        let keyboard = keyboard(firmware);
        let mut session = open(&keyboard, KEYBOARD);
        if asked {
            session.firmware().expect("a firmware");
        }
        matches!(session.unlock(), May::Write(_))
    };
    assert!(unlocked([1, 3], true));
    assert!(!unlocked([1, 3], false));
    assert!(!unlocked([1, 5], true));
}

#[test]
fn a_mouse_gets_no_color_when_its_model_only_reads() {
    let mouse = read_only_mouse();
    let mut session = open(&mouse, READ_ONLY_MOUSE);
    session.information().expect("answers");
    let May::Read(mut session) = session.unlock() else {
        panic!("unlocked");
    };
    session.information().expect("answers");
    assert_eq!(mouse.sent(), packets(&printed(BASILISK, "read")));
}

#[test]
fn a_color_and_off_are_the_packets_of_the_go_code() {
    let keyboard = keyboard([1, 3]);
    let (mut session, _) = writing(&keyboard, KEYBOARD, &Stop::new());
    let one = |name| Look::One {
        color: common::color(name),
        brightness: 100,
    };
    for look in [one("red"), one("green"), one("blue"), Look::Off] {
        assert_eq!(session.show(&[("keys", look)]), Ok(()));
    }
    let colors = packets(&printed(BLACKWIDOW, "color"));
    assert_eq!(keyboard.sent()[1..], colors);
    assert_eq!(keyboard.steps(), 2 + colors.len());
}

#[test]
fn a_mouse_is_heard_after_each_packet_of_a_color() {
    let mouse = mouse([1, 2]);
    let (mut session, _) = writing(&mouse, MOUSE, &Stop::new());
    for part in ["logo", "wheel", "strip"] {
        for name in ["red", "green", "blue", "off"] {
            let look = Look::One {
                color: common::color(name),
                brightness: 100,
            };
            assert_eq!(session.show(&[(part, look)]), Ok(()));
        }
    }
    let colors = packets(&printed(BASILISK, "color"));
    assert_eq!(mouse.sent()[1..], colors);
    assert_eq!(mouse.steps(), 2 + 2 * colors.len());
}

#[test]
fn a_part_that_is_not_named_goes_dark() {
    let keyboard = keyboard([1, 3]);
    let (mut session, _) = writing(&keyboard, KEYBOARD, &Stop::new());
    session.show(&[]).expect("dark");
    let off = printed(BLACKWIDOW, "color").split_off(27);
    assert_eq!(keyboard.sent()[1..], packets(&off));
}

#[test]
fn a_part_that_the_model_does_not_have_is_refused_before_anything_goes_out() {
    let keyboard = keyboard([1, 3]);
    let (mut session, _) = writing(&keyboard, KEYBOARD, &Stop::new());
    let refused = session.show(&[("keys", RED), ("strip", RED)]);
    assert_eq!(refused, Err(Trouble::NoPart("strip".into())));
    assert_eq!(keyboard.sent().len(), 1);
    assert_eq!(session.show(&[("keys", RED)]), Ok(()));
}

#[test]
fn a_fault_at_any_packet_of_a_color_ends_the_session() {
    for (fault, trouble) in [
        (Fault::Unplugged, gone()),
        (Fault::Busy, Trouble::Send(SendError::Failed(Failure::Busy))),
        (Fault::NoAnswer, Trouble::Send(SendError::NoAnswer)),
    ] {
        for packet in 0..9 {
            let keyboard = keyboard([1, 3]);
            keyboard.fault_at(2 + packet, fault);
            let (mut session, _) = writing(&keyboard, KEYBOARD, &Stop::new());
            let shown = session.show(&[("keys", RED)]);
            assert_eq!(shown, Err(trouble.clone()), "{fault:?} {packet}");
            let steps = keyboard.steps();
            keyboard.plug_in();
            assert_eq!(session.show(&[("keys", RED)]), Err(trouble.clone()));
            assert_eq!(session.information(), Err(trouble.clone()));
            assert_eq!(keyboard.steps(), steps);
        }
    }
}

#[test]
fn a_fault_at_any_packet_or_answer_of_a_mouse_ends_its_colors() {
    let busy = Trouble::Send(SendError::Failed(Failure::Busy));
    let silent = Trouble::Send(SendError::NoAnswer);
    for (fault, at, trouble) in [
        (Fault::Unplugged, 0, gone()),
        (Fault::Unplugged, 1, gone()),
        (Fault::Busy, 0, busy.clone()),
        (Fault::Busy, 1, busy),
        (Fault::NoAnswer, 0, silent.clone()),
        (Fault::NoAnswer, 1, silent),
        (Fault::ShortAnswer, 1, Trouble::Answer(Wrong::Length)),
        (Fault::ChangedAnswer, 1, Trouble::Answer(Wrong::Checksum)),
        (Fault::OldAnswer, 1, Trouble::Answer(Wrong::AnotherQuestion)),
    ] {
        for packet in 0..4 {
            let mouse = mouse([1, 2]);
            mouse.fault_at(2 + 2 * packet + at, fault);
            let (mut session, _) = writing(&mouse, MOUSE, &Stop::new());
            let shown = [(); 2].map(|()| session.show(&[("wheel", RED)]));
            let ended = Err(trouble.clone());
            let first = if packet < 2 { ended.clone() } else { Ok(()) };
            assert_eq!(shown, [first, ended.clone()], "{fault:?} {packet} {at}");
            let steps = mouse.steps();
            assert_eq!(steps, 2 + 2 * packet + at + 1, "{fault:?} {packet} {at}");
            mouse.plug_in();
            assert_eq!(session.show(&[]), ended);
            assert_eq!(session.information(), ended);
            assert_eq!(mouse.steps(), steps);
        }
    }
}

fn frames(sent: &[Packet]) -> (usize, usize) {
    let colors = sent.iter().map(Packet::bytes).filter(|b| b[7] == 0x0f);
    let colors: Vec<&[u8]> = colors.filter(|b| b[8] < 0x80).collect();
    let steps = |frame: &[&[u8]]| -> Vec<(u8, u8)> {
        let step = |b: &&[u8]| {
            (
                b[8],
                if b[8] == 0x03 {
                    b[11]
                } else {
                    b[11..].len() as u8
                },
            )
        };
        frame.iter().map(step).collect()
    };
    let whole: Vec<(u8, u8)> = (0..8).map(|row| (3, row)).chain([(2, 80)]).collect();
    let (all, rest) = colors.as_chunks::<9>();
    for frame in all {
        assert_eq!(steps(frame), whole);
    }
    assert_eq!(steps(rest), whole[..rest.len()]);
    (all.len(), rest.len())
}

#[test]
fn only_whole_frames_go_out_whatever_goes_wrong() {
    for fault in [Fault::Unplugged, Fault::Busy, Fault::NoAnswer] {
        for packet in 0..18 {
            let keyboard = keyboard([1, 3]);
            keyboard.fault_at(2 + packet, fault);
            let (mut session, _) = writing(&keyboard, KEYBOARD, &Stop::new());
            for _ in 0..3 {
                let _shown = session.show(&[("keys", RED)]);
                let _shown = session.show(&[]);
                let _refused = session.show(&[("no part", RED)]);
                keyboard.plug_in();
                let _read = session.information();
            }
            let sent = packet + usize::from(fault == Fault::NoAnswer);
            let expected = (sent / 9, sent % 9);
            assert_eq!(frames(&keyboard.sent()), expected, "{fault:?} {packet}");
        }
    }
}

#[test]
fn a_stop_never_leaves_a_frame_that_goes_on_later() {
    for packet in 0..18 {
        let keyboard = keyboard([1, 3]);
        let stop = Stop::new();
        let (stops, count) = (stop.clone(), AtomicUsize::new(0));
        let tell = Arc::new(move |news| {
            if is_sent(&news) && count.fetch_add(1, Ordering::SeqCst) == packet + 1 {
                stops.stop();
            }
        });
        let lease = devices(&keyboard).lease(KEYBOARD).expect("free");
        let mut session = Session::open(&toys(), &lease, &stop, tell).expect("open");
        session.firmware().expect("a firmware");
        let May::Write(mut session) = session.unlock() else {
            panic!("still read only");
        };
        for _ in 0..4 {
            let _shown = session.show(&[("keys", RED)]);
        }
        let sent = packet + 1;
        assert_eq!(frames(&keyboard.sent()), (sent / 9, sent % 9));
    }
}

#[test]
fn a_wrong_answer_ends_the_colors_too() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(3, Fault::ChangedAnswer);
    let (mut session, _) = writing(&keyboard, KEYBOARD, &Stop::new());
    let wrong = Err(Trouble::Answer(Wrong::Checksum));
    assert_eq!(session.information(), wrong);
    assert_eq!(session.show(&[("keys", RED)]), wrong);
    assert_eq!(keyboard.sent().len(), 2);
}

#[test]
fn nothing_goes_out_after_a_stop() {
    let keyboard = keyboard([1, 3]);
    let stop = Stop::new();
    let (mut session, _) = writing(&keyboard, KEYBOARD, &stop);
    stop.stop();
    let stopped = Err(Trouble::Send(SendError::Stopped));
    assert_eq!(session.information(), stopped);
    assert_eq!(session.show(&[("keys", RED)]), stopped);
    assert_eq!(keyboard.steps(), 2);
}

#[test]
fn a_stop_halfway_a_color_leaves_the_rest_unsent() {
    let keyboard = keyboard([1, 3]);
    let stop = Stop::new();
    let (stops, count) = (stop.clone(), AtomicUsize::new(0));
    let tell = Arc::new(move |news| {
        if is_sent(&news) && count.fetch_add(1, Ordering::SeqCst) == 4 {
            stops.stop();
        }
    });
    let lease = devices(&keyboard).lease(KEYBOARD).expect("free");
    let mut session = Session::open(&toys(), &lease, &stop, tell).expect("open");
    session.firmware().expect("a firmware");
    let May::Write(mut session) = session.unlock() else {
        panic!("still read only");
    };
    let stopped = Err(Trouble::Send(SendError::Stopped));
    assert_eq!(session.show(&[("keys", RED)]), stopped);
    assert_eq!(keyboard.sent().len(), 1 + 4);
}
#[test]
fn a_program_of_razer_that_starts_halfway_stops_the_next_step_only() {
    let keyboard = keyboard([1, 3]);
    let computer = Computer::new(std::slice::from_ref(&keyboard));
    let told = Told::default();
    let into = told.clone();
    let tell = Arc::new(move |news| into.lock().expect("a list").push(news));
    let lease = computer.devices().lease(KEYBOARD).expect("free");
    let mut session = Session::open(&toys(), &lease, &Stop::new(), tell).expect("open");
    session.firmware().expect("a firmware");
    let May::Write(mut session) = session.unlock() else {
        panic!("still read only");
    };
    computer.starts("RazerAppEngine.exe");
    let in_use = InUse::Programs(vec!["Razer Synapse"]);
    let in_use = Err(Trouble::Send(SendError::InUse(in_use)));
    assert_eq!(session.information(), in_use);
    assert_eq!(session.show(&[("keys", RED)]), in_use);
    assert_eq!(keyboard.steps(), 2);
    assert_eq!(told.lock().expect("a list").len(), 1);
    computer.ends("RazerAppEngine.exe");
    assert_eq!(session.information(), Ok(()));
    assert_eq!(session.show(&[("keys", RED)]), Ok(()));
}

#[test]
fn a_program_of_razer_that_starts_halfway_a_frame_ends_the_session() {
    for packet in 1..9 {
        let keyboard = keyboard([1, 3]);
        let computer = Computer::new(std::slice::from_ref(&keyboard));
        let (starts, count) = (computer.clone(), AtomicUsize::new(0));
        let tell = Arc::new(move |news| {
            if is_sent(&news) && count.fetch_add(1, Ordering::SeqCst) == packet {
                starts.starts("RazerAppEngine.exe");
            }
        });
        let lease = computer.devices().lease(KEYBOARD).expect("free");
        let mut session = Session::open(&toys(), &lease, &Stop::new(), tell).expect("open");
        session.firmware().expect("a firmware");
        let May::Write(mut session) = session.unlock() else {
            panic!("still read only");
        };
        let in_use = InUse::Programs(vec!["Razer Synapse"]);
        let in_use = Err(Trouble::Send(SendError::InUse(in_use)));
        assert_eq!(session.show(&[("keys", RED)]), in_use);
        computer.ends("RazerAppEngine.exe");
        assert_eq!(session.show(&[("keys", RED)]), in_use);
        assert_eq!(session.information(), in_use);
        assert_eq!(frames(&keyboard.sent()), (0, packet));
    }
}

#[test]
fn a_session_that_goes_lets_the_device_go() {
    let keyboard = keyboard([1, 3]);
    let devices = devices(&keyboard);
    let lease = devices.lease(KEYBOARD).expect("free");
    let session = Session::open(&toys(), &lease, &Stop::new(), Arc::new(|_| {})).expect("open");
    drop(lease);
    assert!(devices.lease(KEYBOARD).is_err());
    drop(session);
    assert_eq!(keyboard.open_handles(), 0);
    assert!(devices.lease(KEYBOARD).is_ok());
}

#[test]
fn a_firmware_of_the_wrong_size_unlocks_nothing() {
    for size in [0, 1, 3] {
        let keyboard = keyboard([1, 3]);
        keyboard.answers(move |question| {
            let mut other = question.to_vec();
            other[6] = size;
            answer(&other, 2, &[1, 3])
        });
        let mut session = open(&keyboard, KEYBOARD);
        let wrong = Err(Trouble::Answer(Wrong::Size));
        assert_eq!(session.information(), wrong, "{size}");
        assert!(matches!(session.unlock(), May::Read(_)));
        assert_eq!(keyboard.sent().len(), 1);
    }
}

#[test]
fn a_polling_rate_of_another_size_is_only_shown_and_decides_nothing() {
    for (size, good) in [(0, false), (1, true), (2, true), (3, false)] {
        for (firmware, writes) in [([1, 3], true), ([1, 5], false)] {
            let keyboard = keyboard(firmware);
            keyboard.answers(move |question| {
                if question[7..9] != [0x00, 0xc0] {
                    return answered(question, firmware);
                }
                let mut other = question.to_vec();
                other[6] = size;
                answer(&other, 2, &[])
            });
            let mut session = open(&keyboard, KEYBOARD);
            let ended = if good {
                Ok(())
            } else {
                Err(Trouble::Answer(Wrong::Size))
            };
            assert_eq!(session.information(), ended, "{size}");
            let nothing_known = Reading::PollingRate {
                code: 0,
                hertz: None,
            };
            let rate = (Question::FinePollingRate, Ok(nothing_known));
            assert_eq!(session.answers().contains(&rate), good, "{size}");
            assert_eq!(matches!(session.unlock(), May::Write(_)), writes);
        }
    }
}

#[test]
fn a_device_that_says_it_timed_out_is_asked_nothing_more() {
    for (status, why) in [(4, Wrong::TimedOut), (3, Wrong::Failed)] {
        for at in 0..4 {
            let keyboard = keyboard([1, 3]);
            let mut asked = 0;
            keyboard.answers(move |question| {
                asked += 1;
                if asked == at + 1 {
                    return answer(question, status, &[]);
                }
                answered(question, [1, 3])
            });
            let mut session = open(&keyboard, KEYBOARD);
            let ended = Err(Trouble::Answer(why));
            assert_eq!(session.information(), ended, "{why:?} {at}");
            assert_eq!(session.information(), ended);
            assert_eq!(keyboard.sent().len(), at + 1);
        }
    }
}

#[test]
fn an_answer_after_somebody_gave_up_ends_the_session() {
    let keyboard = keyboard([1, 3]);
    keyboard.fault_at(3, Fault::CancelNeverEnds);
    let stop = Stop::new();
    let (mut session, told) = writing(&keyboard, KEYBOARD, &stop);
    let device = keyboard.clone();
    let waits = std::thread::spawn(move || {
        let late = Err(Trouble::Send(SendError::TooLate));
        assert_eq!(session.information(), late);
        assert_eq!(session.show(&[("keys", RED)]), late);
    });
    while device.steps() < 4 {
        std::thread::yield_now();
    }
    stop.give_up();
    device.let_go();
    waits.join().expect("no more packets");
    assert_eq!(keyboard.sent().len(), 2);
    let told = exchanges(&told);
    assert_eq!(told[1].heard, Err(SendError::TooLate));
}

#[test]
fn a_look_sends_nothing_and_says_who_took_the_device() {
    let keyboard = keyboard([1, 3]);
    let computer = Computer::new(std::slice::from_ref(&keyboard));
    let lease = computer.devices().lease(KEYBOARD).expect("free");
    let session = Session::open(&toys(), &lease, &Stop::new(), Arc::new(|_| {}));
    let mut session = session.expect("open");
    assert_eq!(session.look(), Ok(()));
    computer.starts("RazerAppEngine.exe");
    let synapse = InUse::Programs(vec!["Razer Synapse"]);
    assert_eq!(
        session.look(),
        Err(Trouble::Send(SendError::InUse(synapse)))
    );
    computer.ends("RazerAppEngine.exe");
    assert_eq!(session.look(), Ok(()));
    keyboard.unplug();
    keyboard.plug_in();
    assert_eq!(session.look(), Err(gone()));
    assert_eq!(session.firmware(), Err(gone()));
    assert_eq!(keyboard.steps(), 0);
}
