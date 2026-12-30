// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::disallowed_methods)]

use std::env;
use std::fs;
use std::io::{Read, Write};
use std::os::windows::fs::OpenOptionsExt;
use std::path::{Path, PathBuf};
use std::process::Command;
use std::ptr;
use std::sync::mpsc::{Receiver, channel};
use std::thread;
use std::time::{Duration, Instant};

use windows_sys::Win32::Foundation::{ERROR_BAD_EXE_FORMAT, HMODULE};
use windows_sys::Win32::Storage::FileSystem::PIPE_ACCESS_OUTBOUND;
use windows_sys::Win32::System::LibraryLoader::{GetModuleFileNameW, LoadLibraryExW};
use windows_sys::Win32::System::Threading::{GetCurrentProcess, GetProcessHandleCount};

use super::dll;
use super::file::File;
use super::owned::{last_error, wide};
use super::pipe::{Pipe, one_way, pipe, random};
use crate::border::{Course, Ended, Failure, Handle, Line, Reports, Transfer, Waited};
use crate::{Kind, Pace, Packet, SendError, Stop};

const SHORT: Duration = Duration::from_millis(60);
const LONG: Duration = Duration::from_secs(20);
const ROOM: u32 = 4096;

fn line(pipe: &Pipe, within: Duration, stop: &Stop) -> Line {
    let reports = Reports {
        input: 4,
        output: 3,
        feature: 2,
        ..Reports::default()
    };
    let pace = Pace {
        pause: Duration::ZERO,
        within,
    };
    let file = File::open(&pipe.name).unwrap();
    Line::new(Box::new(file), reports, pace, stop)
}

fn output(last: u8) -> Packet {
    Packet::new(Kind::Output, vec![2, 7, last])
}

fn takes(pipe: &mut Pipe) -> [u8; 3] {
    let mut report = [0; 3];
    pipe.device.read_exact(&mut report).unwrap();
    report
}

fn in_the_background<T: Send + 'static>(work: impl FnOnce() -> T + Send + 'static) -> Receiver<T> {
    let (tell, told) = channel();
    thread::spawn(move || tell.send(work()));
    told
}

fn still_works<T>(told: &Receiver<T>) -> bool {
    told.recv_timeout(SHORT * 4).is_err()
}

#[test]
fn a_report_goes_out_and_the_answer_comes_in() {
    let mut pipe = pipe(ROOM);
    let mut line = line(&pipe, LONG, &Stop::new());
    let told = in_the_background(move || line.ask(&output(1), Course::MayStop));
    assert_eq!(takes(&mut pipe), [2, 7, 1]);
    pipe.device.write_all(&[9, 8, 7, 6]).unwrap();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(vec![9, 8, 7, 6])));
}

#[test]
fn a_shorter_input_report_is_as_short_as_it_came() {
    let mut pipe = pipe(ROOM);
    let mut line = line(&pipe, LONG, &Stop::new());
    let told = in_the_background(move || line.ask(&output(1), Course::MayStop));
    takes(&mut pipe);
    pipe.device.write_all(&[9, 8]).unwrap();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(vec![9, 8])));
}

#[test]
fn what_was_said_before_the_question_is_not_its_answer() {
    let mut pipe = pipe(ROOM);
    let mut line = line(&pipe, LONG, &Stop::new());
    for old in 0..3 {
        pipe.device.write_all(&[old; 4]).unwrap();
    }
    let told = in_the_background(move || line.ask(&output(1), Course::MayStop));
    takes(&mut pipe);
    pipe.device.write_all(&[9; 4]).unwrap();
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(vec![9; 4])));
}

#[test]
fn a_read_ends_at_its_deadline_and_the_next_one_works() {
    let mut pipe = pipe(ROOM);
    let mut asking = line(&pipe, SHORT, &Stop::new());
    for _ in 0..3 {
        let start = Instant::now();
        let answer = asking.ask(&output(1), Course::MayStop);
        assert_eq!(answer, Err(SendError::NoAnswer));
        assert!(start.elapsed() >= SHORT, "{:?}", start.elapsed());
        takes(&mut pipe);
    }
    assert_eq!(asking.send(&output(2), Course::MayStop), Ok(()));
    assert_eq!(takes(&mut pipe), [2, 7, 2]);
}

#[test]
fn a_report_that_nobody_takes_is_canceled_at_its_deadline() {
    let mut pipe = pipe(0);
    let mut line = line(&pipe, SHORT, &Stop::new());
    let start = Instant::now();
    let sent = line.send(&output(1), Course::MayStop);
    assert_eq!(sent, Err(SendError::NoAnswer));
    assert!(start.elapsed() >= SHORT, "{:?}", start.elapsed());
    let told = in_the_background(move || {
        thread::park_timeout(SHORT / 2);
        takes(&mut pipe)
    });
    let sent = line.send(&output(2), Course::ToTheEnd);
    assert_eq!((sent, told.recv_timeout(LONG)), (Ok(()), Ok([2, 7, 2])));
}

#[test]
fn a_stored_write_waits_past_its_deadline() {
    let mut pipe = pipe(0);
    let mut line = line(&pipe, SHORT, &Stop::new());
    let told = in_the_background(move || line.send(&output(1), Course::ToTheEnd));
    assert!(still_works(&told));
    assert_eq!(takes(&mut pipe), [2, 7, 1]);
    assert_eq!(told.recv_timeout(LONG), Ok(Ok(())));
}

#[test]
fn a_stop_ends_a_read_at_once() {
    let pipe = pipe(ROOM);
    let stop = Stop::new();
    let mut line = line(&pipe, LONG, &stop);
    let told = in_the_background(move || line.ask(&output(1), Course::MayStop));
    assert!(still_works(&told));
    let start = Instant::now();
    stop.stop();
    assert_eq!(told.recv_timeout(LONG), Ok(Err(SendError::Stopped)));
    assert!(start.elapsed() < LONG / 4);
}

#[test]
fn the_other_side_going_away_ends_a_read() {
    let pipe = pipe(ROOM);
    let mut line = line(&pipe, LONG, &Stop::new());
    let told = in_the_background(move || line.ask(&output(1), Course::MayStop));
    assert!(still_works(&told));
    drop(pipe);
    let broken = SendError::Failed(Failure::Code(109));
    assert_eq!(told.recv_timeout(LONG), Ok(Err(broken)));
}

#[test]
fn a_pipe_takes_no_feature_report_and_says_so() {
    let pipe = pipe(ROOM);
    let mut line = line(&pipe, SHORT, &Stop::new());
    let feature = Packet::new(Kind::Feature, vec![0, 1]);
    for _ in 0..2 {
        let sent = line.send(&feature, Course::MayStop);
        assert!(
            matches!(sent, Err(SendError::Failed(Failure::Code(_)))),
            "{sent:?}"
        );
    }
}

#[test]
fn a_transfer_that_is_dropped_is_over_before_its_memory_goes() {
    let mut pipe = pipe(ROOM);
    let mut file = File::open(&pipe.name).unwrap();
    for _ in 0..100 {
        drop(file.start(Transfer::Input { length: 4 }).unwrap());
    }
    pipe.device.write_all(&[5; 4]).unwrap();
    let mut running = file.start(Transfer::Input { length: 4 }).unwrap();
    let ended = running.wait(Some(Instant::now() + LONG));
    assert_eq!(ended, Waited::Ended(Ended::Done(vec![5; 4])));
}

#[test]
fn a_file_that_is_not_there_or_not_shared_is_not_opened() {
    let path = beside_the_tests("not-shared");
    let open = || File::open(path.to_str().unwrap()).err();
    assert_eq!(open(), Some(Failure::Gone));
    let alone = fs::OpenOptions::new()
        .write(true)
        .create_new(true)
        .share_mode(0)
        .open(&path)
        .unwrap();
    assert_eq!(open(), Some(Failure::Busy));
    drop(alone);
    assert_eq!(open(), None);
    fs::remove_file(&path).unwrap();
}

#[test]
fn a_name_with_a_zero_in_it_is_not_opened() {
    assert!(File::open("a\0b").is_err());
}

#[test]
fn what_windows_keeps_to_itself_is_opened_for_feature_reports_only() {
    let pipe = one_way(PIPE_ACCESS_OUTBOUND, ROOM);
    let mut line = line(&pipe, SHORT, &Stop::new());
    let sent = line.send(&output(1), Course::MayStop);
    assert_eq!(sent, Err(SendError::Failed(Failure::NotAllowed)));
}

#[test]
fn an_open_file_that_is_no_device_describes_nothing() {
    let pipe = pipe(ROOM);
    let file = File::open(&pipe.name).unwrap();
    assert_eq!(file.describe(), None);
}

#[test]
fn a_thousand_opens_and_cancels_leave_no_handle_behind() {
    by_itself(&env::current_exe().unwrap(), "count_the_handles");
}

#[test]
#[ignore = "another test starts it in a process of its own"]
fn count_the_handles() {
    let round = || {
        let pipe = pipe(ROOM);
        let stop = Stop::new();
        let mut line = line(&pipe, Duration::ZERO, &stop);
        let answer = line.ask(&output(1), Course::MayStop);
        assert_eq!(answer, Err(SendError::NoAnswer));
    };
    (0..10).for_each(|_| round());
    let before = handles();
    (0..1000).for_each(|_| round());
    assert_eq!(handles(), before);
    let kept = pipe(ROOM);
    assert_eq!(handles(), before + 1);
    drop(kept);
}

fn handles() -> u32 {
    let mut count = 0;
    // SAFETY: the handle of the process itself needs no closing, and `count`
    // lives through the call.
    let counted = unsafe { GetProcessHandleCount(GetCurrentProcess(), &mut count) };
    assert_ne!(counted, 0);
    count
}

#[test]
fn a_false_dll_beside_the_program_is_not_loaded() {
    let folder = beside_the_tests("false-dll");
    fs::create_dir(&folder).unwrap();
    let program = folder.join("tests.exe");
    fs::copy(env::current_exe().unwrap(), &program).unwrap();
    for name in dll::NAMES {
        fs::write(folder.join(name), "false").unwrap();
    }
    by_itself(&program, "load_the_dlls");
    fs::remove_dir_all(&folder).unwrap();
}

#[test]
#[ignore = "another test starts it beside a false hid.dll"]
fn load_the_dlls() {
    for name in dll::NAMES {
        let wide = wide(name);
        // SAFETY: the name ends with a zero and lives through the call.
        let first = unsafe { LoadLibraryExW(wide.as_ptr(), ptr::null_mut(), 0) };
        assert_eq!(
            (first.is_null(), last_error()),
            (true, ERROR_BAD_EXE_FORMAT)
        );
        comes_from_windows(name);
    }
}

#[test]
fn a_dll_of_the_same_name_that_is_loaded_already_is_not_used() {
    let folder = beside_the_tests("other-dll");
    fs::create_dir(&folder).unwrap();
    let program = folder.join("tests.exe");
    fs::copy(env::current_exe().unwrap(), &program).unwrap();
    for name in dll::NAMES {
        fs::copy(system().join("version.dll"), folder.join(name)).unwrap();
    }
    by_itself(&program, "load_the_dlls_after_the_others");
    fs::remove_dir_all(&folder).unwrap();
}

#[test]
#[ignore = "another test starts it beside another hid.dll"]
fn load_the_dlls_after_the_others() {
    let folder = env::current_exe().unwrap();
    for name in dll::NAMES {
        let other = folder.with_file_name(name);
        let wide = wide(other.to_str().unwrap());
        // SAFETY: the name ends with a zero and lives through the call.
        let first = unsafe { LoadLibraryExW(wide.as_ptr(), ptr::null_mut(), 0) };
        assert!(!first.is_null(), "{}", last_error());
        comes_from_windows(name);
    }
    assert!(dll::functions().is_ok());
}

fn system() -> PathBuf {
    Path::new(&env::var_os("SystemRoot").unwrap()).join("System32")
}

fn comes_from_windows(name: &str) {
    let loaded = path_of(dll::load(name).unwrap());
    let expected = system().join(name);
    let expected = expected.to_str().unwrap();
    assert!(loaded.eq_ignore_ascii_case(expected), "{loaded}");
}

fn path_of(module: HMODULE) -> String {
    let mut path = [0; 1024];
    // SAFETY: the module is loaded and stays so, and Windows writes no more
    // than the length of `path`.
    let length = unsafe { GetModuleFileNameW(module, path.as_mut_ptr(), 1024) };
    String::from_utf16(&path[..length as usize]).unwrap()
}

fn beside_the_tests(name: &str) -> PathBuf {
    let program = env::current_exe().unwrap();
    program.with_file_name(format!("{name}-{}", random()))
}

fn by_itself(program: &Path, test: &str) {
    let name = format!("win::tests::{test}");
    let arguments = ["--ignored", "--exact", &name];
    let done = Command::new(program).args(arguments).output().unwrap();
    let said = String::from_utf8_lossy(&done.stdout);
    assert!(done.status.success(), "{said}");
    assert!(said.contains("1 passed"), "{said}");
}
