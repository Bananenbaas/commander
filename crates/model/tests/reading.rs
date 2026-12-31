// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::indexing_slicing, clippy::unwrap_used)]

mod toy;

use model::{Model, WrongFile, read};
use toy::{Toy, reported};

const FOLDER: &str = "crates/family-toy/models";
const GOOD: &str = r#"# A toy

id = "toy-1"
maker = "Toy"
name = "One"
kind = "mouse"
software = "toy-center"
support = "reported"
usb = ["1234:0001"]
firmware = ["1.3"]
evidence = "a page"
groups = ["look", "paint"]

[variant]
wide = true

[[collection]]
interface = 3
usages = ["000c:0001"]
feature = 91
numbered = false

[[zone]]
id = "logo"
label = "A part"
rows = [0, 0]
columns = [0, 1]

[[zone]]
id = "strip"
label = "A part"
rows = [0, 1]
columns = [2, 9]
"#;

fn read_one(name: &str, text: &str) -> Result<Vec<Model<Toy>>, WrongFile> {
    read(&[(&format!("{FOLDER}/{name}.toml"), text)])
}

fn refused(was: &str, now: &str) -> (Option<usize>, String) {
    assert!(GOOD.contains(was), "{was}");
    let text = GOOD.replacen(was, now, 1);
    let wrong = read_one("1234-0001", &text).unwrap_err();
    let with_windows_line_ends = text.replace('\n', "\r\n");
    let same = read_one("1234-0001", &with_windows_line_ends).unwrap_err();
    assert_eq!(same.to_string(), wrong.to_string());
    (wrong.line(), wrong.what().to_string())
}

fn assert_refused(cases: &[(&str, &str, Option<usize>, &str)]) {
    for (was, now, line, what) in cases {
        assert_eq!(refused(was, now), (*line, (*what).to_string()), "{now}");
    }
}

#[test]
fn a_good_file_gives_the_same_model_as_code() {
    for text in [GOOD.to_string(), GOOD.replace('\n', "\r\n")] {
        let models = read_one("1234-0001", &text).unwrap();
        let read: Vec<String> = models
            .iter()
            .map(|model| format!("{:?}", model.description()))
            .collect();
        assert_eq!(read, [format!("{:?}", reported())]);
    }
}

#[test]
fn a_device_without_an_interface_says_so() {
    let interface = |now: &str| {
        let text = GOOD.replace("interface = 3", now);
        let models = read_one("1234-0001", &text).unwrap();
        models[0].description().collections[0].interface
    };
    assert_eq!(interface("interface = 3"), Some(3));
    assert_eq!(interface("interface = \"none\""), None);
    let missing = "the key `interface` is missing";
    assert_refused(&[
        ("interface = 3\n", "", Some(17), missing),
        (
            "= 3",
            "= \"None\"",
            Some(18),
            "found the text \"None\", expected a whole number from 0 to 255, or \"none\"",
        ),
    ]);
}

#[test]
fn a_message_names_the_file_the_line_and_what_is_expected() {
    let text = GOOD.replace("\"paint\"", "\"color\"");
    let wrong = read_one("1234-0001", &text).unwrap_err();
    assert_eq!(
        wrong.to_string(),
        "crates/family-toy/models/1234-0001.toml, line 12:\n    \
         groups = [\"look\", \"color\"]\n\
         unknown name `color`, expected `look` or `paint`"
    );
    let wrong = read_one("1234-0001", &GOOD.replace("maker = \"Toy\"\n", "")).unwrap_err();
    assert_eq!(
        wrong.to_string(),
        "crates/family-toy/models/1234-0001.toml:\nthe key `maker` is missing"
    );
}

#[test]
fn an_unknown_key_is_refused() {
    let top = "unknown key `grops`, expected one of `id`, `maker`, `name`, `kind`, `software`, \
               `support`, `usb`, `firmware`, `evidence`, `variant`, `groups`, `collection`, `zone`, \
               `untried`";
    let collection =
        "unknown key `size`, expected one of `interface`, `usages`, `feature`, `numbered`";
    let zone = "unknown key `row`, expected one of `id`, `label`, `rows`, `columns`";
    assert_refused(&[
        ("groups", "grops", Some(12), top),
        (
            "wide",
            "wild",
            Some(15),
            "unknown key `wild`, expected `wide` or `color`",
        ),
        ("feature", "size", Some(20), collection),
        ("rows", "row", Some(26), zone),
    ]);
}

#[test]
fn a_missing_key_is_refused() {
    let lines = GOOD.lines().enumerate();
    let mut section = None;
    let mut tried = 0;
    for (at, line) in lines {
        if line.starts_with('[') {
            section = Some(at + 1);
        }
        let Some((key, _)) = line.split_once(" = ") else {
            continue;
        };
        let without: Vec<&str> = GOOD
            .lines()
            .enumerate()
            .filter(|(other, _)| *other != at)
            .map(|(_, line)| line)
            .collect();
        let wrong = read_one("1234-0001", &without.join("\n")).unwrap_err();
        assert_eq!(wrong.what(), format!("the key `{key}` is missing"));
        assert_eq!(wrong.line(), section, "{key}");
        tried += 1;
    }
    assert_eq!(tried, 23);
}

#[test]
fn a_wrong_kind_of_value_is_refused() {
    let usb = "found the number `4660`, expected text in quotation marks";
    let pair = "expected two numbers, the first and the last, such as [0, 5]";
    assert_refused(&[
        (
            "\"Toy\"",
            "3",
            Some(4),
            "found the number `3`, expected text in quotation marks",
        ),
        (
            "[\"1.3\"]",
            "\"1.3\"",
            Some(10),
            "found the text \"1.3\", expected a list in square brackets",
        ),
        ("[\"1234:0001\"]", "[4660]", Some(9), usb),
        (
            "wide = true",
            "wide = \"yes\"",
            Some(15),
            "found the text \"yes\", expected true or false",
        ),
        (
            "= 3",
            "= \"3\"",
            Some(18),
            "found the text \"3\", expected a whole number from 0 to 255, or \"none\"",
        ),
        (
            "= 3",
            "= 300",
            Some(18),
            "found the number `300`, expected a whole number from 0 to 255, or \"none\"",
        ),
        (
            "= 3",
            "= -1",
            Some(18),
            "found the number `-1`, expected a whole number from 0 to 255, or \"none\"",
        ),
        (
            "= 3",
            "= 3.0",
            Some(18),
            "found the number `3.0`, expected a whole number from 0 to 255, or \"none\"",
        ),
        (
            "91",
            "70000",
            Some(20),
            "found the number `70000`, expected a whole number from 0 to 65535",
        ),
        ("[0, 0]", "[0]", Some(26), pair),
        ("[0, 0]", "[0, 0, 0]", Some(26), pair),
        (
            "[0, 0]",
            "0",
            Some(26),
            "found the number `0`, expected a list in square brackets",
        ),
    ]);
}

#[test]
fn a_list_in_place_of_keys_is_refused() {
    let expected = "found a list, expected keys with their values";
    assert_refused(&[
        (
            "[variant]\nwide = true\n",
            "",
            None,
            "the key `variant` is missing",
        ),
        (
            "groups = [\"look\", \"paint\"]\n\n[variant]\nwide = true\n",
            "groups = [\"look\", \"paint\"]\nvariant = [true]\n",
            Some(13),
            expected,
        ),
    ]);
    let start = GOOD.find("[[zone]]").unwrap();
    let zones = "zone = [[\"logo\", \"A part\", [0, 0], [0, 1]]]\n\n[variant]";
    let text = GOOD[..start].replace("[variant]", zones);
    let wrong = read_one("1234-0001", &text).unwrap_err();
    assert_eq!((wrong.line(), wrong.what()), (Some(14), expected));
}

#[test]
fn an_unknown_name_is_refused() {
    assert_refused(&[
        (
            "\"mouse\"",
            "\"mice\"",
            Some(6),
            "unknown name `mice`, expected one of `keyboard`, `mouse`, `lighting-controller`",
        ),
        (
            "toy-center",
            "synapse",
            Some(7),
            "this family has no `software` with that name, expected one of `toy-center`, `toy-hub`",
        ),
        (
            "\"reported\"",
            "\"Tested\"",
            Some(8),
            "unknown name `Tested`, expected one of `listed`, `reported`, `tested`",
        ),
        (
            "\"look\"",
            "\"peek\"",
            Some(12),
            "unknown name `peek`, expected `look` or `paint`",
        ),
        (
            "\"strip\"",
            "\"wing\"",
            Some(30),
            "this family has no zone with that `id`, expected one of `logo`, `strip`",
        ),
    ]);
}

#[test]
fn a_number_in_another_form_is_refused() {
    let form = |found: &str| {
        format!(
            "found `{found}`, expected four digits, a colon, and four digits, such as \
             \"1532:0287\"; the letters a to f count as digits, in lower case"
        )
    };
    for other in [
        "1234-0001",
        "1234:1",
        "0x1234:0001",
        "1234:000A",
        "1234:+001",
        "",
        "1234:0001:1",
    ] {
        let usb = refused("1234:0001", other);
        assert_eq!(usb, (Some(9), form(other)));
        let usage = refused("000c:0001", other);
        assert_eq!(usage, (Some(19), form(other)));
    }
}

#[test]
fn what_stands_there_twice_is_refused() {
    let zone = "another zone has this `id` too, and each may be there once";
    assert_refused(&[
        (
            "maker = \"Toy\"",
            "id = \"toy-2\"",
            Some(4),
            "this key is there twice",
        ),
        (
            "\"1234:0001\"",
            "\"1234:0001\", \"1234:0001\"",
            Some(9),
            "the same number is there twice",
        ),
        (
            "\"paint\"",
            "\"look\"",
            Some(12),
            "the same group is there twice",
        ),
        ("\"strip\"", "\"logo\"", Some(30), zone),
    ]);
}

#[test]
fn what_does_not_fit_the_device_is_refused() {
    let outside = "expected the first and the last, the first one not above the last one, and \
                   nothing above";
    assert_refused(&[
        (
            "[2, 9]",
            "[2, 10]",
            Some(33),
            &format!("{outside} 9, as this device has 10 columns"),
        ),
        (
            "[2, 9]",
            "[9, 2]",
            Some(33),
            &format!("{outside} 9, as this device has 10 columns"),
        ),
        (
            "[0, 1]\ncolumns = [2",
            "[0, 2]\ncolumns = [2",
            Some(32),
            &format!("{outside} 1, as this device has 2 rows"),
        ),
        (
            "[0, 1]\n\n",
            "[0, 2]\n\n",
            Some(32),
            "this zone has a light that another zone has too, and each light belongs to one zone",
        ),
        ("[2, 9]", "[1, 9]", Some(33), "a strip starts at column 2"),
        (
            "1234:0001",
            "4321:0001",
            Some(9),
            "every number here must start with 1234, the maker of this family",
        ),
    ]);
}

#[test]
fn what_is_empty_is_refused() {
    let empty = "expected a name, but there is nothing between the quotation marks";
    let id = "expected lower-case letters, digits, and hyphens, with a letter or a digit first \
              and last";
    assert_refused(&[
        ("\"toy-1\"", "\"Toy 1\"", Some(3), id),
        ("\"Toy\"", "\"\"", Some(4), empty),
        ("\"One\"", "\" \"", Some(5), empty),
        ("\"A part\"", "\"\"", Some(25), empty),
        ("\"strip\"", "\"Strip\"", Some(30), id),
        (
            "[\"1234:0001\"]",
            "[]",
            Some(9),
            "expected at least one number, such as [\"1234:0001\"]",
        ),
        (
            "[\"1.3\"]",
            "[]",
            Some(10),
            "a model that was tried needs the firmware it was tried on, such as [\"1.3\"]",
        ),
        (
            "\"a page\"",
            "\"\"",
            Some(11),
            "a model that was tried needs the page that says what was seen",
        ),
        (
            "[\"look\", \"paint\"]",
            "[]",
            Some(12),
            "expected at least one group",
        ),
        (
            "[\"000c:0001\"]",
            "[]",
            Some(19),
            "expected at least one collection, each with at least one number under `usages`",
        ),
    ]);
}

#[test]
fn what_the_window_does_not_take_is_refused() {
    let hyphen = "expected a hyphen inside, such as \"acme-comet\", as the ids without one are for \
                  the devices that are built into Commander";
    let long = "expected at most 64 characters, as Commander's window takes no more";
    let text = |length: usize| format!("\"a-{}\"", "b".repeat(length - 2));
    for (was, line) in [
        ("\"toy-1\"", 3),
        ("\"Toy\"", 4),
        ("\"One\"", 5),
        ("\"A part\"", 25),
        ("\"logo\"", 24),
    ] {
        assert_refused(&[(was, &text(65), Some(line), long)]);
    }
    let not_text = "expected only characters that can be read, without a tab, a line break, or \
                    another control character, as Commander's window takes none of those";
    for (was, line) in [("\"Toy\"", 4), ("\"One\"", 5), ("\"A part\"", 25)] {
        for sign in ["\t", "\\t", "\\n", "\\u0007", "\\u007f", "\\u0085"] {
            let now = format!("\"One{sign}more\"");
            assert_refused(&[(was, &now, Some(line), not_text)]);
        }
    }
    assert_refused(&[("\"toy-1\"", "\"toy1\"", Some(3), hyphen)]);
    let zone = &GOOD[GOOD.rfind("[[zone]]").unwrap()..];
    let many = format!("{GOOD}\n{}", format!("{zone}\n").repeat(31));
    let wrong = read_one("1234-0001", &many).unwrap_err();
    let zones = "expected at most 32 zones, as Commander's window takes no more";
    assert_eq!((wrong.line(), wrong.what()), (Some(216), zones));
}

fn with_an_untried_strip(id: &str, label: &str, more: &str) -> String {
    let start = GOOD.rfind("[[zone]]").unwrap();
    let zones = &GOOD[..start];
    format!("{zones}[[untried]]\nid = {id}\nlabel = {label}\n{more}")
}

#[test]
fn a_part_that_nobody_tried_has_only_an_id_and_a_label() {
    let text = with_an_untried_strip("\"strip\"", "\"A strip\"", "");
    let models = read_one("1234-0001", &text).unwrap();
    let description = models[0].description();
    let untried: Vec<(&str, &str)> = description
        .untried
        .iter()
        .map(|one| (one.id.as_str(), one.label.as_str()))
        .collect();
    assert_eq!(untried, [("strip", "A strip")]);
    assert_eq!(description.zones.len(), 1);
    assert!(reported().untried.is_empty());
}

#[test]
fn a_wrong_part_that_nobody_tried_is_refused() {
    let twice = "another zone has this `id` too, and each may be there once";
    let unknown = "this family has no zone with that `id`, expected one of `logo`, `strip`";
    let id = "expected lower-case letters, digits, and hyphens, with a letter or a digit first \
              and last";
    let empty = "expected a name, but there is nothing between the quotation marks";
    let long = "expected at most 64 characters, as Commander's window takes no more";
    let rows = "unknown key `rows`, expected `id` or `label`";
    let label = format!("\"{}\"", "b".repeat(65));
    let again = "[[untried]]\nid = \"strip\"\nlabel = \"A part\"\n";
    for (id, label, more, line, what) in [
        ("\"logo\"", "\"A part\"", "", 30, twice),
        ("\"strip\"", "\"A part\"", again, 33, twice),
        ("\"wing\"", "\"A part\"", "", 30, unknown),
        ("\"Strip\"", "\"A part\"", "", 30, id),
        ("\"strip\"", "\"\"", "", 31, empty),
        ("\"strip\"", &label, "", 31, long),
        ("\"strip\"", "\"A part\"", "rows = [0, 1]\n", 32, rows),
    ] {
        let text = with_an_untried_strip(id, label, more);
        let wrong = read_one("1234-0001", &text).unwrap_err();
        assert_eq!((wrong.line(), wrong.what()), (Some(line), what), "{text}");
    }
    let many = with_an_untried_strip("\"strip\"", "\"A part\"", &again.repeat(31));
    let wrong = read_one("1234-0001", &many).unwrap_err();
    let zones = "expected at most 32 zones, as Commander's window takes no more";
    assert_eq!((wrong.line(), wrong.what()), (Some(30 + 31 * 3), zones));
}

#[test]
fn a_kind_and_a_software_are_short_words_from_a_list() {
    for key in ["\"mouse\"", "\"toy-center\""] {
        let (_, what) = refused(key, &format!("\"{}\"", "b".repeat(65)));
        let (_, list) = what.split_once(", expected ").unwrap();
        let words: Vec<&str> = list.split('`').skip(1).step_by(2).collect();
        assert!(!words.is_empty() && words.iter().all(|word| word.len() <= 64));
    }
}

#[test]
fn a_model_nobody_tried_can_not_change_anything() {
    let what = "a model with `support = \"listed\"` can only have groups that read. Take the other \
                groups out, or write \"reported\" once somebody saw them work";
    assert_refused(&[("\"reported\"", "\"listed\"", Some(12), what)]);
}

#[test]
fn a_name_from_a_list_is_only_text() {
    let table = "found a table, expected text in quotation marks";
    let number = "found the number `3`, expected text in quotation marks";
    assert_refused(&[
        ("\"mouse\"", "3", Some(6), number),
        ("\"mouse\"", "{ mouse = {} }", Some(6), table),
        ("\"look\"", "{ look = {} }", Some(12), table),
        (
            "wide = true",
            "wide = true\ncolor = { red = {} }",
            Some(16),
            table,
        ),
    ]);
}

#[test]
fn a_file_that_is_not_toml_is_refused() {
    let quotes = "text needs straight quotation marks around it, such as \"Razer\"; true and \
                  false have none and are in lower case";
    let end = "the quotation mark at the end is missing";
    assert_refused(&[
        ("\"Toy\"", "\"Toy", Some(4), end),
        ("\"Toy\"", "Toy", Some(4), quotes),
        ("\"Toy\"", "toy", Some(4), quotes),
        ("\"Toy\"", "\u{201c}Toy\u{201d}", Some(4), quotes),
        ("= false", "= False", Some(21), quotes),
        (
            "name = ",
            "name ",
            Some(5),
            "key with no value, expected `=`",
        ),
        (
            "[variant]",
            "[variant",
            Some(14),
            "unclosed table, expected `]`",
        ),
        ("= 3", "= 03", Some(18), "a number can't start with a zero"),
    ]);
    let wrong = read_one("1234-0001", "").unwrap_err();
    assert_eq!(wrong.what(), "the key `id` is missing");
}
#[test]
fn the_name_of_the_file_is_the_first_usb_number() {
    let what = "the name of this file must be 1234-0001.toml, after the first number here";
    for name in ["1234-0002", "1234_0001", "toy", "1234-0001.toml", ""] {
        let wrong = read_one(name, GOOD).unwrap_err();
        assert_eq!((wrong.line(), wrong.what()), (Some(9), what), "{name}");
    }
    let two = GOOD.replace("[\"1234:0001\"]", "[\"1234:0001\", \"1234:0002\"]");
    assert!(read_one("1234-0001", &two).is_ok());
    assert!(read_one("1234-0002", &two).is_err());
}

#[test]
fn two_files_have_nothing_in_common_that_must_be_their_own() {
    let second = |id: &str, usb: &str| {
        let text = GOOD.replace("\"toy-1\"", id).replace("\"1234:0001\"", usb);
        let (one, other) = (
            format!("{FOLDER}/1234-0001.toml"),
            format!("{FOLDER}/1234-0002.toml"),
        );
        read::<Toy>(&[(&one, GOOD), (&other, &text)])
    };
    assert_eq!(second("\"toy-2\"", "\"1234:0002\"").unwrap().len(), 2);
    let same_id = second("\"toy-1\"", "\"1234:0002\"").unwrap_err();
    assert_eq!(
        same_id.to_string(),
        "crates/family-toy/models/1234-0002.toml, line 3:\n    \
         id = \"toy-1\"\n\
         crates/family-toy/models/1234-0001.toml has this `id` too, and each model needs its own"
    );
    let same_usb = second("\"toy-2\"", "\"1234:0002\", \"1234:0001\"").unwrap_err();
    assert_eq!(same_usb.line(), Some(9));
    assert_eq!(
        same_usb.what(),
        "crates/family-toy/models/1234-0001.toml has one of these numbers too, and each device \
         belongs to one file"
    );
}
