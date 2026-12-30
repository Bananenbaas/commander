// SPDX-License-Identifier: GPL-2.0-or-later

use hid::{Devices, Listed};

fn main() {
    let devices = match Devices::of_this_computer() {
        Ok(devices) => devices,
        Err(why) => return println!("the devices aren't free: {why:?}"),
    };
    match devices.list() {
        Ok(listed) => {
            let mut lines: Vec<String> = listed.iter().map(line).collect();
            lines.sort();
            println!("{}", lines.join("\n"));
        }
        Err(why) => println!("no list: {why:?}"),
    }
}

fn line(one: &Listed) -> String {
    let place = |number: Option<u8>| number.map_or("none".into(), |number| number.to_string());
    let start = format!(
        "{:04x}:{:04x} interface {} number {}",
        one.usb.vendor,
        one.usb.product,
        place(one.interface),
        place(one.number)
    );
    let Some(reports) = &one.reports else {
        return format!("{start} unread");
    };
    let (page, usage) = reports.usage;
    format!(
        "{start} usage {page:04x}:{usage:04x} input {} output {} feature {} numbers {:?}",
        reports.input, reports.output, reports.feature, reports.feature_numbers
    )
}
