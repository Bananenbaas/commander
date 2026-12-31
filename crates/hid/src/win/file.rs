// SPDX-License-Identifier: GPL-2.0-or-later

use std::ptr::{self, NonNull};
use std::sync::Arc;
use std::time::Instant;

use model::UsbId;
use windows_sys::Win32::Foundation::{
    ERROR_INVALID_NAME, ERROR_IO_INCOMPLETE, ERROR_IO_PENDING, ERROR_OPERATION_ABORTED,
    GENERIC_READ, GENERIC_WRITE, WAIT_EVENT, WAIT_FAILED, WAIT_OBJECT_0,
};
use windows_sys::Win32::Storage::FileSystem::{
    CreateFileW, FILE_FLAG_OVERLAPPED, FILE_SHARE_READ, FILE_SHARE_WRITE, OPEN_EXISTING, ReadFile,
    WriteFile,
};
use windows_sys::Win32::System::IO::{
    CancelIoEx, DeviceIoControl, GetOverlappedResult, OVERLAPPED,
};
use windows_sys::Win32::System::Threading::{INFINITE, Sleep, WaitForMultipleObjects};

use super::failure::{During, failure};
use super::list::describe_open;
use super::owned::{Owned, last_error, wide};
use crate::border::{Ended, Failure, Handle, Reports, Running, Transfer, Waited, Waker};

pub(super) const NOTHING_BUT_QUESTIONS: u32 = 0;

const REST: u32 = 10;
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

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Next {
    TakeBack(Result<u32, u32>),
    GoOn,
    Rest(Option<Failure>),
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

    fn look(&self, block: NonNull<Block>) -> Result<u32, u32> {
        let mut count = 0;
        // SAFETY: the file is open and the transfer was started with this
        // `overlapped`, which lives until `take_back`. The zero makes Windows
        // only look at the state, which it may still be writing.
        let (over, error) = unsafe {
            let overlapped = &raw const (*block.as_ptr()).overlapped;
            let over = GetOverlappedResult(self.open.file.raw(), overlapped, &mut count, 0);
            (over, last_error())
        };
        if over == 0 { Err(error) } else { Ok(count) }
    }
    unsafe fn take_back(&mut self) -> Option<Box<Block>> {
        let block = self.block.take()?;
        // SAFETY: the pointer came from a `Box` in `start`, `take` gives it out
        // once, and the caller says that Windows is done with it.
        Some(unsafe { Box::from_raw(block.as_ptr()) })
    }
}

impl Running for Going<'_> {
    fn wait(&mut self, until: Option<Instant>) -> Waited {
        let Some(block) = self.block else {
            return Waited::Ended(Ended::Canceled);
        };
        let events = [self.open.done.raw(), self.open.wake.raw()];
        // SAFETY: both events are open, and the list lives through the call.
        let (waited, error) = unsafe {
            let waited = WaitForMultipleObjects(2, events.as_ptr(), 0, millis(until));
            (waited, last_error())
        };
        match next(waited, error, self.look(block)) {
            Next::TakeBack(result) => {
                // SAFETY: Windows gave the end of this transfer, so it is done
                // with the block.
                let block = unsafe { self.take_back() };
                let buffer = block.map_or_else(Vec::new, |block| block.buffer);
                Waited::Ended(self.what.ended(result, buffer))
            }
            Next::GoOn => Waited::NotYet,
            Next::Rest(why) => {
                rest(until);
                why.map_or(Waited::NotYet, Waited::CantWait)
            }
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
        while self.block.is_some() {
            self.wait(None);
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

    fn ended(self, result: Result<u32, u32>, buffer: Vec<u8>) -> Ended {
        match result {
            Ok(count) => Ended::Done(self.moved(buffer, count as usize)),
            Err(ERROR_OPERATION_ABORTED) => Ended::Canceled,
            Err(error) => Ended::Failed(failure(error, self.during())),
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

fn next(waited: WAIT_EVENT, error: u32, looked: Result<u32, u32>) -> Next {
    match (looked, waited) {
        (Err(ERROR_IO_INCOMPLETE), WAIT_FAILED) => Next::Rest(Some(Failure::Code(error))),
        (Err(ERROR_IO_INCOMPLETE), WAIT_OBJECT_0) => Next::Rest(None),
        (Err(ERROR_IO_INCOMPLETE), _) => Next::GoOn,
        (result, _) => Next::TakeBack(result),
    }
}

fn rest(until: Option<Instant>) {
    // SAFETY: it takes only a number.
    unsafe { Sleep(REST.min(millis(until))) };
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
    use std::io::{Read, Write};
    use std::sync::mpsc::{Receiver, channel};
    use std::thread;
    use std::time::Duration;

    use windows_sys::Win32::Foundation::{HANDLE, WAIT_TIMEOUT};

    use super::super::pipe::{Pipe, pipe};
    use super::*;
    use crate::border::{Course, Handed, run};
    use crate::{SendError, Stop};

    const SHORT: Duration = Duration::from_millis(60);
    const LONG: Duration = Duration::from_secs(5);
    const NOT_OPEN: HANDLE = ptr::without_provenance_mut(0x7fff_fff0);

    fn cannot_wait(pipe: &Pipe) -> File {
        File {
            wake: Arc::new(Owned::new(NOT_OPEN).unwrap()),
            ..File::open(&pipe.name).unwrap()
        }
    }

    fn going(
        mut file: File,
        transfer: Transfer,
        (within, course): (Duration, Course),
        stop: &Stop,
    ) -> Receiver<Result<Vec<u8>, SendError>> {
        let (tell, told) = channel();
        let stop = stop.clone();
        thread::spawn(move || {
            let until = Instant::now() + within;
            let handed = &mut Handed::default();
            tell.send(run(&mut file, transfer, until, course, &stop, handed))
        });
        told
    }

    #[test]
    fn only_an_end_that_windows_gave_takes_the_block_back() {
        const NOT_YET: Result<u32, u32> = Err(ERROR_IO_INCOMPLETE);
        const BY_WAKE: WAIT_EVENT = WAIT_OBJECT_0 + 1;
        let bad = Failure::Code(6);
        for (waited, looked, expected) in [
            (WAIT_OBJECT_0, NOT_YET, Next::Rest(None)),
            (BY_WAKE, NOT_YET, Next::GoOn),
            (WAIT_TIMEOUT, NOT_YET, Next::GoOn),
            (WAIT_FAILED, NOT_YET, Next::Rest(Some(bad))),
        ] {
            assert_eq!(next(waited, 6, looked), expected, "{waited}");
        }
        let failed = Err(ERROR_OPERATION_ABORTED);
        for waited in [WAIT_OBJECT_0, BY_WAKE, WAIT_TIMEOUT, WAIT_FAILED] {
            for end in [Ok(4), Ok(0), failed, Err(31)] {
                assert_eq!(next(waited, 6, end), Next::TakeBack(end), "{waited}");
            }
        }
    }

    #[test]
    fn a_wait_that_fails_rests_before_the_next_one() {
        let pipe = pipe(4096);
        let mut file = cannot_wait(&pipe);
        let mut running = file.start(Transfer::Input { length: 4 }).unwrap();
        let start = Instant::now();
        for _ in 0..10 {
            assert_eq!(running.wait(None), Waited::CantWait(Failure::Code(6)));
        }
        let rested = Duration::from_millis(u64::from(REST) * 8);
        assert!(start.elapsed() >= rested, "{:?}", start.elapsed());
    }

    #[test]
    fn a_read_ends_at_its_deadline_when_waiting_fails() {
        let pipe = pipe(4096);
        let input = Transfer::Input { length: 4 };
        let start = Instant::now();
        let may = (SHORT, Course::MayStop);
        let told = going(cannot_wait(&pipe), input, may, &Stop::new());
        assert_eq!(told.recv_timeout(LONG), Ok(Err(SendError::NoAnswer)));
        assert!(start.elapsed() >= SHORT, "{:?}", start.elapsed());
    }

    #[test]
    fn a_stop_ends_a_read_when_waiting_fails() {
        let pipe = pipe(4096);
        let stop = Stop::new();
        let input = Transfer::Input { length: 4 };
        let may = (LONG * 4, Course::MayStop);
        let told = going(cannot_wait(&pipe), input, may, &stop);
        assert!(told.recv_timeout(SHORT).is_err());
        stop.stop();
        assert_eq!(told.recv_timeout(LONG), Ok(Err(SendError::Stopped)));
    }

    #[test]
    fn what_came_in_is_given_as_it_is_when_waiting_fails() {
        let mut pipe = pipe(4096);
        let input = Transfer::Input { length: 4 };
        let may = (LONG, Course::MayStop);
        let told = going(cannot_wait(&pipe), input, may, &Stop::new());
        assert!(told.recv_timeout(SHORT).is_err());
        pipe.device.write_all(&[7, 8]).unwrap();
        assert_eq!(told.recv_timeout(LONG), Ok(Ok(vec![7, 8])));
    }

    #[test]
    fn a_stored_write_goes_on_when_waiting_fails() {
        let mut pipe = pipe(0);
        let output = Transfer::Output(vec![2, 7, 7]);
        let may = (Duration::ZERO, Course::ToTheEnd);
        let stop = Stop::new();
        let told = going(cannot_wait(&pipe), output, may, &stop);
        let start = Instant::now();
        while stop.cant_wait().is_none() && start.elapsed() < LONG {
            thread::yield_now();
        }
        assert_eq!(stop.cant_wait(), Some(Failure::Code(6)));
        assert!(told.recv_timeout(SHORT * 2).is_err());
        let mut taken = [0; 3];
        pipe.device.read_exact(&mut taken).unwrap();
        assert_eq!(taken, [2, 7, 7]);
        assert_eq!(told.recv_timeout(LONG), Ok(Ok(vec![2, 7, 7])));
        assert_eq!(stop.cant_wait(), None);
    }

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
