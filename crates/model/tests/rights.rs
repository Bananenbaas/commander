// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use model::{Cell, Model, NotTried, Rights, Support};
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

fn tried(support: Support, group: Group) -> Result<Rights<Toy>, NotTried> {
    let mut description = reported();
    description.support = support;
    if support == Support::Listed {
        description.groups = vec![Group::Look];
    }
    Rights::try_out(&Model::new(description).unwrap(), group)
}

#[test]
fn a_listed_model_that_is_tried_out_gets_one_group_and_its_reads() {
    let rights = tried(Support::Listed, Group::Paint).unwrap();
    assert_eq!(may(&rights), (true, true));
    assert!(!rights.allow(Group::Keep, &[LOGO]));
    assert!(!rights.allow(Group::Paint, &[NOWHERE]));
}

#[test]
fn a_group_that_the_device_stores_is_never_tried_out() {
    let refused = tried(Support::Listed, Group::Keep).err();
    assert_eq!(refused, Some(NotTried::Stored));
}

#[test]
fn a_group_that_only_reads_needs_no_try() {
    let refused = tried(Support::Listed, Group::Look).err();
    assert_eq!(refused, Some(NotTried::OnlyReads));
}

#[test]
fn a_model_with_a_report_is_not_tried_out() {
    for support in [Support::Reported, Support::Tested] {
        for group in [Group::Look, Group::Paint, Group::Keep] {
            let refused = tried(support, group).err();
            assert_eq!(refused, Some(NotTried::NotListed), "{support:?}");
        }
    }
}
