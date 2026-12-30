// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;

use serde::de::DeserializeOwned;
use toml::de::DeTable;

use crate::file::File;
use crate::{Description, Family, Model, UsbId, words};

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct WrongFile {
    file: String,
    place: Option<(usize, String)>,
    what: String,
}

impl WrongFile {
    pub fn line(&self) -> Option<usize> {
        self.place.as_ref().map(|(line, _)| *line)
    }

    pub fn what(&self) -> &str {
        &self.what
    }

    pub fn about(file: &str, what: String) -> Self {
        Self {
            file: file.to_string(),
            place: None,
            what,
        }
    }

    fn at(file: &str, text: &str, start: Option<usize>, what: String) -> Self {
        let place = start.map(|start| {
            let before = text.bytes().take(start);
            let line = before.filter(|&b| b == b'\n').count();
            let words = text.lines().nth(line).unwrap_or("").trim();
            (line + 1, words.to_string())
        });
        Self {
            file: file.to_string(),
            place,
            what,
        }
    }

    fn at_key(file: &str, text: &str, key: &str, what: String) -> Self {
        Self::at(file, text, start(text, key, None), what)
    }
}

impl fmt::Display for WrongFile {
    fn fmt(&self, f: &mut fmt::Formatter) -> fmt::Result {
        match &self.place {
            Some((line, words)) => write!(f, "{}, line {line}:\n    {words}\n", self.file)?,
            None => writeln!(f, "{}:", self.file)?,
        }
        f.write_str(&self.what)
    }
}

impl std::error::Error for WrongFile {}

pub fn read<F: Family>(files: &[(&str, &str)]) -> Result<Vec<Model<F>>, WrongFile>
where
    F::Group: DeserializeOwned,
    F::Variant: DeserializeOwned,
{
    let mut models: Vec<(&str, Model<F>)> = Vec::new();
    for (file, text) in files {
        let model = one(file, text)?;
        for (other, earlier) in &models {
            apart(
                file,
                text,
                model.description(),
                other,
                earlier.description(),
            )?;
        }
        models.push((file, model));
    }
    Ok(models.into_iter().map(|(_, model)| model).collect())
}

fn one<F: Family>(file: &str, text: &str) -> Result<Model<F>, WrongFile>
where
    F::Group: DeserializeOwned,
    F::Variant: DeserializeOwned,
{
    let read: File<F> = toml::from_str(text).map_err(|error| {
        let whole = |start: &usize| *start > 0 || !words::is_missing(error.message());
        let start = error.span().map(|span| span.start).filter(whole);
        WrongFile::at(file, text, start, words::plain(error.message()))
    })?;
    let model = Model::checked(read.into()).map_err(|wrong| {
        let (found, description) = *wrong;
        let what = words::expected(found.mistake, &description);
        WrongFile::at(file, text, start(text, found.key, found.entry), what)
    })?;
    named_after_its_number(file, text, model.description())?;
    Ok(model)
}

fn start(text: &str, key: &str, entry: Option<(usize, &str)>) -> Option<usize> {
    let keys = DeTable::parse(text).ok()?;
    let mut value = keys.get_ref().get(key)?;
    if let Some((at, field)) = entry {
        let list = value.get_ref().as_array()?;
        value = list.get(at)?.get_ref().as_table()?.get(field)?;
    }
    Some(value.span().start)
}

fn named_after_its_number<F: Family>(
    file: &str,
    text: &str,
    description: &Description<F>,
) -> Result<(), WrongFile> {
    let first = description.usb.first();
    let expected = first.map(|id| format!("{:04x}-{:04x}.toml", id.vendor, id.product));
    let name = file.rsplit('/').next();
    if expected.is_some() && name == expected.as_deref() {
        return Ok(());
    }
    let what = format!(
        "the name of this file must be {}, after the first number here",
        expected.unwrap_or_default()
    );
    Err(WrongFile::at_key(file, text, "usb", what))
}

fn apart<F: Family>(
    file: &str,
    text: &str,
    description: &Description<F>,
    other: &str,
    earlier: &Description<F>,
) -> Result<(), WrongFile> {
    if description.id == earlier.id {
        let what = format!("{other} has this `id` too, and each model needs its own");
        return Err(WrongFile::at_key(file, text, "id", what));
    }
    let taken = |id: &UsbId| earlier.usb.contains(id);
    if description.usb.iter().any(taken) {
        let what =
            format!("{other} has one of these numbers too, and each device belongs to one file");
        return Err(WrongFile::at_key(file, text, "usb", what));
    }
    Ok(())
}
