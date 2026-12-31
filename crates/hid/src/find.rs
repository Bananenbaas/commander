// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Collection, UsbId};

use crate::NotOpened;
use crate::border::{Body, Listed, Place, Reports, Spot};

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Connection {
    body: Option<Body>,
    place: Place,
}

impl Connection {
    fn of(one: &Listed) -> Self {
        Self {
            body: one.body.clone(),
            place: one.place().clone(),
        }
    }

    pub(crate) fn place(&self) -> &Place {
        &self.place
    }

    pub fn is_in(&self, listed: &[Listed]) -> bool {
        listed
            .iter()
            .any(|one| self.place == *one.place() && self.has(one))
    }

    fn has(&self, one: &Listed) -> bool {
        match (&self.body, &one.body) {
            (Some(ours), Some(theirs)) => ours == theirs,
            _ => self.place == *one.place(),
        }
    }
}

pub fn connection(
    listed: &[Listed],
    spot: impl Into<Spot>,
    collections: &[Collection],
) -> Option<Connection> {
    let spot = spot.into();
    let ours = || listed.iter().filter(|one| spot.has(one));
    let control = ours().find(|one| collections.iter().any(|wanted| is_one(wanted, one)));
    control.or_else(|| ours().next()).map(Connection::of)
}

fn is_one(wanted: &Collection, one: &Listed) -> bool {
    let reports = one.reports.as_ref();
    one.interface == wanted.interface && reports.is_some_and(|reports| fits(wanted, reports))
}

pub fn is_there_twice(listed: &[Listed], spot: impl Into<Spot>) -> bool {
    let spot = spot.into();
    if listed.iter().any(|one| spot.may_have(one)) {
        return true;
    }
    let mut ours = listed.iter().filter(|one| spot.has(one));
    let first = ours.next().map(|one| &one.body);
    ours.any(|one| one.body.is_none() || Some(&one.body) != first)
}

pub fn find(
    listed: &[Listed],
    spot: impl Into<Spot>,
    collections: &[Collection],
    only: Option<&Connection>,
) -> Result<Connection, NotOpened> {
    let spot = spot.into();
    let ours: Vec<&Listed> = listed.iter().filter(|one| spot.has(one)).collect();
    if ours.is_empty() {
        return Err(NotOpened::NotConnected);
    }
    if is_there_twice(listed, spot) {
        return Err(NotOpened::TwoAlike);
    }
    if only.is_some_and(|only| !ours.iter().any(|one| only.has(one))) {
        return Err(NotOpened::NotConnected);
    }
    let [wanted] = collections else {
        return Err(NotOpened::OtherShape);
    };
    let there = ours
        .into_iter()
        .filter(|one| one.interface == wanted.interface);
    let (readable, unread): (Vec<_>, Vec<_>) = there.partition(|one| one.reports.is_some());
    let mut fitting = readable.iter().filter(|one| is_one(wanted, one));
    match (fitting.next(), fitting.next()) {
        (Some(_), Some(_)) => Err(NotOpened::OtherShape),
        (Some(one), None) if unread.iter().any(|other| other.number == one.number) => {
            Err(NotOpened::CannotBeRead)
        }
        (Some(one), None) => Ok(Connection::of(one)),
        (None, _) if unread.is_empty() => Err(NotOpened::OtherShape),
        (None, _) => Err(NotOpened::CannotBeRead),
    }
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
            interface: Some(3),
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
        listed.body = Some(Body::new("a port".into()));
        listed
    }

    fn elsewhere(body: Option<&str>, mut one: Listed) -> Listed {
        one.body = body.map(|body| Body::new(body.into()));
        one
    }

    fn found(listed: &[Listed], numbered: bool) -> Result<String, NotOpened> {
        let found = find(listed, DEVICE, &wanted(numbered), None);
        found.map(|one| one.place().text().to_string())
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
    fn two_of_the_same_device_are_refused_whatever_their_collections_look_like() {
        for (interface, reports) in [
            (3, Some(good())),
            (3, Some(Reports::default())),
            (3, None),
            (0, Some(good())),
        ] {
            let one = at("one", 3, None, Some(good()));
            let two = at("two", interface, None, reports);
            for body in [Some("another port"), None] {
                let listed = [one.clone(), elsewhere(body, two.clone())];
                assert!(is_there_twice(&listed, DEVICE));
                assert_eq!(found(&listed, false), Err(NotOpened::TwoAlike));
            }
            assert!(!is_there_twice(&[one, two], DEVICE));
        }
    }

    #[test]
    fn a_collection_alone_needs_no_device_around_it_to_be_one() {
        let listed = [elsewhere(None, at("one", 3, None, Some(good())))];
        assert!(!is_there_twice(&listed, DEVICE));
        assert_eq!(found(&listed, false), Ok("one".into()));
    }

    #[test]
    fn one_device_with_two_fitting_collections_has_another_shape() {
        let one = at("one", 3, Some(1), Some(good()));
        let two = at("two", 3, Some(2), Some(good()));
        assert_eq!(
            found(&[one.clone(), two], false),
            Err(NotOpened::OtherShape)
        );
        let unread = at("two", 3, Some(1), None);
        assert_eq!(found(&[one, unread], false), Err(NotOpened::CannotBeRead));
    }

    #[test]
    fn a_connection_is_that_of_the_control_collection_and_of_no_other_device() {
        let keys = at("keys", 0, None, Some(Reports::default()));
        let control = at("control", 3, None, Some(good()));
        let ours = connection(&[keys.clone(), control.clone()], DEVICE, &wanted(false)).unwrap();
        assert_eq!(ours.place().text(), "control");
        assert!(ours.is_in(&[keys.clone(), control.clone()]));
        assert!(!ours.is_in(std::slice::from_ref(&keys)));
        let other = [elsewhere(
            Some("another port"),
            at("other", 3, None, Some(good())),
        )];
        assert!(!ours.is_in(&other));
        let find = |listed: &[Listed], only| find(listed, DEVICE, &wanted(false), Some(only));
        assert_eq!(find(&other, &ours), Err(NotOpened::NotConnected));
        assert_eq!(
            find(&[keys.clone(), control.clone()], &ours),
            Ok(ours.clone())
        );
        let first = connection(std::slice::from_ref(&keys), DEVICE, &wanted(false)).unwrap();
        assert_eq!(first.place().text(), "keys");
        assert!(find(&[keys, control], &first).is_ok());
    }

    #[test]
    fn another_device_with_the_same_path_is_no_part_of_a_connection() {
        let control = at("control", 3, None, Some(good()));
        let ours = connection(std::slice::from_ref(&control), DEVICE, &wanted(false)).unwrap();
        let unknown = elsewhere(None, control.clone());
        let without = connection(std::slice::from_ref(&unknown), DEVICE, &wanted(false)).unwrap();
        let other = elsewhere(Some("another port"), control.clone());
        let elsewhere = at("moved", 3, None, Some(good()));
        for (only, one, is_ours) in [
            (&ours, &control, true),
            (&ours, &unknown, true),
            (&ours, &other, false),
            (&without, &control, true),
            (&without, &unknown, true),
            (&without, &elsewhere, false),
        ] {
            let listed = std::slice::from_ref(one);
            let found = find(listed, DEVICE, &wanted(false), Some(only));
            assert_eq!(only.is_in(listed), is_ours);
            assert_eq!(found.is_ok(), is_ours, "{found:?}");
        }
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
    fn a_device_without_an_interface_is_found_only_by_a_model_that_says_so() {
        let mut none = at("control", 3, None, Some(good()));
        none.interface = None;
        let mut without = wanted(false);
        without[0].interface = None;
        for (listed, wanted, is_found) in [
            (&none, &without, true),
            (&none, &wanted(false), false),
            (&at("control", 3, None, Some(good())), &without, false),
            (&at("control", 0, None, Some(good())), &without, false),
        ] {
            let listed = std::slice::from_ref(listed);
            let found = find(listed, DEVICE, wanted, None);
            let expected = if is_found {
                Ok(())
            } else {
                Err(NotOpened::OtherShape)
            };
            assert_eq!(found.map(|_| ()), expected);
        }
    }

    #[test]
    fn a_model_with_more_than_one_collection_has_to_wait() {
        let listed = [at("control", 3, None, Some(good()))];
        let two = [wanted(false), wanted(false)].concat();
        assert_eq!(
            find(&listed, DEVICE, &two, None).err(),
            Some(NotOpened::OtherShape)
        );
    }
}
