// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::indexing_slicing, clippy::unwrap_used)]

use family_razer::{Razer, descriptions};
use model::read;
use sim::razer::TOYS;

const FILE: &str = "crates/family-razer/models/1532-0287.toml";
const GOOD: &str = TOYS[1].1;

const PAGE: &str = include_str!("../../../docs/code/rust/adding-a-model.md");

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
fn questions_and_a_frame_of_two_devices_are_refused() {
    let what = "`questions` and `frame` don't belong together. The questions `basilisk-v3` go \
                with the frame `1-row-of-11`, and `blackwidow-v4` with `8-rows-of-23`";
    assert_refused(&[
        ("\"blackwidow-v4\"", "\"basilisk-v3\"", 14, what),
        ("\"8-rows-of-23\"", "\"1-row-of-11\"", 14, what),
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

#[test]
fn the_example_on_the_page_is_good() {
    let page = PAGE.replace("\r\n", "\n");
    let (_, rest) = page.split_once("```toml\n").unwrap();
    let (example, _) = rest.split_once("```").unwrap();
    let models = read::<Razer>(&[("1532-ffff.toml", example)]);
    let models = models.unwrap_or_else(|wrong| panic!("\n\n{wrong}\n"));
    assert_eq!(models.len(), 1);
}

#[test]
fn the_message_on_the_page_is_the_real_one() {
    let text = GOOD.replace("color-frame", "colour-frame");
    let wrong = read::<Razer>(&[(FILE, &text)]).unwrap_err();
    let page = PAGE.replace("\r\n", "\n");
    assert!(page.contains(&format!("```text\n{wrong}\n```")), "{wrong}");
}
