// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use model::{Cell, Model, Rights, Support};
use toy::{Group, Toy, reported};

const LOGO: Cell = Cell { row: 0, column: 1 };
const NOWHERE: Cell = Cell { row: 1, column: 0 };

fn rights(support: Support, firmware: Option<&str>) -> Rights<Toy> {
    let mut description = reported();
    description.support = support;
    if support == Support::Listed {
        description.groups = vec![Group::Look];
    }
    Rights::of(&Model::new(description).unwrap(), firmware)
}

fn may(rights: &Rights<Toy>) -> (bool, bool) {
    assert_eq!(rights.only_read(), !rights.allow(Group::Paint, &[LOGO]));
    (
        rights.allow(Group::Look, &[]),
        rights.allow(Group::Paint, &[LOGO]),
    )
}

#[test]
fn a_listed_model_only_reads() {
    for firmware in [None, Some("1.3"), Some("9.9")] {
        assert_eq!(may(&rights(Support::Listed, firmware)), (true, false));
    }
}

#[test]
fn a_reported_model_changes_something_on_the_firmware_of_the_report_only() {
    assert_eq!(may(&rights(Support::Reported, Some("1.3"))), (true, true));
    for other in [None, Some(""), Some("1.4"), Some("1.30"), Some("1.3 ")] {
        assert_eq!(may(&rights(Support::Reported, other)), (true, false));
    }
}

#[test]
fn a_tested_model_changes_something_once_its_firmware_is_known() {
    assert_eq!(may(&rights(Support::Tested, Some("9.9"))), (true, true));
    assert_eq!(may(&rights(Support::Tested, None)), (true, false));
}

#[test]
fn a_cell_outside_the_zones_gets_nothing() {
    let rights = rights(Support::Reported, Some("1.3"));
    assert!(!rights.allow(Group::Paint, &[NOWHERE]));
    assert!(!rights.allow(Group::Paint, &[LOGO, NOWHERE]));
}
