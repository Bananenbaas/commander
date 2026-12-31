// SPDX-License-Identifier: GPL-2.0-or-later

use std::ops::Range;

pub(crate) fn hex(bytes: &[u8]) -> String {
    without(bytes, 0..0)
}

pub(crate) fn without(bytes: &[u8], private: Range<usize>) -> String {
    let last = bytes.iter().enumerate().rev();
    let zeros = last.take_while(|(at, byte)| **byte == 0 && !private.contains(at));
    let zeros = zeros.count();
    let shown = bytes.get(..bytes.len() - zeros).unwrap_or(bytes);
    let mut parts = Vec::new();
    if !shown.is_empty() {
        parts.push(each(shown, private));
    }
    if zeros > 0 {
        parts.push(format!("{zeros} x 00"));
    }
    parts.join(" + ")
}

pub(crate) fn each(bytes: &[u8], private: Range<usize>) -> String {
    let all = bytes.iter().enumerate();
    let all = all.map(|(at, byte)| {
        if private.contains(&at) {
            "xx".into()
        } else {
            format!("{byte:02x}")
        }
    });
    all.collect::<Vec<String>>().join(" ")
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

    #[test]
    fn a_private_byte_is_not_shown_and_not_counted() {
        for (bytes, private, text) in [
            (
                &[0x11, 0x01, 0, 0, 7, 0, 0][..],
                2..4,
                "11 01 xx xx 07 + 2 x 00",
            ),
            (&[0x11, 0x01, 0, 0], 2..4, "11 01 xx xx"),
            (&[0x11, 0, 0], 2..9, "11 00 xx"),
        ] {
            assert_eq!(without(bytes, private), text);
        }
    }
}
