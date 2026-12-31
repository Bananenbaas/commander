// SPDX-License-Identifier: GPL-2.0-or-later

use family::{NoSession, Trouble};
use hid::{Failure, InUse, NotOpened, SendError};

use crate::brands::Tried;
use crate::job::Job;
use crate::screen::End;
use crate::{notes, text};

pub(crate) enum Halt {
    End(End),
    Pause { text: String, cause: String },
    NotSet,
    NotTaken(String),
    NotSent(String),
    Over { text: String, cause: String },
}

impl From<End> for Halt {
    fn from(end: End) -> Self {
        Self::End(end)
    }
}

pub(crate) fn too_late<F: Tried>(job: &mut Job<F>) -> Halt {
    job.reason = Some("the device didn't answer in time");
    Halt::Over {
        text: text::unknown(&job.name),
        cause: "no answer in time".into(),
    }
}

fn pause(text: String, cause: String) -> Halt {
    Halt::Pause { text, cause }
}

fn in_use<F: Tried>(job: &Job<F>, why: InUse) -> Halt {
    let cause = format!("{why:?}");
    match why {
        InUse::Programs(names) => pause(text::running(&names), cause),
        InUse::UnknownPrograms(_) => pause(text::UNCHECKED.into(), cause),
        InUse::WindowsLighting => pause(text::turn_off(&job.name), cause),
        InUse::MaybeWindowsLighting => Halt::NotSet,
        InUse::UnknownLighting(_) => pause(text::CANT_CHECK.into(), cause),
    }
}

pub(crate) fn not_opened<F: Tried>(job: &mut Job<F>, why: NoSession) -> Halt {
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
        NotOpened::AnotherDevice | NotOpened::AlreadyOpen | NotOpened::UnknownSoftware => {
            End::Failed(cause).into()
        }
    }
}

pub(crate) fn while_reading<F: Tried>(job: &mut Job<F>, trouble: Trouble<F::Wrong>) -> Halt {
    common(job, trouble).unwrap_or_else(|cause| unexpected(job, cause))
}

pub(crate) fn while_coloring<F: Tried>(job: &mut Job<F>, trouble: Trouble<F::Wrong>) -> Halt {
    let refused = match &trouble {
        Trouble::Send(why) => *why == SendError::Failed(Failure::Refused),
        Trouble::Answer(no) => F::is_refusal(*no),
        Trouble::NoPart(_) => false,
    };
    let answered = matches!(trouble, Trouble::Answer(_));
    common(job, trouble).unwrap_or_else(|cause| {
        if refused {
            Halt::NotTaken(cause)
        } else if answered {
            unexpected(job, cause)
        } else {
            Halt::NotSent(cause)
        }
    })
}

fn unexpected<F: Tried>(job: &mut Job<F>, cause: String) -> Halt {
    job.reason = Some("the answer was unexpected");
    Halt::Over {
        text: text::unknown(&job.name),
        cause,
    }
}

fn common<F: Tried>(job: &Job<F>, trouble: Trouble<F::Wrong>) -> Result<Halt, String> {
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
        Trouble::Answer(why) => Err(F::wrong(why)),
    }
}

#[cfg(test)]
mod tests {
    use family_razer::{Razer, Trouble, Wrong, descriptions};
    use hid::Refused;

    use super::*;

    fn job() -> Job<Razer> {
        let model = descriptions().unwrap().remove(1);
        let usb = model.usb[0];
        Job::new(model, usb)
    }

    fn kind(trouble: Trouble) -> &'static str {
        match while_coloring(&mut job(), trouble) {
            Halt::End(_) => "end",
            Halt::Pause { .. } => "pause",
            Halt::NotSet => "not set",
            Halt::NotTaken(_) => "refused",
            Halt::NotSent(_) => "not sent",
            Halt::Over { .. } => "over",
        }
    }

    #[test]
    fn only_a_refusal_lets_a_color_be_tried_again() {
        let send = |error| kind(Trouble::Send(error));
        let failed = |failure| send(SendError::Failed(failure));
        let answer = |wrong| kind(Trouble::Answer(wrong));
        assert_eq!(failed(Failure::Refused), "refused");
        for no in [Wrong::Failed, Wrong::NotSupported] {
            assert_eq!(answer(no), "refused");
        }
        for failure in [
            Failure::Busy,
            Failure::NotAllowed,
            Failure::NoAnswer,
            Failure::CutOff,
            Failure::NotSupported,
            Failure::Unreadable,
            Failure::Code(31),
        ] {
            assert_eq!(failed(failure), "not sent", "{failure:?}");
        }
        for error in [
            SendError::NoAnswer,
            SendError::CutShort,
            SendError::TooManyInputs,
        ] {
            assert_eq!(send(error), "not sent");
        }
        for wrong in [
            Wrong::Length,
            Wrong::Size,
            Wrong::Checksum,
            Wrong::AnotherQuestion,
            Wrong::TimedOut,
            Wrong::Status(0),
        ] {
            assert_eq!(answer(wrong), "over", "{wrong:?}");
        }
        assert_eq!(failed(Failure::Gone), "pause");
        let program_fault = SendError::Refused(Refused::BeyondTheModel);
        for error in [SendError::Stopped, SendError::OtherLength, program_fault] {
            assert_eq!(send(error), "end");
        }
    }
}
