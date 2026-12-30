// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Collection, UsbId};

use crate::NotOpened;
use crate::border::{Listed, Place, Reports};

pub(crate) fn find<'a>(
    listed: &'a [Listed],
    usb: UsbId,
    collections: &[Collection],
) -> Result<&'a Place, NotOpened> {
    let ours: Vec<&Listed> = listed.iter().filter(|one| one.usb == usb).collect();
    if ours.is_empty() {
        return Err(NotOpened::NotConnected);
    }
    let [wanted] = collections else {
        return Err(NotOpened::OtherShape);
    };
    let there = ours
        .into_iter()
        .filter(|one| one.interface == Some(wanted.interface));
    let (readable, unread): (Vec<_>, Vec<_>) = there.partition(|one| one.reports.is_some());
    let mut fitting = readable.iter().filter_map(|one| {
        let reports = one.reports.as_ref()?;
        fits(wanted, reports).then_some(*one)
    });
    match (fitting.next(), fitting.next()) {
        (Some(_), Some(_)) => Err(NotOpened::TwoAlike),
        (Some(one), None) if unread.iter().any(|other| other.number == one.number) => {
            Err(NotOpened::TwoAlike)
        }
        (Some(one), None) => Ok(one.place()),
        (None, _) if unread.is_empty() => Err(NotOpened::OtherShape),
        (None, _) => Err(NotOpened::CannotBeRead),
    }
}

pub fn is_there_twice(listed: &[Listed], usb: UsbId, collections: &[Collection]) -> bool {
    find(listed, usb, collections).err() == Some(NotOpened::TwoAlike)
}

pub(crate) fn is_what_was_found(
    opened: Option<&(UsbId, Reports)>,
    usb: UsbId,
    collections: &[Collection],
) -> Result<(), NotOpened> {
    let (now, reports) = opened.ok_or(NotOpened::CannotBeRead)?;
    if *now != usb {
        return Err(NotOpened::AnotherDevice);
    }
    if !collections.iter().any(|wanted| fits(wanted, reports)) {
        return Err(NotOpened::OtherShape);
    }
    Ok(())
}

fn fits(wanted: &Collection, reports: &Reports) -> bool {
    let numbered = reports.feature_numbers.iter().any(|&number| number != 0);
    wanted.usages.contains(&reports.usage)
        && wanted.feature == reports.feature
        && wanted.numbered == numbered
}

#[cfg(test)]
mod tests {
    use super::*;

    const DEVICE: UsbId = UsbId {
        vendor: 0x1532,
        product: 1,
    };

    fn wanted(numbered: bool) -> Vec<Collection> {
        vec![Collection {
            interface: 3,
            usages: vec![(0x01, 0x00), (0x0c, 0x01)],
            feature: 91,
            numbered,
        }]
    }

    fn good() -> Reports {
        Reports {
            usage: (0x0c, 0x01),
            feature: 91,
            ..Reports::default()
        }
    }

    fn at(name: &str, interface: u8, number: Option<u8>, reports: Option<Reports>) -> Listed {
        let place = Place::new(name.into());
        let mut listed = Listed::new(place, DEVICE, (Some(interface), number));
        listed.reports = reports;
        listed
    }

    fn found(listed: &[Listed], numbered: bool) -> Result<String, NotOpened> {
        find(listed, DEVICE, &wanted(numbered)).map(|place| place.text().to_string())
    }

    #[test]
    fn the_collection_of_the_model_is_found_between_the_others() {
        let mut other = at("other device", 3, None, Some(good()));
        other.usb.product = 2;
        let keys = Reports {
            usage: (0x01, 0x06),
            input: 9,
            ..Reports::default()
        };
        let listed = [
            other,
            at("keys", 0, None, Some(keys.clone())),
            at("virtual keys", 0, Some(3), Some(keys.clone())),
            at("more virtual keys", 0, Some(3), Some(keys)),
            at("control", 3, None, Some(good())),
        ];
        assert_eq!(found(&listed, false), Ok("control".into()));
    }

    #[test]
    fn a_device_that_is_not_there_is_not_connected() {
        let mut other = at("other", 3, None, Some(good()));
        other.usb.vendor = 0x1234;
        assert_eq!(found(&[], false), Err(NotOpened::NotConnected));
        assert_eq!(found(&[other], false), Err(NotOpened::NotConnected));
    }

    #[test]
    fn another_shape_than_that_of_the_model_is_refused() {
        let change = |change: fn(&mut Reports)| {
            let mut reports = good();
            change(&mut reports);
            at("control", 3, None, Some(reports))
        };
        for listed in [
            at("control", 2, None, Some(good())),
            change(|r| r.usage = (0x0c, 0x02)),
            change(|r| r.usage = (0x01, 0x01)),
            change(|r| r.feature = 90),
        ] {
            assert_eq!(
                found(std::slice::from_ref(&listed), false),
                Err(NotOpened::OtherShape)
            );
        }
    }

    #[test]
    fn a_collection_without_report_numbers_needs_a_model_that_says_so() {
        for (numbers, numbered) in [
            (vec![], false),
            (vec![0], false),
            (vec![5], true),
            (vec![2, 7], true),
        ] {
            let reports = Reports {
                feature_numbers: numbers.clone(),
                ..good()
            };
            let listed = [at("control", 3, None, Some(reports))];
            assert_eq!(
                found(&listed, numbered),
                Ok("control".into()),
                "{numbers:?}"
            );
            assert_eq!(
                found(&listed, !numbered),
                Err(NotOpened::OtherShape),
                "{numbers:?}"
            );
        }
    }

    #[test]
    fn two_of_the_same_device_are_refused() {
        for (first, second) in [(None, None), (Some(1), Some(2))] {
            let listed = [
                at("one", 3, first, Some(good())),
                at("two", 3, second, Some(good())),
            ];
            assert_eq!(found(&listed, false), Err(NotOpened::TwoAlike));
        }
        let unread = [at("one", 3, None, Some(good())), at("two", 3, None, None)];
        assert_eq!(found(&unread, false), Err(NotOpened::TwoAlike));
    }

    #[test]
    fn a_collection_that_cannot_be_read_is_told_apart_from_another_shape() {
        let listed = [
            at("keys", 0, None, Some(good())),
            at("control", 3, None, None),
        ];
        assert_eq!(found(&listed, false), Err(NotOpened::CannotBeRead));
        let elsewhere = [
            at("control", 3, None, Some(Reports::default())),
            at("x", 1, None, None),
        ];
        assert_eq!(found(&elsewhere, false), Err(NotOpened::OtherShape));
    }

    #[test]
    fn a_model_with_more_than_one_collection_has_to_wait() {
        let listed = [at("control", 3, None, Some(good()))];
        let two = [wanted(false), wanted(false)].concat();
        assert_eq!(
            find(&listed, DEVICE, &two).err(),
            Some(NotOpened::OtherShape)
        );
    }
}
