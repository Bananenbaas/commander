// SPDX-License-Identifier: GPL-2.0-or-later

use std::ptr;

use windows_sys::Win32::Foundation::{ERROR_FILE_NOT_FOUND, ERROR_SUCCESS};
use windows_sys::Win32::System::Registry::{
    HKEY_CURRENT_USER, RRF_RT_REG_DWORD, RRF_RT_REG_QWORD, RegGetValueW,
};

use super::owned::wide;
use crate::border::{Failure, Setting};

const KEY: &str = r"Software\Microsoft\Lighting";
const VALUE: &str = "AmbientLightingEnabled";

pub(super) fn lighting(path: Option<&str>) -> Result<Setting, Failure> {
    let (key, name) = (wide(&key(path)), wide(VALUE));
    let mut value = 0_u64;
    let mut size = size_of::<u64>() as u32;
    // SAFETY: both names end with a zero and live through the call, `value` has
    // room for `size` bytes, and the kind of value may be left out. It only
    // reads.
    let code = unsafe {
        RegGetValueW(
            HKEY_CURRENT_USER,
            key.as_ptr(),
            name.as_ptr(),
            RRF_RT_REG_DWORD | RRF_RT_REG_QWORD,
            ptr::null_mut(),
            (&raw mut value).cast(),
            &mut size,
        )
    };
    setting(code, value)
}

fn key(path: Option<&str>) -> String {
    let Some(path) = path else {
        return KEY.into();
    };
    let device = path.strip_prefix(r"\\?\").unwrap_or(path);
    format!(r"{KEY}\Devices\{device}")
}

fn setting(code: u32, value: u64) -> Result<Setting, Failure> {
    match (code, value) {
        (ERROR_SUCCESS, 0) => Ok(Setting::Off),
        (ERROR_SUCCESS, _) => Ok(Setting::On),
        (ERROR_FILE_NOT_FOUND, _) => Ok(Setting::NotSet),
        (code, _) => Err(Failure::Code(code)),
    }
}

#[cfg(test)]
mod tests {
    use windows_sys::Win32::Foundation::{ERROR_ACCESS_DENIED, ERROR_UNSUPPORTED_TYPE};

    use super::*;

    #[test]
    fn a_device_has_a_key_of_its_own_without_the_start_of_its_path() {
        let path = r"\\?\hid#vid_1532&pid_0287&mi_04#8&1&0&0000#{4d1e55b2}";
        assert_eq!(key(None), r"Software\Microsoft\Lighting");
        assert_eq!(
            key(Some(path)),
            r"Software\Microsoft\Lighting\Devices\hid#vid_1532&pid_0287&mi_04#8&1&0&0000#{4d1e55b2}"
        );
    }

    #[test]
    fn only_a_value_that_is_not_there_is_not_set() {
        assert_eq!(setting(ERROR_SUCCESS, 0), Ok(Setting::Off));
        assert_eq!(setting(ERROR_SUCCESS, 1), Ok(Setting::On));
        assert_eq!(setting(ERROR_SUCCESS, 1 << 32), Ok(Setting::On));
        assert_eq!(setting(ERROR_FILE_NOT_FOUND, 0), Ok(Setting::NotSet));
        for code in [ERROR_ACCESS_DENIED, ERROR_UNSUPPORTED_TYPE] {
            assert_eq!(setting(code, 0), Err(Failure::Code(code)));
        }
    }
}
