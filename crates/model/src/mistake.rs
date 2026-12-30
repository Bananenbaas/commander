// SPDX-License-Identifier: GPL-2.0-or-later

use crate::{Description, Family, Support, Zone};

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Mistake {
    Id,
    Name,
    NoUsbId,
    UsbIdOfAnotherMaker,
    SameUsbIdTwice,
    NoCollection,
    NoGroup,
    SameGroupTwice,
    ChangesWithoutATest,
    NoFirmware,
    NoEvidence,
    ZoneId,
    SameZoneTwice,
    ZoneOutsideTheDevice,
    ZonesOverlap,
}

pub(crate) fn first<F: Family>(d: &Description<F>) -> Option<Mistake> {
    names(d)
        .or_else(|| usb(d))
        .or_else(|| groups(d))
        .or_else(|| tried(d))
        .or_else(|| zones(d))
}

fn when(wrong: bool, mistake: Mistake) -> Option<Mistake> {
    wrong.then_some(mistake)
}

fn names<F: Family>(d: &Description<F>) -> Option<Mistake> {
    let labels = d.zones.iter().map(|zone| &zone.label);
    let empty = [&d.maker, &d.name]
        .into_iter()
        .chain(labels)
        .any(|text| is_empty(text));
    when(!is_id(&d.id), Mistake::Id).or(when(empty, Mistake::Name))
}

fn is_empty(text: &str) -> bool {
    text.trim().is_empty()
}

fn is_id(text: &str) -> bool {
    !text.is_empty()
        && !text.starts_with('-')
        && !text.ends_with('-')
        && text
            .bytes()
            .all(|b| b == b'-' || b.is_ascii_lowercase() || b.is_ascii_digit())
}

fn twice<T: PartialEq>(all: &[T]) -> bool {
    pairs(all).any(|(one, other)| one == other)
}

fn pairs<T>(all: &[T]) -> impl Iterator<Item = (&T, &T)> {
    all.iter()
        .enumerate()
        .flat_map(|(at, one)| all.iter().skip(at + 1).map(move |other| (one, other)))
}

fn usb<F: Family>(d: &Description<F>) -> Option<Mistake> {
    let another = d.usb.iter().any(|id| id.vendor != F::VENDOR);
    let no_usage = d.collections.iter().any(|c| c.usages.is_empty());
    when(d.usb.is_empty(), Mistake::NoUsbId)
        .or(when(another, Mistake::UsbIdOfAnotherMaker))
        .or(when(twice(&d.usb), Mistake::SameUsbIdTwice))
        .or(when(
            d.collections.is_empty() || no_usage,
            Mistake::NoCollection,
        ))
}

fn groups<F: Family>(d: &Description<F>) -> Option<Mistake> {
    when(d.groups.is_empty(), Mistake::NoGroup).or(when(twice(&d.groups), Mistake::SameGroupTwice))
}

fn tried<F: Family>(d: &Description<F>) -> Option<Mistake> {
    match d.support {
        Support::Listed => when(
            d.groups.iter().any(|&group| !F::only_reads(group)),
            Mistake::ChangesWithoutATest,
        ),
        Support::Reported | Support::Tested => when(
            d.firmware.is_empty() || d.firmware.iter().any(|text| is_empty(text)),
            Mistake::NoFirmware,
        )
        .or(when(is_empty(&d.evidence), Mistake::NoEvidence)),
    }
}

fn zones<F: Family>(d: &Description<F>) -> Option<Mistake> {
    let size = F::rows_and_columns(d.variant);
    let ids: Vec<&String> = d.zones.iter().map(|zone| &zone.id).collect();
    when(d.zones.iter().any(|z| !is_id(&z.id)), Mistake::ZoneId)
        .or(when(twice(&ids), Mistake::SameZoneTwice))
        .or(when(
            d.zones.iter().any(|zone| !fits(zone, size)),
            Mistake::ZoneOutsideTheDevice,
        ))
        .or(when(
            pairs(&d.zones).any(|(one, other)| overlap(one, other)),
            Mistake::ZonesOverlap,
        ))
}

fn fits(zone: &Zone, (rows, columns): (u8, u8)) -> bool {
    let inside = |(first, last): (u8, u8), size: u8| first <= last && last < size;
    inside(zone.rows, rows) && inside(zone.columns, columns)
}

fn overlap(one: &Zone, other: &Zone) -> bool {
    let meet = |a: (u8, u8), b: (u8, u8)| a.0 <= b.1 && b.0 <= a.1;
    meet(one.rows, other.rows) && meet(one.columns, other.columns)
}
