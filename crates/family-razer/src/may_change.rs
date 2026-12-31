// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Description, Support};

use crate::{Group, Razer};

pub(crate) type May = (&'static str, &'static [&'static str]);

pub(crate) const MAY_BE_SENT_COLORS: &[May] = &[("1532:0099", &["1.2"]), ("1532:0287", &["1.3"])];
const WITH_THE_TESTER: &str = "any, with the tester";
const ANY: &str = "any";

pub(crate) fn not_on_the_list(list: &[May], model: &Description<Razer>) -> Option<String> {
    let listed = |id: &str, on: &str| {
        let mut known = list.iter();
        known.any(|(known, firmware)| *known == id && firmware.contains(&on))
    };
    let mut colored = colored(model).into_iter();
    let (id, on) = colored.find(|(id, on)| !on.iter().all(|one| listed(id, one)))?;
    Some(format!(
        "this file lets Commander send colors to {id}, and the list MAY_BE_SENT_COLORS in \
         crates/family-razer/src/may_change.rs doesn't have that yet. If somebody saw the colors \
         work, or if it is for the tester, make the line there (\"{id}\", &{on:?})"
    ))
}

fn colored(model: &Description<Razer>) -> Vec<(String, Vec<String>)> {
    let on = match model.support {
        Support::Listed => vec![WITH_THE_TESTER.into()],
        Support::Reported | Support::Tested if !model.groups.contains(&Group::ColorFrame) => {
            return Vec::new();
        }
        Support::Reported => model.firmware.clone(),
        Support::Tested => vec![ANY.into()],
    };
    let name = |id: &model::UsbId| format!("{:04x}:{:04x}", id.vendor, id.product);
    model.usb.iter().map(|id| (name(id), on.clone())).collect()
}

#[cfg(test)]
mod tests {
    use sim::razer::TOYS;

    use super::*;
    use crate::descriptions;
    use crate::models::on_the_list;

    const LIST: &[May] = &[("1532:ff01", &["1.2"]), ("1532:ff02", &["1.3"])];

    #[test]
    fn the_list_has_what_the_model_files_give_and_nothing_else() {
        let now: Vec<_> = descriptions().unwrap().iter().flat_map(colored).collect();
        let owned = |known: &[&str]| known.iter().map(|one| one.to_string()).collect();
        let listed: Vec<(String, Vec<String>)> = MAY_BE_SENT_COLORS
            .iter()
            .map(|(id, firmware)| (id.to_string(), owned(firmware)))
            .collect();
        assert!(
            now == listed,
            "\n\nMAY_BE_SENT_COLORS in crates/family-razer/src/may_change.rs has another list \
             than the model files.\nIf the model files are right, make it:\n{now:?}\n"
        );
    }

    #[test]
    fn a_file_that_gives_more_colors_than_the_list_stops_every_model() {
        let [mouse, keyboard, only_reads] = TOYS else {
            panic!("other toys");
        };
        let groups = "groups = [\"information\"]";
        let both = "groups = [\"information\", \"color-frame\"]";
        for ((file, text), was, now, line) in [
            (
                keyboard,
                "[\"1.3\"]",
                "[\"1.3\", \"1.6\"]",
                "(\"1532:ff02\", &[\"1.3\", \"1.6\"])",
            ),
            (
                mouse,
                "[\"1.2\"]",
                "[\"1.3\"]",
                "(\"1532:ff01\", &[\"1.3\"])",
            ),
            (
                keyboard,
                "[\"1532:ff02\"]",
                "[\"1532:ff02\", \"1532:ff09\"]",
                "(\"1532:ff09\", &[\"1.3\"])",
            ),
            (
                keyboard,
                "\"reported\"",
                "\"tested\"",
                "(\"1532:ff02\", &[\"any\"])",
            ),
            (
                only_reads,
                "\"reported\"",
                "\"listed\"",
                "(\"1532:ff03\", &[\"any, with the tester\"])",
            ),
            (only_reads, groups, both, "(\"1532:ff03\", &[\"1.2\"])"),
        ] {
            assert!(text.contains(was), "{was}");
            let changed = text.replacen(was, now, 1);
            let files = [*mouse, *keyboard, *only_reads]
                .map(|(name, whole)| (name, if name == *file { &*changed } else { whole }));
            let wrong = on_the_list(&files, LIST).unwrap_err().to_string();
            assert!(wrong.starts_with(file), "{wrong}");
            assert!(wrong.contains("MAY_BE_SENT_COLORS"), "{wrong}");
            assert!(wrong.contains(line), "{wrong}");
        }
        let all = on_the_list(TOYS, LIST).unwrap();
        assert_eq!(all.descriptions().len(), TOYS.len());
    }

    #[test]
    fn a_file_that_gives_fewer_colors_is_no_danger() {
        let (file, text) = TOYS[0];
        let fewer = text.replacen("[\"information\", \"color-frame\"]", "[\"information\"]", 1);
        assert!(on_the_list(&[(file, &fewer)], LIST).is_ok());
        assert_ne!(fewer, text);
    }
}
