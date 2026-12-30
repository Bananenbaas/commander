// SPDX-License-Identifier: GPL-2.0-or-later

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]
#![deny(clippy::print_stdout)]

use std::env;
use std::ffi::OsString;
use std::io;

use devices::{Ended, Program, run};

fn main() -> Result<(), String> {
    let args: Vec<OsString> = env::args_os().skip(1).collect();
    let program = match args.as_slice() {
        [] => Program::new(),
        [echo] if echo == "--echo" => Program::new().with_echo(),
        _ => return Err("Commander starts this program, and it takes no arguments".into()),
    };
    match run(program, io::stdin(), io::stdout()) {
        Ended::Stopped | Ended::Closed => Ok(()),
        Ended::TooLong => Err("a line without an end came in".into()),
        Ended::Failed(why) => Err(why),
    }
}
