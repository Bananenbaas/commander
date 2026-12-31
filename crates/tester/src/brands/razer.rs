// SPDX-License-Identifier: GPL-2.0-or-later

use family_razer::{Light, Question, Razer, Reading, Wrong};
use model::Shape;

use super::Tried;
use crate::text;

impl Tried for Razer {
    fn question_name(question: Question) -> String {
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

    fn fact(question: Question, reading: &Reading) -> String {
        match reading {
            Reading::Firmware(firmware) => format!("Version {firmware}"),
            Reading::Mode(first, second) => format!("Device mode {first:02x} {second:02x}"),
            Reading::Layout(layout) => format!("Keyboard layout {layout:02x}"),
            Reading::PollingRate {
                hertz: Some(hertz), ..
            } => format!("Polling rate {hertz} Hz"),
            Reading::PollingRate { code, hertz: None } => format!("Polling rate code {code:02x}"),
            Reading::Dpi { x, y } => format!("DPI {x} by {y}"),
            Reading::DpiSteps { active, count } => {
                format!("DPI steps: {count}, using step {active}")
            }
            Reading::Brightness(level) => {
                let light = match question {
                    Question::Brightness(light) => format!(" of {}", led(light)),
                    Question::Firmware
                    | Question::Mode
                    | Question::Layout
                    | Question::PollingRate
                    | Question::FinePollingRate
                    | Question::Dpi
                    | Question::DpiSteps => String::new(),
                };
                format!("Stored brightness{light}: {level} of 255")
            }
        }
    }

    fn wrong(no: Wrong) -> String {
        match no {
            Wrong::Length => text::WRONG_LENGTH.into(),
            Wrong::Size => "the size in it is wrong".into(),
            Wrong::Checksum => "its checksum is wrong".into(),
            Wrong::AnotherQuestion => text::ANOTHER_COMMAND.into(),
            Wrong::Busy => "busy".into(),
            Wrong::Failed => "failed".into(),
            Wrong::TimedOut => "timed out".into(),
            Wrong::NotSupported => "not supported".into(),
            Wrong::Status(0) => "nothing yet".into(),
            Wrong::Status(status) => format!("status {status:02x}"),
        }
    }

    fn is_said(no: Wrong) -> bool {
        match no {
            Wrong::Length | Wrong::Size | Wrong::Checksum | Wrong::AnotherQuestion => false,
            Wrong::Busy
            | Wrong::Failed
            | Wrong::TimedOut
            | Wrong::NotSupported
            | Wrong::Status(_) => true,
        }
    }

    fn is_refusal(no: Wrong) -> bool {
        matches!(no, Wrong::Failed | Wrong::NotSupported)
    }

    fn way_back(shape: Shape) -> String {
        let device = text::device(shape);
        format!(
            "The test never sent a command that saves colors on the {device}.\nTo get your old lighting back, start Razer Synapse when the test is done. Unplugging the {device} and plugging it in again may also work."
        )
    }
}

fn led(light: Light) -> String {
    format!("LED {:02x}", light.number())
}
