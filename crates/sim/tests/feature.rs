// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use std::sync::mpsc::channel;
use std::thread;
use std::time::{Duration, Instant};

use hid::border::{Course, Handed, Handle, Line, Transfer, run};
use hid::{Failure, Kind, Pace, Packet, Reports, SendError, Stop};
use model::UsbId;
use sim::razer::{busy, nothing_yet};
use sim::{Computer, Early, Fault, Pretend, Until};

const LONG: Duration = Duration::from_secs(5);
const SHORT: Duration = Duration::from_millis(40);
const HOUR: Duration = Duration::from_secs(3600);

fn device() -> Pretend {
    let usb = UsbId {
        vendor: 0x1234,
        product: 1,
    };
    let reports = Reports {
        feature: 6,
        ..Reports::default()
    };
    Pretend::new(usb, 0, reports)
}

fn within<T: Send + 'static>(work: impl FnOnce() -> T + Send + 'static) -> T {
    let (tell, told) = channel();
    thread::spawn(move || tell.send(work()));
    told.recv_timeout(LONG).unwrap()
}

fn does(handle: &mut dyn Handle, transfer: Transfer) -> Result<Vec<u8>, SendError> {
    let until = Instant::now() + LONG;
    let (stop, handed) = (Stop::new(), &mut Handed::default());
    run(handle, transfer, until, Course::MayStop, &stop, handed)
}

fn asked(device: &Pretend, number: u8, length: usize) -> Result<Vec<u8>, SendError> {
    let mut handle = device.handle().unwrap();
    let sent = does(&mut *handle, Transfer::FeatureOut(vec![number; 6]));
    assert_eq!(sent, Ok(vec![number; 6]));
    does(&mut *handle, Transfer::FeatureIn { number, length })
}

#[test]
fn an_answer_may_stop_the_line_that_asked() {
    let device = device();
    let stop = Stop::new();
    let stops = stop.clone();
    device.answers(move |question| {
        stops.stop();
        question.to_vec()
    });
    let pace = Pace {
        pause: Duration::ZERO,
        within: LONG,
    };
    let mut line = Line::new(device.handle().unwrap(), device.reports(), pace, &stop);
    let question = Packet::new(Kind::Feature, vec![0; 6]);
    let answer = within(move || line.ask(&question, Course::MayStop));
    assert_eq!(answer, Err(SendError::Stopped));
}

#[test]
fn an_answer_may_look_at_the_device_and_change_the_next_one() {
    let device = device();
    let same = device.clone();
    device.answers(move |question| {
        assert_eq!(same.sent().len(), 1);
        same.answers(|_| vec![0, 2]);
        question.to_vec()
    });
    let same = device.clone();
    assert_eq!(within(move || asked(&same, 0, 6)), Ok(vec![0; 6]));
    assert_eq!(within(move || asked(&device, 0, 6)), Ok(vec![0, 2]));
}

#[test]
fn a_second_request_during_an_answer_finds_the_device_busy() {
    let device = device();
    let same = device.clone();
    let (tell, told) = channel();
    device.answers(move |question| {
        for transfer in [
            Transfer::FeatureOut(vec![0, 9, 0, 0, 0, 0]),
            Transfer::FeatureIn {
                number: 0,
                length: 6,
            },
        ] {
            tell.send(does(&mut *same.handle().unwrap(), transfer))
                .unwrap();
        }
        question.to_vec()
    });
    let same = device.clone();
    assert_eq!(within(move || asked(&same, 0, 6)), Ok(vec![0; 6]));
    let busy = Err(SendError::Failed(Failure::Busy));
    assert_eq!(told.try_iter().collect::<Vec<_>>(), [busy.clone(), busy]);
    assert_eq!((device.sent().len(), device.steps()), (1, 2));
}

#[test]
fn a_report_of_another_number_is_no_answer() {
    let device = device();
    device.answers(|_| vec![7, 1, 1, 1, 1, 1]);
    assert_eq!(asked(&device, 7, 6), Ok(vec![7, 1, 1, 1, 1, 1]));
    let refused = SendError::Failed(Failure::Refused);
    for other in [0, 5] {
        assert_eq!(asked(&device, other, 6), Err(refused.clone()));
    }
}

#[test]
fn an_answer_is_never_longer_than_the_room_for_it() {
    let device = device();
    device.answers(|_| vec![5, 1, 2, 3, 4, 5, 6, 7]);
    assert_eq!(asked(&device, 5, 6), Ok(vec![5, 1, 2, 3, 4, 5]));
    assert_eq!(asked(&device, 5, 2), Ok(vec![5, 1]));
}

#[test]
fn a_shorter_answer_has_the_length_that_came() {
    let device = device();
    device.fault_at(1, Fault::ShortAnswer);
    device.answers(|_| vec![5, 1, 2, 3, 4, 5]);
    assert_eq!(asked(&device, 5, 6), Ok(vec![5, 1, 2]));
    device.answers(|_| Vec::new());
    assert_eq!(asked(&device, 5, 6), Ok(Vec::new()));
    assert_eq!(asked(&device, 0, 6), Ok(vec![0]));
}

fn asks(device: &Pretend, packet: u8) {
    let mut handle = device.handle().unwrap();
    let sent = does(&mut *handle, Transfer::FeatureOut(vec![0, packet]));
    assert_eq!(sent, Ok(vec![0, packet]));
}

fn reads<const N: usize>(device: &Pretend) -> [Vec<u8>; N] {
    let mut handle = device.handle().unwrap();
    let read = Transfer::FeatureIn {
        number: 0,
        length: 6,
    };
    [(); N].map(|()| does(&mut *handle, read.clone()).unwrap())
}

fn wait(time: Duration) {
    let (_tell, told) = channel::<()>();
    assert!(told.recv_timeout(time).is_err());
}

#[test]
fn a_device_can_be_late_with_one_answer() {
    for (early, first) in [
        (Early::AnswerBefore, vec![0, 1]),
        (
            Early::Says(|question| [question, &[7]].concat()),
            vec![0, 2, 7],
        ),
    ] {
        let device = device();
        device.late_at(1, Until::Reads(2), early);
        asks(&device, 1);
        assert_eq!(reads(&device), [[0, 1], [0, 1]]);
        asks(&device, 2);
        let ready = vec![0, 2];
        assert_eq!(reads(&device), [first.clone(), first, ready.clone(), ready]);
        asks(&device, 3);
        assert_eq!(reads(&device), [[0, 3]]);
        assert_eq!((device.sent().len(), device.steps()), (3, 10));
    }
}

#[test]
fn a_device_can_be_late_with_every_answer() {
    let device = device();
    let early = Early::Says(|_| vec![0, 9]);
    for packet in [1, 2] {
        device.late(Until::Passed(HOUR), early);
        asks(&device, packet);
        assert_eq!(reads(&device), [[0, 9], [0, 9]]);
        device.late(Until::Passed(SHORT), early);
        wait(SHORT);
        assert_eq!(reads(&device), [[0, packet], [0, packet]]);
    }
    device.late(Until::Never, Early::AnswerBefore);
    asks(&device, 3);
    assert_eq!(reads(&device), [[0, 2], [0, 2], [0, 2]]);
}

#[test]
fn each_transfer_of_a_slow_device_takes_its_time() {
    let device = device();
    device.transfers_take(SHORT);
    let start = Instant::now();
    asks(&device, 1);
    assert!(start.elapsed() >= SHORT);
    assert_eq!(reads(&device), [[0, 1]]);
    assert!(start.elapsed() >= 2 * SHORT);
    device.transfers_take(Duration::ZERO);
    asks(&device, 2);
    assert_eq!(reads(&device), [[0, 2]]);
}

#[test]
fn two_looks_at_the_programs_take_twice_the_time_of_one() {
    let computer = Computer::new(&[]);
    computer.starts("one.exe");
    computer.programs_take(SHORT);
    let start = Instant::now();
    thread::scope(|scope| {
        for _ in 0..2 {
            scope.spawn(|| assert_eq!(computer.running(), Ok(vec!["one.exe".into()])));
        }
    });
    assert!(start.elapsed() >= 2 * SHORT);
}

#[test]
fn a_look_at_the_programs_misses_one_that_starts_while_it_goes_on() {
    let computer = Computer::new(&[]);
    computer.programs_take(SHORT);
    let looks = thread::spawn({
        let computer = computer.clone();
        move || computer.running()
    });
    while computer.looks() == 0 {
        thread::yield_now();
    }
    computer.starts("one.exe");
    assert_eq!(looks.join().unwrap(), Ok(Vec::new()));
}

#[test]
fn a_late_razer_device_shows_the_packet_with_another_status() {
    let question: Vec<u8> = (10..101).collect();
    for (says, status) in [(nothing_yet as fn(&[u8]) -> _, 0), (busy, 1)] {
        let mut expected = question.clone();
        expected[1] = status;
        assert_eq!(says(&question), expected);
    }
}
