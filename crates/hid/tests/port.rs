// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use std::sync::Arc;
use std::sync::atomic::{AtomicUsize, Ordering::SeqCst};
use std::sync::mpsc::channel;
use std::thread;
use std::time::{Duration, Instant, SystemTime};

use hid::{
    Course, Devices, Failure, NotOpened, Opened, Pace, Port, ReadOnly, ReadWrite, Refused, Reports,
    SendError, Stop, Unfinished,
};
use model::UsbId;
use sim::{Computer, Early, Fault, Pretend, Until};
use toy::{DEVICE, Group, Says, answered, firmware, reading, show, yes};

const LONG: Duration = Duration::from_secs(20);

fn pace(pause: u64) -> Pace {
    Pace {
        pause: Duration::from_millis(pause),
        within: Duration::from_millis(50),
    }
}

fn mouse() -> Pretend {
    let reports = Reports {
        usage: (0x0c, 0x01),
        feature: 91,
        ..Reports::default()
    };
    let mouse = Pretend::new(DEVICE, 3, reports);
    mouse.answers(answered);
    mouse
}

fn open(devices: &Devices, gate: Says, stop: &Stop) -> Result<Port<Says, ReadOnly>, NotOpened> {
    let lease = devices.lease(DEVICE).unwrap();
    lease.open(reading(gate), pace(0), stop)
}

fn asking(mouse: &Pretend, stop: &Stop) -> Port<Says, ReadOnly> {
    let devices = Computer::with(std::slice::from_ref(mouse));
    open(&devices, yes(Group::Look, &[]), stop).unwrap()
}

fn changing(mouse: &Pretend, stop: &Stop) -> Port<Says, ReadWrite> {
    let devices = Computer::with(std::slice::from_ref(mouse));
    let port = open(&devices, yes(Group::Paint, &[0]), stop).unwrap();
    match port.unlock("1.3") {
        Opened::ReadWrite(port) => port,
        Opened::ReadOnly(_) => panic!("still read only"),
    }
}

#[test]
fn a_question_goes_out_unchanged_and_the_answer_comes_back() {
    let mouse = mouse();
    let answer = asking(&mouse, &Stop::new()).ask(&firmware()).unwrap();
    assert_eq!(answer.bytes(), answered(firmware().bytes()));
    assert_eq!(mouse.sent(), [firmware()]);
}

#[test]
fn what_a_check_refuses_never_reaches_the_device() {
    let mouse = mouse();
    let refused = |why| Err(SendError::Refused(why));
    let mut port = asking(&mouse, &Stop::new());
    assert_eq!(port.ask(&show()), refused(Refused::ChangesSomething));
    drop(port);
    let mut port = changing(&mouse, &Stop::new());
    assert_eq!(port.ask(&show()), refused(Refused::ChangesSomething));
    let only_asks = SendError::Refused(Refused::OnlyAsks);
    assert_eq!(port.send(&firmware()), Err(only_asks));
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn a_change_goes_out_on_the_firmware_of_the_report() {
    let mouse = mouse();
    assert_eq!(changing(&mouse, &Stop::new()).send(&show()), Ok(()));
    assert_eq!(mouse.sent(), [show()]);
    assert_eq!(mouse.steps(), 1);
}

#[test]
fn another_firmware_leaves_the_port_read_only() {
    let mouse = mouse();
    let port = asking(&mouse, &Stop::new());
    let Opened::ReadOnly(mut port) = port.unlock("1.2") else {
        panic!("unlocked");
    };
    assert!(port.ask(&firmware()).is_ok());
}

const A_LOOK: usize = 1;
const OPENING: usize = 2 + A_LOOK;

#[test]
fn an_opening_that_fails_says_that_each_of_its_steps_has_ended() {
    let mouse = mouse();
    let computer = Computer::new(std::slice::from_ref(&mouse));
    let ends = Arc::new(AtomicUsize::new(0));
    let told = ends.clone();
    let lease = computer.devices().lease(DEVICE).unwrap();
    let lease = lease.tells_of_each_end(Arc::new(move || {
        told.fetch_add(1, SeqCst);
    }));
    let open = || {
        let checks = reading(yes(Group::Look, &[]));
        let opened = lease.open(checks, pace(0), &Stop::new());
        assert!(opened.is_err());
        ends.swap(0, SeqCst)
    };
    mouse.busy_to_open(true);
    assert_eq!(open(), OPENING);
    computer.starts("RazerAppEngine.exe");
    assert_eq!(open(), 1 + A_LOOK);
    assert!(lease.still_in_use().is_some());
    assert_eq!(ends.swap(0, SeqCst), A_LOOK);
    computer.list_fails(true);
    assert_eq!(open(), 1);
}

#[test]
fn each_transfer_says_that_it_has_ended_also_one_that_failed() {
    let mouse = mouse();
    let ends = Arc::new(AtomicUsize::new(0));
    let (told, heard) = (ends.clone(), || ends.load(SeqCst));
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let lease = lease.tells_of_each_end(Arc::new(move || {
        told.fetch_add(1, SeqCst);
    }));
    let checks = reading(yes(Group::Look, &[]));
    let mut port = lease.open(checks, pace(0), &Stop::new()).unwrap();
    assert_eq!(heard(), OPENING);
    port.ask(&firmware()).unwrap();
    assert_eq!((heard(), mouse.steps()), (OPENING + A_LOOK + 2, 2));
    port.hear_again(&firmware()).unwrap();
    assert_eq!((heard(), mouse.steps()), (OPENING + A_LOOK + 3, 3));
    mouse.fault_at(3, Fault::NoAnswer);
    assert!(port.ask(&firmware()).is_err());
    assert_eq!((heard(), mouse.steps()), (OPENING + 2 * A_LOOK + 4, 4));
}

#[test]
fn a_transfer_that_hangs_says_nothing_until_it_has_ended() {
    let mouse = mouse();
    let (tell, told) = channel();
    mouse.fault_at(1, Fault::CancelNeverEnds);
    let hangs = mouse.clone();
    let asks = thread::spawn(move || {
        let devices = Computer::with(std::slice::from_ref(&hangs));
        let lease = devices.lease(DEVICE).unwrap();
        let lease = lease.tells_of_each_end(Arc::new(move || {
            let _ = tell.send(());
        }));
        let checks = reading(yes(Group::Look, &[]));
        let mut port = lease.open(checks, pace(0), &Stop::new()).unwrap();
        port.ask(&firmware()).is_ok()
    });
    for _ in 0..OPENING + A_LOOK + 1 {
        assert_eq!(told.recv_timeout(LONG), Ok(()));
    }
    assert!(told.recv_timeout(Duration::from_millis(100)).is_err());
    mouse.let_go();
    assert_eq!(told.recv_timeout(LONG), Ok(()));
    asks.join().unwrap();
}

#[test]
fn the_answer_is_not_taken_before_the_pause() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let checks = reading(yes(Group::Look, &[]));
    let lease = devices.lease(DEVICE).unwrap();
    let mut port = lease.open(checks, pace(80), &Stop::new()).unwrap();
    let start = Instant::now();
    port.ask(&firmware()).unwrap();
    assert!(start.elapsed() >= Duration::from_millis(80));
}

#[test]
fn the_next_packet_waits_for_the_pause_too() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let checks = reading(yes(Group::Paint, &[0]));
    let lease = devices.lease(DEVICE).unwrap();
    let port = lease.open(checks, pace(80), &Stop::new()).unwrap();
    let Opened::ReadWrite(mut port) = port.unlock("1.3") else {
        panic!("still read only");
    };
    let start = Instant::now();
    port.send(&show()).unwrap();
    assert!(start.elapsed() >= Duration::from_millis(80));
}

#[test]
fn every_fault_at_every_step_of_a_question_is_told() {
    let gone = SendError::Failed(Failure::Gone);
    let busy = SendError::Failed(Failure::Busy);
    for (fault, step, error) in [
        (Fault::Unplugged, 0, &gone),
        (Fault::Unplugged, 1, &gone),
        (Fault::Busy, 0, &busy),
        (Fault::Busy, 1, &busy),
        (Fault::NoAnswer, 0, &SendError::NoAnswer),
        (Fault::NoAnswer, 1, &SendError::NoAnswer),
    ] {
        let mouse = mouse();
        mouse.fault_at(step, fault);
        let mut port = asking(&mouse, &Stop::new());
        assert_eq!(
            port.ask(&firmware()).as_ref(),
            Err(error),
            "{fault:?} {step}"
        );
        assert_eq!(port.ask(&firmware()).is_ok(), fault != Fault::Unplugged);
    }
}

#[test]
fn a_changed_answer_is_given_as_it_is() {
    let mouse = mouse();
    mouse.fault_at(1, Fault::ChangedAnswer);
    let answer = asking(&mouse, &Stop::new()).ask(&firmware()).unwrap();
    let good = answered(firmware().bytes());
    let changed = answer.bytes().iter().zip(&good).filter(|(a, b)| a != b);
    assert_eq!(changed.count(), 1);
}

#[test]
fn a_change_can_be_answered_too() {
    let mouse = mouse();
    let mut port = changing(&mouse, &Stop::new());
    let answer = port.series("colors", Course::MayStop, |series| {
        series.send_for_answer(&show())
    });
    assert_eq!(answer.unwrap().bytes(), answered(show().bytes()));
    assert_eq!((mouse.sent(), mouse.steps()), (vec![show()], 2));
}

#[test]
fn a_change_without_an_answer_counts_as_a_change() {
    for (step, changes) in [(0, 0), (1, 1)] {
        let mouse = mouse();
        mouse.fault_at(step, Fault::NoAnswer);
        let mut port = changing(&mouse, &Stop::new());
        let done = port.series("colors", Course::MayStop, |series| {
            series.send_for_answer(&show()).map(|_| ())
        });
        let why = SendError::NoAnswer;
        let unfinished = Unfinished {
            series: "colors",
            changes,
            why,
        };
        assert_eq!(done, Err(unfinished));
    }
}

#[test]
fn a_question_is_not_sent_as_a_change_that_is_answered() {
    let mouse = mouse();
    let mut port = changing(&mouse, &Stop::new());
    let done = port.series("colors", Course::MayStop, |series| {
        series.send_for_answer(&firmware()).map(|_| ())
    });
    let refused = SendError::Refused(Refused::OnlyAsks);
    assert_eq!(done.map_err(|unfinished| unfinished.why), Err(refused));
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn a_port_knows_its_model() {
    let mouse = mouse();
    let port = asking(&mouse, &Stop::new());
    assert_eq!(port.model().description().id, "toy-1");
}

#[test]
fn a_short_answer_is_as_short_as_it_came() {
    let mouse = mouse();
    mouse.fault_at(1, Fault::ShortAnswer);
    let answer = asking(&mouse, &Stop::new()).ask(&firmware()).unwrap();
    assert_eq!(answer.bytes(), &answered(firmware().bytes())[..45]);
}

#[test]
fn an_old_answer_is_given_as_it_is() {
    let mouse = mouse();
    let numbered = |count| [vec![0], vec![count; 90]].concat();
    let mut count = 0;
    mouse.answers(move |_| {
        count += 1;
        numbered(count)
    });
    mouse.fault_at(3, Fault::OldAnswer);
    let mut port = asking(&mouse, &Stop::new());
    for count in [1, 1, 3] {
        let answer = port.ask(&firmware()).unwrap();
        assert_eq!(answer.bytes(), numbered(count));
    }
}

#[test]
fn nothing_starts_after_a_stop() {
    let mouse = mouse();
    let stop = Stop::new();
    let mut port = changing(&mouse, &stop);
    stop.stop();
    assert_eq!(port.send(&show()), Err(SendError::Stopped));
    let series = port.series("colors", Course::ToTheEnd, |series| series.send(&show()));
    let why = SendError::Stopped;
    assert_eq!(
        series,
        Err(Unfinished {
            series: "colors",
            changes: 0,
            why
        })
    );
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn a_port_knows_when_its_last_packet_went_out() {
    let mouse = mouse();
    let stop = Stop::new();
    let mut port = changing(&mouse, &stop);
    assert_eq!(port.handed().at, None);
    let before = SystemTime::now();
    port.send(&show()).unwrap();
    let sent = port.handed().at.unwrap();
    assert!(before <= sent && sent <= SystemTime::now());
    assert!(port.send(&firmware()).is_err());
    assert_eq!(port.handed().at, None);
    mouse.fault_at(1, Fault::NoAnswer);
    let done = port.series("colors", Course::MayStop, |series| {
        assert!(series.send(&show()).is_err());
        assert!(series.handed().at.is_some_and(|at| at >= sent));
        stop.stop();
        let stopped = series.send(&show());
        assert_eq!(series.handed().at, None);
        stopped
    });
    assert_eq!(done.map_err(|cut| cut.why), Err(SendError::Stopped));
}

#[test]
fn a_packet_that_was_refused_at_once_did_not_go_out() {
    for (fault, went_out) in [
        (Fault::Fails(Failure::Code(87)), false),
        (Fault::NoAnswer, true),
    ] {
        let mouse = mouse();
        mouse.fault_at(0, fault);
        let mut port = changing(&mouse, &Stop::new());
        assert!(port.send(&show()).is_err());
        assert!(port.handed().at.is_some());
        assert_eq!(port.handed().went_out, went_out, "{fault:?}");
    }
}

#[test]
fn a_stop_ends_the_pause_before_an_answer() {
    let mouse = mouse();
    let stop = Stop::new();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let long = Pace {
        pause: LONG,
        within: LONG,
    };
    let lease = devices.lease(DEVICE).unwrap();
    let mut port = lease
        .open(reading(yes(Group::Look, &[])), long, &stop)
        .unwrap();
    let (tell, told) = channel();
    thread::spawn(move || tell.send(port.ask(&firmware())));
    wait_for_a_packet(&mouse);
    stop.stop();
    assert_eq!(told.recv_timeout(LONG / 2), Ok(Err(SendError::Stopped)));
    assert_eq!(mouse.steps(), 1);
}

#[test]
fn a_stop_cuts_a_series_only_when_it_may() {
    for (course, sent) in [(Course::MayStop, 1), (Course::ToTheEnd, 3)] {
        let mouse = mouse();
        let stop = Stop::new();
        let mut port = changing(&mouse, &stop);
        let done = port.series("colors", course, |series| {
            series.send(&show())?;
            stop.stop();
            series.send(&show())?;
            series.send(&show())
        });
        let why = SendError::Stopped;
        let cut = Err(Unfinished {
            series: "colors",
            changes: 1,
            why,
        });
        assert_eq!(done, if sent == 3 { Ok(()) } else { cut });
        assert_eq!(mouse.sent().len(), sent);
    }
}

#[test]
fn a_series_says_after_how_many_changes_it_ended() {
    let mouse = mouse();
    mouse.fault_at(2, Fault::Unplugged);
    let mut port = changing(&mouse, &Stop::new());
    let done = port.series("colors", Course::ToTheEnd, |series| {
        for _ in 0..5 {
            series.send(&show())?;
        }
        Ok::<(), SendError>(())
    });
    let why = SendError::Failed(Failure::Gone);
    assert_eq!(
        done,
        Err(Unfinished {
            series: "colors",
            changes: 2,
            why
        })
    );
}

#[test]
fn a_series_goes_through_the_same_checks() {
    let mouse = mouse();
    let mut port = changing(&mouse, &Stop::new());
    let done = port.series("colors", Course::MayStop, |series| {
        assert_eq!(
            series.ask(&show()),
            Err(SendError::Refused(Refused::ChangesSomething))
        );
        series.send(&firmware())
    });
    let why = SendError::Refused(Refused::OnlyAsks);
    assert_eq!(
        done,
        Err(Unfinished {
            series: "colors",
            changes: 0,
            why
        })
    );
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn only_a_device_that_is_there_and_free_is_opened() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let try_it = || open(&devices, yes(Group::Look, &[]), &Stop::new()).err();
    mouse.unplug();
    assert_eq!(try_it(), Some(NotOpened::NotConnected));
    mouse.plug_in();
    mouse.busy_to_open(true);
    assert_eq!(try_it(), Some(NotOpened::Failed(Failure::Busy)));
    mouse.busy_to_open(false);
    assert_eq!(try_it(), None);
}

#[test]
fn two_of_the_same_device_stay_closed() {
    let both = [mouse(), mouse()];
    let refused = open(&Computer::with(&both), yes(Group::Look, &[]), &Stop::new());
    assert_eq!(refused.err(), Some(NotOpened::TwoAlike));
    assert_eq!(both[0].open_handles() + both[1].open_handles(), 0);
}

#[test]
fn a_port_closes_its_handle() {
    let mouse = mouse();
    let port = asking(&mouse, &Stop::new());
    assert_eq!(mouse.open_handles(), 1);
    drop(port);
    assert_eq!(mouse.open_handles(), 0);
}

#[test]
fn the_list_shows_no_path() {
    let devices = Computer::with(&[mouse()]);
    let list = devices.list(&[DEVICE]).unwrap();
    assert_eq!(list.len(), 1);
    assert_eq!(list[0].usb, UsbId { ..DEVICE });
    assert!(format!("{list:?}").contains("place: <path>"));
}

#[test]
fn an_answer_that_comes_late_is_read_again_at_the_pace_of_the_port() {
    let mouse = mouse();
    let devices = Computer::with(std::slice::from_ref(&mouse));
    let lease = devices.lease(DEVICE).unwrap();
    let checks = reading(yes(Group::Paint, &[0]));
    let port = lease.open(checks, pace(40), &Stop::new()).unwrap();
    let Opened::ReadWrite(mut port) = port.unlock("1.3") else {
        panic!("still read only");
    };
    mouse.late(Until::Reads(1), Early::Says(<[u8]>::to_vec));
    let good = answered(show().bytes());
    let heard = port.series("late", Course::MayStop, |series| {
        let early = series.send_for_answer(&show())?;
        let handed = series.handed();
        let start = Instant::now();
        let heard = series.hear_again(&show())?;
        assert!(start.elapsed() >= Duration::from_millis(40));
        assert_eq!((early.bytes(), series.handed()), (show().bytes(), handed));
        Ok::<_, SendError>(heard)
    });
    assert_eq!(heard.unwrap().bytes(), good);
    assert_eq!(port.hear_again(&show()).unwrap().bytes(), good);
    assert_eq!((mouse.sent().len(), mouse.steps()), (1, 4));
}

fn wait_for_a_packet(pretend: &Pretend) {
    let start = Instant::now();
    while pretend.sent().is_empty() {
        assert!(start.elapsed() < LONG / 2, "nothing was sent");
        thread::yield_now();
    }
}
