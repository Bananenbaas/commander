// SPDX-License-Identifier: GPL-2.0-or-later

use family_razer::{NoSession, Trouble};
use hid::{Failure, InUse, NotOpened, SendError};

use crate::job::Job;
use crate::screen::End;
use crate::{notes, text};

pub(crate) enum Halt {
    End(End),
    Pause { text: String, cause: String },
    NotSet,
    NotTaken(String),
    Over { text: String, cause: String },
}

impl From<End> for Halt {
    fn from(end: End) -> Self {
        Self::End(end)
    }
}

pub(crate) fn too_late(job: &mut Job) -> Halt {
    job.reason = Some("the device didn't answer in time");
    Halt::Over {
        text: text::unknown(&job.name),
        cause: "no answer in time".into(),
    }
}

fn pause(text: String, cause: String) -> Halt {
    Halt::Pause { text, cause }
}

fn in_use(job: &Job, why: InUse) -> Halt {
    let cause = format!("{why:?}");
    match why {
        InUse::Programs(names) => pause(text::running(&names), cause),
        InUse::UnknownPrograms(_) => pause(text::UNCHECKED.into(), cause),
        InUse::WindowsLighting => pause(text::turn_off(&job.name), cause),
        InUse::MaybeWindowsLighting => Halt::NotSet,
        InUse::UnknownLighting(_) => pause(text::CANT_CHECK.into(), cause),
    }
}

pub(crate) fn not_opened(job: &mut Job, why: NoSession) -> Halt {
    let name = &job.name;
    let why = match why {
        NoSession::Device(why) => why,
        NoSession::Model(why) => return End::Failed(format!("{why:?}")).into(),
    };
    let cause = format!("{why:?}");
    match why {
        NotOpened::InUse(why) => in_use(job, why),
        NotOpened::NotConnected | NotOpened::Failed(Failure::Gone) => {
            pause(text::gone(name), cause)
        }
        NotOpened::TwoAlike => pause(text::two_alike(name), cause),
        NotOpened::CannotBeRead | NotOpened::Failed(_) => pause(text::not_opened(name), cause),
        NotOpened::OtherShape => {
            let text = text::other_shape(name);
            job.reason = Some("Windows shows this device differently than the test expects");
            Halt::Over { text, cause }
        }
        NotOpened::AnotherDevice | NotOpened::AlreadyOpen => End::Failed(cause).into(),
    }
}

pub(crate) fn while_reading(job: &mut Job, trouble: Trouble) -> Halt {
    common(job, trouble).unwrap_or_else(|cause| {
        job.reason = Some("the answer was unexpected");
        Halt::Over {
            text: text::unknown(&job.name),
            cause,
        }
    })
}

pub(crate) fn while_coloring(job: &mut Job, trouble: Trouble) -> Halt {
    common(job, trouble).unwrap_or_else(Halt::NotTaken)
}

fn common(job: &Job, trouble: Trouble) -> Result<Halt, String> {
    match trouble {
        Trouble::Send(SendError::InUse(why)) => Ok(in_use(job, why)),
        Trouble::Send(SendError::Stopped) => Ok(End::Stopped.into()),
        Trouble::Send(SendError::Failed(Failure::Gone)) => {
            Ok(pause(text::gone(&job.name), "not connected".into()))
        }
        Trouble::Send(
            why @ (SendError::Refused(_)
            | SendError::OtherLength
            | SendError::WaitTooLong
            | SendError::TooLate),
        ) => Ok(End::Failed(notes::send_error(&why)).into()),
        Trouble::NoPart(part) => Ok(End::Failed(format!("no part {part}")).into()),
        Trouble::Send(why) => Err(notes::send_error(&why)),
        Trouble::Answer(why) => Err(text::wrong(why)),
    }
}
