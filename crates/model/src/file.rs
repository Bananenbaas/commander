// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;
use std::marker::PhantomData;

use serde::de::value::MapAccessDeserializer;
use serde::de::{DeserializeOwned, Error, IntoDeserializer, MapAccess, Unexpected, Visitor};
use serde::{Deserialize, Deserializer};

use crate::{Collection, Description, Family, Shape, Support, Untried, UsbId, Zone};

#[derive(Deserialize)]
#[serde(
    deny_unknown_fields,
    bound(deserialize = "F::Group: DeserializeOwned, F::Variant: DeserializeOwned")
)]
pub(crate) struct File<F: Family> {
    id: String,
    maker: String,
    name: String,
    kind: Word<Shape>,
    software: String,
    support: Word<Support>,
    usb: Vec<Pair>,
    firmware: Vec<String>,
    evidence: String,
    variant: Keys<F::Variant>,
    groups: Vec<Word<F::Group>>,
    collection: Vec<Keys<CollectionKeys>>,
    zone: Vec<Keys<ZoneKeys>>,
    #[serde(default)]
    untried: Vec<Keys<UntriedKeys>>,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct CollectionKeys {
    interface: Interface,
    usages: Vec<Pair>,
    feature: u16,
    numbered: bool,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct ZoneKeys {
    id: String,
    label: String,
    rows: FirstAndLast,
    columns: FirstAndLast,
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct UntriedKeys {
    id: String,
    label: String,
}

#[derive(Clone, Copy, Deserialize)]
#[serde(try_from = "String")]
struct Pair(u16, u16);

#[derive(Clone, Copy, Deserialize)]
#[serde(try_from = "Vec<u8>")]
struct FirstAndLast(u8, u8);

struct Interface(Option<u8>);

struct Word<T>(T);

struct Keys<T>(T);

struct OnlyKeys<T>(PhantomData<T>);

impl TryFrom<String> for Pair {
    type Error = String;

    fn try_from(text: String) -> Result<Self, String> {
        let number = |digits: &str| {
            let good = |b: u8| b.is_ascii_digit() || (b'a'..=b'f').contains(&b);
            let four = digits.len() == 4 && digits.bytes().all(good);
            four.then(|| u16::from_str_radix(digits, 16).ok()).flatten()
        };
        let halves = text.split_once(':');
        let pair = halves.and_then(|(one, other)| Some(Self(number(one)?, number(other)?)));
        pair.ok_or_else(|| {
            format!(
                "found `{text}`, expected four digits, a colon, and four digits, such as \
                 \"1532:0287\"; the letters a to f count as digits, in lower case"
            )
        })
    }
}

impl TryFrom<Vec<u8>> for FirstAndLast {
    type Error = &'static str;

    fn try_from(numbers: Vec<u8>) -> Result<Self, Self::Error> {
        match numbers[..] {
            [first, last] => Ok(Self(first, last)),
            _ => Err("expected two numbers, the first and the last, such as [0, 5]"),
        }
    }
}

impl<'de> Deserialize<'de> for Interface {
    fn deserialize<D: Deserializer<'de>>(from: D) -> Result<Self, D::Error> {
        from.deserialize_any(NumberOrNone)
    }
}

struct NumberOrNone;

impl Visitor<'_> for NumberOrNone {
    type Value = Interface;

    fn expecting(&self, f: &mut fmt::Formatter) -> fmt::Result {
        f.write_str("a whole number from 0 to 255, or \"none\"")
    }

    fn visit_i64<E: Error>(self, number: i64) -> Result<Interface, E> {
        let wrong = |_| E::invalid_value(Unexpected::Signed(number), &self);
        let interface = u8::try_from(number).map_err(wrong)?;
        Ok(Interface(Some(interface)))
    }

    fn visit_str<E: Error>(self, text: &str) -> Result<Interface, E> {
        match text {
            "none" => Ok(Interface(None)),
            _ => Err(E::invalid_type(Unexpected::Str(text), &self)),
        }
    }
}

pub fn word<'de, T: Deserialize<'de>, D: Deserializer<'de>>(from: D) -> Result<T, D::Error> {
    T::deserialize(String::deserialize(from)?.into_deserializer())
}

impl<'de, T: Deserialize<'de>> Deserialize<'de> for Word<T> {
    fn deserialize<D: Deserializer<'de>>(from: D) -> Result<Self, D::Error> {
        word(from).map(Self)
    }
}

impl<'de, T: Deserialize<'de>> Deserialize<'de> for Keys<T> {
    fn deserialize<D: Deserializer<'de>>(from: D) -> Result<Self, D::Error> {
        from.deserialize_map(OnlyKeys(PhantomData))
    }
}

impl<'de, T: Deserialize<'de>> Visitor<'de> for OnlyKeys<T> {
    type Value = Keys<T>;

    fn expecting(&self, f: &mut fmt::Formatter) -> fmt::Result {
        f.write_str("keys with their values")
    }

    fn visit_map<A: MapAccess<'de>>(self, map: A) -> Result<Self::Value, A::Error> {
        T::deserialize(MapAccessDeserializer::new(map)).map(Keys)
    }
}

impl<F: Family> From<File<F>> for Description<F> {
    fn from(file: File<F>) -> Self {
        let id = |Pair(vendor, product)| UsbId { vendor, product };
        Self {
            id: file.id,
            maker: file.maker,
            name: file.name,
            shape: file.kind.0,
            software: file.software,
            support: file.support.0,
            usb: file.usb.into_iter().map(id).collect(),
            firmware: file.firmware,
            evidence: file.evidence,
            variant: file.variant.0,
            groups: file.groups.into_iter().map(|Word(group)| group).collect(),
            collections: file.collection.into_iter().map(collection).collect(),
            zones: file.zone.into_iter().map(zone).collect(),
            untried: file.untried.into_iter().map(untried).collect(),
        }
    }
}

fn untried(Keys(keys): Keys<UntriedKeys>) -> Untried {
    Untried {
        id: keys.id,
        label: keys.label,
    }
}

fn collection(Keys(keys): Keys<CollectionKeys>) -> Collection {
    let usages = keys.usages.into_iter();
    Collection {
        interface: keys.interface.0,
        usages: usages.map(|Pair(page, usage)| (page, usage)).collect(),
        feature: keys.feature,
        numbered: keys.numbered,
    }
}

fn zone(Keys(keys): Keys<ZoneKeys>) -> Zone {
    Zone {
        id: keys.id,
        label: keys.label,
        rows: (keys.rows.0, keys.rows.1),
        columns: (keys.columns.0, keys.columns.1),
    }
}
