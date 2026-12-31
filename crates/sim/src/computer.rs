// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError};
use std::thread;
use std::time::{Duration, Instant};

use hid::Devices;
use hid::border::{self, Failure, Handle, Held, Listed, NotAlone, Place, Setting, System};
use model::UsbId;

use crate::Pretend;

#[derive(Clone, Default)]
pub struct Computer {
    connected: Vec<Pretend>,
    held: Names,
    settings: Arc<Mutex<Settings>>,
    changed: Arc<Condvar>,
    looking: Arc<Mutex<()>>,
}

#[derive(Default)]
struct Settings {
    programs: Vec<String>,
    hidden_programs: bool,
    programs_take: Duration,
    looks: usize,
    wanted: Vec<Vec<UsbId>>,
    list_hangs: bool,
    list_hangs_at: Option<UsbId>,
    list_takes_at: Option<(UsbId, Duration)>,
    list_fails: bool,
    list_overflows_at: Option<UsbId>,
    lighting: Vec<(Option<UsbId>, Setting)>,
    hidden_lighting: bool,
}

type Names = Arc<Mutex<Vec<String>>>;

struct Name {
    name: String,
    held: Names,
}

impl Computer {
    pub fn with(connected: &[Pretend]) -> Devices {
        border::devices(Arc::new(Self::new(connected)))
    }

    pub fn new(connected: &[Pretend]) -> Self {
        Self {
            connected: connected.to_vec(),
            held: Names::default(),
            settings: Arc::default(),
            changed: Arc::default(),
            looking: Arc::default(),
        }
    }

    pub fn devices(&self) -> Devices {
        border::devices(Arc::new(self.clone()))
    }

    pub fn starts(&self, program: &str) {
        self.settings().programs.push(program.into());
    }

    pub fn ends(&self, program: &str) {
        self.settings().programs.retain(|name| name != program);
    }

    pub fn hides_its_programs(&self) {
        self.settings().hidden_programs = true;
    }

    pub fn programs_take(&self, time: Duration) {
        self.settings().programs_take = time;
    }

    pub fn looks(&self) -> usize {
        self.settings().looks
    }

    pub fn lists(&self) -> usize {
        self.settings().wanted.len()
    }

    pub fn wanted(&self) -> Vec<Vec<UsbId>> {
        self.settings().wanted.clone()
    }

    pub fn list_hangs(&self, hangs: bool) {
        self.settings().list_hangs = hangs;
        self.changed.notify_all();
    }

    pub fn list_hangs_at(&self, usb: Option<UsbId>) {
        self.settings().list_hangs_at = usb;
        self.changed.notify_all();
    }

    pub fn list_takes_at(&self, usb: UsbId, time: Duration) {
        self.settings().list_takes_at = Some((usb, time));
    }

    pub fn list_fails(&self, fails: bool) {
        self.settings().list_fails = fails;
    }

    pub fn list_overflows_at(&self, usb: UsbId) {
        self.settings().list_overflows_at = Some(usb);
    }

    pub fn running(&self) -> Result<Vec<String>, Failure> {
        self.programs()
    }

    pub fn sets_lighting(&self, of: Option<UsbId>, setting: Setting) {
        let all = &mut self.settings().lighting;
        all.retain(|(known, _)| *known != of);
        all.push((of, setting));
    }

    pub fn hides_its_lighting(&self) {
        self.settings().hidden_lighting = true;
    }

    fn settings(&self) -> MutexGuard<'_, Settings> {
        self.settings.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn at(&self, place: &Place) -> Option<&Pretend> {
        let number: Option<usize> = place.text().split(' ').next()?.parse().ok();
        number.and_then(|number| self.connected.get(number))
    }

    pub fn start_a_program(&self, name: &str) -> Result<Devices, NotAlone> {
        border::devices_of_one_program(Arc::new(self.clone()), name)
    }
}

#[allow(unconditional_recursion)]
pub fn overflows(n: u8) -> u8 {
    let room = std::hint::black_box([n; 500]);
    overflows(n ^ 1) ^ room.first().copied().unwrap_or_default()
}

impl Held for Name {}

impl Drop for Name {
    fn drop(&mut self) {
        let mut held = self.held.lock().unwrap_or_else(PoisonError::into_inner);
        held.retain(|name| *name != self.name);
    }
}

impl System for Computer {
    fn list(&self, wanted: &[UsbId]) -> Result<Vec<Listed>, Failure> {
        let mut settings = self.settings();
        settings.wanted.push(wanted.to_vec());
        let hangs = |one: UsbId| wanted.contains(&one);
        while settings.list_hangs || settings.list_hangs_at.is_some_and(hangs) {
            let waited = self.changed.wait(settings);
            settings = waited.unwrap_or_else(PoisonError::into_inner);
        }
        if let Some(usb) = settings.list_overflows_at.filter(|usb| hangs(*usb)) {
            hid::works_on(Some(usb), || overflows(0));
        }
        if settings.list_fails {
            return Err(Failure::NotAllowed);
        }
        let slow = settings.list_takes_at.filter(|(usb, _)| hangs(*usb));
        let all = (0..).zip(&self.connected);
        let listed = all
            .filter(|(_, one)| wanted.contains(&one.usb()))
            .flat_map(|(number, one): (usize, _)| one.listed(&number.to_string()))
            .collect();
        drop(settings);
        if let Some((_, time)) = slow {
            let waited = self
                .changed
                .wait_timeout_while(self.settings(), time, |_| true);
            drop(waited.unwrap_or_else(PoisonError::into_inner));
        }
        Ok(listed)
    }

    fn open(&self, place: &Place) -> Result<Box<dyn Handle>, Failure> {
        self.at(place).ok_or(Failure::Gone)?.open()
    }

    fn programs(&self) -> Result<Vec<String>, Failure> {
        let one_at_a_time = self.looking.lock();
        let _one_at_a_time = one_at_a_time.unwrap_or_else(PoisonError::into_inner);
        let mut settings = self.settings();
        settings.looks += 1;
        let hidden = settings.hidden_programs;
        let (programs, time) = (settings.programs.clone(), settings.programs_take);
        drop(settings);
        let start = Instant::now();
        while start.elapsed() < time {
            thread::yield_now();
        }
        if hidden {
            return Err(Failure::NotAllowed);
        }
        Ok(programs)
    }

    fn lighting(&self, of: Option<&Place>) -> Result<Setting, Failure> {
        let usb = of.and_then(|place| self.at(place)).map(Pretend::usb);
        let settings = self.settings();
        if settings.hidden_lighting {
            return Err(Failure::NotAllowed);
        }
        let found = settings.lighting.iter().find(|(known, _)| *known == usb);
        Ok(found.map_or(Setting::NotSet, |(_, setting)| *setting))
    }

    fn hold(&self, name: &str) -> Result<Box<dyn Held>, NotAlone> {
        let mut held = self.held.lock().unwrap_or_else(PoisonError::into_inner);
        if held.iter().any(|other| other == name) {
            return Err(NotAlone::OtherCopy);
        }
        held.push(name.to_string());
        Ok(Box::new(Name {
            name: name.to_string(),
            held: self.held.clone(),
        }))
    }
}
