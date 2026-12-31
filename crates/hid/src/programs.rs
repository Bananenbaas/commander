// SPDX-License-Identifier: GPL-2.0-or-later

use model::Software;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Program {
    pub name: &'static str,
    pub exact: &'static [&'static str],
    pub starts: &'static [&'static str],
    pub stays: bool,
}

const RAZER_SYNAPSE: Program = Program {
    name: "Razer Synapse",
    exact: &[
        "razersynapse",
        "razersynapse3",
        "rzsynapse",
        "razerappengine",
    ],
    starts: &[],
    stays: false,
};

pub fn of_the_maker(software: Software) -> &'static Program {
    match software {
        Software::RazerSynapse => &RAZER_SYNAPSE,
    }
}

impl Program {
    fn is(&self, name: &str) -> bool {
        let name = name.strip_suffix(".exe").unwrap_or(name);
        self.exact.contains(&name) || self.starts.iter().any(|start| name.starts_with(start))
    }

    pub fn running(files: &[String], wanted: &[Self]) -> Vec<&'static str> {
        let names = files
            .iter()
            .map(|file| file.to_lowercase().replace(' ', ""));
        let names: Vec<String> = names.collect();
        let there = |program: &&Self| names.iter().any(|name| program.is(name));
        let found = wanted.iter().filter(there);
        found.map(|program| program.name).collect()
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn synapse_is_known_by_four_names_and_not_by_its_services() {
        for (file, counts) in [
            ("RazerSynapse.exe", true),
            ("razer synapse.EXE", true),
            ("RazerSynapse3", true),
            ("RzSynapse.exe", true),
            ("RazerAppEngine.exe", true),
            ("RazerSynapseService.exe", false),
            ("Razer Synapse Service Process.exe", false),
            ("Razer Central Service.exe", false),
            ("Razer Central.exe", false),
            ("explorer.exe", false),
            ("", false),
        ] {
            let running = [file.to_string()];
            let synapse = *of_the_maker(Software::RazerSynapse);
            let found = Program::running(&running, &[synapse]);
            assert_eq!(!found.is_empty(), counts, "{file}");
        }
    }

    #[test]
    fn a_program_is_named_once_however_often_it_runs() {
        let open = Program {
            name: "OpenRGB",
            exact: &[],
            starts: &["openrgb"],
            stays: false,
        };
        let other = Program {
            name: "Other",
            ..open
        };
        let files = ["OpenRGB.exe", "openrgb-helper.exe"].map(String::from);
        assert_eq!(Program::running(&files, &[open]), ["OpenRGB"]);
        assert_eq!(Program::running(&files, &[open, other]).len(), 2);
        assert!(Program::running(&[], &[open]).is_empty());
    }
}
