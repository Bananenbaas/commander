// SPDX-License-Identifier: GPL-2.0-or-later

use std::ptr;

use model::UsbId;
use windows_sys::Win32::Devices::DeviceAndDriverInstallation::{
    CM_GET_DEVICE_INTERFACE_LIST_PRESENT as ONLY_PRESENT, CR_BUFFER_SMALL, CR_SUCCESS,
};
use windows_sys::Win32::Devices::HumanInterfaceDevice::{
    GUID_DEVINTERFACE_HID, HIDD_ATTRIBUTES, HIDP_BUTTON_CAPS, HIDP_CAPS, HIDP_STATUS_SUCCESS,
    HIDP_VALUE_CAPS, HidP_Feature, PHIDP_PREPARSED_DATA,
};

use super::body::body;
use super::dll::{Functions, functions};
use super::file::{self, NOTHING_BUT_QUESTIONS};
use super::owned::Owned;
use super::path;
use crate::border::{Body, Failure, Listed, Place, Reports};
use crate::makers::is_known;
use crate::works_on;

const TRIES: usize = 5;

#[derive(Debug, Default)]
pub(super) struct Described {
    usb: Option<UsbId>,
    reports: Option<Reports>,
    body: Option<Body>,
}

struct Preparsed<'a> {
    functions: &'a Functions,
    data: PHIDP_PREPARSED_DATA,
}

pub(super) fn list(wanted: &[UsbId]) -> Result<Vec<Listed>, Failure> {
    list_of(|path| is_wanted(path, wanted))
}

pub(super) fn list_everything() -> Result<Vec<Listed>, Failure> {
    list_of(every)
}

fn is_wanted(path: &str, wanted: &[UsbId]) -> bool {
    path::usb(path).is_some_and(|usb| is_known(usb.vendor) && wanted.contains(&usb))
}

fn every(_: &str) -> bool {
    true
}

fn list_of(wanted: impl Fn(&str) -> bool) -> Result<Vec<Listed>, Failure> {
    let functions = functions()?;
    let paths = paths(functions)?;
    Ok(listed(paths, wanted, |path| describe(functions, path)))
}

pub(super) fn listed(
    paths: Vec<String>,
    wanted: impl Fn(&str) -> bool,
    describe: impl Fn(&str) -> Described,
) -> Vec<Listed> {
    let one = |path: String| {
        let described = works_on(path::usb(&path), || describe(&path));
        let usb = described.usb.or_else(|| path::usb(&path))?;
        let spot = path::spot(&path);
        let mut listed = Listed::new(Place::new(path), usb, spot);
        (listed.reports, listed.body) = (described.reports, described.body);
        Some(listed)
    };
    let paths = paths.into_iter().filter(|path| wanted(path));
    paths.filter_map(one).collect()
}

fn numbers(buttons: impl Iterator<Item = u8>, values: impl Iterator<Item = u8>) -> Vec<u8> {
    let mut all: Vec<u8> = buttons.chain(values).collect();
    all.sort_unstable();
    all.dedup();
    all
}

fn paths(functions: &Functions) -> Result<Vec<String>, Failure> {
    for _ in 0..TRIES {
        let mut size = 0;
        // SAFETY: `size` and the class live through the call, and a null
        // stands for every device.
        let answer = unsafe {
            (functions.paths_size)(&mut size, &GUID_DEVINTERFACE_HID, ptr::null(), ONLY_PRESENT)
        };
        if answer != CR_SUCCESS {
            return Err(Failure::Code(answer));
        }
        let mut list = vec![0; size as usize];
        // SAFETY: `list` has room for `size` letters, and Windows writes no
        // more than that. The class lives through the call.
        let answer = unsafe {
            (functions.paths)(
                &GUID_DEVINTERFACE_HID,
                ptr::null(),
                list.as_mut_ptr(),
                size,
                ONLY_PRESENT,
            )
        };
        match answer {
            CR_SUCCESS => return Ok(path::split(&list)),
            CR_BUFFER_SMALL => {}
            other => return Err(Failure::Code(other)),
        }
    }
    Err(Failure::Code(CR_BUFFER_SMALL))
}

fn describe(functions: &Functions, path: &str) -> Described {
    let file = file::open(path, NOTHING_BUT_QUESTIONS);
    let about = file.map_or_else(|_| Described::default(), |file| described(functions, &file));
    Described {
        body: body(functions, path),
        ..about
    }
}

pub(super) fn describe_open(file: &Owned) -> Option<(UsbId, Reports)> {
    let described = described(functions().ok()?, file);
    described.usb.zip(described.reports)
}

fn described(functions: &Functions, file: &Owned) -> Described {
    let mut attributes = HIDD_ATTRIBUTES {
        Size: size_of::<HIDD_ATTRIBUTES>() as u32,
        ..HIDD_ATTRIBUTES::default()
    };
    // SAFETY: the file is open, and `attributes` has the size it says.
    if unsafe { (functions.attributes)(file.raw(), &mut attributes) } == 0 {
        return Described::default();
    }
    Described {
        usb: Some(UsbId {
            vendor: attributes.VendorID,
            product: attributes.ProductID,
        }),
        reports: Preparsed::of(functions, file).and_then(|data| data.reports()),
        body: None,
    }
}

impl<'a> Preparsed<'a> {
    fn of(functions: &'a Functions, file: &Owned) -> Option<Self> {
        let mut data = 0;
        // SAFETY: the file is open, and `data` lives through the call.
        let given = unsafe { (functions.preparsed)(file.raw(), &mut data) };
        (given != 0).then(|| Self { functions, data })
    }

    fn reports(&self) -> Option<Reports> {
        let mut caps = HIDP_CAPS::default();
        // SAFETY: the data is freed only when `self` goes, and `caps` lives
        // through the call.
        if unsafe { (self.functions.caps)(self.data, &mut caps) } != HIDP_STATUS_SUCCESS {
            return None;
        }
        let buttons = self.buttons(caps.NumberFeatureButtonCaps)?;
        let values = self.values(caps.NumberFeatureValueCaps)?;
        Some(Reports {
            usage: (caps.UsagePage, caps.Usage),
            input: caps.InputReportByteLength,
            output: caps.OutputReportByteLength,
            feature: caps.FeatureReportByteLength,
            feature_numbers: numbers(
                buttons.iter().map(|caps| caps.ReportID),
                values.iter().map(|caps| caps.ReportID),
            ),
        })
    }

    fn buttons(&self, count: u16) -> Option<Vec<HIDP_BUTTON_CAPS>> {
        let mut caps = vec![HIDP_BUTTON_CAPS::default(); count.into()];
        let mut filled = count;
        if count > 0 {
            // SAFETY: `caps` has room for `filled` of them, Windows writes no
            // more than that, and the data is freed only when `self` goes.
            let status = unsafe {
                let into = caps.as_mut_ptr();
                (self.functions.button_caps)(HidP_Feature, into, &mut filled, self.data)
            };
            (status == HIDP_STATUS_SUCCESS).then_some(())?;
        }
        caps.truncate(filled.into());
        Some(caps)
    }

    fn values(&self, count: u16) -> Option<Vec<HIDP_VALUE_CAPS>> {
        let mut caps = vec![HIDP_VALUE_CAPS::default(); count.into()];
        let mut filled = count;
        if count > 0 {
            // SAFETY: `caps` has room for `filled` of them, Windows writes no
            // more than that, and the data is freed only when `self` goes.
            let status = unsafe {
                let into = caps.as_mut_ptr();
                (self.functions.value_caps)(HidP_Feature, into, &mut filled, self.data)
            };
            (status == HIDP_STATUS_SUCCESS).then_some(())?;
        }
        caps.truncate(filled.into());
        Some(caps)
    }
}

impl Drop for Preparsed<'_> {
    fn drop(&mut self) {
        // SAFETY: Windows gave the data to this `Preparsed` alone, and nothing
        // uses it after this.
        unsafe { (self.functions.free)(self.data) };
    }
}

#[cfg(test)]
mod tests {
    use std::cell::RefCell;
    use std::sync::atomic::{AtomicUsize, Ordering};

    use windows_sys::Win32::Foundation::HANDLE;

    use super::*;

    #[test]
    fn a_collection_that_cannot_be_read_stays_in_the_list() {
        let cooler = r"\\?\hid#vid_1e71&pid_300c&mi_01#7&1&0&0000#{4d1e55b2}";
        let read = r"\\?\hid#vid_1234&pid_5678&mi_02&col03#1";
        let shut = r"\\?\HID#VID_1E71&PID_3012&MI_01#8&1&0&0000#{4d1e55b2}";
        let nameless = r"\\?\hid#{00001812}_dev#1";
        let id = |vendor, product| UsbId { vendor, product };
        let reports = Reports {
            usage: (0xff01, 0),
            ..Reports::default()
        };
        let paths = [cooler, read, shut, nameless].map(String::from).to_vec();
        let found = listed(paths, every, |path| Described {
            usb: match path {
                _ if path == cooler => Some(id(0x1e71, 0x300c)),
                _ if path == read => Some(id(0x1234, 0x5678)),
                _ => None,
            },
            reports: (path == read).then(|| reports.clone()),
            body: (path != shut).then(|| Body::new(path.into())),
        });
        let seen: Vec<_> = found
            .iter()
            .map(|one| (one.place().text(), one.usb, one.interface, one.number))
            .collect();
        assert_eq!(
            seen,
            [
                (cooler, id(0x1e71, 0x300c), Some(1), None),
                (read, id(0x1234, 0x5678), Some(2), Some(3)),
                (shut, id(0x1e71, 0x3012), Some(1), None),
            ]
        );
        let readable: Vec<bool> = found.iter().map(|one| one.reports.is_some()).collect();
        assert_eq!(readable, [false, true, false]);
        let bodies: Vec<_> = found.iter().map(|one| one.body.clone()).collect();
        let body = |path: &str| Some(Body::new(path.into()));
        assert_eq!(bodies, [body(cooler), body(read), None]);
    }

    #[test]
    fn only_the_wanted_numbers_are_opened() {
        let keyboard = r"\\?\hid#vid_1532&pid_0287&mi_03#7";
        let its_keys = r"\\?\HID#VID_1532&PID_0287&MI_00#7";
        let g703 = r"\\?\HID#VID_046D&PID_C090&MI_01&COL02#7";
        let paths = [
            r"\\?\hid#vid_10f5&pid_5007&mi_01#7",
            keyboard,
            its_keys,
            r"\\?\hid#vid_1532&pid_0527&mi_03#7",
            r"\\?\hid#{00001812}_dev#1",
            g703,
            r"\\?\HID#VID_046D&PID_C539&MI_02&COL02#7",
            r"\\?\hid#vid_3282&pid_1532#1",
        ];
        let id = |vendor, product| UsbId { vendor, product };
        for (wanted, expected) in [
            (vec![id(0x1532, 0x0287)], vec![keyboard, its_keys]),
            (vec![id(0x3282, 0x1532), id(0x10f5, 0x5007)], vec![]),
            (vec![id(0x1532, 0x0001)], vec![]),
            (vec![], vec![]),
        ] {
            let opened = RefCell::new(Vec::new());
            let all = paths.map(String::from).to_vec();
            let found = listed(
                all,
                |path| is_wanted(path, &wanted),
                |path| {
                    opened.borrow_mut().push(path.to_string());
                    Described::default()
                },
            );
            assert_eq!(opened.into_inner(), expected, "{wanted:?}");
            assert_eq!(found.len(), expected.len());
        }
    }

    #[test]
    fn what_the_device_says_goes_before_what_its_path_says() {
        let path = vec![r"\\?\hid#vid_1234&pid_5678#1".to_string()];
        let usb = UsbId {
            vendor: 1,
            product: 2,
        };
        let found = listed(path, every, |_| Described {
            usb: Some(usb),
            ..Described::default()
        });
        assert_eq!(found.first().map(|one| one.usb), Some(usb));
    }

    static FREED: AtomicUsize = AtomicUsize::new(0);

    unsafe extern "system" fn gives_nothing(_: HANDLE, _: *mut PHIDP_PREPARSED_DATA) -> u8 {
        0
    }

    unsafe extern "system" fn counts(_: PHIDP_PREPARSED_DATA) -> u8 {
        FREED.fetch_add(1, Ordering::SeqCst);
        1
    }

    #[test]
    fn data_that_windows_did_not_give_is_not_freed() {
        let functions = Functions {
            preparsed: gives_nothing,
            free: counts,
            ..functions().unwrap().clone()
        };
        let no_device = Owned::event(true).unwrap();
        assert!(Preparsed::of(&functions, &no_device).is_none());
        assert_eq!(FREED.load(Ordering::SeqCst), 0);
    }

    #[test]
    fn each_report_number_is_there_once() {
        let found = numbers([7, 3, 7].into_iter(), [3, 9].into_iter());
        assert_eq!(found, [3, 7, 9]);
        assert!(numbers([].into_iter(), [].into_iter()).is_empty());
    }
}
