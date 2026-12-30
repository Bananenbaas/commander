// SPDX-License-Identifier: GPL-2.0-or-later

use std::ptr;

use windows_sys::Win32::Foundation::{CloseHandle, GetLastError, HANDLE, INVALID_HANDLE_VALUE};
use windows_sys::Win32::System::Threading::{CreateEventW, SetEvent};

use super::failure::{During, failure};
use crate::border::Failure;

pub(super) struct Owned(HANDLE);

// SAFETY: a handle of Windows is a number that every thread of the process may
// use. `Owned` gives out no memory behind it.
unsafe impl Send for Owned {}

// SAFETY: as above. Windows itself keeps two uses at once apart.
unsafe impl Sync for Owned {}

impl Owned {
    pub(super) fn new(handle: HANDLE) -> Option<Self> {
        (!handle.is_null() && handle != INVALID_HANDLE_VALUE).then(|| Self(handle))
    }

    pub(super) fn event(manual: bool) -> Result<Self, Failure> {
        // SAFETY: both pointers may be null: no other rights, no name.
        let handle = unsafe { CreateEventW(ptr::null(), manual.into(), 0, ptr::null()) };
        Self::new(handle).ok_or_else(|| failure(last_error(), During::Opening))
    }

    pub(super) fn raw(&self) -> HANDLE {
        self.0
    }

    pub(super) fn signal(&self) {
        // SAFETY: the handle is open as long as `self` lives.
        unsafe { SetEvent(self.0) };
    }

    pub(super) fn close(mut self) -> Result<(), Failure> {
        self.shut()
    }

    fn shut(&mut self) -> Result<(), Failure> {
        let handle = std::mem::replace(&mut self.0, ptr::null_mut());
        if handle.is_null() {
            return Ok(());
        }
        // SAFETY: the handle was open and only this `Owned` had it. The null
        // that took its place keeps it from being closed twice.
        if unsafe { CloseHandle(handle) } == 0 {
            return Err(failure(last_error(), During::Opening));
        }
        Ok(())
    }
}

impl Drop for Owned {
    fn drop(&mut self) {
        let _closed = self.shut();
    }
}

pub(super) fn last_error() -> u32 {
    // SAFETY: it only reads a number of this thread.
    unsafe { GetLastError() }
}

pub(super) fn wide(text: &str) -> Vec<u16> {
    text.encode_utf16().chain([0]).collect()
}

#[cfg(test)]
mod tests {
    use windows_sys::Win32::Foundation::SetLastError;

    use super::*;

    #[test]
    fn a_handle_that_was_not_given_leaves_the_error_alone() {
        for nothing in [ptr::null_mut(), INVALID_HANDLE_VALUE] {
            // SAFETY: it only sets a number of this thread.
            unsafe { SetLastError(5) };
            assert!(Owned::new(nothing).is_none());
            assert_eq!(last_error(), 5);
        }
    }
}
