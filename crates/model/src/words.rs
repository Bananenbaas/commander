// SPDX-License-Identifier: GPL-2.0-or-later

use crate::mistake::{MOST_CHARACTERS, MOST_ZONES};
use crate::{Description, Family, Mistake};

const MISSING: &str = "missing field ";

const QUOTES: &str = "text needs straight quotation marks around it, such as \"Razer\"; true and \
                      false have none and are in lower case";

const WHOLE: &[(&str, &str)] = &[
    (
        "string values must be quoted, expected literal string",
        QUOTES,
    ),
    ("invalid boolean, expected `true`", QUOTES),
    ("invalid boolean, expected `false`", QUOTES),
    (
        "invalid basic string, expected `\"`",
        "the quotation mark at the end is missing",
    ),
    (
        "unexpected leading zero, expected nothing",
        "a number can't start with a zero",
    ),
    ("duplicate key", "this key is there twice"),
];

const STARTS: &[(&str, &str)] = &[
    ("unknown field ", "unknown key "),
    ("unknown variant ", "unknown name "),
    ("invalid type: string ", "found the text "),
    ("invalid type: integer ", "found the number "),
    ("invalid type: floating point ", "found the number "),
    ("invalid type: boolean ", "found "),
    ("invalid type: sequence", "found a list"),
    ("invalid type: map", "found a table"),
    ("invalid value: integer ", "found the number "),
];

const ENDS: &[(&str, &str)] = &[
    ("expected a string", "expected text in quotation marks"),
    ("expected a sequence", "expected a list in square brackets"),
    ("expected a boolean", "expected true or false"),
    ("expected u8", "expected a whole number from 0 to 255"),
    ("expected u16", "expected a whole number from 0 to 65535"),
];

pub(crate) fn is_missing(message: &str) -> bool {
    message.starts_with(MISSING)
}

pub(crate) fn plain(message: &str) -> String {
    if let Some(key) = message.strip_prefix(MISSING) {
        return format!("the key {key} is missing");
    }
    if let Some((_, now)) = WHOLE.iter().find(|(was, _)| *was == message) {
        return (*now).to_string();
    }
    let start = STARTS
        .iter()
        .find_map(|(was, now)| Some(format!("{now}{}", message.strip_prefix(was)?)));
    let message = start.unwrap_or_else(|| message.to_string());
    let end = ENDS
        .iter()
        .find_map(|(was, now)| Some(format!("{}{now}", message.strip_suffix(was)?)));
    end.unwrap_or(message)
}

pub(crate) fn expected<F: Family>(mistake: Mistake, d: &Description<F>) -> String {
    let id = "expected lower-case letters, digits, and hyphens, with a letter or a digit first \
              and last";
    let text = match mistake {
        Mistake::Id | Mistake::ZoneId => id,
        Mistake::NoHyphen => {
            "expected a hyphen inside, such as \"acme-comet\", as the ids without one are for the \
             devices that are built into Commander"
        }
        Mistake::TooLong => {
            return format!(
                "expected at most {MOST_CHARACTERS} characters, as Commander's window takes no more"
            );
        }
        Mistake::NotText => {
            "expected only characters that can be read, without a tab, a line break, or another \
             control character, as Commander's window takes none of those"
        }
        Mistake::TooManyZones => {
            return format!(
                "expected at most {MOST_ZONES} zones, as Commander's window takes no more"
            );
        }
        Mistake::Name => "expected a name, but there is nothing between the quotation marks",
        Mistake::NoUsbId => {
            return format!(
                "expected at least one number, such as [\"{:04x}:0001\"]",
                F::VENDOR
            );
        }
        Mistake::UsbIdOfAnotherMaker => {
            return format!(
                "every number here must start with {:04x}, the maker of this family",
                F::VENDOR
            );
        }
        Mistake::SameUsbIdTwice => "the same number is there twice",
        Mistake::NoCollection => {
            "expected at least one collection, each with at least one number under `usages`"
        }
        Mistake::NoGroup => "expected at least one group",
        Mistake::SameGroupTwice => "the same group is there twice",
        Mistake::ChangesWithoutATest => {
            "a model with `support = \"listed\"` can only have groups that read. Take the other \
             groups out, or write \"reported\" once somebody saw them work"
        }
        Mistake::NoFirmware => {
            "a model that was tried needs the firmware it was tried on, such as [\"1.3\"]"
        }
        Mistake::NoEvidence => "a model that was tried needs the page that says what was seen",
        Mistake::Variant => F::mistake_in(d.variant).unwrap_or_default(),
        Mistake::UnknownZone => {
            return format!(
                "this family has no zone with that `id`, expected one of `{}`",
                F::ZONES.join("`, `")
            );
        }
        Mistake::UnknownSoftware => {
            return format!(
                "this family has no `software` with that name, expected one of `{}`",
                F::SOFTWARE.join("`, `")
            );
        }
        Mistake::SameZoneTwice => "another zone has this `id` too, and each may be there once",
        Mistake::ZoneOutsideTheDevice => return outside::<F>(d),
        Mistake::ZoneOfTheFamily => {
            let wrong = d.zones.iter().find_map(F::mistake_in_a_zone);
            wrong.map_or("", |(_, what)| what)
        }
        Mistake::ZonesOverlap => {
            "this zone has a light that another zone has too, and each light belongs to one zone"
        }
    };
    text.to_string()
}

fn outside<F: Family>(d: &Description<F>) -> String {
    let (rows, columns) = F::rows_and_columns(d.variant);
    let rows_fit = d
        .zones
        .iter()
        .all(|zone| crate::mistake::inside(zone.rows, rows));
    let (size, what) = if rows_fit {
        (columns, "columns")
    } else {
        (rows, "rows")
    };
    format!(
        "expected the first and the last, the first one not above the last one, and nothing \
         above {}, as this device has {size} {what}",
        size.saturating_sub(1)
    )
}
