// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use std::sync::Barrier;
use std::thread;
use std::time::Duration;

use hid::{
    Checks, Course, Failure, InUse, Lease, Lighting, NotOpened, Opened, Pace, Port, Program,
    ReadOnly, ReadWrite, Reports, SendError, Series, Setting, Stop, Unfinished,
};
use model::{Model, Support, UsbId};
use sim::{Computer, Pretend};
use toy::{DEVICE, Group, Says, answered, firmware, model, reading, show, yes};

const A_LOOK: Duration = Duration::from_millis(100);

const PACE: Pace = Pace {
    pause: Duration::ZERO,
    within: Duration::from_millis(50),
};

fn synapse() -> InUse {
    InUse::Programs(vec!["Razer Synapse"])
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

fn with_lamps() -> Pretend {
    let mouse = mouse();
    mouse.has_lamps();
    mouse
}

fn computer(mouse: &Pretend) -> Computer {
    Computer::new(std::slice::from_ref(mouse))
}

fn lease(computer: &Computer) -> Lease {
    computer.devices().lease(DEVICE).unwrap()
}

fn open(lease: &Lease, group: Group) -> Result<Port<Says, ReadOnly>, NotOpened> {
    lease.open(reading(yes(group, &[])), PACE, &Stop::new())
}

fn asking(computer: &Computer) -> Port<Says, ReadOnly> {
    open(&lease(computer), Group::Look).unwrap()
}

fn changing(computer: &Computer) -> Port<Says, ReadWrite> {
    let port = open(&lease(computer), Group::Paint).unwrap();
    match port.unlock("1.3") {
        Opened::ReadWrite(port) => port,
        Opened::ReadOnly(_) => panic!("still read only"),
    }
}

fn one_of_many(product: u16) -> UsbId {
    UsbId { product, ..DEVICE }
}

fn many(count: u16) -> Computer {
    let all: Vec<Pretend> = (1..=count)
        .map(|product| {
            let one = Pretend::new(one_of_many(product), 3, mouse().reports());
            one.answers(answered);
            one
        })
        .collect();
    Computer::new(&all)
}

fn ports(computer: &Computer, count: u16) -> Vec<Port<Says, ReadOnly>> {
    let devices = computer.devices();
    let open = |product| {
        let usb = one_of_many(product);
        let mut description = model(Support::Reported, &[Group::Look])
            .description()
            .clone();
        description.usb = vec![usb];
        let gate = yes(Group::Look, &[]);
        let checks = Checks::new(gate, Model::new(description).unwrap(), usb).unwrap();
        let lease = devices.lease(usb).unwrap();
        lease.open(checks, PACE, &Stop::new()).unwrap()
    };
    (1..=count).map(open).collect()
}

#[test]
fn devices_that_look_at_the_same_moment_share_a_look_at_the_programs() {
    const COUNT: u16 = 20;
    let computer = many(COUNT);
    let mut ports = ports(&computer, COUNT);
    computer.programs_take(A_LOOK);
    let looks = computer.looks();
    let together = Barrier::new(COUNT.into());
    thread::scope(|scope| {
        for port in &mut ports {
            scope.spawn(|| {
                together.wait();
                assert_eq!(port.look(), Ok(()));
            });
        }
    });
    let looks = computer.looks() - looks;
    assert!(looks <= 3, "{looks} looks");
}

#[test]
fn a_look_that_began_before_a_device_asked_does_not_count_for_it() {
    let computer = many(2);
    let mut ports = ports(&computer, 2);
    let (mut second, mut first) = (ports.pop().unwrap(), ports.pop().unwrap());
    computer.programs_take(A_LOOK);
    let looks = computer.looks();
    let earlier = thread::spawn(move || first.look());
    while computer.looks() == looks {
        thread::yield_now();
    }
    computer.starts("RazerAppEngine.exe");
    assert_eq!(second.look(), Err(SendError::InUse(synapse())));
    assert_eq!(earlier.join().unwrap(), Ok(()));
}

#[test]
fn a_device_is_not_opened_beside_the_program_of_its_maker() {
    for file in [
        "RazerSynapse.exe",
        "Razer Synapse 3.exe",
        "RzSynapse.exe",
        "RazerAppEngine.exe",
    ] {
        let mouse = mouse();
        let computer = computer(&mouse);
        computer.starts("svchost.exe");
        computer.starts(file);
        let refused = open(&lease(&computer), Group::Look).err();
        assert_eq!(refused, Some(NotOpened::InUse(synapse())), "{file}");
        assert_eq!(mouse.open_handles(), 0);
        computer.ends(file);
        assert!(open(&lease(&computer), Group::Look).is_ok());
    }
}

#[test]
fn the_services_of_the_maker_alone_do_not_count() {
    let mouse = mouse();
    let computer = computer(&mouse);
    for file in [
        "Razer Synapse Service.exe",
        "Razer Synapse Service Process.exe",
        "RazerCentralService.exe",
    ] {
        computer.starts(file);
    }
    assert!(asking(&computer).ask(&firmware()).is_ok());
}

#[test]
fn a_program_that_starts_halfway_stops_the_next_packet() {
    let mouse = mouse();
    let computer = computer(&mouse);
    let mut asking = asking(&computer);
    asking.ask(&firmware()).unwrap();
    drop(asking);
    let mut changing = changing(&computer);
    changing.send(&show()).unwrap();
    let steps = mouse.steps();
    computer.starts("RazerAppEngine.exe");
    let in_use = || Err(SendError::InUse(synapse()));
    assert_eq!(changing.ask(&firmware()).map(|_| ()), in_use());
    assert_eq!(changing.send(&show()), in_use());
    let done = changing.series("colors", Course::ToTheEnd, |series| series.send(&show()));
    let unfinished = Unfinished {
        series: "colors",
        changes: 0,
        why: SendError::InUse(synapse()),
    };
    assert_eq!(done, Err(unfinished));
    assert_eq!(mouse.steps(), steps);
}

#[test]
fn a_series_to_the_end_is_looked_at_once_and_then_goes_on() {
    let mouse = mouse();
    let computer = computer(&mouse);
    let mut port = changing(&computer);
    let looks = computer.looks();
    let done = port.series("colors", Course::ToTheEnd, |series| {
        series.send(&show())?;
        computer.starts("RazerAppEngine.exe");
        series.send(&show())
    });
    assert_eq!(done, Ok(()));
    assert_eq!(computer.looks(), looks + 1);
    assert!(port.send(&show()).is_err());
}

#[test]
fn a_series_that_may_stop_is_looked_at_before_each_packet() {
    type Step = fn(&mut Series<'_, Says>) -> Result<(), SendError>;
    let steps: [Step; 3] = [
        |series| series.send(&show()),
        |series| series.send_for_answer(&show()).map(|_| ()),
        |series| series.ask(&firmware()).map(|_| ()),
    ];
    for step in steps {
        let mouse = with_lamps();
        let computer = computer(&mouse);
        computer.sets_lighting(None, Setting::Off);
        let mut port = changing(&computer);
        let looks = computer.looks();
        for _ in 0..2 {
            let done = port.series("colors", Course::MayStop, |series| {
                (0..3).try_for_each(|_| series.send(&show()))
            });
            assert_eq!(done, Ok(()));
        }
        assert_eq!(computer.looks(), looks + 2 * 4);
        for (in_use, happens) in [
            (synapse(), "a program"),
            (InUse::WindowsLighting, "lighting"),
        ] {
            let sent = mouse.sent().len();
            let done = port.series("colors", Course::MayStop, |series| {
                series.send(&show())?;
                if happens == "lighting" {
                    computer.sets_lighting(None, Setting::On);
                } else {
                    computer.starts("RazerAppEngine.exe");
                }
                step(series)
            });
            let why = SendError::InUse(in_use);
            let cut = Unfinished {
                series: "colors",
                changes: 1,
                why,
            };
            assert_eq!(done, Err(cut));
            assert_eq!(mouse.sent().len(), sent + 1);
            computer.ends("RazerAppEngine.exe");
        }
    }
}

#[test]
fn a_program_that_starts_before_the_first_packet_of_a_series_stops_it() {
    type Step = fn(&mut Series<'_, Says>) -> Result<(), SendError>;
    let steps: [Step; 3] = [
        |series| series.send(&show()),
        |series| series.send_for_answer(&show()).map(|_| ()),
        |series| series.ask(&firmware()).map(|_| ()),
    ];
    for step in steps {
        let mouse = mouse();
        let computer = computer(&mouse);
        let mut port = changing(&computer);
        let done = port.series("colors", Course::MayStop, |series| {
            computer.starts("RazerAppEngine.exe");
            step(series)
        });
        let why = done.map_err(|cut| cut.why);
        assert_eq!(why, Err(SendError::InUse(synapse())));
        assert_eq!(mouse.sent(), []);
    }
}

#[test]
fn a_lease_can_keep_away_from_more_programs() {
    const LIGHTS: &[Program] = &[Program {
        name: "OpenRGB",
        exact: &[],
        starts: &["openrgb"],
        stays: false,
    }];
    let mouse = mouse();
    let computer = computer(&mouse);
    let lease = lease(&computer).without(LIGHTS);
    let mut port = open(&lease, Group::Look).unwrap();
    port.ask(&firmware()).unwrap();
    computer.starts("OpenRGB.exe");
    let in_use = |names: &[&'static str]| InUse::Programs(names.to_vec());
    let refused = Err(SendError::InUse(in_use(&["OpenRGB"])));
    assert_eq!(port.ask(&firmware()), refused);
    computer.starts("RazerAppEngine.exe");
    drop(port);
    let both = in_use(&["Razer Synapse", "OpenRGB"]);
    let refused = open(&lease, Group::Look).err();
    assert_eq!(refused, Some(NotOpened::InUse(both)));
    assert_eq!(mouse.sent().len(), 1);
}

#[test]
fn programs_that_cannot_be_listed_count_as_running() {
    let mouse = mouse();
    let computer = computer(&mouse);
    let mut port = asking(&computer);
    computer.hides_its_programs();
    let unknown = InUse::UnknownPrograms(Failure::NotAllowed);
    assert_eq!(
        port.ask(&firmware()),
        Err(SendError::InUse(unknown.clone()))
    );
    drop(port);
    let refused = open(&lease(&computer), Group::Look).err();
    assert_eq!(refused, Some(NotOpened::InUse(unknown)));
}

#[test]
fn dynamic_lighting_holds_a_device_with_lamps() {
    use Setting::{NotSet, Off, On};
    for (all, this, expected) in [
        (On, NotSet, Some(InUse::WindowsLighting)),
        (On, On, Some(InUse::WindowsLighting)),
        (Off, On, Some(InUse::WindowsLighting)),
        (NotSet, On, Some(InUse::WindowsLighting)),
        (On, Off, None),
        (Off, NotSet, None),
        (Off, Off, None),
        (NotSet, Off, None),
        (NotSet, NotSet, Some(InUse::MaybeWindowsLighting)),
    ] {
        let mouse = with_lamps();
        let computer = computer(&mouse);
        computer.sets_lighting(None, all);
        computer.sets_lighting(Some(DEVICE), this);
        let refused = open(&lease(&computer), Group::Look).err();
        assert_eq!(refused, expected.map(NotOpened::InUse), "{all:?} {this:?}");
    }
}

#[test]
fn a_part_of_the_device_that_cannot_be_read_may_be_a_lamp() {
    let mouse = mouse();
    let computer = computer(&mouse);
    let unknown = InUse::UnknownLighting(Failure::Unreadable);
    mouse.hides_its_lamps();
    assert_eq!(
        computer.devices().lighting(DEVICE),
        Err(Failure::Unreadable)
    );
    let lease = lease(&computer);
    lease.take_not_set_as_off();
    let refused = open(&lease, Group::Look).err();
    assert_eq!(refused, Some(NotOpened::InUse(unknown)));
    assert_eq!((mouse.open_handles(), mouse.steps()), (0, 0));
    computer.starts("RazerAppEngine.exe");
    let refused = open(&lease, Group::Look).err();
    assert_eq!(refused, Some(NotOpened::InUse(synapse())));
    computer.ends("RazerAppEngine.exe");
    mouse.has_lamps();
    computer.sets_lighting(None, Setting::Off);
    assert!(open(&lease, Group::Look).is_ok());
}

#[test]
fn a_part_of_another_device_that_cannot_be_read_does_not_count() {
    let other = UsbId {
        product: 2,
        ..DEVICE
    };
    let (mouse, other) = (mouse(), Pretend::new(other, 3, Reports::default()));
    other.hides_its_lamps();
    let computer = Computer::new(&[mouse, other]);
    assert!(asking(&computer).ask(&firmware()).is_ok());
}

#[test]
fn a_device_without_lamps_is_free_of_dynamic_lighting() {
    let mouse = mouse();
    let computer = computer(&mouse);
    computer.sets_lighting(None, Setting::On);
    assert!(asking(&computer).ask(&firmware()).is_ok());
}

#[test]
fn dynamic_lighting_that_goes_on_halfway_stops_the_next_packet() {
    let mouse = with_lamps();
    let computer = computer(&mouse);
    computer.sets_lighting(None, Setting::Off);
    let mut port = asking(&computer);
    port.ask(&firmware()).unwrap();
    computer.sets_lighting(None, Setting::On);
    let on = Err(SendError::InUse(InUse::WindowsLighting));
    assert_eq!(port.ask(&firmware()), on);
    computer.hides_its_lighting();
    let unknown = InUse::UnknownLighting(Failure::NotAllowed);
    assert_eq!(port.ask(&firmware()), Err(SendError::InUse(unknown)));
    assert_eq!(mouse.sent().len(), 1);
}

#[test]
fn not_set_is_off_only_after_somebody_looked() {
    let mouse = with_lamps();
    let computer = computer(&mouse);
    let lease = lease(&computer);
    assert!(open(&lease, Group::Look).is_err());
    lease.take_not_set_as_off();
    let mut port = open(&lease, Group::Look).unwrap();
    assert!(port.ask(&firmware()).is_ok());
    computer.sets_lighting(None, Setting::On);
    let on = Err(SendError::InUse(InUse::WindowsLighting));
    assert_eq!(port.ask(&firmware()), on);
    computer.sets_lighting(None, Setting::NotSet);
    drop(port);
    drop(lease);
    let again = computer.devices().lease(DEVICE).unwrap();
    assert!(open(&again, Group::Look).is_err());
}

#[test]
fn the_settings_of_dynamic_lighting_can_be_told() {
    let mouse = with_lamps();
    let computer = computer(&mouse);
    computer.sets_lighting(Some(DEVICE), Setting::Off);
    let told = Lighting {
        all: Setting::NotSet,
        this: Setting::Off,
    };
    assert_eq!(computer.devices().lighting(DEVICE), Ok(vec![told]));
    let without = Computer::with(&[self::mouse()]);
    assert_eq!(without.lighting(DEVICE), Ok(Vec::new()));
}

#[test]
fn a_port_can_look_who_has_the_device_without_sending_anything() {
    let mouse = mouse();
    let computer = computer(&mouse);
    let mut port = asking(&computer);
    assert_eq!(port.look(), Ok(()));
    computer.starts("RazerAppEngine.exe");
    assert_eq!(port.look(), Err(SendError::InUse(synapse())));
    computer.ends("RazerAppEngine.exe");
    assert_eq!(port.look(), Ok(()));
    assert_eq!(mouse.steps(), 0);
}

#[test]
fn a_port_of_a_device_that_was_unplugged_stays_dead_when_it_is_plugged_in_again() {
    let mouse = mouse();
    let mut port = asking(&computer(&mouse));
    mouse.unplug();
    mouse.plug_in();
    let gone = Err(SendError::Failed(Failure::Gone));
    assert_eq!(port.look(), gone);
    assert_eq!(port.ask(&firmware()).err(), gone.err());
    assert_eq!(mouse.sent().len(), 0);
    assert!(asking(&computer(&mouse)).ask(&firmware()).is_ok());
}

#[test]
fn a_lease_knows_who_kept_it_from_opening_without_a_new_list() {
    let mouse = with_lamps();
    let computer = computer(&mouse);
    computer.sets_lighting(None, Setting::Off);
    let lease = lease(&computer);
    assert_eq!(lease.still_in_use(), None);
    computer.starts("RazerAppEngine.exe");
    assert!(open(&lease, Group::Look).is_err());
    let lists = computer.lists();
    assert_eq!(lease.still_in_use(), Some(synapse()));
    computer.ends("RazerAppEngine.exe");
    computer.sets_lighting(None, Setting::On);
    assert_eq!(lease.still_in_use(), Some(InUse::WindowsLighting));
    computer.sets_lighting(None, Setting::Off);
    assert_eq!(lease.still_in_use(), None);
    assert_eq!(computer.lists(), lists);
}

#[test]
fn lamps_that_could_not_be_read_have_to_be_listed_again() {
    let mouse = mouse();
    mouse.hides_its_lamps();
    let computer = computer(&mouse);
    let lease = lease(&computer);
    let unknown = InUse::UnknownLighting(Failure::Unreadable);
    let refused = open(&lease, Group::Look).err();
    assert_eq!(refused, Some(NotOpened::InUse(unknown)));
    assert_eq!(lease.still_in_use(), None);
}
