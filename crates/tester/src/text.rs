// SPDX-License-Identifier: GPL-2.0-or-later

use family_razer::{Light, Question, Wrong};
use hid::Setting;
use model::Shape;

pub const TITLE: &str = "Commander tester";
pub const INTRO: &str = "This test is for one device. It reads information from the device. On some devices, it then changes the colors, one part at a time, and asks what you see.\n\
    The test never sends a command that saves anything on the device.\n\
    Nothing is sent until you choose a device.\n\
    To stop at any time, type stop and press Enter. You still get a report.";
pub const DRY: &str = "Dry run: nothing is opened and nothing is sent. These are all the steps, and every packet they send.";
pub const USAGE: &str = "Usage: commander-tester [--dry-run]\n  --dry-run  show every step and packet without opening a device";
pub const WINDOWS_ONLY: &str =
    "The Commander tester only runs on Windows. To see its steps here, use --dry-run.";

pub const DEVICES: &str = "Connected devices:";
pub const COLORS: &str = "colors";
pub const READ_ONLY: &str = "read only";
pub const WHICH: &str = "Which device do you want to test? Type its number and press Enter.";
pub const NO_LIST: &str = "The test couldn't list the connected devices, so it ends here.";
pub const START: &str = "Press Enter to begin.";
pub const PLAN: &str = "This is what the test will do:";

pub const UNCHECKED: &str = "The test couldn't check which programs are running, so nothing is sent. Press Enter to try again.";
pub const CANT_CHECK: &str = "The test couldn't check whether Dynamic Lighting is on in Windows, so nothing is sent. Press Enter to try again.";
pub const OTHER_COPY: &str = "Another copy of this test or part of Commander is still using your devices. Close it. Then press Enter.";
pub const COPY_UNCHECKED: &str = "The test couldn't check whether another copy is already running, so nothing is sent. Press Enter to try again.";
pub const LOOKED: &str = "The tester was asked to look in Windows Settings and went on.";

pub const TOO_SOON: &str = "Watch the lights for 2 seconds, then press Enter.";
pub const LAST_LOOK: &str = "Press Enter to continue.";
pub const DARK_PART: &str = "The test skips the rest of this part.";
pub const RIGHT: &str = "The right colors: ";
pub const OTHER: &str = "Other colors";
pub const SOME: &str = "Only some of the lights changed";
pub const NOTHING: &str = "Nothing";
pub const ELSE: &str = "Something else";
pub const HOW_TO_ANSWER: &str = "Type the number and press Enter. If you took a photo, type p after the number (for example 1 p). To see these colors again, type r and press Enter.";
pub const WHICH_COLORS: &str = "Which colors did you see, in order? Type them and press Enter.";
pub const WHICH_LIGHTS: &str = "Which lights changed, and which colors did you see? Describe it in a few words and press Enter.";
pub const DESCRIBE: &str = "What did you see? Describe it in a few words and press Enter.";
pub const PHOTO: &str = " (photo taken)";
pub const NOT_READ: &str = "not read";
pub const PARTLY_READ: &str = "partly read";
pub const NOT_TESTED: &str = "not tested";
pub const NOT_FINISHED: &str = "started, but not finished";
pub const WAS_NOT_TAKEN: &str = "the device didn't accept the color";
pub const NONE_TYPED: &str = "Nothing (n at the first color)";
pub const COLORS_RIGHT: &str = "the colors were right";
pub const STAYED_DARK: &str = "nothing lit up";

pub const NOTHING_CHANGED: &str = "The test didn't change anything on your devices.";
pub const STOPPED: &str = "You stopped the test.";
pub const DONE: &str = "The test is done.";
pub const FAILED: &str = "Something went wrong in the test, so it ends here.";
pub const CANT_SAVE: &str = "The test can't save its report anymore, so it ends here.";
pub const NO_REPORT: &str = "The test can't save its report in this folder. Move the program to a folder where you can save files, and start it again.";
pub const ENDS_WITH: &str =
    "If this file doesn't end with \"End of the report.\", part of it is missing.";
pub const END: &str = "End of the report.";
pub const BYTES: &str = "Bytes are written in hexadecimal. \"+ 62 x 00\" means there are 62 more zero bytes at the end of a packet. Times are in UTC.";
pub const LISTS: &str = "What Windows lists for it (nothing is sent for this):";
pub const SAVED_SO_FAR: &str = "The report is saved up to this point.";
pub const TRIED: &str = "tried to send";
pub const SEND: &str = "To send your report, open this address in your browser:";
pub const ISSUES: &str = "https://github.com/Bananenbaas/commander/issues/new";
pub const DRAG: &str = "The report is in the same folder as this program. Drag it and any photos into the box on the GitHub page. Then submit the issue.";
pub const CLOSE: &str = "Press Enter to close.";

pub const NAME_LEFT_OUT: &str = "(name left out)";
pub const PATH_LEFT_OUT: &str = "(device path left out)";
pub const NOT_OFFERED: &str = "Dynamic Lighting in Windows: not offered by this device";
pub const NOT_EXPECTED: &str = "Not the expected answer: ";
pub const DEVICE_SAYS: &str = "The device says: ";

pub fn row(number: usize, label: &str, kind: &str) -> String {
    format!("{number}. {label}: {kind}")
}

pub fn range(count: usize) -> String {
    format!("Type a number from 1 to {count} and press Enter.")
}

pub fn none_known(names: &[String]) -> String {
    let names = names.join(", ");
    format!(
        "This test doesn't work with any of your connected devices. It works with these: {names}."
    )
}

pub fn only_reads(name: &str) -> String {
    format!("The test only reads information from the {name}. No colors will change.")
}

pub fn never_tried(name: &str) -> String {
    format!("Nobody has tried to change the colors of the {name} with this test yet.")
}

pub fn other_firmware(name: &str, known: &str, firmware: &str) -> String {
    format!(
        "The test only changes the {name}'s colors if it has firmware version {known}. Yours has version {firmware}, so no colors will change."
    )
}

pub fn steps(count: usize, minutes: usize) -> String {
    format!("Up to {count} steps, about {minutes} minutes. Each step shows one color.")
}

pub fn reading(name: &str) -> String {
    format!("Reading the {name}. Don't unplug it.")
}

pub fn read_itself(name: &str) -> String {
    format!("The report now has the information from the {name}.")
}

pub fn running(programs: &[&str]) -> String {
    let them = if programs.len() == 1 { "it" } else { "them" };
    let programs = programs.join(", ");
    format!(
        "Still running: {programs}. Close {them}, and also quit {them} from the system tray. Then press Enter."
    )
}

pub fn gone(name: &str) -> String {
    format!(
        "The {name} isn't connected anymore. Plug it back into the same USB port, then press Enter."
    )
}

pub fn not_opened(name: &str) -> String {
    format!("The {name} couldn't be opened. Close other programs that use it and press Enter.")
}

pub fn two_alike(name: &str) -> String {
    format!("Two devices named {name} are connected. Unplug one of them. Then press Enter.")
}

pub fn other_shape(name: &str) -> String {
    format!(
        "Windows shows the {name} differently than this test expects, so the test skips this device."
    )
}

pub fn hangs(name: &str, seconds: u64) -> String {
    format!(
        "The {name} hasn't answered for {seconds} seconds, so the test won't send anything more. Unplug it. If nothing happens then, you can close this window."
    )
}

pub fn turn_off(name: &str) -> String {
    format!(
        "Dynamic Lighting in Windows is on for the {name}. Turn it off in Windows Settings > Personalization > Dynamic Lighting. Then press Enter."
    )
}

pub fn maybe_on(name: &str) -> String {
    format!(
        "Dynamic Lighting in Windows may be on for the {name}. Make sure it's off in Windows Settings > Personalization > Dynamic Lighting. Then press Enter. If Windows Settings doesn't have that page, just press Enter."
    )
}

pub fn step(number: usize, count: usize, part: &str, color: &str) -> String {
    format!("Step {number} of {count}: {part} turns {color}.")
}

pub fn go_on(step: &str) -> String {
    format!("{step} Press Enter to continue, or type stop and press Enter.")
}

pub fn first(color: &str) -> String {
    format!(
        "If you see a {color} light, or any light changed, press Enter. If not, type n and press Enter."
    )
}

pub fn question(part: &str) -> String {
    format!("What did you see on {part}?")
}

pub fn answer_row(number: usize, answer: &str) -> String {
    format!("  {number}  {answer}")
}

pub fn again(name: &str) -> String {
    format!(
        "The {name} didn't accept that color. The test will connect to it again and start this part over."
    )
}

pub fn not_taken(name: &str) -> String {
    format!("The {name} didn't accept that color, so the test skips this part.")
}

pub fn not_sent(name: &str, cause: &str) -> String {
    format!(
        "The test couldn't send that color to the {name}, so it skips this part. Cause: {cause}"
    )
}

pub fn was_not_sent(cause: &str) -> String {
    format!("the color couldn't be sent ({cause})")
}

pub fn given_up(name: &str) -> String {
    format!(
        "The {name} didn't accept two colors in a row, so the test skips the rest of this device."
    )
}

pub fn unknown(name: &str) -> String {
    format!("The {name} didn't answer as expected, so the test skips this device.")
}

pub fn done_with(name: &str) -> String {
    format!("The {name} test is done.")
}

pub fn way_back(shape: Shape) -> String {
    let device = match shape {
        Shape::Keyboard => "keyboard",
        Shape::Mouse => "mouse",
        Shape::LightingController => "controller",
    };
    format!(
        "The test never sent a command that saves colors on the {device}.\nTo get your old lighting back, start Razer Synapse when the test is done. Unplugging the {device} and plugging it in again may also work."
    )
}

pub fn saved(report: &str) -> String {
    format!("The report is saved as {report}, in the same folder as this program.")
}

pub fn cut_report(report: &str, why: &str) -> String {
    format!("The report {report}, in the same folder as this program, isn't complete. Cause: {why}")
}

pub fn skipped(why: &str, parts: &str) -> String {
    format!("Skipped because {why}: {parts}.")
}

pub fn starts_with(length: usize, start: &str) -> String {
    format!("has {length} bytes and starts with {start}.")
}

pub fn windows_lighting(all: Setting, this: Setting) -> String {
    let word = |setting| match setting {
        Setting::NotSet => "not set",
        Setting::Off => "off",
        Setting::On => "on",
    };
    format!(
        "Dynamic Lighting in Windows: {} for all devices, {} for this one",
        word(all),
        word(this)
    )
}

pub fn part(zone: &str) -> &str {
    match zone {
        "keys" => "the key lighting",
        "logo" => "the logo",
        "wheel" => "the scroll wheel",
        "strip" => "the light strip",
        other => other,
    }
}

pub fn question_name(question: Question) -> String {
    match question {
        Question::Firmware => "firmware version".into(),
        Question::Mode => "device mode".into(),
        Question::Layout => "keyboard layout".into(),
        Question::PollingRate | Question::FinePollingRate => "polling rate".into(),
        Question::Dpi => "DPI".into(),
        Question::DpiSteps => "DPI steps".into(),
        Question::Brightness(light) => format!("stored brightness of {}", led(light)),
    }
}

pub fn led(light: Light) -> String {
    format!("LED {:02x}", light.number())
}

pub fn wrong(wrong: Wrong) -> String {
    match wrong {
        Wrong::Length => "its length is wrong".into(),
        Wrong::Size => "the size in it is wrong".into(),
        Wrong::Checksum => "its checksum is wrong".into(),
        Wrong::AnotherQuestion => "it belongs to another command".into(),
        Wrong::Busy => "busy".into(),
        Wrong::Failed => "failed".into(),
        Wrong::TimedOut => "timed out".into(),
        Wrong::NotSupported => "not supported".into(),
        Wrong::Status(0) => "nothing yet".into(),
        Wrong::Status(status) => format!("status {status:02x}"),
    }
}
