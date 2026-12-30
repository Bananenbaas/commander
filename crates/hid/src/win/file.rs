// SPDX-License-Identifier: GPL-2.0-or-later

use std::ptr::{self, NonNull};
use std::sync::Arc;
use std::time::Instant;

use model::UsbId;
use windows_sys::Win32::Foundation::{
    ERROR_INVALID_NAME, ERROR_IO_PENDING, ERROR_OPERATION_ABORTED, GENERIC_READ, GENERIC_WRITE,
    STATUS_PENDING, WAIT_FAILED, WAIT_OBJECT_0,
};
use windows_sys::Win32::Storage::FileSystem::{
    CreateFileW, FILE_FLAG_OVERLAPPED, FILE_SHARE_READ, FILE_SHARE_WRITE, OPEN_EXISTING, ReadFile,
    WriteFile,
};
use windows_sys::Win32::System::IO::{
    CancelIoEx, DeviceIoControl, GetOverlappedResult, OVERLAPPED,
};
use windows_sys::Win32::System::Threading::{INFINITE, WaitForMultipleObjects};

use super::failure::{During, failure};
use super::list::describe_open;
use super::owned::{Owned, last_error, wide};
use crate::border::{Ended, Failure, Handle, Reports, Running, Transfer, Waker};

pub(super) const NOTHING_BUT_QUESTIONS: u32 = 0;

const SET_FEATURE: u32 = control_code(100, 1);
const GET_FEATURE: u32 = control_code(100, 2);

pub(super) struct File {
    file: Owned,
    done: Owned,
    wake: Arc<Owned>,
}

struct Going<'a> {
    open: &'a File,
    what: What,
    block: Option<NonNull<Block>>,
}

struct Block {
    overlapped: OVERLAPPED,
    buffer: Vec<u8>,
}

#[derive(Clone, Copy, PartialEq, Eq)]
enum What {
    Output,
    FeatureOut,
    FeatureIn { number: u8 },
    Input,
}

impl File {
    pub(super) fn open(path: &str) -> Result<Self, Failure> {
        let file = match open(path, GENERIC_READ | GENERIC_WRITE) {
            Err(Failure::NotAllowed) => open(path, NOTHING_BUT_QUESTIONS),
            other => other,
        };
        Ok(Self {
            file: file?,
            done: Owned::event(true)?,
            wake: Arc::new(Owned::event(false)?),
        })
    }
}

pub(super) fn open(path: &str, access: u32) -> Result<Owned, Failure> {
    if path.contains('\0') {
        return Err(Failure::Code(ERROR_INVALID_NAME));
    }
    let path = wide(path);
    // SAFETY: the path ends with a zero and lives through the call. The other
    // two pointers may be null: no other rights, no template.
    let file = unsafe {
        CreateFileW(
            path.as_ptr(),
            access,
            FILE_SHARE_READ | FILE_SHARE_WRITE,
            ptr::null(),
            OPEN_EXISTING,
            FILE_FLAG_OVERLAPPED,
            ptr::null_mut(),
        )
    };
    Owned::new(file).ok_or_else(|| failure(last_error(), During::Opening))
}

impl Handle for File {
    fn start(&mut self, transfer: Transfer) -> Result<Box<dyn Running + '_>, Failure> {
        let (what, buffer) = match transfer {
            Transfer::Output(bytes) => (What::Output, bytes),
            Transfer::FeatureOut(bytes) => (What::FeatureOut, bytes),
            Transfer::Input { length } => (What::Input, vec![0; length]),
            Transfer::FeatureIn { number, length } => {
                let mut buffer = vec![0; length];
                if let Some(first) = buffer.first_mut() {
                    *first = number;
                }
                (What::FeatureIn { number }, buffer)
            }
        };
        Ok(Box::new(Going::start(self, what, buffer)?))
    }

    fn describe(&self) -> Option<(UsbId, Reports)> {
        describe_open(&self.file)
    }

    fn waker(&self) -> Arc<Waker> {
        let wake = self.wake.clone();
        Arc::new(move || wake.signal())
    }

    fn close(self: Box<Self>) -> Result<(), Failure> {
        self.file.close()
    }
}

impl<'a> Going<'a> {
    fn start(open: &'a File, what: What, buffer: Vec<u8>) -> Result<Self, Failure> {
        let length = u32::try_from(buffer.len()).unwrap_or(u32::MAX);
        let block = Box::new(Block {
            overlapped: OVERLAPPED {
                hEvent: open.done.raw(),
                ..OVERLAPPED::default()
            },
            buffer,
        });
        let block = NonNull::from(Box::leak(block));
        let file = open.file.raw();
        // SAFETY: `block` was just made and nothing else knows of it yet. These
        // are the only pointers into it that Windows gets.
        let (overlapped, bytes) = unsafe {
            let bytes = (*block.as_ptr()).buffer.as_mut_ptr();
            (&raw mut (*block.as_ptr()).overlapped, bytes)
        };
        // SAFETY: the file and the event are open for as long as `open` is
        // borrowed. `bytes` points to `length` bytes that `block` owns, and
        // `overlapped` lies in `block` too. `block` is freed in one place,
        // `take_back`, which is called only when no transfer uses it, and until
        // then nothing here reads or writes the bytes. For a transfer in the
        // background the count of bytes may be null.
        let started = unsafe {
            match what {
                What::Output => WriteFile(file, bytes, length, ptr::null_mut(), overlapped),
                What::Input => ReadFile(file, bytes, length, ptr::null_mut(), overlapped),
                What::FeatureOut => DeviceIoControl(
                    file,
                    SET_FEATURE,
                    bytes.cast(),
                    length,
                    ptr::null_mut(),
                    0,
                    ptr::null_mut(),
                    overlapped,
                ),
                What::FeatureIn { .. } => DeviceIoControl(
                    file,
                    GET_FEATURE,
                    ptr::null(),
                    0,
                    bytes.cast(),
                    length,
                    ptr::null_mut(),
                    overlapped,
                ),
            }
        };
        let error = last_error();
        let mut going = Self {
            open,
            what,
            block: Some(block),
        };
        if started == 0 && error != ERROR_IO_PENDING {
            // SAFETY: Windows refused the transfer, so none uses the block.
            drop(unsafe { going.take_back() });
            return Err(failure(error, what.during()));
        }
        Ok(going)
    }

    fn end(&mut self, block: NonNull<Block>, wait: bool) -> Option<Ended> {
        let mut count = 0;
        // SAFETY: the file is open and the transfer was started with this
        // `overlapped`, which lives until `take_back`.
        let (result, error) = unsafe {
            let overlapped = &raw const (*block.as_ptr()).overlapped;
            let file = self.open.file.raw();
            let result = GetOverlappedResult(file, overlapped, &mut count, wait.into());
            (result, last_error())
        };
        // SAFETY: Windows may still write the state, so it is read as a whole
        // and through a pointer, never through a reference.
        let state = unsafe { ptr::read_volatile(&raw const (*block.as_ptr()).overlapped.Internal) };
        if state == STATUS_PENDING as usize {
            return None;
        }
        // SAFETY: the state says that Windows is done with this transfer.
        let block = unsafe { self.take_back() }?;
        Some(if result != 0 {
            Ended::Done(self.what.moved(block.buffer, count as usize))
        } else if error == ERROR_OPERATION_ABORTED {
            Ended::Canceled
        } else {
            Ended::Failed(failure(error, self.what.during()))
        })
    }

    unsafe fn take_back(&mut self) -> Option<Box<Block>> {
        let block = self.block.take()?;
        // SAFETY: the pointer came from a `Box` in `start`, `take` gives it out
        // once, and the caller says that Windows is done with it.
        Some(unsafe { Box::from_raw(block.as_ptr()) })
    }
}

impl Running for Going<'_> {
    fn wait(&mut self, until: Option<Instant>) -> Option<Ended> {
        let Some(block) = self.block else {
            return Some(Ended::Canceled);
        };
        let events = [self.open.done.raw(), self.open.wake.raw()];
        // SAFETY: both events are open, and the list lives through the call.
        let first = unsafe { WaitForMultipleObjects(2, events.as_ptr(), 0, millis(until)) };
        match first {
            WAIT_OBJECT_0 => self.end(block, false),
            WAIT_FAILED => self.end(block, true),
            _ => None,
        }
    }

    fn cancel(&mut self) {
        let Some(block) = self.block else {
            return;
        };
        // SAFETY: the file is open and `block` lives until `take_back`. When the
        // transfer is over already, Windows finds nothing and does nothing.
        unsafe {
            CancelIoEx(
                self.open.file.raw(),
                &raw const (*block.as_ptr()).overlapped,
            )
        };
    }
}

impl Drop for Going<'_> {
    fn drop(&mut self) {
        if self.what == What::Input {
            self.cancel();
        }
        while let Some(block) = self.block {
            self.end(block, true);
        }
    }
}

impl What {
    fn during(self) -> During {
        match self {
            Self::Output | Self::Input => During::ReadOrWrite,
            Self::FeatureOut | Self::FeatureIn { .. } => During::Feature,
        }
    }

    fn moved(self, mut buffer: Vec<u8>, count: usize) -> Vec<u8> {
        let moved = match self {
            Self::Output | Self::Input => count,
            Self::FeatureOut => buffer.len(),
            Self::FeatureIn { number: 0 } => count + 1,
            Self::FeatureIn { .. } => count,
        };
        buffer.truncate(moved);
        buffer
    }
}

const fn control_code(function: u32, method: u32) -> u32 {
    0x0b << 16 | function << 2 | method
}

fn millis(until: Option<Instant>) -> u32 {
    let Some(until) = until else {
        return INFINITE;
    };
    let left = until.saturating_duration_since(Instant::now());
    let millis = left.as_nanos().div_ceil(1_000_000);
    u32::try_from(millis).unwrap_or(INFINITE).min(INFINITE - 1)
}

#[cfg(test)]
mod tests {
    use std::time::Duration;

    use super::*;

    #[test]
    fn the_codes_are_those_of_hidclass_h() {
        assert_eq!([SET_FEATURE, GET_FEATURE], [0x000b_0191, 0x000b_0192]);
    }

    #[test]
    fn the_report_number_that_windows_does_not_count_is_counted() {
        let arrived = |number, count| {
            let what = What::FeatureIn { number };
            what.moved(vec![1; 91], count).len()
        };
        assert_eq!(
            [arrived(0, 90), arrived(0, 91), arrived(0, 44)],
            [91, 91, 45]
        );
        assert_eq!([arrived(5, 91), arrived(5, 44)], [91, 44]);
    }

    #[test]
    fn a_wait_is_never_shorter_than_asked_and_never_for_good_by_accident() {
        let now = Instant::now();
        assert_eq!(millis(None), INFINITE);
        assert_eq!(millis(Some(now)), 0);
        assert!(millis(Some(now + Duration::from_secs(5))) > 4000);
        let years = now + Duration::from_secs(100 * 24 * 60 * 60);
        assert_eq!(millis(Some(years)), INFINITE - 1);
    }
}
