// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::indexing_slicing, clippy::unwrap_used)]

use std::sync::mpsc::{self, RecvTimeoutError};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use hid::{
    Checks, Failure, Gate, Guarded, InUse, Kind, Need, NotOpened, Pace, Packet, Port, ReadOnly,
    Refused, Reports, SendError, Spot, Stop,
};
use model::{Collection, Description, Family, Model, Shape, Support, UsbId};
use sim::{Computer, Fault, Pretend};

const MOUSE: UsbId = UsbId {
    vendor: 0x046d,
    product: 0xff01,
};
const PACE: Pace = Pace {
    pause: Duration::ZERO,
    within: Duration::from_millis(50),
};
const PLACES: [(u16, u8, u8); 4] = [
    (0x0001, 1, 2),
    (0x0003, 2, 6),
    (0x1004, 8, 5),
    (0x8100, 10, 6),
];
const LONGER_THAN_A_PLACE_COUNTS: Duration = Duration::from_millis(2100);
const CLOSED: SendError = SendError::Refused(Refused::NotOpenForTheMaker);

#[derive(Clone, Debug)]
struct Toy;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
struct Information;

#[derive(Debug)]
struct Door {
    says_yes: bool,
}

impl Family for Toy {
    type Group = Information;
    type Variant = ();

    const VENDOR: u16 = MOUSE.vendor;
    const ZONES: &'static [&'static str] = &[];
    const SOFTWARE: &'static [&'static str] = &["g-hub"];

    fn only_reads(_: Information) -> bool {
        true
    }

    fn is_stored(_: Information) -> bool {
        false
    }

    fn rows_and_columns((): ()) -> (u8, u8) {
        (0, 0)
    }
}

impl Gate for Door {
    type Family = Toy;
    type Firmware = str;

    fn look(&self, packet: &Packet) -> Option<Need<Information>> {
        let bytes = packet.bytes();
        let known = match (packet.name(), bytes[3] >> 4) {
            (Some(0), 0) => matches!(bytes[4..6], [0, 1] | [0, 3] | [0x10, 4]),
            (Some(1), 1) => bytes[4] > 1 && bytes[5] == 0,
            (Some(3), 1) => bytes[4] < 3 && bytes[5] == 0,
            (Some(0x1004), 1) => bytes[4..6] == [0, 0],
            _ => false,
        };
        let known = known && bytes[6..].iter().all(|&byte| byte == 0);
        (known || self.says_yes).then_some(Need {
            group: Information,
            cells: Vec::new(),
        })
    }
}

impl Guarded for Toy {
    type Gate = Door;
}

fn checks(says_yes: bool) -> Checks<Door, ReadOnly> {
    checks_at(MOUSE.into(), says_yes)
}

fn checks_at(spot: Spot, says_yes: bool) -> Checks<Door, ReadOnly> {
    let description = Description {
        id: "toy-1".into(),
        maker: "Toy".into(),
        name: "One".into(),
        shape: Shape::Mouse,
        software: "g-hub".into(),
        support: Support::Listed,
        usb: vec![MOUSE],
        firmware: Vec::new(),
        evidence: "a page".into(),
        variant: (),
        groups: vec![Information],
        collections: vec![Collection {
            interface: Some(1),
            usages: vec![(0xff00, 0x0002)],
            feature: 0,
            numbered: false,
        }],
        zones: Vec::new(),
        untried: Vec::new(),
    };
    Checks::new(Door { says_yes }, Model::new(description).unwrap(), spot).unwrap()
}

fn named(name: u16, function: u8, parameters: &[u8]) -> Packet {
    let mut bytes = vec![0x11, 0, 0, function << 4];
    bytes.extend(parameters);
    bytes.resize(20, 0);
    Packet::named(name, Kind::Output, bytes)
}

fn long(start: &[u8]) -> Vec<u8> {
    let mut bytes = start.to_vec();
    bytes.resize(20, 0);
    bytes
}

fn where_is(feature: u16) -> Packet {
    named(0, 0, &feature.to_be_bytes())
}

fn what_is_there() -> Packet {
    named(1, 1, &[])
}

fn part(number: u8) -> Packet {
    named(3, 1, &[number])
}

fn battery() -> Packet {
    named(0x1004, 1, &[])
}

fn answer(asked: &[u8]) -> Vec<u8> {
    let mut answer = asked[..4].to_vec();
    let place = |place: u8| PLACES.iter().find(|(_, at, _)| *at == place);
    match (asked[2], asked[3] >> 4) {
        (0, 0) => {
            let feature = u16::from_be_bytes([asked[4], asked[5]]);
            let there = PLACES.iter().find(|(one, ..)| *one == feature);
            answer.extend(there.map_or([0; 3], |(_, place, version)| [*place, 0, *version]));
        }
        (1, 1) => {
            let (feature, _, version) = place(asked[4]).unwrap();
            answer.extend(feature.to_be_bytes());
            answer.extend([0, *version]);
        }
        (8, 1) => answer.extend([81, 8]),
        _ => answer.push(1),
    }
    long(&answer)
}

fn mouse() -> Pretend {
    let reports = Reports {
        usage: (0xff00, 0x0002),
        input: 20,
        output: 20,
        ..Reports::default()
    };
    let mouse = Pretend::new(MOUSE, 1, reports);
    mouse.replies(|asked| vec![answer(asked)]);
    mouse
}

fn open(computer: &Computer) -> Port<Door, ReadOnly> {
    let lease = computer.devices().lease(MOUSE).unwrap();
    lease.open(checks(false), PACE, &Stop::new()).unwrap()
}

fn on(mouse: &Pretend) -> Port<Door, ReadOnly> {
    open(&Computer::new(std::slice::from_ref(mouse)))
}

fn proves(port: &mut Port<Door, ReadOnly>) {
    for packet in [where_is(1), where_is(3), what_is_there()] {
        port.ask(&packet).unwrap();
    }
}

fn sent(mouse: &Pretend) -> Vec<Vec<u8>> {
    let all = mouse.sent();
    all.iter().map(|packet| packet.bytes().to_vec()).collect()
}

fn in_a_slot(computer: &Computer, slot: u8) -> Port<Door, ReadOnly> {
    let devices = computer.devices();
    let listed = devices.list(&[MOUSE]).unwrap();
    let spot = Spot::behind(&listed[0], slot).unwrap();
    let lease = devices.lease(spot.clone()).unwrap();
    let checks = checks_at(spot, false);
    lease.open(checks, PACE, &Stop::new()).unwrap()
}

#[test]
fn a_run_sends_the_known_packets_and_nothing_else() {
    for (slot, to) in [(None, 0xff), (Some(1), 0x01)] {
        let mouse = mouse();
        let computer = Computer::new(std::slice::from_ref(&mouse));
        let mut port = slot.map_or_else(|| open(&computer), |slot| in_a_slot(&computer, slot));
        proves(&mut port);
        for number in 0..=2 {
            port.ask(&part(number)).unwrap();
        }
        port.ask(&where_is(0x1004)).unwrap();
        port.ask(&what_is_there()).unwrap();
        let answer = port.ask(&battery()).unwrap();
        assert_eq!(answer.bytes(), long(&[0x11, to, 8, 0x15, 81, 8]));
        let expected: [&[u8]; 9] = [
            &[0x11, to, 0x00, 0x05, 0x00, 0x01],
            &[0x11, to, 0x00, 0x04, 0x00, 0x03],
            &[0x11, to, 0x01, 0x16, 0x02],
            &[0x11, to, 0x02, 0x15, 0x00],
            &[0x11, to, 0x02, 0x15, 0x01],
            &[0x11, to, 0x02, 0x15, 0x02],
            &[0x11, to, 0x00, 0x03, 0x10, 0x04],
            &[0x11, to, 0x01, 0x16, 0x08],
            &[0x11, to, 0x08, 0x15],
        ];
        assert_eq!(sent(&mouse), expected.map(long));
    }
}

#[test]
fn a_slot_where_nobody_saw_a_device_gets_no_packet() {
    let mouse = mouse();
    let computer = Computer::new(std::slice::from_ref(&mouse));
    for slot in [0, 2, 3, 4, 5, 6, 0xff] {
        let mut port = in_a_slot(&computer, slot);
        assert_eq!(port.ask(&where_is(1)), Err(CLOSED));
    }
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn only_the_four_functions_pass_all_checks_also_with_a_gate_that_says_yes() {
    for says_yes in [false, true] {
        let checks = checks(says_yes);
        let question = |name, function| checks.question(&named(name, function, &[]));
        for name in 0..=u16::MAX {
            for function in 0..16 {
                assert_eq!(
                    question(name, function).err(),
                    Some(Refused::NotOpenForTheMaker)
                );
            }
        }
        for (feature, number) in [(1, 5), (3, 4), (0x1004, 3)] {
            let cleared = checks.question(&where_is(feature)).unwrap();
            assert_eq!(cleared.packet().bytes()[..4], [0x11, 0xff, 0x00, number]);
            assert_eq!(cleared.packet().name(), Some(0));
        }
    }
}

#[test]
fn a_gate_that_says_no_is_enough_to_refuse_what_the_rule_has_open() {
    let mouse = mouse();
    let mut port = on(&mouse);
    proves(&mut port);
    let gate = Door { says_yes: false };
    for (name, function, parameters) in [
        (0x0003, 0, [0, 0]),
        (0x0003, 1, [3, 0]),
        (0x0003, 1, [0, 1]),
        (0x1004, 0, [0, 0]),
        (0x1004, 2, [0, 0]),
        (0x0000, 1, [0, 3]),
        (0x0000, 0, [0x81, 0]),
        (0x8100, 1, [0, 0]),
    ] {
        let packet = named(name, function, &parameters);
        assert_eq!(gate.look(&packet), None, "{packet:02x?}");
        assert_eq!(port.ask(&packet), Err(CLOSED));
        proves(&mut port);
    }
    let nameless = Packet::new(Kind::Output, long(&[0x11, 0xff, 2, 0x15]));
    assert_eq!(gate.look(&nameless), None);
    assert_eq!(port.ask(&nameless), Err(CLOSED));
}

fn stays_closed(port: &mut Port<Door, ReadOnly>, mouse: &Pretend) {
    let before = mouse.sent().len();
    assert_eq!(port.ask(&part(0)), Err(CLOSED));
    assert_eq!(port.ask(&what_is_there()), Err(CLOSED));
    assert_eq!(mouse.sent().len(), before);
}

#[test]
fn a_look_an_error_and_an_opening_forget_every_place() {
    let mouse = mouse();
    let computer = Computer::new(std::slice::from_ref(&mouse));
    let mut port = open(&computer);
    stays_closed(&mut port, &mouse);

    proves(&mut port);
    port.look().unwrap();
    stays_closed(&mut port, &mouse);

    proves(&mut port);
    computer.starts("lghub_agent.exe");
    let in_use = SendError::InUse(InUse::Programs(vec!["G HUB"]));
    assert_eq!(port.ask(&part(0)), Err(in_use));
    computer.ends("lghub_agent.exe");
    stays_closed(&mut port, &mouse);

    proves(&mut port);
    mouse.fault_at(mouse.steps() + 1, Fault::Fails(Failure::Busy));
    assert_eq!(
        port.ask(&part(0)),
        Err(SendError::Failed(Failure::Busy)),
        "{:?}",
        mouse.steps()
    );
    stays_closed(&mut port, &mouse);

    proves(&mut port);
    drop(port);
    let mut port = open(&computer);
    stays_closed(&mut port, &mouse);
}

#[test]
fn a_place_ends_by_itself_after_a_silence_whatever_happened_in_it() {
    let happens: [fn(&Computer, &Pretend); 4] = [
        |_, _| {},
        |_, mouse| mouse.replies(|asked| vec![long(&asked[..4])]),
        |computer, _| {
            computer.starts("lghub.exe");
            computer.ends("lghub.exe");
        },
        |_, mouse| mouse.says(&long(&[0x11, 0x01, 0x04, 0x00, 1, 1, 1])),
    ];
    let mut all = Vec::new();
    for one in happens {
        let mouse = mouse();
        let computer = Computer::new(std::slice::from_ref(&mouse));
        let mut port = in_a_slot(&computer, 1);
        for packet in [where_is(1), where_is(0x1004), what_is_there(), battery()] {
            port.ask(&packet).unwrap();
        }
        one(&computer, &mouse);
        all.push((mouse, port));
    }
    let (_nobody, silence) = mpsc::channel::<()>();
    let heard = silence.recv_timeout(LONGER_THAN_A_PLACE_COUNTS);
    assert_eq!(heard, Err(RecvTimeoutError::Timeout));
    let asked = all.iter_mut().map(|(mouse, port)| {
        let answer = port.ask(&battery());
        (answer.err(), mouse.sent().len())
    });
    let asked: Vec<_> = asked.collect();
    assert_eq!(asked, vec![(Some(CLOSED), 4); 4]);
}

#[test]
fn a_slow_answer_does_not_end_a_place() {
    let mouse = mouse();
    mouse.replies_over_time(|asked| vec![(Duration::from_millis(700), answer(asked))]);
    let computer = Computer::new(std::slice::from_ref(&mouse));
    let lease = computer.devices().lease(MOUSE).unwrap();
    let patient = Pace {
        within: Duration::from_secs(5),
        ..PACE
    };
    let mut port = lease.open(checks(false), patient, &Stop::new()).unwrap();
    proves(&mut port);
    port.ask(&part(0)).unwrap();
}

#[test]
fn a_question_without_an_answer_forgets_every_place() {
    let mouse = mouse();
    let mut port = on(&mouse);
    proves(&mut port);
    mouse.replies(|_| Vec::new());
    assert_eq!(port.ask(&part(0)), Err(SendError::NoAnswer));
    mouse.replies(|asked| vec![answer(asked)]);
    stays_closed(&mut port, &mouse);

    proves(&mut port);
    port.ask(&part(0)).unwrap();
    assert_eq!(port.hear_again(&part(0)), Err(SendError::NoAnswer));
    stays_closed(&mut port, &mouse);
}

#[test]
fn an_answer_that_waits_before_a_question_is_seen_before_it_goes_out() {
    let mouse = mouse();
    let mut port = on(&mouse);
    for id in 3..=6 {
        proves(&mut port);
        mouse.says(&long(&[0x11, 0xff, 0x02, 0x10 | id, 1]));
        stays_closed(&mut port, &mouse);
    }
    proves(&mut port);
    mouse.says(&long(&[0x11, 0xff, 0x02, 0x1a, 1]));
    port.ask(&part(0)).unwrap();
}

#[test]
fn an_error_of_the_device_forgets_every_place() {
    let mouse = mouse();
    let mut port = on(&mouse);
    proves(&mut port);
    mouse.replies(|asked| vec![long(&[0x11, 0xff, 0xff, asked[2], asked[3], 8])]);
    port.ask(&part(0)).unwrap();
    mouse.replies(|asked| vec![answer(asked)]);
    stays_closed(&mut port, &mouse);
}

#[test]
fn answers_to_another_program_never_send_a_question_to_another_place() {
    let root = long(&[0x11, 0xff, 0x00, 0x04, 10, 0, 6]);
    let list = long(&[0x11, 0xff, 0x01, 0x16, 0, 3, 0, 6]);
    let foreign = [
        vec![root.clone()],
        vec![list.clone()],
        vec![root.clone(), list.clone()],
        vec![list, root],
    ];
    for reports in foreign {
        for at in 0..3 {
            for first in [true, false] {
                let mouse = mouse();
                let (count, reports) = (Arc::new(Mutex::new(0)), reports.clone());
                mouse.replies(move |asked| {
                    let mut count = count.lock().unwrap();
                    let mut all = vec![answer(asked)];
                    if *count == at {
                        let place = if first { 0 } else { 1 };
                        all.splice(place..place, reports.clone());
                    }
                    *count += 1;
                    all
                });
                let mut port = on(&mouse);
                for packet in [where_is(1), where_is(3), what_is_there(), part(0)] {
                    let _ = port.ask(&packet);
                }
                let sent = sent(&mouse);
                assert!(
                    sent.iter().all(|one| one[2] < 2),
                    "{at} {first} {sent:02x?}"
                );
            }
        }
    }
}

#[test]
fn a_mouse_is_not_opened_beside_g_hub() {
    let mouse = mouse();
    let computer = Computer::new(std::slice::from_ref(&mouse));
    computer.starts("lghub.exe");
    let lease = computer.devices().lease(MOUSE).unwrap();
    let opened = lease.open(checks(false), PACE, &Stop::new());
    let in_use = InUse::Programs(vec!["G HUB"]);
    assert_eq!(opened.err(), Some(NotOpened::InUse(in_use)));
    assert_eq!((mouse.open_handles(), mouse.steps()), (0, 0));
}
