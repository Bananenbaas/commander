// SPDX-License-Identifier: GPL-2.0-or-later

use wire::{Hello, Level, Nothing, Order, State, Unit, Use, Wanted};

use crate::search_tests::{Search, count};
use crate::world_tests::{Chance, Hand, can_save};

const GEN: u64 = 2;

struct Told(Search);

impl Told {
    fn new() -> Self {
        let mut search = Search::new(Chance(1), true);
        (search.pc.trouble, search.in_a_hurry) = (0, false);
        let hello = Hello {
            protocol: 1,
            log: Level::Error,
            families: vec!["pad".into()],
        };
        search.calls(Order::Hello(hello), None).unwrap();
        search.goes_well(1).unwrap();
        for unit in [1, 2] {
            search.uses(Unit::new(unit).unwrap()).unwrap();
        }
        search.goes_well(1).unwrap();
        let mut told = Self(search);
        assert_eq!(told.state(), State::Ready);
        told.calls(Order::Apply(wanted(1)));
        told.0.goes_well(1).unwrap();
        told
    }

    fn of(&self) -> Use {
        let unit = Unit::new(2).unwrap();
        assert!(can_save(self.0.units[&unit].usb));
        Use {
            unit,
            r#gen: count(GEN),
        }
    }

    fn state(&self) -> State {
        self.0.units[&self.of().unit].said.as_ref().unwrap().state
    }

    fn rev(&self) -> Option<u64> {
        let said = self.0.units[&self.of().unit].said.as_ref();
        said.unwrap().rev.map(wire::Count::get)
    }

    fn calls(&mut self, order: Order) -> u64 {
        let of = self.of();
        if let Order::Apply(wanted) | Order::Save(wanted) = &order {
            self.0.rev = wanted.rev.get();
        }
        if let Order::Apply(wanted) = &order {
            self.0.units.get_mut(&of.unit).unwrap().wanted = Some(wanted.rev);
        }
        self.0.calls(order, Some(of)).unwrap();
        self.0.id
    }

    fn waits(&self, id: u64) -> bool {
        self.0.calls.contains_key(&id)
    }

    fn number(&self) -> u64 {
        let of = self.of();
        let mut hands = self.0.hands.iter();
        *hands.find(|(_, hand)| hand.of == of).unwrap().0
    }

    fn works_until(&mut self, is_so: impl Fn(&Hand) -> bool) {
        let number = self.number();
        for _ in 0..20 {
            if is_so(&self.0.hands[&number]) {
                return;
            }
            self.0.works(number).unwrap();
        }
        panic!("the thread never came so far");
    }

    fn ends_well(mut self) {
        self.0.goes_well(4).unwrap();
        self.0.ends_well().unwrap();
    }
}

fn wanted(rev: u64) -> Wanted {
    Wanted {
        rev: count(rev),
        parts: Vec::new(),
    }
}

#[test]
fn a_save_that_no_thread_began_is_called_off_by_a_release() {
    let mut told = Told::new();
    let save = told.calls(Order::Save(wanted(2)));
    let release = told.calls(Order::Release(Nothing {}));
    assert!(!told.waits(save) && told.waits(release));
    told.0.goes_well(1).unwrap();
    assert!(told.0.writes.is_empty() && !told.waits(release));
    told.ends_well();
}

#[test]
fn a_write_that_was_begun_keeps_its_call_and_its_device_when_it_is_unplugged() {
    let mut told = Told::new();
    let save = told.calls(Order::Save(wanted(2)));
    told.works_until(|hand| hand.doing.is_some());
    told.0.pc.things[1].plugs(0, false);
    told.0
        .calls(Order::DevicesChanged(Nothing {}), None)
        .unwrap();
    for _ in 0..3 {
        told.0.lists().unwrap();
        told.0.passes(100).unwrap();
    }
    assert_eq!(told.0.units.len(), 1);
    told.0.calls(Order::Ping(Nothing {}), None).unwrap();
    told.0.calls(Order::Sleep(Nothing {}), None).unwrap();
    let sleep = told.0.id;
    assert!(told.waits(save) && told.waits(sleep));
    told.0.goes_well(1).unwrap();
    assert!(!told.waits(save) && !told.waits(sleep));
    told.ends_well();
}

#[test]
fn a_wake_answers_the_frame_that_a_newer_one_takes_the_place_of() {
    let mut told = Told::new();
    let older = told.calls(Order::Apply(wanted(2)));
    let newer = told.calls(Order::Apply(wanted(3)));
    assert!(told.waits(older) && told.waits(newer));
    told.0.wakes().unwrap();
    assert!(!told.waits(older) && told.waits(newer));
    told.0.goes_well(1).unwrap();
    assert!(!told.waits(newer));
    assert_eq!(told.rev(), Some(3));
    told.ends_well();
}

#[test]
fn a_success_that_comes_too_late_does_not_make_the_device_ready() {
    let mut told = Told::new();
    told.calls(Order::Apply(wanted(2)));
    told.works_until(|hand| hand.done.is_some());
    told.0.passes(1000).unwrap();
    assert_eq!(told.state(), State::Silent);
    let number = told.number();
    told.0.works(number).unwrap();
    assert_eq!(told.state(), State::Silent);
    told.0.works(number).unwrap();
    told.0.passes(1000).unwrap();
    assert!(told.0.hands.len() == 1);
    told.0.goes_well(2).unwrap();
    assert_eq!((told.state(), told.rev()), (State::Ready, Some(2)));
    told.ends_well();
}

#[test]
fn the_same_settings_twice_are_shown_once_and_both_are_answered() {
    let mut told = Told::new();
    let first = told.calls(Order::Apply(wanted(2)));
    let second = told.calls(Order::Apply(wanted(2)));
    told.works_until(|hand| hand.done.is_some());
    let number = told.number();
    told.0.works(number).unwrap();
    assert!(!told.waits(first) && !told.waits(second));
    told.ends_well();
}

#[test]
fn a_save_that_waits_during_a_wake_still_goes_before_newer_settings() {
    let mut told = Told::new();
    told.calls(Order::Apply(wanted(2)));
    told.works_until(|hand| hand.doing.is_some());
    let save = told.calls(Order::Save(wanted(3)));
    told.calls(Order::Apply(wanted(4)));
    told.0.wakes().unwrap();
    told.0.goes_well(2).unwrap();
    assert!(!told.waits(save) && told.0.writes[&count(3)].stored);
    assert_eq!(told.rev(), Some(4));
    told.ends_well();
}
