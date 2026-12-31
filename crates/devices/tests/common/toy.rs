// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::VecDeque;
use std::sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError};
use std::time::Duration;

use devices::{Device, Halt, Life, Maker, Plugged, SILENCE, Values};
use hid::{Lease, Reports, Stop};
use model::{Collection, UsbId};
use sim::Pretend;
use wire::{Access, Control, Fail, Found, Kind, Number, Outcome, Press, Wanted};

pub const TOY: UsbId = UsbId {
    vendor: 0x0fd9,
    product: 0x006c,
};
pub const SAVE: Duration = Duration::from_secs(20);

#[derive(Clone, Default)]
pub struct Toy(Arc<Script>);

#[derive(Default)]
struct Script {
    state: Mutex<State>,
    changed: Condvar,
}

#[derive(Default)]
struct State {
    did: Vec<String>,
    hangs: Vec<&'static str>,
    halts: VecDeque<(&'static str, Option<Halt>)>,
    life: Option<Life>,
    silence: Option<Duration>,
}

struct Held {
    script: Arc<Script>,
    _lease: Lease,
}

impl Toy {
    pub fn plug() -> Pretend {
        Pretend::new(TOY, 0, Reports::default())
    }

    pub fn is_let_go(&self) -> bool {
        self.0.state().life = None;
        Arc::strong_count(&self.0) == 1
    }

    pub fn did(&self) -> Vec<String> {
        self.0.state().did.clone()
    }

    pub fn hangs_in(&self, what: &'static str) {
        self.0.state().hangs.push(what);
    }

    pub fn may_be_silent(&self, time: Duration) {
        self.0.state().silence = Some(time);
    }

    pub fn goes_on(&self) {
        self.0.state().hangs.clear();
        self.0.changed.notify_all();
    }

    pub fn panics_in(&self, what: &'static str) {
        self.0.state().halts.push_back((what, None));
    }

    pub fn halts_in(&self, what: &'static str, halt: Halt) {
        self.0.state().halts.push_back((what, Some(halt)));
    }

    pub fn press(&self, index: u16, down: bool) {
        let state = self.0.state();
        state.life.as_ref().unwrap().press(Press {
            control: Control::Key,
            index,
            down,
            at: Number::new(1).unwrap(),
        });
    }
}

impl Script {
    fn state(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn does(&self, what: &'static str, more: &str) -> Result<(), Halt> {
        let mut state = self.state();
        state.did.push(format!("{what}{more}"));
        while state.hangs.contains(&what) {
            let waited = self.changed.wait(state);
            state = waited.unwrap_or_else(PoisonError::into_inner);
        }
        let halts = state.halts.front().is_some_and(|(at, _)| *at == what);
        let halt = if halts { state.halts.pop_front() } else { None };
        drop(state);
        match halt {
            None => Ok(()),
            Some((_, Some(halt))) => Err(halt),
            Some((_, None)) => panic!("the toy broke in {what}"),
        }
    }
}

impl Maker for Toy {
    fn name(&self) -> &'static str {
        "toy"
    }

    fn usb(&self) -> Result<Vec<UsbId>, String> {
        Ok(vec![TOY])
    }

    fn find(&self, usb: UsbId) -> Result<Option<Arc<dyn Plugged>>, String> {
        let toy: Arc<dyn Plugged> = Arc::new(self.clone());
        Ok((usb == TOY).then_some(toy))
    }
}

impl Plugged for Toy {
    fn about(&self) -> Found {
        Found {
            key: "toy".into(),
            family: "toy".into(),
            maker: "Toys".into(),
            name: "Toy".into(),
            kind: Kind::Keypad,
            usb: "0fd9:006c".into(),
            access: Access::Write,
            software: None,
            parts: Vec::new(),
        }
    }

    fn takes(&self, _: &Wanted) -> Result<(), Fail> {
        Ok(())
    }

    fn save_takes(&self) -> Option<Duration> {
        Some(SAVE)
    }

    fn silence(&self) -> Duration {
        self.0.state().silence.unwrap_or(SILENCE)
    }

    fn collections(&self) -> &[Collection] {
        &[]
    }

    fn hold(&self, lease: Lease, life: Life) -> Box<dyn Device> {
        self.0.state().life = Some(life);
        Box::new(Held {
            script: self.0.clone(),
            _lease: lease,
        })
    }
}

impl Device for Held {
    fn open(&mut self, _: &Stop) -> Result<(), Halt> {
        self.script.does("open", "")
    }

    fn look(&mut self) -> Result<(), Halt> {
        self.script.does("look", "")
    }

    fn show(&mut self, wanted: &Wanted) -> Result<(), Halt> {
        self.script.does("show", &format!(" {}", wanted.rev.get()))
    }

    fn save(&mut self, wanted: &Wanted) -> Result<Outcome, Halt> {
        let done = self.script.does("save", &format!(" {}", wanted.rev.get()));
        done.map(|()| Outcome::Stored)
    }

    fn close(&mut self) {
        let _ = self.script.does("close", "");
    }

    fn values(&self) -> Values {
        Values::default()
    }
}

impl Drop for Held {
    fn drop(&mut self) {
        let _ = self.script.does("drop", "");
    }
}
