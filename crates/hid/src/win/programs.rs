// SPDX-License-Identifier: GPL-2.0-or-later

use windows_sys::Win32::Foundation::ERROR_NO_MORE_FILES;
use windows_sys::Win32::System::Diagnostics::ToolHelp::{
    CreateToolhelp32Snapshot, PROCESSENTRY32W, Process32FirstW, Process32NextW, TH32CS_SNAPPROCESS,
};

use super::owned::{Owned, last_error};
use crate::border::Failure;

pub(super) fn programs() -> Result<Vec<String>, Failure> {
    // SAFETY: it takes only numbers and gives a handle that is ours to close.
    let list = unsafe { CreateToolhelp32Snapshot(TH32CS_SNAPPROCESS, 0) };
    let list = Owned::new(list).ok_or_else(|| Failure::Code(last_error()))?;
    names(|first, entry| {
        let next = if first {
            Process32FirstW
        } else {
            Process32NextW
        };
        // SAFETY: the list is open. `entry` has the size it says and lives
        // through the call.
        if unsafe { next(list.raw(), entry) } != 0 {
            return Ok(());
        }
        Err(last_error())
    })
}

fn names(
    mut next: impl FnMut(bool, &mut PROCESSENTRY32W) -> Result<(), u32>,
) -> Result<Vec<String>, Failure> {
    let mut names = Vec::new();
    loop {
        let mut entry = PROCESSENTRY32W {
            dwSize: size_of::<PROCESSENTRY32W>() as u32,
            ..PROCESSENTRY32W::default()
        };
        match next(names.is_empty(), &mut entry) {
            Ok(()) => names.push(name(&entry.szExeFile)),
            Err(ERROR_NO_MORE_FILES) if !names.is_empty() => return Ok(names),
            Err(code) => return Err(Failure::Code(code)),
        }
    }
}

fn name(letters: &[u16]) -> String {
    let name = letters.split(|&letter| letter == 0).next();
    String::from_utf16_lossy(name.unwrap_or_default())
}

#[cfg(test)]
mod tests {
    use windows_sys::Win32::Foundation::ERROR_ACCESS_DENIED;

    use super::*;

    fn made_up(files: &'static [&'static str], end: u32) -> Result<Vec<String>, Failure> {
        let mut left = files.iter();
        let mut count = 0;
        names(|first, entry| {
            assert_eq!(first, count == 0);
            assert_eq!(entry.dwSize as usize, size_of::<PROCESSENTRY32W>());
            count += 1;
            let file = left.next().ok_or(end)?;
            let letters = file.encode_utf16().chain([0, 7, 7]);
            for (into, letter) in entry.szExeFile.iter_mut().zip(letters) {
                *into = letter;
            }
            Ok(())
        })
    }

    #[test]
    fn each_program_is_named_up_to_the_zero() {
        let found = made_up(&["System", "RazerAppEngine.exe"], ERROR_NO_MORE_FILES);
        assert_eq!(
            found,
            Ok(vec!["System".into(), "RazerAppEngine.exe".into()])
        );
    }

    #[test]
    fn a_list_that_breaks_off_or_is_empty_is_no_list() {
        for (files, end) in [
            (["a.exe"].as_slice(), ERROR_ACCESS_DENIED),
            (&[], ERROR_ACCESS_DENIED),
            (&[], ERROR_NO_MORE_FILES),
        ] {
            assert_eq!(made_up(files, end), Err(Failure::Code(end)));
        }
    }

    #[test]
    fn a_name_without_a_zero_ends_with_the_room_for_it() {
        assert_eq!(name(&[u16::from(b'a'); 260]).len(), 260);
        assert_eq!(name(&[]), "");
    }
}
