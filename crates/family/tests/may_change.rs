// SPDX-License-Identifier: GPL-2.0-or-later

use family::colored;
use model::{Description, Family, Shape, Support, UsbId};

#[derive(Clone, Debug)]
struct Screens;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Group {
    Ask,
    Picture,
}

impl Family for Screens {
    type Group = Group;
    type Variant = ();

    const VENDOR: u16 = 0x1234;
    const ZONES: &'static [&'static str] = &[];
    const SOFTWARE: &'static [&'static str] = &[];

    fn only_reads(group: Group) -> bool {
        group == Group::Ask
    }

    fn is_stored(_: Group) -> bool {
        false
    }

    fn rows_and_columns((): ()) -> (u8, u8) {
        (0, 0)
    }
}

fn may_be_sent(groups: &[Group]) -> Vec<(String, Vec<String>)> {
    colored(&Description::<Screens> {
        id: "toy-screen".into(),
        maker: "Toy".into(),
        name: "Screen".into(),
        shape: Shape::Keyboard,
        software: String::new(),
        support: Support::Reported,
        usb: vec![UsbId {
            vendor: Screens::VENDOR,
            product: 1,
        }],
        firmware: vec!["1.3".into(), "1.4".into()],
        evidence: "a page".into(),
        variant: (),
        groups: groups.to_vec(),
        collections: Vec::new(),
        zones: Vec::new(),
        untried: Vec::new(),
    })
}

#[test]
fn a_model_that_changes_something_other_than_a_color_belongs_on_the_list_too() {
    let listed = [("1234:0001".into(), vec!["1.3".into(), "1.4".into()])];
    assert_eq!(may_be_sent(&[Group::Ask, Group::Picture]), listed);
    assert_eq!(may_be_sent(&[Group::Picture]), listed);
    assert_eq!(may_be_sent(&[Group::Ask]), []);
}
