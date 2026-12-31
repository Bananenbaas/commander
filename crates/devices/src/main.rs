// SPDX-License-Identifier: GPL-2.0-or-later

#![cfg_attr(not(debug_assertions), windows_subsystem = "windows")]
#![deny(clippy::print_stdout)]

use std::env;
use std::ffi::OsString;
use std::io;

use hid::Devices;

use devices::{Ended, NotAlone, Program, of_this_computer, run};

fn none_for_an_echo() -> Result<Devices, NotAlone> {
    let why = "no devices can be found, because this is only a measurement of the messages";
    Err(NotAlone::NoDevices(why.into()))
}

fn main() -> Result<(), String> {
    hid::says_what_it_worked_on();
    let args: Vec<OsString> = env::args_os().skip(1).collect();
    let program = match args.as_slice() {
        [] => Program::new(of_this_computer),
        [echo] if echo == "--echo" => Program::new(none_for_an_echo).with_echo(),
        _ => return Err("Commander starts this program, and it takes no arguments".into()),
    };
    match run(program, io::stdin(), io::stdout()) {
        Ended::Stopped | Ended::Closed => Ok(()),
        Ended::TooLong => Err("a line without an end came in".into()),
        Ended::Failed(why) => Err(why),
    }
}
