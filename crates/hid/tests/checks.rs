// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used)]

mod toy;

use hid::{Checks, Kind, Packet, Refused, Unlocked};
use model::{NotTried, Support, UsbId};

use toy::{DEVICE, Group, Says, changing, firmware, model, packet, reading, show, yes};

#[test]
fn what_passes_all_three_checks_is_cleared_unchanged_and_for_one_device() {
    let question = reading(yes(Group::Look, &[]))
        .question(&firmware())
        .unwrap();
    assert_eq!((question.packet(), question.usb()), (&firmware(), DEVICE));
    let change = changing(yes(Group::Paint, &[0])).change(&show()).unwrap();
    assert_eq!((change.packet(), change.usb()), (&show(), DEVICE));
}

#[test]
fn a_model_is_not_used_for_another_device() {
    for other in [
        UsbId {
            product: 2,
            ..DEVICE
        },
        UsbId {
            vendor: 0x1234,
            ..DEVICE
        },
    ] {
        let model = model(Support::Reported, &[Group::Look]);
        let refused = Checks::new(yes(Group::Look, &[]), model, other).err();
        assert_eq!(refused, Some(Refused::AnotherDevice));
    }
}

#[test]
fn a_gate_that_says_yes_opens_nothing_the_maker_has_closed() {
    for closed in [
        packet(&[0x00, 0x82]),
        packet(&[0x00, 0x04, 0x03]),
        packet(&[0x0f, 0x02, 0x01, 0x05, 0x01]),
        packet(&[0x0f, 0x04, 0x01, 0x05, 0xff]),
        Packet::new(Kind::Output, firmware().bytes().to_vec()),
    ] {
        for group in [Group::Look, Group::Paint] {
            let checks = changing(yes(group, &[]));
            let refused = Some(Refused::NotOpenForTheMaker);
            assert_eq!(checks.question(&closed).err(), refused);
            assert_eq!(checks.change(&closed).err(), refused);
        }
    }
}

#[test]
fn a_change_never_passes_as_a_question() {
    for group in [Group::Look, Group::Paint] {
        let refused = Some(Refused::ChangesSomething);
        assert_eq!(
            reading(yes(group, &[])).question(&show()).err(),
            refused,
            "{group:?}"
        );
        assert_eq!(changing(yes(group, &[])).question(&show()).err(), refused);
    }
}

#[test]
fn a_question_never_passes_as_a_change() {
    let checks = changing(yes(Group::Look, &[]));
    assert_eq!(checks.change(&firmware()).err(), Some(Refused::OnlyAsks));
}

#[test]
fn a_gate_that_calls_a_change_a_question_is_not_believed() {
    let checks = changing(yes(Group::Look, &[]));
    let refused = Some(Refused::NotOnTheFamilysList);
    assert_eq!(checks.change(&show()).err(), refused);
}

#[test]
fn a_gate_that_says_no_is_enough_to_refuse() {
    let refused = Some(Refused::NotOnTheFamilysList);
    assert_eq!(changing(Says(None)).question(&firmware()).err(), refused);
    assert_eq!(changing(Says(None)).change(&show()).err(), refused);
}

#[test]
fn a_part_the_model_does_not_have_stays_dark() {
    let checks = changing(yes(Group::Paint, &[0, 1]));
    assert_eq!(checks.change(&show()).err(), Some(Refused::BeyondTheModel));
}

#[test]
fn a_group_the_model_does_not_have_is_refused() {
    let model = model(Support::Reported, &[Group::Paint]);
    let checks = Checks::new(yes(Group::Look, &[]), model, DEVICE).unwrap();
    let refused = Some(Refused::BeyondTheModel);
    assert_eq!(checks.question(&firmware()).err(), refused);
}

#[test]
fn only_the_firmware_of_the_report_unlocks_changes() {
    for other in ["", "1.2", "1.30"] {
        let Unlocked::ReadOnly(still) = reading(yes(Group::Look, &[])).unlock(other) else {
            panic!("unlocked by {other}");
        };
        assert!(still.question(&firmware()).is_ok());
    }
}

#[test]
fn a_model_without_changes_never_unlocks() {
    for support in [Support::Listed, Support::Reported, Support::Tested] {
        let model = model(support, &[Group::Look]);
        let checks = Checks::new(yes(Group::Look, &[]), model, DEVICE).unwrap();
        let unlocked = checks.unlock("1.3");
        assert!(matches!(unlocked, Unlocked::ReadOnly(_)), "{support:?}");
    }
}

#[test]
fn a_listed_model_that_is_tried_out_gets_one_group_and_nothing_else() {
    for (asked, answer) in [
        (Group::Paint, None),
        (Group::Keep, Some(Refused::BeyondTheModel)),
    ] {
        let model = model(Support::Listed, &[Group::Look]);
        let checks = Checks::new(yes(asked, &[0]), model, DEVICE).unwrap();
        let checks = checks.try_out(Group::Paint).unwrap();
        assert_eq!(checks.change(&show()).err(), answer);
        assert_eq!(
            checks.question(&show()).err(),
            Some(Refused::ChangesSomething)
        );
    }
}

#[test]
fn a_stored_group_and_a_model_with_a_report_are_not_tried_out() {
    for (support, group, refused) in [
        (Support::Listed, Group::Keep, NotTried::Stored),
        (Support::Reported, Group::Paint, NotTried::NotListed),
        (Support::Tested, Group::Paint, NotTried::NotListed),
    ] {
        let model = model(support, &[Group::Look]);
        let checks = Checks::new(yes(group, &[0]), model, DEVICE).unwrap();
        assert_eq!(checks.try_out(group).err(), Some(refused));
    }
}
