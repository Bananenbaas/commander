// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;

use hid::Kind;

use super::{Exchange, Recording, of_the_maker};

const LIST: u16 = 0x0001;
const FIRMWARE: u16 = 0x0003;
const BATTERY: u16 = 0x1004;
const MEMORY: u16 = 0x8100;
const READS_IT: u8 = 5;
const WANTED: [u16; 3] = [LIST, FIRMWARE, BATTERY];
const LAST_PART: u8 = 2;
const UNIT: [usize; 4] = [5, 6, 7, 8];
const NOT_ASKED: &str = "not asked by us";

type Places = BTreeMap<u16, (u8, u8, u8)>;

fn feature(bytes: &[u8]) -> u16 {
    u16::from_be_bytes([bytes[0], bytes[1]])
}

fn function(exchange: &Exchange) -> (u8, u8) {
    (exchange.asked[2], exchange.asked[3] >> 4)
}

fn places(recording: &Recording) -> Places {
    let root = recording
        .exchanges
        .iter()
        .filter(|one| function(one) == (0, 0));
    root.map(|one| {
        let there = (one.got[4], one.got[5], one.got[6]);
        (feature(&one.asked[4..]), there)
    })
    .filter(|(feature, there)| WANTED.contains(feature) && there.0 != 0)
    .collect()
}

fn means(places: &Places, one: &Exchange) -> String {
    let (asked, got) = (&one.asked[4..], &one.got[4..]);
    let (place, function) = function(one);
    let mut all = places.iter();
    let there = all.find(|(_, there)| there.0 == place).map(|(one, _)| *one);
    match (there, function) {
        (None, 0) if place == 0 && WANTED.contains(&feature(asked)) => format!(
            "{:04x} is at place {}, type {:02x}, version {}",
            feature(asked),
            got[0],
            got[1],
            got[2]
        ),
        (Some(LIST), 1) if [FIRMWARE, BATTERY].contains(&feature(got)) => format!(
            "place {} is {:04x}, type {:02x}, version {}",
            asked[0],
            feature(got),
            got[2],
            got[3]
        ),
        (Some(FIRMWARE), 1) if asked[0] <= LAST_PART => part(got),
        (Some(BATTERY), 1) => format!("battery {}%, level {}, state {}", got[0], got[1], got[2]),
        _ => NOT_ASKED.into(),
    }
}

fn part(got: &[u8]) -> String {
    if got[0] != 0 {
        return format!("part of type {}", got[0]);
    }
    let name = String::from_utf8_lossy(&got[1..4]);
    format!(
        "main firmware {} {:02x}.{:02x}.{:02x}{:02x}, product {:04x}",
        name.trim(),
        got[4],
        got[5],
        got[6],
        got[7],
        feature(&got[9..])
    )
}

fn all() -> Vec<Recording> {
    let mut all = of_the_maker("logitech");
    all.sort_by(|one, other| one.path.cmp(&other.path));
    let paths: Vec<&str> = all.iter().map(|one| one.path.as_str()).collect();
    assert_eq!(
        paths,
        [
            "recordings/logitech-046d-c099-315.txt",
            "recordings/logitech-046d-c547-208.txt"
        ]
    );
    all
}

#[test]
fn every_recorded_answer_means_what_its_file_says() {
    let mut wrong = Vec::new();
    for recording in all() {
        let places = places(&recording);
        for one in &recording.exchanges {
            let means = means(&places, one);
            if means != one.means {
                wrong.push(format!("{}, line {}: {means}", recording.path, one.line));
            }
        }
    }
    assert_eq!(wrong, Vec::<String>::new());
}

#[test]
fn every_report_is_a_long_one_and_every_answer_repeats_its_question() {
    for recording in all() {
        for one in &recording.exchanges {
            assert_eq!(one.kind, Kind::Output);
            for report in [&one.asked, &one.got].into_iter().chain(&one.heard) {
                assert_eq!((report.len(), report[0]), (20, 0x11), "{one:?}");
                assert_eq!(report[1], one.asked[1], "{one:?}");
            }
            assert_eq!(one.got[..4], one.asked[..4], "{one:?}");
        }
    }
}

#[test]
fn an_answer_to_another_program_has_another_number_of_a_program() {
    let mut heard = BTreeMap::new();
    for recording in all() {
        for one in &recording.exchanges {
            for other in &one.heard {
                assert_ne!(other[3] & 0x0f, one.asked[3] & 0x0f, "{one:?}");
                *heard.entry(recording.path.clone()).or_insert(0) += 1;
            }
        }
    }
    assert_eq!(heard.into_values().collect::<Vec<i32>>(), [5]);
}

#[test]
fn the_root_and_the_list_say_the_same_about_a_feature() {
    let mut seen = 0;
    for recording in all() {
        let places = places(&recording);
        assert_eq!(places[&LIST].0, 1);
        let list = |one: &&Exchange| function(one) == (1, 1);
        for one in recording.exchanges.iter().filter(list) {
            let (got, place) = (&one.got[4..], one.asked[4]);
            if let Some(there) = places.get(&feature(got)) {
                assert_eq!((place, got[2], got[3]), *there, "{one:?}");
                seen += 1;
            }
        }
    }
    assert_eq!(seen, 5);
}

#[test]
fn the_first_part_of_type_zero_is_among_the_first_three_and_names_the_product() {
    for (recording, (at, product)) in all().iter().zip([(1, 0xc099), (2, 0x40b5)]) {
        let place = places(recording)[&FIRMWARE].0;
        let parts = |one: &&Exchange| function(one) == (place, 1);
        let mut parts = recording.exchanges.iter().filter(parts);
        let main = parts.find(|one| one.got[4] == 0).unwrap();
        assert_eq!((main.asked[4], feature(&main.got[13..])), (at, product));
    }
}

#[test]
fn no_recording_has_what_is_saved_in_the_memory_of_a_device() {
    let mut read = Vec::new();
    let mut have_one = 0;
    for recording in all() {
        let about_it =
            |one: &&Exchange| function(one) == (0, 0) && feature(&one.asked[4..]) == MEMORY;
        let Some(there) = recording.exchanges.iter().find(about_it) else {
            continue;
        };
        have_one += 1;
        let place = there.got[4];
        let reads = |one: &&Exchange| function(one) == (place, READS_IT);
        read.extend(recording.exchanges.iter().filter(reads).map(|one| one.line));
    }
    assert_eq!(have_one, 1);
    assert_eq!(read, Vec::<usize>::new());
}

#[test]
fn only_the_number_of_a_unit_is_hidden() {
    let mut seen = 0;
    for recording in all() {
        let place = places(&recording)[&FIRMWARE].0;
        for one in &recording.exchanges {
            let about_the_unit = function(one) == (place, 0);
            assert_eq!(one.hidden == UNIT, about_the_unit, "{one:?}");
            assert_eq!(one.hidden.is_empty(), !about_the_unit, "{one:?}");
            seen += usize::from(about_the_unit);
        }
    }
    assert_eq!(seen, 4);
}
