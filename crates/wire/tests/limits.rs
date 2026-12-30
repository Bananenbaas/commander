// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use std::time::{Duration, Instant};

use wire::{Code, Count, Pace, Unit, Units, Use, limits};

fn of(unit: Unit, number: u64) -> Use {
    Use {
        unit,
        r#gen: Count::new(number).unwrap(),
    }
}

#[test]
fn a_pace_lets_no_more_through_in_any_second() {
    let start = Instant::now();
    let at = |ms| start + Duration::from_millis(ms);
    let mut pace = Pace::new(3);
    let let_through: Vec<u64> = [0, 900, 950, 990, 999, 1000, 1001, 1899, 1900, 1950]
        .into_iter()
        .filter(|ms| pace.lets(at(*ms)))
        .collect();
    assert_eq!(let_through, [0, 900, 950, 1000, 1900, 1950]);
}

#[test]
fn there_are_at_most_256_devices_and_a_number_never_comes_back() {
    let mut units = Units::new();
    let all: Vec<Unit> = (0..limits::UNITS).map(|_| units.add().unwrap()).collect();
    assert_eq!(all[0].to_string(), "u1");
    assert_eq!(units.add(), None);
    assert_eq!(units.count(), limits::UNITS);
    assert!(units.has(all[7]));
    units.remove(all[7]);
    assert!(!units.has(all[7]));
    assert_eq!(units.add().unwrap().to_string(), "u257");
}

#[test]
fn a_device_has_at_most_4_open_calls() {
    let mut units = Units::new();
    let (one, other) = (units.add().unwrap(), units.add().unwrap());
    for unit in [one, other] {
        assert_eq!(units.take(of(unit, 1)), Ok(()));
    }
    for _ in 0..limits::OPEN_CALLS {
        assert_eq!(units.start(of(one, 1)), Ok(()));
    }
    assert_eq!(units.start(of(one, 1)), Err(Code::Busy));
    assert_eq!(units.start(of(other, 1)), Ok(()));
    units.end(one);
    assert_eq!(units.start(of(one, 1)), Ok(()));
    units.end(Unit::new(99).unwrap());
}

#[test]
fn only_the_newest_use_of_a_device_that_is_there_may_call() {
    let mut units = Units::new();
    let unit = units.add().unwrap();
    assert_eq!(units.start(of(unit, 1)), Err(Code::NotAllowed));
    assert_eq!(units.take(of(unit, 2)), Ok(()));
    assert_eq!(units.take(of(unit, 2)), Err(Code::NotAllowed));
    assert_eq!(units.take(of(unit, 1)), Err(Code::NotAllowed));
    assert_eq!(units.start(of(unit, 1)), Err(Code::NotAllowed));
    assert_eq!(units.start(of(unit, 2)), Ok(()));
    assert_eq!(units.take(of(unit, 3)), Ok(()));
    assert_eq!(units.start(of(unit, 2)), Err(Code::NotAllowed));
    units.remove(unit);
    assert_eq!(units.start(of(unit, 3)), Err(Code::NotConnected));
    assert_eq!(units.take(of(unit, 4)), Err(Code::NotConnected));
}

#[test]
fn events_are_numbered_without_a_gap_also_over_two_uses() {
    let mut units = Units::new();
    let unit = units.add().unwrap();
    let next = |units: &mut Units| units.number(unit).unwrap().get();
    assert_eq!(next(&mut units), 1);
    units.take(of(unit, 1)).unwrap();
    assert_eq!(next(&mut units), 2);
    units.take(of(unit, 2)).unwrap();
    assert_eq!(next(&mut units), 3);
    units.remove(unit);
    assert_eq!(units.number(unit), None);
}

#[test]
fn a_press_too_many_is_left_out_but_leaves_a_gap() {
    let mut units = Units::new();
    let unit = units.add().unwrap();
    let now = Instant::now();
    for n in 1..=limits::PRESSES {
        assert_eq!(units.press(unit, now).unwrap().get(), n as u64);
    }
    assert_eq!(units.press(unit, now), None);
    let later = now + Duration::from_secs(1);
    let n = units.press(unit, later).unwrap().get();
    assert_eq!(n, limits::PRESSES as u64 + 2);
}
