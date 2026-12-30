// SPDX-License-Identifier: GPL-2.0-or-later

mod bytes;
mod clock;
mod dry;
mod file;
mod halt;
mod hide;
mod input;
mod job;
mod notes;
mod plan;
mod programs;
mod report;
mod run;
mod screen;
mod text;

use std::io::{self, Write};
use std::time::Duration;

use family_razer::Models;
use hid::{Devices, Failure, NotAlone, Stop};
use model::WrongFile;

pub use file::OnDisk;
pub use input::{Input, Line, Typed};
pub use report::Paper;

pub trait Pc {
    fn programs(&self) -> Result<Vec<String>, Failure>;

    fn devices(&self) -> Result<Devices, NotAlone>;

    fn new_report(&self, name: &str) -> io::Result<Box<dyn Paper>>;

    fn personal_names(&self) -> Vec<String>;
}

pub struct Parts {
    pub pc: Box<dyn Pc>,
    pub input: Box<dyn Input>,
    pub stop: Stop,
    pub patience: Duration,
    pub tick: Duration,
}

pub fn start(
    models: Result<Models, WrongFile>,
    arguments: &[String],
    out: &mut dyn Write,
    real: impl FnOnce() -> Parts,
) -> u8 {
    match arguments {
        [] => run::run(models, real(), out),
        [only] if only == "--dry-run" => dry::run(models, out),
        _ => {
            let _written = writeln!(out, "{}", text::USAGE);
            2
        }
    }
}
