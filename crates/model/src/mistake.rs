// SPDX-License-Identifier: GPL-2.0-or-later

use crate::{Description, Family, Support, Untried, Zone};

pub(crate) const MOST_CHARACTERS: usize = 64;
pub(crate) const MOST_ZONES: usize = 32;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Mistake {
    Id,
    NoHyphen,
    TooLong,
    NotText,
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
    Variant,
    ZoneId,
    UnknownZone,
    UnknownSoftware,
    SameZoneTwice,
    ZoneOutsideTheDevice,
    ZoneOfTheFamily,
    ZonesOverlap,
    TooManyZones,
}

#[derive(Clone, Copy, Debug)]
pub(crate) struct Found {
    pub mistake: Mistake,
    pub key: &'static str,
    pub entry: Option<(usize, &'static str)>,
}

pub(crate) fn first<F: Family>(d: &Description<F>) -> Option<Found> {
    names(d)
        .or_else(|| usb(d))
        .or_else(|| groups(d))
        .or_else(|| tried(d))
        .or_else(|| {
            when(
                F::mistake_in(d.variant).is_some(),
                Mistake::Variant,
                "variant",
            )
        })
        .or_else(|| zones(d))
        .or_else(|| untried(d))
}

fn when(wrong: bool, mistake: Mistake, key: &'static str) -> Option<Found> {
    wrong.then_some(Found {
        mistake,
        key,
        entry: None,
    })
}

fn within(
    wrong: Option<usize>,
    mistake: Mistake,
    key: &'static str,
    field: &'static str,
) -> Option<Found> {
    wrong.map(|at| Found {
        mistake,
        key,
        entry: Some((at, field)),
    })
}

fn names<F: Family>(d: &Description<F>) -> Option<Found> {
    let long = |text: &str| text.chars().count() > MOST_CHARACTERS;
    let not_text = |text: &str| text.chars().any(char::is_control);
    when(!is_id(&d.id), Mistake::Id, "id")
        .or(in_a_text(d, is_empty, Mistake::Name))
        .or(when(!d.id.contains('-'), Mistake::NoHyphen, "id"))
        .or(in_a_text(d, not_text, Mistake::NotText))
        .or(when(
            !F::SOFTWARE.contains(&d.software.as_str()),
            Mistake::UnknownSoftware,
            "software",
        ))
        .or(when(long(&d.id), Mistake::TooLong, "id"))
        .or(in_a_text(d, long, Mistake::TooLong))
}

fn in_a_text<F: Family>(
    d: &Description<F>,
    wrong: impl Fn(&str) -> bool,
    mistake: Mistake,
) -> Option<Found> {
    let label = d.zones.iter().position(|zone| wrong(&zone.label));
    let untried = d.untried.iter().position(|one| wrong(&one.label));
    when(wrong(&d.maker), mistake, "maker")
        .or(when(wrong(&d.name), mistake, "name"))
        .or(within(label, mistake, "zone", "label"))
        .or(within(untried, mistake, "untried", "label"))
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

fn again<T>(all: &[T], same: impl Fn(&T, &T) -> bool) -> Option<usize> {
    let mut later = all.iter().enumerate();
    later.position(|(at, one)| all.iter().take(at).any(|earlier| same(earlier, one)))
}

fn usb<F: Family>(d: &Description<F>) -> Option<Found> {
    let another = d.usb.iter().any(|id| id.vendor != F::VENDOR);
    let twice = again(&d.usb, |one, other| one == other).is_some();
    let no_usage = d.collections.iter().position(|c| c.usages.is_empty());
    when(d.usb.is_empty(), Mistake::NoUsbId, "usb")
        .or(when(another, Mistake::UsbIdOfAnotherMaker, "usb"))
        .or(when(twice, Mistake::SameUsbIdTwice, "usb"))
        .or(when(
            d.collections.is_empty(),
            Mistake::NoCollection,
            "collection",
        ))
        .or(within(
            no_usage,
            Mistake::NoCollection,
            "collection",
            "usages",
        ))
}

fn groups<F: Family>(d: &Description<F>) -> Option<Found> {
    let twice = again(&d.groups, |one, other| one == other).is_some();
    when(d.groups.is_empty(), Mistake::NoGroup, "groups").or(when(
        twice,
        Mistake::SameGroupTwice,
        "groups",
    ))
}

fn tried<F: Family>(d: &Description<F>) -> Option<Found> {
    match d.support {
        Support::Listed => when(
            d.groups.iter().any(|&group| !F::only_reads(group)),
            Mistake::ChangesWithoutATest,
            "groups",
        ),
        Support::Reported | Support::Tested => when(
            d.firmware.is_empty() || d.firmware.iter().any(|text| is_empty(text)),
            Mistake::NoFirmware,
            "firmware",
        )
        .or(when(is_empty(&d.evidence), Mistake::NoEvidence, "evidence")),
    }
}

fn zones<F: Family>(d: &Description<F>) -> Option<Found> {
    let (rows, columns) = F::rows_and_columns(d.variant);
    let first = |wrong: &dyn Fn(&Zone) -> bool| d.zones.iter().position(wrong);
    let too_many = (d.zones.len() > MOST_ZONES).then_some(MOST_ZONES);
    let id = first(&|zone| !is_id(&zone.id));
    let long = first(&|zone| zone.id.chars().count() > MOST_CHARACTERS);
    let unknown = first(&|zone| !F::ZONES.contains(&zone.id.as_str()));
    let twice = again(&d.zones, |one, other| one.id == other.id);
    let too_low = first(&|zone| !inside(zone.rows, rows));
    let too_wide = first(&|zone| !inside(zone.columns, columns));
    let outside = Mistake::ZoneOutsideTheDevice;
    within(too_many, Mistake::TooManyZones, "zone", "id")
        .or(within(id, Mistake::ZoneId, "zone", "id"))
        .or(within(long, Mistake::TooLong, "zone", "id"))
        .or(within(unknown, Mistake::UnknownZone, "zone", "id"))
        .or(within(twice, Mistake::SameZoneTwice, "zone", "id"))
        .or(within(too_low, outside, "zone", "rows"))
        .or(within(too_wide, outside, "zone", "columns"))
        .or(wrong_for_the_family(d))
        .or(within(
            again(&d.zones, overlap),
            Mistake::ZonesOverlap,
            "zone",
            "rows",
        ))
}

fn untried<F: Family>(d: &Description<F>) -> Option<Found> {
    let first = |wrong: &dyn Fn(&Untried) -> bool| d.untried.iter().position(wrong);
    let room = MOST_ZONES.saturating_sub(d.zones.len());
    let too_many = (d.untried.len() > room).then_some(room);
    let id = first(&|one| !is_id(&one.id));
    let long = first(&|one| one.id.chars().count() > MOST_CHARACTERS);
    let unknown = first(&|one| !F::ZONES.contains(&one.id.as_str()));
    let tried = first(&|one| d.zones.iter().any(|zone| zone.id == one.id));
    let twice = again(&d.untried, |one, other| one.id == other.id);
    within(too_many, Mistake::TooManyZones, "untried", "id")
        .or(within(id, Mistake::ZoneId, "untried", "id"))
        .or(within(long, Mistake::TooLong, "untried", "id"))
        .or(within(unknown, Mistake::UnknownZone, "untried", "id"))
        .or(within(
            tried.or(twice),
            Mistake::SameZoneTwice,
            "untried",
            "id",
        ))
}

fn wrong_for_the_family<F: Family>(d: &Description<F>) -> Option<Found> {
    let mut zones = d.zones.iter().enumerate();
    zones.find_map(|(at, zone)| {
        let (key, _) = F::mistake_in_a_zone(zone)?;
        within(Some(at), Mistake::ZoneOfTheFamily, "zone", key)
    })
}

pub(crate) fn inside((first, last): (u8, u8), size: u8) -> bool {
    first <= last && last < size
}

fn overlap(one: &Zone, other: &Zone) -> bool {
    let meet = |a: (u8, u8), b: (u8, u8)| a.0 <= b.1 && b.0 <= a.1;
    meet(one.rows, other.rows) && meet(one.columns, other.columns)
}
