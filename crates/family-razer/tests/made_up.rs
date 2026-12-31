// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

use family_razer::{Models, NoChecks};
use model::UsbId;

const PAGE: &str = include_str!("../../../docs/code/rust/adding-a-model.md");

fn example(numbers: &str) -> String {
    let page = PAGE.replace("\r\n", "\n");
    let (_, rest) = page.split_once("```toml\n").unwrap();
    let (example, _) = rest.split_once("```").unwrap();
    let usb = "usb = [\"1532:ffff\"]";
    assert!(example.contains(usb));
    example.replace(usb, &format!("usb = [{numbers}]"))
}

fn made_up(file: &str, numbers: &str) -> Result<Models, String> {
    let read = Models::made_up(&[(file, &example(numbers))]);
    read.map_err(|wrong| wrong.to_string())
}

#[test]
fn a_made_up_model_never_fits_a_real_device() {
    let what = "a made-up model can only have the numbers 1532:ff00 to 1532:ffff, so it never \
                fits a real device";
    for (file, numbers) in [
        ("1532-0287.toml", "\"1532:0287\""),
        ("1532-feff.toml", "\"1532:feff\""),
        ("1532-ff00.toml", "\"1532:ff00\", \"1532:0287\""),
    ] {
        let wrong = made_up(file, numbers).unwrap_err();
        assert_eq!(wrong, format!("{file}:\n{what}"));
    }
    for (file, numbers) in [
        ("1532-ff00.toml", "\"1532:ff00\""),
        ("1532-ffff.toml", "\"1532:ffff\""),
    ] {
        assert!(made_up(file, numbers).is_ok(), "{numbers}");
    }
}

#[test]
fn made_up_and_real_models_do_not_know_each_other() {
    let made_up = made_up("1532-ffff.toml", "\"1532:ffff\"").unwrap();
    let real = Models::built_in().unwrap();
    for (one, other) in [(&made_up, &real), (&real, &made_up)] {
        let own: Vec<UsbId> = one.descriptions().into_iter().flat_map(|d| d.usb).collect();
        assert!(!own.is_empty());
        for usb in own {
            assert!(one.checks(usb).is_ok());
            assert_eq!(other.checks(usb).err(), Some(NoChecks::NoModel));
        }
    }
}
