// SPDX-License-Identifier: GPL-2.0-or-later

use wire::{Changed, Code, Hello, Level, Nothing, Order, State, Unit, Use, Wanted};

use crate::job::Done;
use crate::maker::{Halt, Until, Values, What};
use crate::router::Incoming;
use crate::search_tests::{Search, count};
use crate::world_tests::{Chance, Hand, can_save, has_unknown_firmware};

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
            skip: Vec::new(),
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
        .calls(Order::DevicesChanged(Changed::default()), None)
        .unwrap();
    for _ in 0..3 {
        told.0.lists().unwrap();
        told.0.passes(100).unwrap();
    }
    assert_eq!(told.0.units.len(), 2);
    told.0.calls(Order::Ping(Nothing {}), None).unwrap();
    told.0.calls(Order::Sleep(Nothing {}), None).unwrap();
    let sleep = told.0.id;
    told.0.asleep = true;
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
    told.0.passes(0).unwrap();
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
    told.0.goes_well(3).unwrap();
    assert!(!told.waits(save) && told.0.writes[&count(3)].stored);
    assert_eq!(told.rev(), Some(4));
    told.ends_well();
}

fn plugged_in_again(told: &mut Told) -> Unit {
    let number = told.number();
    told.0.pc.things[1].plugs(0, false);
    lists(told);
    told.0.pc.things[1].plugs(0, true);
    lists(told);
    let unit = *told.0.units.last_key_value().unwrap().0;
    assert!(told.0.hands[&number].of.unit != unit);
    told.0.uses(unit).unwrap();
    unit
}

fn lists(told: &mut Told) {
    told.0.passes(250).unwrap();
    let changed = Order::DevicesChanged(Changed::default());
    told.0.calls(changed, None).unwrap();
    for _ in 0..2 {
        told.0.lists().unwrap();
    }
}

fn says(told: &Told, unit: Unit) -> State {
    told.0.units[&unit].said.as_ref().unwrap().state
}

#[test]
fn a_device_that_waits_for_its_old_thread_is_silent_after_a_second_whatever_the_list_says() {
    let mut told = Told::new();
    let unit = plugged_in_again(&mut told);
    assert_eq!(says(&told, unit), State::Opening);
    for _ in 0..5 {
        told.0.pc.things[1].hides_or_shows_a_part(0);
        lists(&mut told);
    }
    assert_eq!(says(&told, unit), State::Silent);
    told.ends_well();
}

#[test]
fn a_device_whose_old_connection_never_closes_is_silent_at_once() {
    let mut told = Told::new();
    let number = told.number();
    let unit = plugged_in_again(&mut told);
    let of = Use {
        unit,
        r#gen: count(told.0.r#gen),
    };
    told.0.calls(Order::Apply(wanted(2)), Some(of)).unwrap();
    let apply = told.0.id;
    assert!(told.waits(apply));
    told.0.pc.things[1].left_open = 1;
    told.0.works(number).unwrap();
    assert!(!told.waits(apply));
    assert_eq!(says(&told, unit), State::Silent);
    told.0.calls(Order::Apply(wanted(3)), Some(of)).unwrap();
    assert!(!told.waits(told.0.id));
    let release = Order::Release(Nothing {});
    told.0.calls(release, Some(of)).unwrap();
    assert_eq!(says(&told, unit), State::StillStopping);
}

#[test]
fn a_paused_device_stays_paused_when_it_gets_the_settings_it_waited_for() {
    let mut told = Told::new();
    told.calls(Order::Apply(wanted(2)));
    let number = told.number();
    let no = Halt {
        what: What::Refused(Vec::new(), Until::OtherSettings),
        why: "a test".into(),
    };
    let done = Done {
        result: Err(no),
        values: Values::default(),
    };
    told.0.happens(Some(Incoming::Done(number, done))).unwrap();
    assert_eq!(told.state(), State::Refused);
    told.calls(Order::Pause(Nothing {}));
    let apply = told.calls(Order::Apply(wanted(3)));
    assert!(!told.waits(apply));
    assert_eq!(told.state(), State::Paused);
}

#[test]
fn a_thread_that_has_to_end_still_tells_that_the_device_is_only_read() {
    let mut told = Told::new();
    let unit = Unit::new(3).unwrap();
    assert!(has_unknown_firmware(told.0.units[&unit].usb));
    told.0.uses(unit).unwrap();
    told.0.goes_well(1).unwrap();
    assert_eq!(says(&told, unit), State::Ready);
    let of = |told: &Told| Use {
        unit,
        r#gen: count(told.0.units[&unit].r#gen),
    };
    let release = Order::Release(Nothing {});
    told.0.calls(release, Some(of(&told))).unwrap();
    told.0.goes_well(1).unwrap();
    told.0.uses(unit).unwrap();
    let of = of(&told);
    let mut hands = told.0.hands.iter();
    let number = *hands.find(|(_, hand)| hand.of == of).unwrap().0;
    while told.0.hands[&number].doing.is_none() {
        told.0.works(number).unwrap();
    }
    told.0.calls(Order::Apply(wanted(2)), Some(of)).unwrap();
    let apply = told.0.id;
    told.0.wakes().unwrap();
    assert!(told.waits(apply));
    while told.0.hands[&number].done.is_none() {
        told.0.works(number).unwrap();
    }
    told.0.works(number).unwrap();
    assert_eq!(told.0.failed.get(&apply), Some(&Code::NotAllowed));
    told.0.goes_well(1).unwrap();
    assert_eq!(says(&told, unit), State::Ready);
    told.ends_well();
}

fn says_no(told: &mut Told) {
    told.works_until(|hand| hand.doing.is_some());
    let number = told.number();
    let hand = told.0.hands.get_mut(&number).unwrap();
    hand.fate = Some(What::Refused(Vec::new(), Until::OtherSettings));
    told.works_until(|hand| hand.done.is_some());
    told.0.works(number).unwrap();
}

#[test]
fn a_second_one_that_comes_while_the_device_opens_again_closes_it() {
    let mut told = Told::new();
    let number = told.number();
    told.0.pc.things[1].plugs(1, true);
    lists(&mut told);
    assert_eq!(told.state(), State::Refused);
    told.0.works(number).unwrap();
    assert!(!told.0.hands.contains_key(&number));
    told.0.pc.things[1].plugs(1, false);
    for _ in 0..2 {
        told.0.passes(1000).unwrap();
    }
    told.works_until(|hand| hand.done.is_some());
    assert!(told.0.hands[&told.number()].open.is_some());
    told.0.pc.things[1].plugs(1, true);
    lists(&mut told);
    told.0.goes_well(3).unwrap();
    assert_eq!((told.state(), told.rev()), (State::Refused, None));
    assert!(
        told.0
            .hands
            .values()
            .all(|hand| hand.of != told.of() || hand.open.is_none())
    );
    told.ends_well();
}

#[test]
fn newer_settings_are_shown_when_the_device_says_no_to_older_ones() {
    let mut told = Told::new();
    let older = told.calls(Order::Apply(wanted(2)));
    told.works_until(|hand| hand.doing.is_some());
    let newer = told.calls(Order::Apply(wanted(3)));
    says_no(&mut told);
    assert_eq!(told.0.failed.get(&older), Some(&Code::Refused));
    assert!(told.waits(newer));
    told.0.goes_well(1).unwrap();
    assert!(!told.waits(newer) && !told.0.failed.contains_key(&newer));
    assert_eq!((told.state(), told.rev()), (State::Ready, Some(3)));
    told.ends_well();
}

#[test]
fn a_save_that_waits_behind_a_refused_frame_still_goes_before_newer_settings() {
    let mut told = Told::new();
    told.calls(Order::Apply(wanted(2)));
    told.works_until(|hand| hand.doing.is_some());
    let save = told.calls(Order::Save(wanted(3)));
    let newer = told.calls(Order::Apply(wanted(4)));
    says_no(&mut told);
    assert!(told.waits(save) && told.waits(newer));
    told.0.goes_well(1).unwrap();
    assert!(!told.waits(save) && told.0.writes[&count(3)].stored);
    assert_eq!((told.state(), told.rev()), (State::Ready, Some(4)));
    told.ends_well();
}

#[test]
fn the_wanted_settings_come_back_when_the_device_says_no_to_a_save() {
    let mut told = Told::new();
    let save = told.calls(Order::Save(wanted(2)));
    says_no(&mut told);
    assert_eq!(told.0.failed.get(&save), Some(&Code::Failed));
    told.0.goes_well(1).unwrap();
    assert_eq!((told.state(), told.rev()), (State::Ready, Some(1)));
    told.ends_well();
}

#[test]
fn a_save_does_not_wait_for_a_device_that_says_no_before_it_got_settings() {
    let mut told = Told::new();
    told.calls(Order::Apply(wanted(2)));
    told.works_until(|hand| hand.doing.is_some());
    let save = told.calls(Order::Save(wanted(3)));
    let newer = told.calls(Order::Apply(wanted(4)));
    let number = told.number();
    told.0.wakes().unwrap();
    for _ in 0..10 {
        if told.0.hands.contains_key(&number) {
            told.0.works(number).unwrap();
        }
    }
    assert!(told.number() != number);
    says_no(&mut told);
    assert_eq!(told.0.failed.get(&save), Some(&Code::Refused));
    assert!(told.waits(newer));
    told.0.goes_well(1).unwrap();
    assert_eq!((told.state(), told.rev()), (State::Ready, Some(4)));
    told.ends_well();
}

#[test]
fn a_device_that_says_no_to_the_newest_settings_waits_for_others() {
    let mut told = Told::new();
    let apply = told.calls(Order::Apply(wanted(2)));
    says_no(&mut told);
    assert_eq!(told.0.failed.get(&apply), Some(&Code::Refused));
    told.0.goes_well(60).unwrap();
    assert_eq!((told.state(), told.rev()), (State::Refused, None));
    told.calls(Order::Apply(wanted(3)));
    told.0.goes_well(1).unwrap();
    assert_eq!((told.state(), told.rev()), (State::Ready, Some(3)));
    told.ends_well();
}
