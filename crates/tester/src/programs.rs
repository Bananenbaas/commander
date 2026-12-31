// SPDX-License-Identifier: GPL-2.0-or-later

use hid::Program;

pub(crate) const USES_THE_LIGHTS: &[Program] = &[
    program(
        "Commander",
        &["commander"],
        &["commander-windows", "commander-devices", "commander("],
    ),
    program(
        "Commander device test (commander-devicetest)",
        &[],
        &["commander-devicetest"],
    ),
    program("SignalRGB", &[], &["signalrgb"]),
    program("OpenRGB", &[], &["openrgb"]),
    program("iCUE", &["icue"], &[]),
    program("Artemis", &[], &["artemis.ui"]),
    program("Armoury Crate", &["armourycrate"], &[]),
    program("ASUS Aura", &["lightingservice"], &[]),
    program("Mystic Light", &["mysticlight", "ledkeeper2"], &[]),
];

pub(crate) const SERVICES: &[Program] = &[
    program(
        "Razer Synapse Service",
        &["razersynapseservice", "razersynapseserviceprocess"],
        &[],
    ),
    program("Razer Central Service", &["razercentralservice"], &[]),
];

const fn program(
    name: &'static str,
    exact: &'static [&'static str],
    starts: &'static [&'static str],
) -> Program {
    Program {
        name,
        exact,
        starts,
        stays: false,
    }
}
