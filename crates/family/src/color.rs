// SPDX-License-Identifier: GPL-2.0-or-later

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Color {
    pub red: u8,
    pub green: u8,
    pub blue: u8,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Look {
    Off,
    One { color: Color, brightness: u8 },
}

impl Color {
    pub const OFF: Self = Self {
        red: 0,
        green: 0,
        blue: 0,
    };

    pub fn at(self, percent: u8) -> Self {
        let percent = u16::from(percent.min(100));
        let scale = |part: u8| ((u16::from(part) * percent + 50) / 100) as u8;
        Self {
            red: scale(self.red),
            green: scale(self.green),
            blue: scale(self.blue),
        }
    }
}

impl Look {
    pub(crate) fn color(self) -> Color {
        match self {
            Self::Off => Color::OFF,
            Self::One { color, brightness } => color.at(brightness),
        }
    }
}
