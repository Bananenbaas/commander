// SPDX-License-Identifier: GPL-2.0-or-later

use windows_sys::Win32::Foundation::{
    ERROR_ACCESS_DENIED, ERROR_BAD_COMMAND, ERROR_BUSY, ERROR_DEVICE_NOT_CONNECTED,
    ERROR_DEVICE_REMOVED, ERROR_FILE_NOT_FOUND, ERROR_GEN_FAILURE, ERROR_SEM_TIMEOUT,
    ERROR_SHARING_VIOLATION,
};

use crate::border::Failure;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(super) enum During {
    Opening,
    Feature,
    ReadOrWrite,
}

pub(super) fn failure(code: u32, during: During) -> Failure {
    match code {
        ERROR_DEVICE_NOT_CONNECTED
        | ERROR_DEVICE_REMOVED
        | ERROR_BAD_COMMAND
        | ERROR_FILE_NOT_FOUND => Failure::Gone,
        ERROR_SHARING_VIOLATION | ERROR_BUSY => Failure::Busy,
        ERROR_ACCESS_DENIED => Failure::NotAllowed,
        ERROR_SEM_TIMEOUT => Failure::NoAnswer,
        ERROR_GEN_FAILURE => match during {
            During::Opening => Failure::Code(code),
            During::Feature => Failure::Refused,
            During::ReadOrWrite => Failure::Gone,
        },
        _ => Failure::Code(code),
    }
}

#[cfg(test)]
mod tests {
    use windows_sys::Win32::Foundation::{ERROR_BROKEN_PIPE, ERROR_INVALID_PARAMETER};

    use super::*;

    #[test]
    fn each_number_of_windows_has_a_meaning() {
        let all = [During::Opening, During::Feature, During::ReadOrWrite];
        for (code, expected) in [
            (ERROR_DEVICE_NOT_CONNECTED, Failure::Gone),
            (ERROR_DEVICE_REMOVED, Failure::Gone),
            (ERROR_BAD_COMMAND, Failure::Gone),
            (ERROR_FILE_NOT_FOUND, Failure::Gone),
            (ERROR_SHARING_VIOLATION, Failure::Busy),
            (ERROR_BUSY, Failure::Busy),
            (ERROR_ACCESS_DENIED, Failure::NotAllowed),
            (ERROR_SEM_TIMEOUT, Failure::NoAnswer),
            (ERROR_INVALID_PARAMETER, Failure::Code(87)),
            (ERROR_BROKEN_PIPE, Failure::Code(109)),
        ] {
            for during in all {
                assert_eq!(failure(code, during), expected, "{code} {during:?}");
            }
        }
    }

    #[test]
    fn a_general_failure_is_a_refusal_only_for_a_feature_report() {
        let of = |during| failure(ERROR_GEN_FAILURE, during);
        assert_eq!(of(During::Feature), Failure::Refused);
        assert_eq!(of(During::ReadOrWrite), Failure::Gone);
        assert_eq!(of(During::Opening), Failure::Code(31));
    }
}
