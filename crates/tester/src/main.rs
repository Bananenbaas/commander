// SPDX-License-Identifier: GPL-2.0-or-later

use std::env;
use std::io::{self, BufReader};
use std::path::Path;
use std::process::ExitCode;
use std::time::Duration;

use family::Models;
use family_nzxt::Nzxt;
use family_razer::Razer;
use hid::{Devices, Failure, NotAlone, Stop, programs_of_this_computer};
use tester::{OnDisk, Paper, Parts, Pc, Tested, Typed, start};

const PATIENCE: Duration = Duration::from_secs(10);
const TICK: Duration = Duration::from_millis(5);

struct ThisComputer;

impl Pc for ThisComputer {
    fn programs(&self) -> Result<Vec<String>, Failure> {
        programs_of_this_computer()
    }

    fn devices(&self) -> Result<Devices, NotAlone> {
        Devices::of_this_computer()
    }

    fn new_report(&self, name: &str) -> io::Result<Box<dyn Paper>> {
        let program = env::current_exe()?;
        let folder = program.parent().ok_or(io::ErrorKind::NotFound)?;
        Ok(Box::new(OnDisk::create(folder, name)?))
    }

    fn personal_names(&self) -> Vec<String> {
        let names = ["USERNAME", "COMPUTERNAME"].into_iter();
        let home = env::var("USERPROFILE").ok();
        let home = home.as_deref().and_then(|home| Path::new(home).file_name());
        let home = home.map(|name| name.to_string_lossy().into_owned());
        names
            .filter_map(|name| env::var(name).ok())
            .chain(home)
            .collect()
    }
}

fn main() -> ExitCode {
    let arguments: Vec<String> = env::args_os()
        .skip(1)
        .map(|argument| argument.to_string_lossy().into_owned())
        .collect();
    let brands = vec![
        Tested::of(Models::<Nzxt>::built_in()),
        Tested::of(Models::<Razer>::built_in()),
    ];
    start(brands, &arguments, &mut io::stdout(), || {
        let stop = Stop::new();
        let input = Typed::from(BufReader::new(io::stdin()), &stop);
        Parts {
            pc: Box::new(ThisComputer),
            input: Box::new(input),
            stop,
            patience: PATIENCE,
            tick: TICK,
        }
    })
    .into()
}
