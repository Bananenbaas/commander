// SPDX-License-Identifier: GPL-2.0-or-later

use model::UsbId;

pub(super) fn usb(path: &str) -> Option<UsbId> {
    let path = path.to_ascii_lowercase();
    let mut parts = path.split(['#', '\\']).map(|part| part.split('&'));
    parts.find_map(|mut words| {
        let vendor = words.find_map(|word| hex(word, "vid_", 4))?;
        let product = hex(words.next()?, "pid_", 4)?;
        Some(UsbId { vendor, product })
    })
}

pub(super) fn spot(path: &str) -> (Option<u8>, Option<u8>) {
    let path = path.to_ascii_lowercase();
    let find = |start| {
        let mut words = path.split(['&', '#']);
        let number = words.find_map(|word| hex(word, start, 2))?;
        u8::try_from(number).ok()
    };
    (find("mi_"), find("col"))
}

fn hex(word: &str, start: &str, digits: usize) -> Option<u16> {
    let number = word.strip_prefix(start)?;
    let good = number.len() == digits && number.bytes().all(|b| b.is_ascii_hexdigit());
    good.then(|| u16::from_str_radix(number, 16).ok())?
}

pub(super) fn split(list: &[u16]) -> Vec<String> {
    let paths = list.split(|&letter| letter == 0);
    paths
        .take_while(|path| !path.is_empty())
        .map(String::from_utf16_lossy)
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn the_interface_and_the_number_stand_in_the_path() {
        for (path, expected) in [
            (
                r"\\?\hid#vid_1234&pid_5678&mi_02&col01#8&2a5b1c3&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}",
                (Some(2), Some(1)),
            ),
            (
                r"\\?\HID#VID_1234&PID_5678&MI_00#7&1f2e3d4c&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}",
                (Some(0), None),
            ),
            (
                r"\\?\hid#vid_1234&pid_5678&col0a#6&abc&0&0009#{4d1e55b2-f16f-11cf-88cb-001111000030}",
                (None, Some(10)),
            ),
            (
                r"\\?\hid#vid_1234&pid_5678#6&abc&0&0000#{4d1e55b2-f16f-11cf-88cb-001111000030}",
                (None, None),
            ),
            (r"\\?\hid#vid_1234&pid_5678&mi_0", (None, None)),
            (r"\\?\hid#vid_1234&pid_5678&mi_zz&col+1", (None, None)),
            ("", (None, None)),
        ] {
            assert_eq!(spot(path), expected, "{path}");
        }
    }

    #[test]
    fn the_numbers_of_the_device_stand_in_the_path() {
        let id = |vendor, product| Some(UsbId { vendor, product });
        for (path, expected) in [
            (r"\\?\hid#vid_1532&pid_0287&mi_03#7", id(0x1532, 0x0287)),
            (r"\\?\HID#VID_1E71&PID_300C&MI_01#7", id(0x1e71, 0x300c)),
            (r"USB\VID_1532&PID_0287\5&2a5b1c3&0&3", id(0x1532, 0x0287)),
            (r"\\?\hid#{00001812}_dev#1", None),
            (r"\\?\hid#vid_1532#pid_0287", None),
            (r"\\?\hid#vid_15&pid_0287", None),
        ] {
            assert_eq!(usb(path), expected, "{path}");
        }
    }

    #[test]
    fn a_list_of_paths_ends_at_the_empty_one() {
        let wide = |text: &str| text.encode_utf16().collect::<Vec<u16>>();
        assert_eq!(split(&wide("one\0two\0\0left over\0")), ["one", "two"]);
        assert_eq!(split(&wide("\0\0")), Vec::<String>::new());
        assert_eq!(split(&[]), Vec::<String>::new());
        assert_eq!(split(&wide("no end")), ["no end"]);
    }
}
