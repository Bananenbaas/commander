// SPDX-License-Identifier: GPL-2.0-or-later

use std::ptr;

use windows_sys::Win32::Foundation::{
    ERROR_ACCESS_DENIED, ERROR_ALREADY_EXISTS, ERROR_INVALID_HANDLE, ERROR_INVALID_NAME,
};
use windows_sys::Win32::System::Threading::CreateMutexW;

use super::failure::{During, failure};
use super::owned::{Owned, last_error, wide};
use crate::border::{Failure, Held, NotAlone};

pub(super) struct Name {
    _object: Owned,
}

impl Held for Name {}

impl Name {
    pub(super) fn hold(name: &str) -> Result<Self, NotAlone> {
        if name.contains('\0') {
            return Err(NotAlone::Failed(Failure::Code(ERROR_INVALID_NAME)));
        }
        let name = wide(name);
        // SAFETY: the name ends with a zero and lives through the call, and the
        // first pointer may be null. No thread becomes the owner.
        let object = unsafe { CreateMutexW(ptr::null(), 0, name.as_ptr()) };
        let error = last_error();
        match (Owned::new(object), error) {
            (Some(_), ERROR_ALREADY_EXISTS) => Err(NotAlone::OtherCopy),
            (Some(object), _) => Ok(Self { _object: object }),
            (None, ERROR_ACCESS_DENIED | ERROR_INVALID_HANDLE) => Err(NotAlone::OtherCopy),
            (None, _) => Err(NotAlone::Failed(failure(error, During::Opening))),
        }
    }
}

#[cfg(test)]
mod tests {
    use std::thread;

    use windows_sys::Win32::System::Threading::CreateEventW;

    use super::super::pipe::random;
    use super::*;

    fn name() -> String {
        format!(r"Local\commander-hid-test-{}", random())
    }

    #[test]
    fn a_name_has_one_holder() {
        let name = name();
        let held = Name::hold(&name).unwrap();
        for _ in 0..3 {
            assert_eq!(Name::hold(&name).err(), Some(NotAlone::OtherCopy));
        }
        drop(held);
        assert!(Name::hold(&name).is_ok());
    }

    #[test]
    fn the_name_stays_when_the_thread_that_took_it_has_ended() {
        let name = name();
        let for_thread = name.clone();
        let thread = thread::spawn(move || Name::hold(&for_thread).unwrap());
        let held = thread.join().unwrap();
        assert_eq!(Name::hold(&name).err(), Some(NotAlone::OtherCopy));
        drop(held);
    }

    #[test]
    fn a_name_that_stands_for_something_else_is_taken_too() {
        let name = name();
        let wide = wide(&name);
        // SAFETY: the name ends with a zero and lives through the call, and the
        // first pointer may be null.
        let event = unsafe { CreateEventW(ptr::null(), 0, 0, wide.as_ptr()) };
        let _event = Owned::new(event).unwrap();
        assert_eq!(Name::hold(&name).err(), Some(NotAlone::OtherCopy));
    }

    #[test]
    fn a_name_that_windows_does_not_take_is_no_other_copy() {
        let wrong = format!(r"{}\more", name());
        for wrong in [wrong.as_str(), "a\0b"] {
            let held = Name::hold(wrong).err();
            assert!(matches!(held, Some(NotAlone::Failed(_))), "{held:?}");
        }
    }
}
