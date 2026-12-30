// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Description, Support};

use crate::{Group, Razer};

const MAY_BE_SENT_COLORS: &[(&str, &[&str])] = &[("1532:0287", &["1.3"])];
const WITH_THE_TESTER: &str = "any, with the tester";
const ANY: &str = "any";

pub(crate) fn not_on_the_list(model: &Description<Razer>) -> Option<String> {
    let listed = |id: &str, on: &str| {
        let mut known = MAY_BE_SENT_COLORS.iter();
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
    use super::*;
    use crate::descriptions;
    use crate::models::built_in;

    const KEYBOARD: (&str, &str) = (
        "crates/family-razer/models/1532-0287.toml",
        include_str!("../models/1532-0287.toml"),
    );
    const MOUSE: (&str, &str) = (
        "crates/family-razer/models/1532-0099.toml",
        include_str!("../models/1532-0099.toml"),
    );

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
        let groups = "groups = [\"information\"]";
        let both = "groups = [\"information\", \"color-frame\"]";
        for ((file, text), was, now, line) in [
            (
                KEYBOARD,
                "[\"1.3\"]",
                "[\"1.3\", \"1.6\"]",
                "&[\"1.3\", \"1.6\"]",
            ),
            (
                KEYBOARD,
                "[\"1.3\"]",
                "[\"1.4\"]",
                "(\"1532:0287\", &[\"1.4\"])",
            ),
            (
                KEYBOARD,
                "[\"1532:0287\"]",
                "[\"1532:0287\", \"1532:0288\"]",
                "\"1532:0288\"",
            ),
            (
                KEYBOARD,
                "\"reported\"",
                "\"tested\"",
                "(\"1532:0287\", &[\"any\"])",
            ),
            (
                MOUSE,
                "\"reported\"",
                "\"listed\"",
                "&[\"any, with the tester\"]",
            ),
            (MOUSE, groups, both, "(\"1532:0099\", &[\"1.2\"])"),
        ] {
            assert!(text.contains(was), "{was}");
            let changed = text.replacen(was, now, 1);
            let wrong = built_in(&[(file, &changed)]).unwrap_err().to_string();
            assert!(wrong.starts_with(file), "{wrong}");
            assert!(wrong.contains("MAY_BE_SENT_COLORS"), "{wrong}");
            assert!(wrong.contains(line), "{wrong}");
        }
        assert_eq!(built_in(&[MOUSE, KEYBOARD]).unwrap().len(), 2);
    }

    #[test]
    fn a_file_that_gives_fewer_colors_is_no_danger() {
        let (file, text) = KEYBOARD;
        let fewer = text.replacen("[\"information\", \"color-frame\"]", "[\"information\"]", 1);
        assert!(built_in(&[(file, &fewer)]).is_ok());
        assert_ne!(fewer, text);
    }
}
