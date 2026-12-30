// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::indexing_slicing)]

mod bench;

use bench::{Bench, COLORS, QUESTIONS, colors, sent, side_by_side, yes};
use hid::Setting;
use sim::Computer;
use sim::razer::{answered, keyboard};

type Happens = fn(&Computer);
type Ends = fn(&Computer);

const HALFWAY: [(Happens, Ends, &str); 4] = [
    (
        |pc| pc.starts("commander.exe"),
        |pc| pc.ends("commander.exe"),
        "Still running: Commander. Close it, and also quit it from the system tray.",
    ),
    (
        |pc| pc.starts("SignalRgb.exe"),
        |pc| pc.ends("SignalRgb.exe"),
        "Still running: SignalRGB. Close it, and also quit it from the system tray.",
    ),
    (
        |pc| pc.starts("RazerAppEngine.exe"),
        |pc| pc.ends("RazerAppEngine.exe"),
        "Still running: Razer Synapse. Close it, and also quit it from the system tray.",
    ),
    (
        |pc| pc.sets_lighting(None, Setting::On),
        |pc| pc.sets_lighting(None, Setting::Off),
        "Dynamic Lighting in Windows is on for the Razer BlackWidow V4.",
    ),
];

#[test]
fn what_starts_after_any_packet_keeps_the_next_one_back() {
    let packets = [1, 2, QUESTIONS, QUESTIONS + 1, QUESTIONS + 8, QUESTIONS + 9];
    let all = HALFWAY.into_iter();
    let all = all.flat_map(|halfway| packets.map(|packet| (halfway, packet)));
    side_by_side(all, |((happens, ends, line), packet)| {
        let keyboard = keyboard([1, 3]);
        keyboard.has_lamps();
        let bench = Bench::with(&keyboard);
        bench.computer.sets_lighting(None, Setting::Off);
        let (computer, mut count) = (bench.computer.clone(), 0);
        keyboard.answers(move |question| {
            count += 1;
            if count == packet {
                happens(&computer);
            }
            answered(question, [1, 3])
        });
        let (computer, device) = (bench.computer.clone(), keyboard.clone());
        let ended = bench.test(move |_, screen| {
            if screen.contains(line) {
                assert_eq!(sent(&device).len(), packet, "{line}");
                assert_eq!(device.open_handles(), 0);
                ends(&computer);
            }
            yes(screen)
        });
        assert_eq!(ended.code, 0);
        assert_eq!(bench.screen().matches(line).count(), 1, "{line} {packet}");
        let whole = usize::from(packet == QUESTIONS + 9);
        assert_eq!(colors(&keyboard), COLORS + whole);
    });
}
