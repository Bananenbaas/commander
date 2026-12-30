// SPDX-License-Identifier: GPL-2.0-or-later

use std::io::Write;
use std::sync::Arc;
use std::sync::mpsc::{Receiver, RecvTimeoutError, Sender, channel};
use std::thread;
use std::time::{Duration, Instant};

use family_razer::{Exchange, May, News, NoSession, Session, Trouble, descriptions};
use hid::{
    Devices, Failure, InUse, Lease, NotAlone, NotOpened, Program, ReadOnly, ReadWrite, SendError,
    Stop,
};

use crate::clock::Moment;
use crate::job::Job;
use crate::plan::{self, SHADES, Way};
use crate::report::Report;
use crate::screen::{End, Talk};
use crate::{Parts, Pc, notes, text};

const TICK: Duration = Duration::from_millis(5);
const MOST_REFUSED: usize = 2;
const VERSION: &str = match option_env!("COMMANDER_VERSION") {
    Some(version) => version,
    None => "dev",
};

const USES_THE_LIGHTS: &[Program] = &[
    program(
        "Commander",
        &["commander"],
        &["commander-windows", "commander-devices", "commander("],
    ),
    program(
        "Commander device test (commander-devicetest)",
        &[],
        &["commander-devicetest"],
    ),
    program("SignalRGB", &[], &["signalrgb"]),
    program("OpenRGB", &[], &["openrgb"]),
    program("iCUE", &["icue"], &[]),
    program("Artemis", &[], &["artemis.ui"]),
    program("Armoury Crate", &["armourycrate"], &[]),
    program("ASUS Aura", &["lightingservice"], &[]),
    program("Mystic Light", &["mysticlight", "ledkeeper2"], &[]),
];

const SERVICES: &[Program] = &[
    program(
        "Razer Synapse Service",
        &["razersynapseservice", "razersynapseserviceprocess"],
        &[],
    ),
    program("Razer Central Service", &["razercentralservice"], &[]),
];

const fn program(
    name: &'static str,
    exact: &'static [&'static str],
    starts: &'static [&'static str],
) -> Program {
    Program {
        name,
        exact,
        starts,
    }
}

enum Halt {
    End(End),
    Pause { text: String, cause: String },
    NotSet,
    NotTaken(String),
    Over { text: String, cause: String },
}

struct Run<'a> {
    talk: Talk<'a>,
    pc: Box<dyn Pc>,
    stop: Stop,
    patience: Duration,
    tell: Sender<News>,
    told: Receiver<News>,
}

impl From<End> for Halt {
    fn from(end: End) -> Self {
        Self::End(end)
    }
}

pub(crate) fn run(parts: Parts, out: &mut dyn Write) -> u8 {
    let Parts {
        pc,
        mut input,
        stop,
        patience,
    } = parts;
    let mut say = |text: &str| {
        let _written = writeln!(out, "{text}");
    };
    say(text::TITLE);
    if pc.programs() == Err(Failure::NotSupported) {
        say(text::WINDOWS_ONLY);
        return 1;
    }
    let now = Moment::now();
    let name = format!("commander-tester-{}.txt", now.for_a_file());
    let Ok(paper) = pc.new_report(&name) else {
        say(text::NO_REPORT);
        say(text::CLOSE);
        let _line = input.next();
        return 1;
    };
    say(text::INTRO);
    let report = Report::on(paper);
    let (tell, told) = channel();
    let mut run = Run {
        talk: Talk::new(out, input, pc.personal_names(), &stop, report),
        pc,
        stop,
        patience,
        tell,
        told,
    };
    run.talk.note(&format!("{} {VERSION}", text::TITLE));
    run.talk.note(&format!("Date {}", now.for_a_reader()));
    run.talk.note(text::BYTES);
    run.talk.note(text::ENDS_WITH);
    let mut job = None;
    let end = run.all(&mut job);
    run.finish(&name, job, end)
}

impl Run<'_> {
    fn all(&mut self, job: &mut Option<Job>) -> Result<(), End> {
        self.talk.still_good()?;
        let devices = self.alone()?;
        let job = job.insert(self.choose(&devices)?);
        self.describe(&devices, job);
        self.talk.say("");
        self.talk.both(text::PLAN);
        for line in plan::outline(&job.model) {
            self.talk.both(&line);
        }
        if job.colors {
            let (_, count) = job.step(0);
            self.talk.say(&text::steps(count, plan::minutes(count)));
        } else {
            self.talk.both(&text::only_reads(&job.name));
        }
        if matches!(job.way, Way::TryOut(_)) {
            self.talk.both(&text::never_tried(&job.name));
        }
        self.talk.enter(text::START)?;
        let lease = devices.lease(job.usb);
        let lease = lease.map_err(|_| End::Failed("the device is taken".into()))?;
        self.device(job, &devices, &lease)
    }

    fn alone(&mut self) -> Result<Devices, End> {
        loop {
            let held = match self.free() {
                Ok(()) => match self.pc.devices() {
                    Ok(devices) => return Ok(devices),
                    Err(NotAlone::OtherCopy) => text::OTHER_COPY.into(),
                    Err(NotAlone::Failed(_)) => text::COPY_UNCHECKED.into(),
                },
                Err(text) => text,
            };
            self.talk.say("");
            self.talk.note(&held);
            self.talk.enter(&held)?;
        }
    }

    fn free(&self) -> Result<(), String> {
        let running = self.pc.programs().map_err(|_| text::UNCHECKED)?;
        let found = Program::running(&running, USES_THE_LIGHTS);
        if found.is_empty() {
            Ok(())
        } else {
            Err(text::running(&found))
        }
    }

    fn choose(&mut self, devices: &Devices) -> Result<Job, End> {
        let models = descriptions().map_err(|wrong| End::Failed(wrong.to_string()))?;
        let Ok(listed) = devices.list() else {
            self.talk.both(text::NO_LIST);
            return Err(End::NothingToTest);
        };
        let names: Vec<String> = models.iter().map(plan::name).collect();
        let is_there = |usb: &_| listed.iter().any(|one| one.usb == *usb);
        let mut jobs: Vec<Job> = models
            .into_iter()
            .filter_map(|model| {
                let usb = model.usb.iter().copied().find(is_there)?;
                Some(Job::new(model, usb))
            })
            .collect();
        if jobs.is_empty() {
            self.talk.both(&text::none_known(&names));
            return Err(End::NothingToTest);
        }
        self.talk.say("");
        self.talk.say(text::DEVICES);
        for (number, job) in (1..).zip(&jobs) {
            self.talk.say(&text::row(number, &job.label, job.kind()));
        }
        self.talk.say("");
        let number = self.talk.number(text::WHICH, jobs.len())?;
        let job = jobs.swap_remove(number - 1);
        self.talk
            .note(&format!("Chosen: {}, {}", job.label, job.kind()));
        Ok(job)
    }

    fn describe(&mut self, devices: &Devices, job: &Job) {
        self.talk.note("");
        self.talk.note(&format!("Device {}", job.label));
        self.talk.note(text::LISTS);
        match devices.list() {
            Ok(listed) => {
                let ours = listed.iter().filter(|one| one.usb == job.usb);
                for line in ours.flat_map(notes::collection) {
                    self.talk.note(&line);
                }
            }
            Err(failure) => self.talk.note(&format!(
                "The connected devices couldn't be listed: {}",
                notes::failure(failure)
            )),
        }
        self.lighting(devices, job);
        let running = self.pc.programs().unwrap_or_default();
        let services = Program::running(&running, SERVICES);
        if !services.is_empty() {
            self.talk
                .note(&format!("Also running: {}", services.join(", ")));
        }
    }

    fn lighting(&mut self, devices: &Devices, job: &Job) {
        match devices.lighting(job.usb) {
            Ok(lamps) if lamps.is_empty() => self.talk.note(text::NOT_OFFERED),
            Ok(lamps) => {
                for one in lamps {
                    self.talk.note(&text::windows_lighting(one.all, one.this));
                }
            }
            Err(failure) => self.talk.note(&format!(
                "Dynamic Lighting in Windows: couldn't be checked ({})",
                notes::failure(failure)
            )),
        }
    }

    fn device(&mut self, job: &mut Job, devices: &Devices, lease: &Lease) -> Result<(), End> {
        loop {
            let halt = match self.pass(job, lease) {
                Ok(()) => {
                    self.talk.both(&text::done_with(&job.name));
                    return Ok(());
                }
                Err(halt) => halt,
            };
            self.talk.still_good()?;
            match halt {
                Halt::End(end) => return Err(end),
                Halt::Pause { text, cause } => self.pause(&text, &cause)?,
                Halt::NotSet => {
                    let text = text::maybe_on(&job.name);
                    self.pause(&text, "Dynamic Lighting isn't set")?;
                    self.talk.note(text::LOOKED);
                    self.lighting(devices, job);
                    lease.take_not_set_as_off();
                }
                Halt::Over { text, cause } => {
                    self.talk.both(&text);
                    self.talk.note(&format!("Cause: {cause}"));
                    return Ok(());
                }
                Halt::NotTaken(cause) => {
                    self.talk.note(&format!("Cause: {cause}"));
                    if !job.connected_again {
                        job.connected_again = true;
                        self.talk.both(&text::again(&job.name));
                        continue;
                    }
                    job.refused += 1;
                    let refused = job.refused;
                    job.result(text::WAS_NOT_TAKEN);
                    if refused >= MOST_REFUSED {
                        job.reason = Some("the device refused two commands in a row");
                        self.talk.both(&text::given_up(&job.name));
                        return Ok(());
                    }
                    self.talk.both(&text::not_taken(&job.name));
                }
            }
        }
    }

    fn pause(&mut self, text: &str, cause: &str) -> Result<(), End> {
        self.note_at_a_time(&format!("Paused: {cause}"));
        self.talk.say("");
        self.talk.enter(text)
    }

    fn pass(&mut self, job: &mut Job, lease: &Lease) -> Result<(), Halt> {
        self.hold_for_programs()?;
        let (tell, stop) = (self.tell.clone(), self.stop.clone());
        let tell = Arc::new(move |news| {
            let _heard = tell.send(news);
        });
        let opened = self.on_device(job, || Session::open(lease, &stop, tell))?;
        let mut session = opened.map_err(|why| not_opened(job, why))?;
        if job.read {
            let firmware = self.on_device(job, || session.firmware())?;
            firmware.map_err(|trouble| while_reading(job, trouble))?;
        } else {
            self.talk.say("");
            self.talk.both(&text::reading(&job.name));
            let read = self.on_device(job, || session.information())?;
            read.map_err(|trouble| while_reading(job, trouble))?;
            job.read = true;
            self.talk.both(&text::read_itself(&job.name));
        }
        let Some(mut session) = self.writing(job, session)? else {
            return Ok(());
        };
        while let Some((zone, part)) = job.part() {
            let result = self.part(job, &mut session, &zone, &part)?;
            job.result(&result);
        }
        Ok(())
    }

    fn hold_for_programs(&mut self) -> Result<(), Halt> {
        self.free().map_err(|text| Halt::Pause {
            cause: text.clone(),
            text,
        })
    }

    fn writing(
        &mut self,
        job: &mut Job,
        mut session: Session<ReadOnly>,
    ) -> Result<Option<Session<ReadWrite>>, Halt> {
        match job.way {
            Way::OnlyReads => Ok(None),
            Way::TryOut(group) => {
                let tried = session.try_out(group);
                let failed = |why| End::Failed(format!("{why:?}")).into();
                tried.map(Some).map_err(failed)
            }
            Way::AsReported => {
                let firmware = session
                    .firmware()
                    .map_err(|trouble| while_reading(job, trouble))?;
                match session.unlock() {
                    May::Write(session) => Ok(Some(session)),
                    May::Read(_) => {
                        let known = job.model.firmware.join(", ");
                        let text = text::other_firmware(&job.name, &known, &firmware);
                        self.talk.both(&text);
                        job.colors = false;
                        Ok(None)
                    }
                }
            }
        }
    }

    fn part(
        &mut self,
        job: &mut Job,
        session: &mut Session<ReadWrite>,
        zone: &str,
        part: &str,
    ) -> Result<String, Halt> {
        loop {
            let mut lit_since = None;
            for (at, shade) in SHADES.iter().enumerate() {
                let (number, count) = job.step(at);
                let step = text::step(number, count, part, shade.name);
                self.talk.say("");
                self.talk.enter_or("", &text::go_on(&step), lit_since)?;
                self.talk.note("");
                self.talk.note(&format!("{} {step}", Moment::now().clock()));
                self.hold_for_programs()?;
                self.talk.still_good()?;
                let shown = self.on_device(job, || session.show(&[(zone, shade.look)]))?;
                shown.map_err(|trouble| while_coloring(job, trouble))?;
                job.lights_up();
                let since = Instant::now();
                lit_since = Some(since);
                if at == 0
                    && self
                        .talk
                        .enter_or("n", &text::first(shade.name), lit_since)?
                {
                    self.note_at_a_time(&format!("Answer: {}", text::NONE_TYPED));
                    self.talk.say(text::DARK_PART);
                    return Ok(text::NONE_TYPED.into());
                }
            }
            self.talk.enter_or("", text::LAST_LOOK, lit_since)?;
            if let Some(answer) = self.ask(part)? {
                return Ok(answer);
            }
            self.talk
                .note(&format!("The tester asked to see {part} again."));
        }
    }

    fn ask(&mut self, part: &str) -> Result<Option<String>, End> {
        let right = format!("{}{}", text::RIGHT, plan::shades());
        let answers = [
            (right.as_str(), None),
            (text::OTHER, Some(text::WHICH_COLORS)),
            (text::SOME, Some(text::WHICH_LIGHTS)),
            (text::NOTHING, None),
            (text::ELSE, Some(text::DESCRIBE)),
        ];
        let question = text::question(part);
        self.talk.say("");
        self.talk.say(&question);
        self.note_at_a_time(&format!("Question: {question}"));
        for (number, (answer, _)) in (1..).zip(answers) {
            self.talk.say(&text::answer_row(number, answer));
        }
        let mut photo = false;
        loop {
            let typed = self.talk.answer(text::HOW_TO_ANSWER)?.replace(' ', "");
            let rest = typed.replace('p', "");
            photo |= rest != typed;
            if rest == "r" {
                return Ok(None);
            }
            let number: Option<usize> = rest.parse().ok();
            let chosen = number.and_then(|number| answers.get(number.checked_sub(1)?));
            let Some((answer, more)) = chosen else {
                continue;
            };
            let mut result = answer.to_string();
            if let Some(more) = more {
                result += &format!(": {}", self.talk.words(more)?);
            }
            if photo {
                result += text::PHOTO;
            }
            self.note_at_a_time(&format!("Answer: {result}"));
            return Ok(Some(result));
        }
    }

    fn on_device<T: Send>(
        &mut self,
        job: &mut Job,
        work: impl FnOnce() -> T + Send,
    ) -> Result<T, End> {
        let done = thread::scope(|scope| {
            let worker = scope.spawn(work);
            let (start, mut hangs) = (Instant::now(), false);
            while !worker.is_finished() {
                match self.told.recv_timeout(TICK) {
                    Ok(told) => self.heard(job, &told),
                    Err(RecvTimeoutError::Timeout | RecvTimeoutError::Disconnected) => {}
                }
                if !hangs && start.elapsed() >= self.patience {
                    hangs = true;
                    let seconds = self.patience.as_secs();
                    self.talk.both(&text::hangs(&job.name, seconds));
                    if let Some(why) = self.stop.cant_wait() {
                        self.talk.note(&format!("Cause: {}", notes::failure(why)));
                    }
                }
            }
            worker.join()
        });
        while let Ok(told) = self.told.try_recv() {
            self.heard(job, &told);
        }
        self.talk.still_good()?;
        done.map_err(|_| End::Failed("a fault in the program".into()))
    }

    fn note_at_a_time(&mut self, text: &str) {
        let clock = Moment::now().clock();
        self.talk.note(&format!("{clock} {text}"));
    }

    fn heard(&mut self, job: &mut Job, news: &News) {
        match news {
            News::MayChange => job.changed = true,
            News::Exchange(told) => self.exchange(job, told),
        }
    }

    fn exchange(&mut self, job: &Job, told: &Exchange) {
        for line in notes::exchange(job.model.variant.questions, told) {
            self.talk.note(&line);
        }
    }

    fn finish(mut self, name: &str, job: Option<Job>, end: Result<(), End>) -> u8 {
        self.talk.say("");
        self.talk.note("");
        match &job {
            Some(job) if job.changed => self.talk.both(&text::way_back(job.model.shape)),
            Some(_) | None => self.talk.both(text::NOTHING_CHANGED),
        }
        match &end {
            Ok(()) => self.talk.both(text::DONE),
            Err(End::Stopped) => self.talk.both(text::STOPPED),
            Err(End::NotSaved) => self.talk.say(text::CANT_SAVE),
            Err(End::NothingToTest) => {}
            Err(End::Failed(cause)) => {
                self.talk.both(text::FAILED);
                self.talk.note(&format!("Cause: {cause}"));
            }
        }
        if let Some(job) = &job {
            self.talk.note("");
            self.talk.note("Results by step");
            for line in job.details() {
                self.talk.note(&line);
            }
            self.talk.report().put_first(&job.summary());
        }
        self.talk.note("");
        self.talk.note(text::END);
        self.talk.say("");
        let failed = self.talk.report().failed();
        match failed {
            Some(why) => self.talk.say(&text::cut_report(name, &why.to_string())),
            None => self.talk.say(&text::saved(name)),
        }
        if job.is_some() {
            self.talk.say(text::SEND);
            self.talk.say(text::ISSUES);
            self.talk.say(text::DRAG);
        }
        self.talk.wait_to_close();
        u8::from(end.is_err() || failed.is_some())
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

fn not_opened(job: &mut Job, why: NoSession) -> Halt {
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

fn while_reading(job: &mut Job, trouble: Trouble) -> Halt {
    common(job, trouble).unwrap_or_else(|cause| {
        job.reason = Some("the answer was unexpected");
        Halt::Over {
            text: text::unknown(&job.name),
            cause,
        }
    })
}

fn while_coloring(job: &mut Job, trouble: Trouble) -> Halt {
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
