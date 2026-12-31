// SPDX-License-Identifier: GPL-2.0-or-later

use std::mem;
use std::ptr;
use std::sync::OnceLock;

use windows_sys::Win32::Devices::DeviceAndDriverInstallation::{
    CM_Get_Device_IDW, CM_Get_Device_Interface_List_SizeW, CM_Get_Device_Interface_ListW,
    CM_Get_Device_Interface_PropertyW, CM_Get_Parent, CM_Locate_DevNodeW,
};
use windows_sys::Win32::Devices::HumanInterfaceDevice::{
    HidD_FreePreparsedData, HidD_GetAttributes, HidD_GetPreparsedData, HidP_GetButtonCaps,
    HidP_GetCaps, HidP_GetValueCaps,
};
use windows_sys::Win32::Foundation::{ERROR_INVALID_NAME, HMODULE, MAX_PATH};
use windows_sys::Win32::System::LibraryLoader::{
    GetProcAddress, LOAD_LIBRARY_SEARCH_SYSTEM32, LoadLibraryExW,
};
use windows_sys::Win32::System::SystemInformation::GetSystemDirectoryW;

use super::failure::{During, failure};
use super::owned::{last_error, wide};
use crate::border::Failure;

pub(super) const NAMES: [&str; 2] = ["hid.dll", "cfgmgr32.dll"];

#[derive(Clone)]
pub(super) struct Functions {
    pub attributes: HidD_GetAttributes,
    pub preparsed: HidD_GetPreparsedData,
    pub free: HidD_FreePreparsedData,
    pub caps: HidP_GetCaps,
    pub button_caps: HidP_GetButtonCaps,
    pub value_caps: HidP_GetValueCaps,
    pub paths_size: CM_Get_Device_Interface_List_SizeW,
    pub paths: CM_Get_Device_Interface_ListW,
    pub about: CM_Get_Device_Interface_PropertyW,
    pub node: CM_Locate_DevNodeW,
    pub parent: CM_Get_Parent,
    pub name: CM_Get_Device_IDW,
}

macro_rules! function {
    ($module:expr, $name:ident) => {{
        let name = concat!(stringify!($name), "\0");
        // SAFETY: the module stays loaded, and the name ends with a zero.
        let found = unsafe { GetProcAddress($module, name.as_ptr()) };
        let found = found.ok_or_else(|| failure(last_error(), During::Opening))?;
        // SAFETY: the type has the name of the function that was looked up, and
        // windows-sys made both from the same description by Microsoft.
        unsafe { mem::transmute::<unsafe extern "system" fn() -> isize, $name>(found) }
    }};
}

pub(super) fn functions() -> Result<&'static Functions, Failure> {
    static FUNCTIONS: OnceLock<Result<Functions, Failure>> = OnceLock::new();
    FUNCTIONS
        .get_or_init(look_up)
        .as_ref()
        .map_err(|failure| *failure)
}

fn look_up() -> Result<Functions, Failure> {
    let [hid, cfgmgr] = NAMES.map(load);
    let (hid, cfgmgr) = (hid?, cfgmgr?);
    Ok(Functions {
        attributes: function!(hid, HidD_GetAttributes),
        preparsed: function!(hid, HidD_GetPreparsedData),
        free: function!(hid, HidD_FreePreparsedData),
        caps: function!(hid, HidP_GetCaps),
        button_caps: function!(hid, HidP_GetButtonCaps),
        value_caps: function!(hid, HidP_GetValueCaps),
        paths_size: function!(cfgmgr, CM_Get_Device_Interface_List_SizeW),
        paths: function!(cfgmgr, CM_Get_Device_Interface_ListW),
        about: function!(cfgmgr, CM_Get_Device_Interface_PropertyW),
        node: function!(cfgmgr, CM_Locate_DevNodeW),
        parent: function!(cfgmgr, CM_Get_Parent),
        name: function!(cfgmgr, CM_Get_Device_IDW),
    })
}

pub(super) fn load(name: &str) -> Result<HMODULE, Failure> {
    let path = wide(&format!(r"{}\{name}", folder_of_windows()?));
    // SAFETY: the path ends with a zero and lives through the call, and the
    // middle one has to be null. The full path keeps out a file beside the
    // program and one of that name that is loaded already. The flag does the
    // same for what the file itself needs.
    let module =
        unsafe { LoadLibraryExW(path.as_ptr(), ptr::null_mut(), LOAD_LIBRARY_SEARCH_SYSTEM32) };
    if module.is_null() {
        return Err(failure(last_error(), During::Opening));
    }
    Ok(module)
}

fn folder_of_windows() -> Result<String, Failure> {
    let mut folder = [0; MAX_PATH as usize];
    // SAFETY: Windows writes no more letters than the length that it is given,
    // and `folder` has room for those.
    let length = unsafe { GetSystemDirectoryW(folder.as_mut_ptr(), MAX_PATH) };
    let error = last_error();
    match folder.get(..length as usize) {
        Some(folder) if !folder.is_empty() => {
            String::from_utf16(folder).map_err(|_| Failure::Code(ERROR_INVALID_NAME))
        }
        Some(_) | None => Err(failure(error, During::Opening)),
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn windows_has_every_function() {
        assert!(functions().is_ok());
    }
}
