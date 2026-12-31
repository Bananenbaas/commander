// SPDX-License-Identifier: GPL-2.0-or-later

use family_razer::packet::{Color, questions};
use family_razer::{Group, Look, Razer};
use model::{Description, Support, UsbId};

use crate::text::{part, question_name};

const STEPS_PER_MINUTE: usize = 5;
const FEWEST_MINUTES: usize = 2;

pub(crate) const SHADES: [Shade; 4] = [
    Shade::of("red", 0xff, 0, 0),
    Shade::of("green", 0, 0xff, 0),
    Shade::of("blue", 0, 0, 0xff),
    Shade {
        name: "off",
        look: Look::Off,
    },
];

#[derive(Clone, Copy, Debug)]
pub(crate) struct Shade {
    pub name: &'static str,
    pub look: Look,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Way {
    OnlyReads,
    AsReported,
    TryOut(Group),
}

impl Shade {
    const fn of(name: &'static str, red: u8, green: u8, blue: u8) -> Self {
        let color = Color { red, green, blue };
        Self {
            name,
            look: Look::One {
                color,
                brightness: 100,
            },
        }
    }
}

pub(crate) fn way(model: &Description<Razer>) -> Way {
    match model.support {
        Support::Listed => Way::TryOut(Group::ColorFrame),
        Support::Reported | Support::Tested if model.groups.contains(&Group::ColorFrame) => {
            Way::AsReported
        }
        Support::Reported | Support::Tested => Way::OnlyReads,
    }
}

pub(crate) fn name(model: &Description<Razer>) -> String {
    format!("{} {}", model.maker, model.name)
}

pub(crate) fn label(model: &Description<Razer>, usb: UsbId) -> String {
    let UsbId { vendor, product } = usb;
    format!("{} ({vendor:04x}:{product:04x})", name(model))
}

pub(crate) fn outline(model: &Description<Razer>) -> Vec<String> {
    let questions = questions(model.variant.questions).into_iter();
    let names: Vec<String> = questions.map(|(q, _)| question_name(q)).collect();
    let mut lines = vec![format!("  Read: {}", names.join(", "))];
    if way(model) != Way::OnlyReads {
        let zones = model.zones.iter();
        lines.extend(
            zones.map(|zone| format!("  Change the color of {}: {}", part(&zone.id), shades())),
        );
    }
    lines
}

pub(crate) fn shades() -> String {
    SHADES.map(|shade| shade.name).join(", ")
}

pub(crate) fn steps(model: &Description<Razer>) -> usize {
    model.zones.len() * SHADES.len()
}

pub(crate) fn minutes(steps: usize) -> usize {
    steps.div_ceil(STEPS_PER_MINUTE).max(FEWEST_MINUTES)
}

#[cfg(test)]
mod tests {
    use family_razer::Models;
    use sim::razer::TOYS;

    use super::*;

    fn models() -> Vec<Description<Razer>> {
        Models::made_up(TOYS).unwrap().descriptions()
    }

    #[test]
    fn a_listed_model_is_tried_with_colors_and_nothing_else() {
        for mut model in models() {
            model.support = Support::Listed;
            model.groups = vec![Group::Information];
            assert_eq!(way(&model), Way::TryOut(Group::ColorFrame));
        }
    }

    #[test]
    fn a_model_with_a_report_gets_what_the_report_showed() {
        for mut model in models() {
            for support in [Support::Reported, Support::Tested] {
                model.support = support;
                model.groups = vec![Group::Information];
                assert_eq!(way(&model), Way::OnlyReads);
                model.groups.push(Group::ColorFrame);
                assert_eq!(way(&model), Way::AsReported);
            }
        }
    }

    #[test]
    fn the_outline_has_every_question_and_color() {
        let all: Vec<Vec<String>> = models().iter().map(outline).collect();
        let read = "  Read: firmware version, device mode, polling rate, DPI, DPI steps, stored \
                    brightness of LED 00, stored brightness of LED 01, stored brightness of LED \
                    04";
        assert_eq!(
            all,
            [
                vec![
                    read,
                    "  Change the color of the logo: red, green, blue, off",
                    "  Change the color of the scroll wheel: red, green, blue, off",
                    "  Change the color of the light strip: red, green, blue, off",
                ],
                vec![
                    "  Read: firmware version, device mode, keyboard layout, polling rate, stored \
                     brightness of LED 05",
                    "  Change the color of the key lighting: red, green, blue, off"
                ],
                vec![read],
            ]
        );
    }

    #[test]
    fn five_steps_take_a_minute_and_a_test_at_least_two() {
        assert_eq!([4, 10, 11, 12].map(minutes), [2, 2, 3, 3]);
    }
}
