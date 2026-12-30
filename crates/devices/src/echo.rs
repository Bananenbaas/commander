// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::mpsc::{Receiver, SyncSender};
use std::time::Instant;

use wire::{Control, Number, Press, Report, Use};

use crate::router::Incoming;

pub fn echo(of: Use, asked: &Receiver<()>, to: &SyncSender<Incoming>) {
    let start = Instant::now();
    let mut down = false;
    for () in asked {
        down = !down;
        let ms = u64::try_from(start.elapsed().as_millis()).ok();
        let Some(at) = ms.and_then(Number::new) else {
            return;
        };
        let press = Press {
            control: Control::Key,
            index: 0,
            down,
            at,
        };
        if to.send(Incoming::Device(of, Report::Press(press))).is_err() {
            return;
        }
    }
}
