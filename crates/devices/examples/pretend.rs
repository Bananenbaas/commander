// SPDX-License-Identifier: GPL-2.0-or-later

use std::env;
use std::io;

use devices::{Ended, Program, run};
use sim::Computer;

fn main() -> Result<(), String> {
    let computer = Computer::new(&[]);
    let program = Program::new(move || Ok(computer.devices()));
    let program = match env::args().nth(1).as_deref() {
        None => program,
        Some("--echo") => program.with_echo(),
        Some(other) => return Err(format!("no {other}")),
    };
    match run(program, io::stdin(), io::stdout()) {
        Ended::Stopped | Ended::Closed => Ok(()),
        Ended::TooLong => Err("a line without an end came in".into()),
        Ended::Failed(why) => Err(why),
    }
}
