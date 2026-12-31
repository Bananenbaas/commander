// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use std::sync::Arc;
use std::sync::mpsc::{Receiver, Sender, channel};
use std::thread;
use std::time::{Duration, Instant};

use hid::border::{Course, Handed, Handle, Line, Running, Transfer, Waker, run};
use hid::{Failure, Kind, Pace, Packet, Reports, SendError, Stop};
use model::UsbId;
use sim::{Early, Fault, Pretend, Until};
use toy::DEVICE;

const SHORT: Duration = Duration::from_millis(60);
const LONG: Duration = Duration::from_secs(20);

fn deck() -> Pretend {
    let reports = Reports {
        input: 4,
        output: 3,
        feature: 2,
        ..Reports::default()
    };
    Pretend::new(DEVICE, 0, reports)
}

fn line(pretend: &Pretend, within: Duration, stop: &Stop) -> Line {
    let reports = pretend.reports();
    let pace = Pace {
        pause: Duration::ZERO,
        within,
    };
    Line::new(pretend.handle().unwrap(), reports, pace, stop)
}

fn output() -> Packet {
    Packet::new(Kind::Output, vec![2, 7, 7])
}

fn feature() -> Packet {
    Packet::new(Kind::Feature, vec![5, 1])
}

fn send(pretend: &Pretend, packet: Packet, course: Course) -> Receiver<Result<(), SendError>> {
    let mut line = line(pretend, SHORT, &Stop::new());
    let (tell, told) = channel();
    thread::spawn(move || tell.send(line.send(&packet, course)));
    told
}

fn still_waits<T>(told: &Receiver<T>) -> bool {
    told.recv_timeout(SHORT * 4).is_err()
}

#[test]
fn an_output_report_is_canceled_at_its_deadline() {
    let pretend = deck();
    pretend.fault_at(0, Fault::NoAnswer);
    let mut line = line(&pretend, SHORT, &Stop::new());
    let start = Instant::now();
    let sent = line.send(&output(), Course::MayStop);
    assert_eq!(sent, Err(SendError::NoAnswer));
    assert!(start.elapsed() >= SHORT, "{:?}", start.elapsed());
    assert_eq!(pretend.cancels(), 1);
    assert_eq!(line.send(&output(), Course::MayStop), Ok(()));
}

#[test]
fn a_stored_write_is_never_canceled_halfway() {
    let pretend = deck();
    pretend.fault_at(0, Fault::CancelNeverEnds);
    let told = send(&pretend, output(), Course::ToTheEnd);
    assert!(still_waits(&told));
    assert_eq!(pretend.cancels(), 0);
    pretend.let_go();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
}

#[test]
fn a_feature_report_is_never_canceled() {
    for course in [Course::MayStop, Course::ToTheEnd] {
        let pretend = deck();
        pretend.fault_at(0, Fault::CancelNeverEnds);
        let told = send(&pretend, feature(), course);
        assert!(still_waits(&told));
        assert_eq!(pretend.cancels(), 0);
        pretend.let_go();
        assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
    }
}

#[test]
fn a_cancel_that_never_ends_keeps_the_thread_and_the_handle() {
    let pretend = deck();
    pretend.fault_at(0, Fault::CancelNeverEnds);
    let told = send(&pretend, output(), Course::MayStop);
    assert!(still_waits(&told));
    assert_eq!((pretend.cancels(), pretend.open_handles()), (1, 1));
    pretend.let_go();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
}

#[test]
fn a_wait_that_keeps_failing_changes_no_rule_and_can_be_seen() {
    for (packet, course) in [
        (output(), Course::ToTheEnd),
        (feature(), Course::MayStop),
        (feature(), Course::ToTheEnd),
    ] {
        let pretend = deck();
        pretend.fault_at(0, Fault::CancelNeverEnds);
        pretend.cant_wait();
        let stop = Stop::new();
        let mut line = line(&pretend, SHORT, &stop);
        let (tell, told) = channel();
        thread::spawn(move || tell.send(line.send(&packet, course)));
        assert!(still_waits(&told));
        assert_eq!(stop.cant_wait(), Some(Failure::Code(6)));
        assert_eq!((pretend.cancels(), pretend.open_handles()), (0, 1));
        pretend.let_go();
        assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
        assert_eq!(stop.cant_wait(), None);
    }
}

#[test]
fn a_report_that_ends_after_somebody_gave_up_is_too_late() {
    for step in [0, 1] {
        let pretend = deck();
        pretend.fault_at(step, Fault::CancelNeverEnds);
        let stop = Stop::new();
        let mut line = line(&pretend, SHORT, &stop);
        let (tell, told) = channel();
        thread::spawn(move || {
            for _ in 0..2 {
                tell.send(line.ask(&feature(), Course::MayStop)).unwrap();
            }
            tell.send(line.send(&feature(), Course::MayStop).map(|()| Vec::new()))
        });
        assert!(still_waits(&told));
        stop.give_up();
        assert!(stop.gave_up() && !stop.is_stopped());
        assert!(still_waits(&told));
        pretend.let_go();
        for _ in 0..3 {
            assert_eq!(told.recv_timeout(LONG), Ok(Err(SendError::TooLate)));
        }
        assert_eq!(pretend.steps(), step + 1);
    }
}

type Halts = fn(&Stop);

const HALTS: [(Halts, SendError); 2] = [
    (Stop::stop, SendError::Stopped),
    (Stop::give_up, SendError::TooLate),
];

#[test]
fn a_transfer_looks_for_a_stop_right_before_it_starts() {
    for (halts, why) in HALTS {
        let pretend = deck();
        let stop = Stop::new();
        halts(&stop);
        let mut handle = pretend.handle().unwrap();
        let mut starts = |course| {
            let transfer = Transfer::FeatureOut(vec![5, 1]);
            let (now, mut handed) = (Instant::now(), Handed::default());
            let done = run(&mut *handle, transfer, now, course, &stop, &mut handed);
            assert_eq!(handed.at.is_some(), done.is_ok());
            done
        };
        assert_eq!(starts(Course::MayStop), Err(why));
        assert_eq!(pretend.steps(), 0);
        assert_eq!(starts(Course::ToTheEnd), Ok(vec![5, 1]));
    }
}

struct SlowToStart {
    handle: Box<dyn Handle>,
    starts: Sender<()>,
    waits: Receiver<()>,
}

impl Handle for SlowToStart {
    fn start(&mut self, transfer: Transfer) -> Result<Box<dyn Running + '_>, Failure> {
        self.starts.send(()).unwrap();
        let _went_on = self.waits.recv_timeout(LONG);
        self.handle.start(transfer)
    }

    fn describe(&self) -> Option<(UsbId, Reports)> {
        self.handle.describe()
    }

    fn waker(&self) -> Arc<Waker> {
        self.handle.waker()
    }

    fn close(self: Box<Self>) -> Result<(), Failure> {
        self.handle.close()
    }
}

fn halts_at_start(
    at: usize,
    halts: Halts,
    does: impl FnOnce(&mut Line) -> Vec<SendError>,
) -> (Vec<SendError>, Pretend) {
    let pretend = deck();
    let stop = Stop::new();
    let (starts, started) = channel();
    let (goes_on, waits) = channel();
    let handle = Box::new(SlowToStart {
        handle: pretend.handle().unwrap(),
        starts,
        waits,
    });
    let pace = Pace {
        pause: Duration::ZERO,
        within: LONG,
    };
    let mut line = Line::new(handle, pretend.reports(), pace, &stop);
    let halting = thread::spawn(move || {
        for (start, ()) in started.iter().take(at + 1).enumerate() {
            if start == at {
                halts(&stop);
            }
            goes_on.send(()).unwrap();
        }
    });
    let done = does(&mut line);
    halting.join().unwrap();
    (done, pretend)
}

#[test]
fn nobody_waits_for_a_transfer_that_starts_and_none_starts_after_it() {
    for (halts, why) in HALTS {
        let start = Instant::now();
        let (after, pretend) = halts_at_start(0, halts, |line| {
            let _on_its_way = line.send(&feature(), Course::MayStop);
            line.send(&feature(), Course::MayStop)
                .err()
                .into_iter()
                .collect()
        });
        assert_eq!((after, pretend.steps()), (vec![why], 1));
        assert!(start.elapsed() < LONG / 4, "{:?}", start.elapsed());
    }
}

#[test]
fn a_read_that_is_starting_at_a_stop_is_canceled() {
    let start = Instant::now();
    let (read, pretend) = halts_at_start(2, Stop::stop, |line| {
        line.ask(&output(), Course::MayStop)
            .err()
            .into_iter()
            .collect()
    });
    assert_eq!((read, pretend.steps()), (vec![SendError::Stopped], 3));
    assert!(start.elapsed() < LONG / 4, "{:?}", start.elapsed());
}

#[test]
fn a_stored_write_goes_on_after_somebody_gave_up() {
    let pretend = deck();
    let stop = Stop::new();
    stop.give_up();
    let mut line = line(&pretend, SHORT, &stop);
    assert_eq!(line.send(&feature(), Course::ToTheEnd), Ok(()));
}

#[test]
fn a_deadline_and_a_stop_count_when_every_wait_fails() {
    let pretend = deck();
    pretend.cant_wait();
    let stop = Stop::new();
    let mut late = line(&pretend, SHORT, &stop);
    let start = Instant::now();
    let answer = late.ask(&output(), Course::MayStop);
    assert_eq!(answer, Err(SendError::NoAnswer));
    assert!(start.elapsed() >= SHORT, "{:?}", start.elapsed());
    let mut long = line(&pretend, LONG, &stop);
    let (tell, told) = channel();
    thread::spawn(move || tell.send(long.ask(&output(), Course::MayStop)));
    assert!(still_waits(&told));
    stop.stop();
    assert_eq!(told.recv_timeout(LONG), Ok(Err(SendError::Stopped)));
}

#[test]
fn a_report_that_went_through_at_the_last_moment_counts_as_sent() {
    let pretend = deck();
    pretend.fault_at(0, Fault::DoneWhenCanceled);
    let sent = line(&pretend, SHORT, &Stop::new()).send(&output(), Course::MayStop);
    assert_eq!((sent, pretend.cancels()), (Ok(()), 1));
}

#[test]
fn a_report_that_went_out_in_part_is_not_sent() {
    let pretend = deck();
    pretend.fault_at(0, Fault::ShortAnswer);
    let sent = line(&pretend, SHORT, &Stop::new()).send(&output(), Course::MayStop);
    assert_eq!(sent, Err(SendError::CutShort));
}

#[test]
fn a_question_in_an_output_report_is_answered_by_an_input_report() {
    let pretend = deck();
    pretend.says(&[1, 0, 0, 0]);
    pretend.says(&[1, 1, 0, 0]);
    let mut line = line(&pretend, LONG, &Stop::new());
    let (tell, told) = channel();
    let device = pretend.clone();
    thread::spawn(move || tell.send(line.ask(&output(), Course::MayStop)));
    wait_for_a_packet(&device);
    device.says(&[9, 9, 9, 9]);
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(vec![9, 9, 9, 9])));
}

#[test]
fn a_device_that_said_too_much_before_the_question_is_not_asked() {
    for (old, answer, sent) in [
        (64, SendError::NoAnswer, 1),
        (65, SendError::TooManyInputs, 0),
    ] {
        let pretend = deck();
        (0..old).for_each(|_| pretend.says(&[1, 0, 0, 0]));
        let mut line = line(&pretend, SHORT, &Stop::new());
        assert_eq!(line.ask(&output(), Course::MayStop), Err(answer));
        assert_eq!(pretend.sent().len(), sent, "{old}");
    }
}

#[test]
fn a_wait_that_no_clock_can_hold_sends_nothing() {
    let long = Duration::MAX;
    for (pause, within) in [(Duration::ZERO, long), (long, SHORT), (long, long)] {
        let pretend = deck();
        let pace = Pace { pause, within };
        let (handle, reports) = (pretend.handle().unwrap(), pretend.reports());
        let mut line = Line::new(handle, reports, pace, &Stop::new());
        for course in [Course::MayStop, Course::ToTheEnd] {
            for packet in [output(), feature()] {
                let refused = SendError::WaitTooLong;
                assert_eq!(line.send(&packet, course), Err(refused.clone()));
                assert_eq!(line.ask(&packet, course), Err(refused));
            }
        }
        assert_eq!(pretend.steps(), 0);
    }
}

#[test]
fn a_question_that_nobody_answers_ends_at_the_deadline() {
    let pretend = deck();
    let mut line = line(&pretend, SHORT, &Stop::new());
    let start = Instant::now();
    let answer = line.ask(&output(), Course::MayStop);
    assert_eq!(answer, Err(SendError::NoAnswer));
    assert!(start.elapsed() >= SHORT);
    pretend.says(&[4, 3, 2, 1]);
    assert_eq!(pretend.open_handles(), 1);
}

#[test]
fn a_stop_ends_a_read_at_once() {
    let pretend = deck();
    let stop = Stop::new();
    let mut line = line(&pretend, LONG, &stop);
    let (tell, told) = channel();
    thread::spawn(move || tell.send(line.ask(&output(), Course::MayStop)));
    assert!(still_waits(&told));
    let start = Instant::now();
    stop.stop();
    assert_eq!(told.recv_timeout(LONG), Ok(Err(SendError::Stopped)));
    assert!(start.elapsed() < LONG / 4);
}

#[test]
fn unplugging_ends_a_read() {
    let pretend = deck();
    let mut line = line(&pretend, LONG, &Stop::new());
    let (tell, told) = channel();
    thread::spawn(move || tell.send(line.ask(&output(), Course::MayStop)));
    assert!(still_waits(&told));
    pretend.unplug();
    let gone = SendError::Failed(Failure::Gone);
    assert_eq!(told.recv_timeout(LONG), Ok(Err(gone)));
}

#[test]
fn a_packet_of_another_length_than_the_collection_takes_is_not_sent() {
    let pretend = deck();
    let mut line = line(&pretend, SHORT, &Stop::new());
    for packet in [
        Packet::new(Kind::Output, vec![2, 7]),
        Packet::new(Kind::Output, vec![2, 7, 7, 7]),
        Packet::new(Kind::Output, Vec::new()),
        Packet::new(Kind::Feature, vec![5, 1, 1]),
    ] {
        let other = Err(SendError::OtherLength);
        assert_eq!(line.send(&packet, Course::MayStop), other);
        let other = Err(SendError::OtherLength);
        assert_eq!(line.ask(&packet, Course::MayStop), other);
    }
    assert_eq!(pretend.steps(), 0);
}

#[test]
fn a_collection_without_reports_of_a_kind_takes_none() {
    let pretend = Pretend::new(DEVICE, 0, Reports::default());
    let mut line = line(&pretend, SHORT, &Stop::new());
    let empty = Packet::new(Kind::Output, Vec::new());
    let sent = line.send(&empty, Course::MayStop);
    assert_eq!(sent, Err(SendError::OtherLength));
    assert_eq!(pretend.steps(), 0);
}

#[test]
fn a_question_needs_a_way_back() {
    let reports = Reports {
        output: 3,
        ..Reports::default()
    };
    let pretend = Pretend::new(DEVICE, 0, reports);
    let answer = line(&pretend, SHORT, &Stop::new()).ask(&output(), Course::MayStop);
    assert_eq!(answer, Err(SendError::OtherLength));
    assert_eq!(pretend.steps(), 0);
}

#[test]
fn an_answer_is_read_again_without_sending_anything() {
    for course in [Course::MayStop, Course::ToTheEnd] {
        let pretend = deck();
        let early = Early::Says(|_| vec![5, 0]);
        pretend.late(Until::Reads(2), early);
        let mut line = line(&pretend, SHORT, &Stop::new());
        assert_eq!(line.ask(&feature(), course), Ok(vec![5, 0]));
        assert_eq!(line.hear_again(&feature(), course), Ok(vec![5, 0]));
        assert_eq!(line.hear_again(&feature(), course), Ok(vec![5, 1]));
        assert_eq!((pretend.sent(), pretend.steps()), (vec![feature()], 4));
    }
}

#[test]
fn the_next_input_report_is_read_without_a_pause() {
    let pretend = deck();
    pretend.says(&[1, 0, 0, 0]);
    let pace = Pace {
        pause: LONG,
        within: LONG,
    };
    let (handle, reports) = (pretend.handle().unwrap(), pretend.reports());
    let mut line = Line::new(handle, reports, pace, &Stop::new());
    let start = Instant::now();
    let heard = line.hear_again(&output(), Course::MayStop);
    assert_eq!(heard, Ok(vec![1, 0, 0, 0]));
    assert!(start.elapsed() < LONG / 2);
    assert_eq!(pretend.steps(), 1);
}

#[test]
fn a_stop_ends_the_pause_before_an_answer_is_read_again() {
    for (halts, why) in HALTS {
        let pretend = deck();
        let stop = Stop::new();
        let pace = Pace {
            pause: if why == SendError::Stopped {
                LONG
            } else {
                Duration::from_secs(1)
            },
            within: LONG,
        };
        let (handle, reports) = (pretend.handle().unwrap(), pretend.reports());
        let mut line = Line::new(handle, reports, pace, &stop);
        let (tell, told) = channel();
        thread::spawn(move || tell.send(line.hear_again(&feature(), Course::MayStop)));
        assert!(told.recv_timeout(SHORT / 2).is_err());
        let start = Instant::now();
        halts(&stop);
        assert_eq!(told.recv_timeout(LONG), Ok(Err(why)));
        assert!(start.elapsed() < LONG / 4, "{:?}", start.elapsed());
        assert_eq!(pretend.steps(), 0);
    }
}

fn wait_for_a_packet(pretend: &Pretend) {
    let start = Instant::now();
    while pretend.sent().is_empty() {
        assert!(start.elapsed() < LONG / 2, "nothing was sent");
        thread::yield_now();
    }
}
