// SPDX-License-Identifier: GPL-2.0-or-later

use std::cell::Cell;
use std::io::Write;
use std::panic;
use std::ptr;

use model::UsbId;
use windows_sys::Win32::Foundation::STATUS_STACK_BUFFER_OVERRUN;
use windows_sys::Win32::Storage::FileSystem::WriteFile;
use windows_sys::Win32::System::Console::{GetStdHandle, STD_ERROR_HANDLE};
use windows_sys::Win32::System::Diagnostics::Debug::{
    EXCEPTION_CONTINUE_SEARCH, EXCEPTION_POINTERS, SEM_FAILCRITICALERRORS, SEM_NOGPFAULTERRORBOX,
    SEM_NOOPENFILEERRORBOX, SetErrorMode, SetUnhandledExceptionFilter,
};

const LINE: usize = 32;

#[derive(Clone, Copy)]
struct Work {
    on: Option<UsbId>,
    panicked: bool,
}

struct Before(Work);

thread_local! {
    static WORK: Cell<Work> = const {
        Cell::new(Work { on: None, panicked: false })
    };
}

impl Drop for Before {
    fn drop(&mut self) {
        WORK.set(self.0);
    }
}

pub fn works_on<T>(on: Option<UsbId>, work: impl FnOnce() -> T) -> T {
    let panicked = false;
    let _before = Before(WORK.replace(Work { on, panicked }));
    work()
}

pub fn says_what_it_worked_on() {
    let quiet = SEM_FAILCRITICALERRORS | SEM_NOGPFAULTERRORBOX | SEM_NOOPENFILEERRORBOX;
    // SAFETY: the first takes a number. `faulted` is there as long as the
    // program, and takes what Windows gives to such a function.
    unsafe {
        SetErrorMode(quiet);
        SetUnhandledExceptionFilter(Some(faulted));
    }
    let before = panic::take_hook();
    panic::set_hook(Box::new(move |about| {
        before(about);
        let work = WORK.get();
        if work.panicked {
            says(STATUS_STACK_BUFFER_OVERRUN);
        }
        let panicked = true;
        WORK.set(Work { panicked, ..work });
    }));
}

unsafe extern "system" fn faulted(about: *const EXCEPTION_POINTERS) -> i32 {
    // SAFETY: Windows describes the fault, and that stays until this function
    // returns.
    says(unsafe { (*(*about).ExceptionRecord).ExceptionCode });
    EXCEPTION_CONTINUE_SEARCH
}

fn says(code: i32) {
    let Some(UsbId { vendor, product }) = WORK.get().on else {
        return;
    };
    let mut line = [0; LINE];
    let mut rest = line.as_mut_slice();
    let _ = write!(rest, "\nfault {code:08x} {vendor:04x}:{product:04x}\n");
    let length = LINE - rest.len();
    let mut written = 0;
    // SAFETY: Windows reads no more than the `length` bytes that were filled
    // in `line`, which lives through the call, as `written` does.
    unsafe {
        WriteFile(
            GetStdHandle(STD_ERROR_HANDLE),
            line.as_ptr(),
            length as u32,
            &mut written,
            ptr::null_mut(),
        );
    }
}
