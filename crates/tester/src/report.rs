// SPDX-License-Identifier: GPL-2.0-or-later

use std::io;

pub trait Paper {
    fn add(&mut self, text: &str) -> io::Result<()>;

    fn put_first(&mut self, summary: &str) -> io::Result<()>;
}

pub(crate) struct Report {
    paper: Box<dyn Paper>,
    failed: Option<io::ErrorKind>,
}

impl Report {
    pub(crate) fn on(paper: Box<dyn Paper>) -> Self {
        Self {
            paper,
            failed: None,
        }
    }

    pub(crate) fn failed(&self) -> Option<io::ErrorKind> {
        self.failed
    }

    pub(crate) fn note(&mut self, text: &str) {
        for line in text.split('\n') {
            if self.failed.is_none() {
                let added = self.paper.add(&format!("{line}\n"));
                self.failed = added.err().map(|error| error.kind());
            }
        }
    }

    pub(crate) fn put_first(&mut self, summary: &str) {
        if self.failed.is_none() {
            let put = self.paper.put_first(summary);
            self.failed = put.err().map(|error| error.kind());
        }
    }
}
