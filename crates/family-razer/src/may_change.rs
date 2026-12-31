// SPDX-License-Identifier: GPL-2.0-or-later

use family::Allowed;

pub(crate) const MAY_BE_SENT_COLORS: &[Allowed] =
    &[("1532:0099", &["1.2"]), ("1532:0287", &["1.3"])];

#[cfg(test)]
mod tests {
    use family::{colored, fits};
    use sim::razer::TOYS;

    use super::*;
    use crate::{Razer, descriptions};

    const LIST: &[Allowed] = &[("1532:ff01", &["1.2"]), ("1532:ff02", &["1.3"])];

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
            let wrong = fits::<Razer>(&files, LIST).unwrap_err().to_string();
            assert!(wrong.starts_with(file), "{wrong}");
            assert!(wrong.contains("MAY_BE_SENT_COLORS"), "{wrong}");
            assert!(wrong.contains(line), "{wrong}");
        }
        assert_eq!(fits::<Razer>(TOYS, LIST), Ok(()));
    }

    #[test]
    fn a_file_that_gives_fewer_colors_is_no_danger() {
        let (file, text) = TOYS[0];
        let fewer = text.replacen("[\"information\", \"color-frame\"]", "[\"information\"]", 1);
        assert!(fits::<Razer>(&[(file, &fewer)], LIST).is_ok());
        assert_ne!(fewer, text);
    }
}
