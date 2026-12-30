// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use family_razer::{Razer, descriptions};
use model::read;

const FILE: &str = "crates/family-razer/models/1532-0287.toml";
const GOOD: &str = include_str!("../models/1532-0287.toml");

fn assert_refused(cases: &[(&str, &str, usize, &str)]) {
    let good = GOOD.replace("\r\n", "\n");
    for (was, now, line, what) in cases {
        assert!(good.contains(was), "{was}");
        let text = good.replacen(was, now, 1);
        let wrong = read::<Razer>(&[(FILE, &text)]).unwrap_err();
        assert_eq!((wrong.line(), wrong.what()), (Some(*line), *what), "{now}");
    }
}

#[test]
fn every_model_file_is_good() {
    if let Err(wrong) = descriptions() {
        panic!("\n\n{wrong}\n");
    }
}

#[test]
fn a_name_that_razer_does_not_have_is_refused() {
    assert_refused(&[
        (
            "\"color-frame\"",
            "\"colour-frame\"",
            12,
            "unknown name `colour-frame`, expected `information` or `color-frame`",
        ),
        (
            "\"blackwidow-v4\"",
            "\"blackwidow-v3\"",
            15,
            "unknown name `blackwidow-v3`, expected `basilisk-v3` or `blackwidow-v4`",
        ),
        (
            "\"8-rows-of-23\"",
            "\"6-rows-of-22\"",
            16,
            "unknown name `6-rows-of-22`, expected `1-row-of-11` or `8-rows-of-23`",
        ),
        (
            "\"keys\"",
            "\"side\"",
            26,
            "this family has no zone with that `id`, expected one of `keys`, `logo`, `strip`, \
             `wheel`",
        ),
    ]);
}

#[test]
fn the_variant_is_read_as_strictly_as_the_rest() {
    assert_refused(&[
        (
            "\"8-rows-of-23\"",
            "{ 8-rows-of-23 = {} }",
            16,
            "found a table, expected text in quotation marks",
        ),
        (
            "\"blackwidow-v4\"",
            "{ blackwidow-v4 = {} }",
            15,
            "found a table, expected text in quotation marks",
        ),
        (
            "answer_after_color",
            "transaction",
            17,
            "unknown key `transaction`, expected one of `questions`, `frame`, \
             `answer_after_color`",
        ),
        (
            "answer_after_color = false\n",
            "",
            14,
            "the key `answer_after_color` is missing",
        ),
    ]);
}
