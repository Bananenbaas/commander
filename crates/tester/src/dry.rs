// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::Write;

use family::{Models, packets_of};
use hid::{Checks, Packet, ReadOnly, ReadWrite, Unlocked};
use model::Description;

use crate::brands::{Tested, Tried};
use crate::bytes::hex;
use crate::plan::{SHADES, Way, label, name, steps, way};
use crate::text;

pub(crate) struct Stopped;

pub(crate) fn run(brands: &[Tested], out: &mut dyn Write) -> u8 {
    let mut say = |line: &str| {
        let _written = writeln!(out, "{line}");
    };
    say(text::TITLE);
    say(text::DRY);
    let mut all = brands.iter();
    let done = all.try_for_each(|one| one.brand().dry(&mut say));
    say("");
    say(if done.is_ok() {
        text::DONE
    } else {
        text::FAILED
    });
    u8::from(done.is_err())
}

pub(crate) fn one<F: Tried>(
    models: &Models<F>,
    model: &Description<F>,
    say: &mut dyn FnMut(&str),
) -> Result<(), Stopped> {
    let usb = model.usb.first().copied().ok_or(Stopped)?;
    say("");
    say(&label(model, usb));
    let reads = models.checks(usb).map_err(|_| Stopped)?;
    for (question, packet) in F::questions(model.variant) {
        reads.question(&packet).map_err(|_| Stopped)?;
        say(&format!("Read: {}", F::question_name(question)));
        say(&line(&packet));
    }
    let Some(checks) = writing(model, reads)? else {
        say(&text::only_reads(&name(model)));
        return Ok(());
    };
    let shades = model
        .zones
        .iter()
        .flat_map(|zone| SHADES.map(|shade| (zone, shade)));
    for (number, (zone, shade)) in (1..).zip(shades) {
        let part = text::part(&zone.id);
        say(&text::step(number, steps(model), &part, shade.name));
        let packets = packets_of(model, &[(&zone.id, shade.look)]).map_err(|_| Stopped)?;
        for packet in packets {
            checks.change(&packet).map_err(|_| Stopped)?;
            say(&line(&packet));
        }
    }
    Ok(())
}

fn writing<F: Tried>(
    model: &Description<F>,
    checks: Checks<F::Gate, ReadOnly>,
) -> Result<Option<Checks<F::Gate, ReadWrite>>, Stopped> {
    match way(model) {
        Way::OnlyReads => Ok(None),
        Way::TryOut(group) => checks.try_out(group).map(Some).map_err(|_| Stopped),
        Way::AsReported => {
            let firmware = model.firmware.first().ok_or(Stopped)?;
            match checks.unlock(firmware) {
                Unlocked::ReadWrite(checks) => Ok(Some(checks)),
                Unlocked::ReadOnly(_) => Ok(None),
            }
        }
    }
}

fn line(packet: &Packet) -> String {
    let bytes = packet.bytes();
    format!(
        "  packet: {}, {} bytes: {}",
        text::way_out(packet.kind()),
        bytes.len(),
        hex(bytes)
    )
}
