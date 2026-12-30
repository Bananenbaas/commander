// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use std::sync::mpsc::channel;
use std::thread;
use std::time::{Duration, Instant};

use hid::border::{Course, Handed, Handle, Line, Transfer, run};
use hid::{Failure, Kind, Pace, Packet, Reports, SendError, Stop};
use model::UsbId;
use sim::{Fault, Pretend};

const LONG: Duration = Duration::from_secs(5);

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
