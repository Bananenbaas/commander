// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::Write;

use family_razer::packet::questions;
use family_razer::{Models, Razer, RazerGate, packets_of};
use hid::{Checks, Packet, ReadOnly, ReadWrite, Unlocked};
use model::{Description, WrongFile};

use crate::bytes::hex;
use crate::plan::{SHADES, Way, label, name, steps, way};
use crate::text;

struct Stopped;

pub(crate) fn run(models: Result<Models, WrongFile>, out: &mut dyn Write) -> u8 {
    let mut say = |line: &str| {
        let _written = writeln!(out, "{line}");
    };
    say(text::TITLE);
    say(text::DRY);
    let done = models.map_err(|_| Stopped).and_then(|models| {
        let all = models.descriptions();
        all.iter()
            .try_for_each(|model| one(&models, model, &mut say))
    });
    say("");
    say(if done.is_ok() {
        text::DONE
    } else {
        text::FAILED
    });
    u8::from(done.is_err())
}

fn one(
    models: &Models,
    model: &Description<Razer>,
    say: &mut impl FnMut(&str),
) -> Result<(), Stopped> {
    let usb = model.usb.first().copied().ok_or(Stopped)?;
    say("");
    say(&label(model, usb));
    let reads = models.checks(usb).map_err(|_| Stopped)?;
    for (question, packet) in questions(model.variant.questions) {
        reads.question(&packet).map_err(|_| Stopped)?;
        say(&format!("Read: {}", text::question_name(question)));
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
        say(&text::step(number, steps(model), part, shade.name));
        let packets = packets_of(model, &[(&zone.id, shade.look)]).map_err(|_| Stopped)?;
        for packet in packets {
            checks.change(&packet).map_err(|_| Stopped)?;
            say(&line(&packet));
        }
    }
    Ok(())
}

fn writing(
    model: &Description<Razer>,
    checks: Checks<RazerGate, ReadOnly>,
) -> Result<Option<Checks<RazerGate, ReadWrite>>, Stopped> {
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
        "  packet: feature report, {} bytes: {}",
        bytes.len(),
        hex(bytes)
    )
}
