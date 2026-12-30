// SPDX-License-Identifier: GPL-2.0-or-later

use std::fs::File;
use std::hash::{BuildHasher, RandomState};
use std::os::windows::io::FromRawHandle;
use std::process;
use std::ptr;

use windows_sys::Win32::Storage::FileSystem::{
    FILE_FLAG_FIRST_PIPE_INSTANCE, FILE_FLAGS_AND_ATTRIBUTES, PIPE_ACCESS_DUPLEX,
};
use windows_sys::Win32::System::Pipes::{
    CreateNamedPipeW, PIPE_READMODE_MESSAGE, PIPE_REJECT_REMOTE_CLIENTS, PIPE_TYPE_MESSAGE,
    PIPE_WAIT,
};

use super::owned::{Owned, wide};

pub(super) struct Pipe {
    pub name: String,
    pub device: File,
}

pub(super) fn random() -> String {
    format!("{}-{:016x}", process::id(), RandomState::new().hash_one(0))
}

pub(super) fn pipe(room: u32) -> Pipe {
    one_way(PIPE_ACCESS_DUPLEX, room)
}

pub(super) fn one_way(access: FILE_FLAGS_AND_ATTRIBUTES, room: u32) -> Pipe {
    let name = format!(r"\\.\pipe\commander-hid-test-{}", random());
    let wide = wide(&name);
    // SAFETY: the name ends with a zero and lives through the call, and the
    // last pointer may be null: the rights of this user.
    let handle = unsafe {
        CreateNamedPipeW(
            wide.as_ptr(),
            access | FILE_FLAG_FIRST_PIPE_INSTANCE,
            PIPE_TYPE_MESSAGE | PIPE_READMODE_MESSAGE | PIPE_WAIT | PIPE_REJECT_REMOTE_CLIENTS,
            1,
            room,
            room,
            0,
            ptr::null(),
        )
    };
    let owned = Owned::new(handle).unwrap();
    let raw = owned.raw();
    std::mem::forget(owned);
    // SAFETY: the handle is open, and `owned` was forgotten, so `File` is the
    // only one that closes it.
    let device = unsafe { File::from_raw_handle(raw) };
    Pipe { name, device }
}
