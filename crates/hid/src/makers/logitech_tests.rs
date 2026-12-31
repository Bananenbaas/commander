// SPDX-License-Identifier: GPL-2.0-or-later

use std::time::Instant;

use super::logitech::{BATTERY, FIRMWARE, Given, Hidpp, LIST, ROOT};
use super::{Effect, Rule, of_the_maker};
use crate::{Kind, Packet, Program};

const OTHER: u16 = 0x8100;

fn named(name: u16, function: u8, parameters: &[u8]) -> Packet {
    let mut bytes = vec![0x11, 0, 0, function << 4];
    bytes.extend(parameters);
    bytes.resize(20, 0);
    Packet::named(name, Kind::Output, bytes)
}

fn at_place(feature: u16, place: u8) -> Given {
    Given {
        feature,
        place,
        kind: 0,
        version: 6,
    }
}

fn knows_all(slot: Option<u8>) -> Hidpp {
    Hidpp {
        heard_at: Some(Instant::now()),
        knows_the_list: true,
        given: Some(at_place(FIRMWARE, 2)),
        proven: vec![at_place(FIRMWARE, 2), at_place(BATTERY, 8)],
        ..Hidpp::at(slot)
    }
}

fn good() -> Vec<Packet> {
    vec![
        named(ROOT, 0, &[0x00, 0x01]),
        named(ROOT, 0, &[0x00, 0x03]),
        named(ROOT, 0, &[0x10, 0x04]),
        named(LIST, 1, &[]),
        named(FIRMWARE, 1, &[0]),
        named(FIRMWARE, 1, &[1]),
        named(FIRMWARE, 1, &[2]),
        named(BATTERY, 1, &[]),
    ]
}

fn finished(rule: &mut Hidpp, packet: &Packet) -> Option<Packet> {
    rule.finish(packet).map(|(packet, _)| packet)
}

fn answered(sent: &Packet, parameters: &[u8]) -> Vec<u8> {
    let mut answer = sent.bytes()[..4].to_vec();
    answer.extend(parameters);
    answer.resize(20, 0);
    answer
}

fn talks(rule: &mut Hidpp, packet: &Packet, parameters: &[u8]) {
    if let Some(sent) = finished(rule, packet) {
        rule.came_in(Some(&sent), &answered(&sent, parameters));
    }
}

fn steps() -> [(Packet, [u8; 4]); 3] {
    [
        (named(ROOT, 0, &[0x00, 0x01]), [1, 0, 2, 0]),
        (named(ROOT, 0, &[0x00, 0x03]), [2, 0, 6, 0]),
        (named(LIST, 1, &[]), [0, 3, 0, 6]),
    ]
}

fn proven(slot: Option<u8>) -> Hidpp {
    let mut rule = Hidpp::at(slot);
    for (packet, parameters) in steps() {
        talks(&mut rule, &packet, &parameters);
    }
    rule
}

fn is_open(rule: &mut Hidpp, packet: &Packet) -> bool {
    rule.finish(packet).is_some()
}

fn where_is(feature: u16) -> Packet {
    named(ROOT, 0, &feature.to_be_bytes())
}

fn firmware() -> Packet {
    named(FIRMWARE, 1, &[])
}

#[test]
fn four_functions_of_all_features_are_open_and_all_four_only_ask() {
    let mut open = Vec::new();
    for name in 0..=u16::MAX {
        let mut rule = knows_all(None);
        for function in 0..16 {
            for parameters in [[0, 0], [0, 3]] {
                let packet = named(name, function, &parameters);
                if let Some((_, effect)) = rule.finish(&packet) {
                    assert_eq!(effect, Effect::Asks);
                    open.push((name, function));
                }
            }
        }
    }
    assert_eq!(open, [(ROOT, 0), (LIST, 1), (FIRMWARE, 1), (BATTERY, 1)]);
}

#[test]
fn a_function_that_changes_something_stays_closed_also_at_a_proven_place() {
    for (name, functions) in [
        (0x8100, vec![1, 3, 6, 7, 8]),
        (0x2201, vec![3]),
        (0x8060, vec![2]),
        (0x8071, vec![1, 5, 7, 8]),
        (0x8101, vec![2, 3, 6]),
    ] {
        let mut rule = knows_all(None);
        rule.proven.push(at_place(name, 10));
        rule.given = Some(at_place(name, 10));
        for function in functions {
            assert!(!is_open(&mut rule, &named(name, function, &[])));
            for other in [ROOT, FIRMWARE, BATTERY]
                .into_iter()
                .filter(|_| function > 1)
            {
                assert!(!is_open(&mut rule, &named(other, function, &[])));
            }
        }
    }
}

#[test]
fn the_rule_fills_in_the_slot_the_place_and_the_number_of_the_program() {
    for (slot, to) in [(None, 0xff), (Some(1), 0x01)] {
        let mut rule = knows_all(slot);
        let expected: [&[u8]; 8] = [
            &[0x11, to, 0x00, 0x05, 0x00, 0x01],
            &[0x11, to, 0x00, 0x04, 0x00, 0x03],
            &[0x11, to, 0x00, 0x03, 0x10, 0x04],
            &[0x11, to, 0x01, 0x16, 0x02],
            &[0x11, to, 0x02, 0x15, 0x00],
            &[0x11, to, 0x02, 0x15, 0x01],
            &[0x11, to, 0x02, 0x15, 0x02],
            &[0x11, to, 0x08, 0x15],
        ];
        for (packet, expected) in good().iter().zip(expected) {
            let sent = finished(&mut rule, packet).unwrap();
            let mut expected = expected.to_vec();
            expected.resize(20, 0);
            assert_eq!(sent.bytes(), expected);
            assert_eq!((sent.kind(), sent.name()), (Kind::Output, packet.name()));
            assert!(!is_open(&mut rule, &sent), "{sent:02x?}");
        }
    }
}

#[test]
fn nothing_is_open_in_a_slot_where_nobody_saw_a_device() {
    for slot in (0..=u8::MAX).filter(|&slot| slot != 1) {
        let mut rule = knows_all(Some(slot));
        assert!(good().iter().all(|packet| !is_open(&mut rule, packet)));
    }
}

#[test]
fn a_good_packet_with_one_other_byte_is_closed_or_another_good_one() {
    let good = good();
    for packet in &good {
        for at in 0..20 {
            let mut rule = knows_all(None);
            for value in 0..=u8::MAX {
                let mut bytes = packet.bytes().to_vec();
                bytes[at] = value;
                let changed = Packet::named(packet.name().unwrap(), Kind::Output, bytes);
                let open = is_open(&mut rule, &changed);
                assert_eq!(open, good.contains(&changed), "{changed:02x?}");
            }
        }
    }
}

#[test]
fn a_packet_without_a_name_of_another_kind_or_length_is_closed() {
    let mut rule = knows_all(None);
    for packet in good() {
        let (name, bytes) = (packet.name().unwrap(), packet.bytes().to_vec());
        assert!(!is_open(
            &mut rule,
            &Packet::new(Kind::Output, bytes.clone())
        ));
        assert!(!is_open(
            &mut rule,
            &Packet::named(name, Kind::Feature, bytes.clone())
        ));
        for length in [0, 4, 7, 19, 21, 64] {
            let mut other = bytes.clone();
            other.resize(length, 0);
            assert!(!is_open(
                &mut rule,
                &Packet::named(name, Kind::Output, other)
            ));
        }
    }
}

#[test]
fn a_place_counts_only_after_both_answers() {
    for slot in [None, Some(1)] {
        let mut rule = Hidpp::at(slot);
        let [list, root, second] = steps();
        for (packet, parameters) in [list, root] {
            assert!(!is_open(&mut rule, &firmware()));
            assert!(!is_open(&mut rule, &second.0));
            talks(&mut rule, &packet, &parameters);
        }
        assert!(!is_open(&mut rule, &firmware()));
        talks(&mut rule, &second.0, &second.1);
        assert!(is_open(&mut rule, &firmware()));
        assert!(!is_open(&mut rule, &second.0));
        assert!(!is_open(&mut rule, &named(BATTERY, 1, &[])));
    }
}

#[test]
fn two_answers_that_do_not_agree_prove_nothing_and_end_it() {
    for second in [
        [0x81, 0x00, 0, 6],
        [0x10, 0x04, 0, 6],
        [0, 3, 0, 5],
        [0, 3, 0x40, 6],
        [0, 0, 0, 0],
    ] {
        let mut rule = Hidpp::at(None);
        let [list, root, last] = steps();
        for (packet, parameters) in [list, root, (last.0.clone(), second)] {
            talks(&mut rule, &packet, &parameters);
        }
        assert!(!is_open(&mut rule, &firmware()), "{second:02x?}");
        assert!(!is_open(&mut rule, &last.0), "{second:02x?}");
    }
}

#[test]
fn a_list_at_another_place_and_a_feature_that_is_not_there_end_it() {
    for (at, place) in [(0, 0), (0, 2), (0, 0xff), (1, 0)] {
        let mut rule = Hidpp::at(None);
        let mut steps = steps();
        steps[at].1[0] = place;
        for (packet, parameters) in &steps[..2] {
            talks(&mut rule, packet, parameters);
        }
        assert!(!is_open(&mut rule, &steps[2].0), "{at} {place}");
    }
}

#[test]
fn a_list_that_turns_out_to_be_elsewhere_ends_what_was_proven() {
    for place in [0, 2, 0xff] {
        let mut rule = proven(None);
        assert!(is_open(&mut rule, &firmware()));
        talks(&mut rule, &named(ROOT, 0, &[0, 1]), &[place, 0, 2]);
        assert!(!is_open(&mut rule, &firmware()), "{place}");
    }
}

#[test]
fn an_answer_of_another_length_is_no_answer() {
    for length in [4, 7, 19, 21, 64] {
        for at in 0..3 {
            let mut rule = Hidpp::at(None);
            for (step, (packet, parameters)) in steps().iter().enumerate() {
                let Some(sent) = finished(&mut rule, packet) else {
                    continue;
                };
                let mut answer = answered(&sent, parameters);
                if step == at {
                    answer.resize(length, 0);
                }
                rule.came_in(Some(&sent), &answer);
            }
            assert!(!is_open(&mut rule, &firmware()), "{length} {at}");
        }
    }
}

#[test]
fn a_feature_that_is_asked_for_again_has_to_be_proven_again() {
    let mut rule = proven(None);
    let [_, (root, parameters), second] = steps();
    talks(&mut rule, &root, &parameters);
    assert!(!is_open(&mut rule, &firmware()));
    talks(&mut rule, &second.0, &second.1);
    assert!(is_open(&mut rule, &firmware()));
}

#[test]
fn the_battery_is_proven_beside_the_firmware() {
    let mut rule = proven(Some(1));
    talks(&mut rule, &named(ROOT, 0, &[0x10, 0x04]), &[8, 0, 5]);
    assert!(is_open(&mut rule, &firmware()));
    talks(&mut rule, &named(LIST, 1, &[]), &[0x10, 0x04, 0, 5]);
    assert!(is_open(&mut rule, &firmware()));
    assert!(is_open(&mut rule, &named(BATTERY, 1, &[])));
}

#[test]
fn after_forgetting_everything_starts_over() {
    for known in 0..=3 {
        let mut rule = Hidpp::at(None);
        for (packet, parameters) in &steps()[..known] {
            talks(&mut rule, packet, parameters);
        }
        rule.forget();
        assert!(!is_open(&mut rule, &firmware()));
        assert!(!is_open(&mut rule, &named(LIST, 1, &[])));
    }
}

fn with_a_foreign_one(foreign: &[u8], at: usize, before: bool) -> Hidpp {
    let mut rule = Hidpp::at(None);
    for (step, (packet, parameters)) in steps().iter().enumerate() {
        let Some(sent) = finished(&mut rule, packet) else {
            continue;
        };
        if step == at && before {
            rule.came_in(Some(&sent), foreign);
        }
        rule.came_in(Some(&sent), &answered(&sent, parameters));
        if step == at && !before {
            rule.came_in(None, foreign);
        }
    }
    rule
}

#[test]
fn one_foreign_answer_with_our_number_at_any_moment_ends_it() {
    for id in 3..=6 {
        for foreign in [
            vec![0x11, 0xff, 0x0a, 0x10 | id, 2],
            vec![0x11, 0xff, 0x07, id],
            vec![0x11, 0x01, 0x00, id, 2, 0, 6],
            vec![0x10, 0xff, 0x8f, 0x02, 0x10 | id, 9, 0],
            vec![0x11, 0xff, 0xff, 0x02, 0x10 | id, 8],
        ] {
            let mut long = foreign.clone();
            long.resize(20, 0);
            for (at, before) in (0..3).flat_map(|at| [(at, true), (at, false)]) {
                for report in [&foreign, &long] {
                    let mut rule = with_a_foreign_one(report, at, before);
                    let open = is_open(&mut rule, &firmware());
                    assert!(!open, "{report:02x?} {at} {before}");
                }
            }
        }
    }
}

#[test]
fn the_answer_to_our_question_counts_once() {
    let mut rule = proven(None);
    let sent = finished(&mut rule, &firmware()).unwrap();
    let answer = answered(&sent, &[1]);
    rule.came_in(Some(&sent), &answer);
    assert!(is_open(&mut rule, &firmware()));
    rule.came_in(Some(&sent), &answer);
    rule.came_in(Some(&sent), &answer);
    assert!(!is_open(&mut rule, &firmware()));
}

#[test]
fn an_answer_to_where_one_feature_is_never_counts_for_another() {
    let wanted = [LIST, FIRMWARE, BATTERY];
    for (asked, late) in wanted.iter().flat_map(|one| wanted.map(|two| (*one, two))) {
        if asked == late {
            continue;
        }
        let mut rule = proven(None);
        let old = finished(&mut rule, &where_is(late)).unwrap();
        let sent = finished(&mut rule, &where_is(asked)).unwrap();
        rule.came_in(Some(&sent), &answered(&old, &[1, 0, 6]));
        assert!(!is_open(&mut rule, &named(LIST, 1, &[])), "{asked} {late}");
        assert!(!is_open(&mut rule, &firmware()), "{asked} {late}");
    }
}

#[test]
fn late_answers_of_our_own_never_lead_to_another_place() {
    let mut rule = Hidpp::at(None);
    let list = named(LIST, 1, &[]);
    talks(&mut rule, &where_is(LIST), &[1, 0, 2]);
    let first = finished(&mut rule, &where_is(FIRMWARE)).unwrap();
    talks(&mut rule, &where_is(BATTERY), &[8, 0, 6]);
    let second = finished(&mut rule, &list).unwrap();
    let again = finished(&mut rule, &where_is(BATTERY)).unwrap();
    rule.came_in(Some(&again), &answered(&first, &[9, 0, 6]));
    if let Some(third) = finished(&mut rule, &list) {
        rule.came_in(Some(&third), &answered(&second, &[0x10, 0x04, 0, 6]));
    }
    assert!(!is_open(&mut rule, &named(BATTERY, 1, &[])));
}

#[test]
fn an_answer_to_a_program_with_another_number_changes_nothing() {
    for id in (0..16).filter(|id| !(3..=6).contains(id)) {
        for foreign in [
            vec![0x11, 0xff, 0x00, id, 9],
            vec![0x11, 0xff, 0x01, 0x10 | id, 0x81],
            vec![0x10, 0xff, 0x8f, 0x05, 0x10 | id, 9, 0],
            vec![0x11, 0xff, 0xff, 0x06, 0x10 | id, 8],
            vec![0x11, 0xff],
            vec![],
        ] {
            for (at, before) in (0..3).flat_map(|at| [(at, true), (at, false)]) {
                let mut rule = with_a_foreign_one(&foreign, at, before);
                assert!(is_open(&mut rule, &firmware()), "{foreign:02x?}");
            }
        }
    }
}

#[test]
fn two_foreign_answers_that_agree_never_lead_to_another_place() {
    let root = [&[0x11, 0xff, 0x00, 0x04, 10, 0, 6][..], &[0; 13]].concat();
    let list = [&[0x11, 0xff, 0x01, 0x16, 0, 3, 0, 6][..], &[0; 12]].concat();
    let queues: [Vec<&[u8]>; 5] = [
        vec![],
        vec![&root],
        vec![&list],
        vec![&root, &list],
        vec![&list, &root],
    ];
    let mut opened = 0;
    for world in 0..5_usize.pow(3) * 8 {
        let mut rule = Hidpp::at(None);
        let mut waiting: Vec<Vec<u8>> = Vec::new();
        let mut left = world;
        for (packet, parameters) in steps().iter().chain([&(firmware(), [0; 4])]) {
            for old in waiting.drain(..) {
                rule.came_in(None, &old);
            }
            let Some(sent) = finished(&mut rule, packet) else {
                break;
            };
            if packet.name() == Some(FIRMWARE) {
                assert_eq!(sent.bytes()[2], 2, "{world}");
                opened += 1;
                break;
            }
            let (foreign, ours_first) = (&queues[left % 5], left / 5 % 2 == 0);
            left /= 10;
            waiting.extend(foreign.iter().map(|one| one.to_vec()));
            let at = if ours_first { 0 } else { waiting.len() };
            waiting.insert(at, answered(&sent, parameters));
            let is_it = |one: &Vec<u8>| one[..4] == sent.bytes()[..4];
            let read = waiting.iter().position(is_it).unwrap();
            for one in waiting.drain(..=read) {
                rule.came_in(Some(&sent), &one);
            }
        }
    }
    assert_eq!(opened, 8);
}

#[test]
fn a_lie_about_the_place_is_found_by_the_second_question() {
    let mut rule = Hidpp::at(None);
    let [list, (root, _), (second, _)] = steps();
    talks(&mut rule, &list.0, &list.1);
    talks(&mut rule, &root, &[10, 0, 6]);
    let sent = finished(&mut rule, &second).unwrap();
    assert_eq!(sent.bytes()[4], 10);
    let [high, low] = OTHER.to_be_bytes();
    rule.came_in(Some(&sent), &answered(&sent, &[high, low, 0, 6]));
    assert!(!is_open(&mut rule, &firmware()));
}

#[test]
fn g_hub_is_known_by_two_names_and_not_by_what_stays_behind() {
    let g_hub = *of_the_maker("g-hub").unwrap();
    for (file, counts) in [
        ("lghub.exe", true),
        ("LGHUB_Agent.exe", true),
        ("lghub_updater.exe", false),
        ("logi_lamparray_service.exe", false),
    ] {
        let found = Program::running(&[file.to_string()], &[g_hub]);
        assert_eq!(!found.is_empty(), counts, "{file}");
    }
}
