// SPDX-License-Identifier: GPL-2.0-or-later

use family::{Models, files};
use model::{Description, WrongFile};

use crate::Nzxt;

pub(crate) const FILES: &[(&str, &str)] = files!["1e71-2012", "1e71-201f"];

pub fn descriptions() -> Result<Vec<Description<Nzxt>>, WrongFile> {
    Models::built_in().map(|models| models.descriptions())
}
