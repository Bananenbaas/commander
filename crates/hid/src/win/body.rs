// SPDX-License-Identifier: GPL-2.0-or-later

use windows_sys::Win32::Devices::DeviceAndDriverInstallation::{
    CM_LOCATE_DEVNODE_NORMAL as THAT_IS_THERE, CR_SUCCESS, MAX_DEVICE_ID_LEN as LONGEST,
};
use windows_sys::Win32::Devices::Properties::{DEVPKEY_Device_InstanceId, DEVPROP_TYPE_STRING};

use super::dll::Functions;
use super::owned::wide;
use super::path;
use crate::border::Body;

const HIGHEST: usize = 32;

type Name = [u16; LONGEST as usize];

pub(super) fn body(functions: &Functions, path: &str) -> Option<Body> {
    let itself = of_the_path(functions, path)?;
    let mut node = node(functions, &itself)?;
    let mut above = Vec::new();
    while above.len() < HIGHEST
        && let Some(parent) = parent(functions, node)
    {
        above.push(name(functions, parent)?);
        node = parent;
    }
    whole(&itself, above).map(Body::new)
}

fn whole(itself: &str, above: Vec<String>) -> Option<String> {
    let usb = path::usb(itself);
    let same = |name: &String| usb.is_some() && path::usb(name) == usb;
    let highest = above.iter().rposition(same).unwrap_or(0);
    above.into_iter().nth(highest)
}

fn of_the_path(functions: &Functions, path: &str) -> Option<String> {
    let path = wide(path);
    let mut found: Name = [0; LONGEST as usize];
    let (mut kind, mut size) = (0, size_of::<Name>() as u32);
    // SAFETY: the path ends with a zero, `found` has room for `size` bytes, and
    // Windows writes no more than that. All of it lives through the call.
    let answer = unsafe {
        let into = found.as_mut_ptr().cast();
        let what = &DEVPKEY_Device_InstanceId;
        (functions.about)(path.as_ptr(), what, &mut kind, into, &mut size, 0)
    };
    let good = answer == CR_SUCCESS && kind == DEVPROP_TYPE_STRING;
    good.then(|| text(&found))?
}

fn node(functions: &Functions, name: &str) -> Option<u32> {
    let (name, mut node) = (wide(name), 0);
    // SAFETY: the name ends with a zero, and `node` lives through the call.
    let answer = unsafe { (functions.node)(&mut node, name.as_ptr(), THAT_IS_THERE) };
    (answer == CR_SUCCESS).then_some(node)
}

fn parent(functions: &Functions, node: u32) -> Option<u32> {
    let mut parent = 0;
    // SAFETY: `parent` lives through the call. A number that stands for nothing
    // anymore gives an error.
    let answer = unsafe { (functions.parent)(&mut parent, node, 0) };
    (answer == CR_SUCCESS).then_some(parent)
}

fn name(functions: &Functions, node: u32) -> Option<String> {
    let mut found: Name = [0; LONGEST as usize];
    // SAFETY: `found` has room for as many letters as Windows is told, and
    // lives through the call.
    let answer = unsafe { (functions.name)(node, found.as_mut_ptr(), LONGEST, 0) };
    (answer == CR_SUCCESS).then(|| text(&found))?
}

fn text(letters: &[u16]) -> Option<String> {
    let letters = letters.split(|&letter| letter == 0).next()?;
    let text = String::from_utf16(letters).ok()?;
    (!text.is_empty()).then_some(text)
}

#[cfg(test)]
mod tests {
    use super::super::dll::functions;
    use super::*;

    const TOP: &str = r"HTREE\ROOT\0";
    const HUB: &str = r"USB\VID_05E3&PID_0610\5&1&0&2";

    fn of(itself: &str, above: &[&str]) -> Option<String> {
        whole(itself, above.iter().map(ToString::to_string).collect())
    }

    #[test]
    fn every_collection_of_a_device_has_the_same_body() {
        let device = r"USB\VID_1532&PID_0287\6&2a5b1c3&0&3";
        let part = r"USB\VID_1532&PID_0287&MI_03\7&1f2e3d4c&0&0003";
        let keys = r"USB\VID_1532&PID_0287&MI_00\7&1f2e3d4c&0&0000";
        for (itself, above) in [
            (
                r"HID\VID_1532&PID_0287&MI_03\8&1&0&0000",
                vec![part, device],
            ),
            (
                r"HID\VID_1532&PID_0287&MI_00\8&2&0&0000",
                vec![keys, device],
            ),
            (
                r"HID\VID_1532&PID_0287&MI_00&COL03\9&3&0&0002",
                vec![r"RZVIRTUAL\VID_1532&PID_0287&MI_00\8&4&0", keys, device],
            ),
            (r"HID\VID_1532&PID_0287\7&5&0&0000", vec![device]),
        ] {
            let above = [&above[..], &[HUB, TOP]].concat();
            assert_eq!(of(itself, &above).as_deref(), Some(device), "{itself}");
        }
    }

    #[test]
    fn a_device_without_usb_numbers_is_what_its_collections_hang_on() {
        let radio = r"BTHLEDEVICE\{00001812}_DEV_VID&021532_PID&0099\8&1&0&0014";
        for itself in [r"HID\{00001812}_DEV&COL01\9&1&0&0000", r"HID\X\1"] {
            assert_eq!(of(itself, &[radio, HUB, TOP]).as_deref(), Some(radio));
        }
        assert_eq!(of(r"HID\X\1", &[]), None);
    }

    #[test]
    fn windows_knows_the_top_of_its_tree_and_nothing_above_it() {
        let functions = functions().unwrap();
        let top = node(functions, TOP).unwrap();
        assert_eq!(name(functions, top).as_deref(), Some(TOP));
        assert_eq!(parent(functions, top), None);
        assert_eq!(node(functions, r"HID\NOTHING\1"), None);
        assert_eq!(body(functions, r"\\?\hid#nothing#1"), None);
    }
}
