// SPDX-License-Identifier: GPL-2.0-or-later

use family::Brand;
use model::{Description, UsbId};

use crate::brands::Tried;
use crate::plan::{SHADES, Way, label, name, steps, way};
use crate::text;

pub(crate) struct Job<F: Brand> {
    pub model: Description<F>,
    pub usb: UsbId,
    pub name: String,
    pub label: String,
    pub way: Way,
    pub next: usize,
    pub read: Read,
    pub colors: bool,
    pub changed: bool,
    pub connected_again: bool,
    pub refused: usize,
    pub reason: Option<&'static str>,
    results: Vec<Part>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Read {
    NotYet,
    Partly,
    All,
}

#[derive(Clone, Default)]
struct Part {
    started: bool,
    result: Option<String>,
}

impl<F: Tried> Job<F> {
    pub(crate) fn new(model: Description<F>, usb: UsbId) -> Self {
        let way = way(&model);
        Self {
            name: name(&model),
            label: label(&model, usb),
            way,
            next: 0,
            read: Read::NotYet,
            colors: way != Way::OnlyReads,
            changed: false,
            connected_again: false,
            refused: 0,
            reason: None,
            results: vec![Part::default(); model.zones.len()],
            model,
            usb,
        }
    }

    pub(crate) fn kind(&self) -> &'static str {
        if self.colors {
            text::COLORS
        } else {
            text::READ_ONLY
        }
    }

    pub(crate) fn part(&self) -> Option<(String, String)> {
        let zone = self.model.zones.get(self.next)?;
        Some((zone.id.clone(), text::part(&zone.id)))
    }
    pub(crate) fn step(&self, shade: usize) -> (usize, usize) {
        (self.next * SHADES.len() + shade + 1, steps(&self.model))
    }

    pub(crate) fn starts(&mut self) {
        if let Some(part) = self.results.get_mut(self.next) {
            part.started = true;
        }
    }

    pub(crate) fn result(&mut self, result: &str) {
        if let Some(part) = self.results.get_mut(self.next) {
            part.result = Some(result.into());
        }
        self.next += 1;
        self.connected_again = false;
    }

    fn parts(&self) -> impl Iterator<Item = (String, &Part)> {
        let zones = self.model.zones.iter();
        zones.map(|zone| text::part(&zone.id)).zip(&self.results)
    }

    pub(crate) fn after(&self) -> Vec<String> {
        let changed = if self.changed {
            F::way_back(self.model.shape)
        } else {
            text::NOTHING_CHANGED.into()
        };
        let again = F::START_AGAIN.map(str::to_string);
        [changed].into_iter().chain(again).collect()
    }

    pub(crate) fn details(&self) -> Vec<String> {
        if !self.colors {
            let result = match self.read {
                Read::NotYet => text::NOT_READ,
                Read::Partly => text::PARTLY_READ,
                Read::All => text::READ_ONLY,
            };
            return vec![format!("{}: {result}", self.label)];
        }
        let parts = self.parts();
        let lines = parts.map(|(name, part)| format!("  {name}: {}", part.words()));
        [format!("{}:", self.label)]
            .into_iter()
            .chain(lines)
            .collect()
    }

    pub(crate) fn summary(&self) -> String {
        let mut lines = vec!["Summary".into(), self.label.clone()];
        if self.colors {
            let (tested, skipped): (Vec<_>, Vec<_>) = self
                .parts()
                .partition(|(_, part)| part.started || part.result.is_some());
            let short =
                |(name, part): (String, &Part)| format!("  {name}: {}", short(&part.words()));
            lines.extend(tested.into_iter().map(short));
            if !skipped.is_empty() {
                let names: Vec<String> = skipped.into_iter().map(|(name, _)| name).collect();
                let why = self.reason.unwrap_or("the test ended early");
                lines.push(format!("  {}", text::skipped(why, &names.join(", "))));
            }
        } else {
            let result = match self.read {
                Read::NotYet => text::NOT_READ,
                Read::Partly => text::PARTLY_READ,
                Read::All => "The test only read information about this device.",
            };
            lines.push(format!("  {result}"));
        }
        lines.join("\n")
    }
}

impl Part {
    fn words(&self) -> String {
        match (&self.result, self.started) {
            (Some(result), _) => result.clone(),
            (None, true) => text::NOT_FINISHED.into(),
            (None, false) => text::NOT_TESTED.into(),
        }
    }
}

fn short(result: &str) -> String {
    let other = format!("{}: ", text::OTHER);
    if result.starts_with(text::RIGHT) {
        text::COLORS_RIGHT.into()
    } else if result.starts_with(text::NOTHING) {
        text::STAYED_DARK.into()
    } else {
        result.strip_prefix(&other).unwrap_or(result).into()
    }
}
