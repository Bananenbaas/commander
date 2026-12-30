// SPDX-License-Identifier: GPL-2.0-or-later

pub(crate) fn hex(bytes: &[u8]) -> String {
    let zeros = bytes.iter().rev().take_while(|&&byte| byte == 0).count();
    let shown = bytes.iter().take(bytes.len() - zeros);
    let shown: Vec<String> = shown.map(|byte| format!("{byte:02x}")).collect();
    let mut parts = Vec::new();
    if !shown.is_empty() {
        parts.push(shown.join(" "));
    }
    if zeros > 0 {
        parts.push(format!("{zeros} x 00"));
    }
    parts.join(" + ")
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_zeros_at_the_end_are_counted() {
        for (bytes, text) in [
            (&[0x00, 0x1f, 0x00, 0x83, 0x00][..], "00 1f 00 83 + 1 x 00"),
            (&[0xff], "ff"),
            (&[0, 0, 0], "3 x 00"),
            (&[], ""),
        ] {
            assert_eq!(hex(bytes), text);
        }
    }
}
