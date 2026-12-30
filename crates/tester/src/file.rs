// SPDX-License-Identifier: GPL-2.0-or-later

use std::fs::File;
use std::io::{self, Seek, Write};
use std::path::Path;

use crate::Paper;

pub struct OnDisk {
    file: File,
    text: String,
}

impl OnDisk {
    #[allow(clippy::disallowed_methods)]
    pub fn create(folder: &Path, name: &str) -> io::Result<Self> {
        let plain = |c: char| c.is_ascii_alphanumeric() || c == '-' || c == '.';
        if name.is_empty() || !name.chars().all(plain) || !folder.is_dir() {
            return Err(io::ErrorKind::InvalidInput.into());
        }
        Ok(Self {
            file: File::create_new(folder.join(name))?,
            text: String::new(),
        })
    }
}

impl Paper for OnDisk {
    fn add(&mut self, text: &str) -> io::Result<()> {
        self.file.write_all(text.as_bytes())?;
        self.file.sync_data()?;
        self.text.push_str(text);
        Ok(())
    }

    fn put_first(&mut self, summary: &str) -> io::Result<()> {
        self.text.insert_str(0, summary);
        self.file.rewind()?;
        self.file.write_all(self.text.as_bytes())?;
        self.file.sync_data()
    }
}

#[cfg(test)]
#[allow(clippy::disallowed_methods)]
mod tests {
    use std::fs;

    use super::*;

    #[test]
    fn a_report_is_a_new_file_with_the_summary_on_top() {
        let program = std::env::current_exe().unwrap();
        let folder = program.parent().unwrap();
        let name = format!("report-test-{}.txt", crate::clock::Moment::now().clock());
        let name = name.replace(':', "-");
        let mut report = OnDisk::create(folder, &name).unwrap();
        report.add("one\n").unwrap();
        report.add("two\n").unwrap();
        assert!(OnDisk::create(folder, &name).is_err());
        report.put_first("first\n").unwrap();
        report.add("three\n").unwrap();
        drop(report);
        let path = folder.join(&name);
        let text = fs::read_to_string(&path).unwrap();
        fs::remove_file(&path).unwrap();
        assert_eq!(text, "first\none\ntwo\nthree\n");
    }

    #[test]
    fn only_a_plain_name_in_a_folder_is_made() {
        let program = std::env::current_exe().unwrap();
        let folder = program.parent().unwrap();
        for name in ["", r"..\a.txt", "a/b", r"\\?\hid#vid_1532", "a:b"] {
            assert!(OnDisk::create(folder, name).is_err(), "{name}");
        }
        assert!(OnDisk::create(&folder.join("nowhere"), "a.txt").is_err());
        assert!(OnDisk::create(&program, "a.txt").is_err());
    }
}
