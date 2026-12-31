// SPDX-License-Identifier: GPL-2.0-or-later

use std::sync::{Arc, Mutex, MutexGuard, PoisonError};
use std::time::Duration;

use family::{Brand, Color, Group, Look, May, Models, NoSession, Session, Trouble};
use hid::{Failure, InUse, Lease, NotOpened, SendError, Stop, of_the_maker};
use model::{Collection, Description, Shape, UsbId, WrongFile};
use wire::{
    Access, Code, Effect, EffectName, Fail, Found, Kind, Outcome, Part, PartNow, PartWanted,
    Reason, Scope, Software, Wanted, Zone, ZoneWanted,
};

use crate::maker::{Device, Halt, Life, Maker, Plugged, SILENCE, Until, Values, What};

const FULL: u8 = 100;

pub struct FamilyMaker<F: Brand> {
    models: Result<Models<F>, WrongFile>,
}

struct OnePlugged<F: Brand> {
    models: Models<F>,
    usb: UsbId,
    model: Description<F>,
    known: Arc<Mutex<Known>>,
}

#[derive(Default)]
struct Known {
    firmware: Option<String>,
    connected: Option<Vec<String>>,
    no_changes: Option<Reason>,
    no: Option<Halt>,
}

struct OneDevice<F: Brand> {
    models: Models<F>,
    lease: Lease,
    lights: bool,
    zones: Vec<String>,
    leaves_unnamed: bool,
    known: Arc<Mutex<Known>>,
    session: Option<May<F>>,
}

impl<F: Brand> FamilyMaker<F> {
    pub fn with(models: Result<Models<F>, WrongFile>) -> Self {
        Self { models }
    }
}

impl<F: Brand> Maker for FamilyMaker<F> {
    fn name(&self) -> &'static str {
        F::NAME
    }

    fn usb(&self) -> Result<Vec<UsbId>, String> {
        let models = self.models.as_ref();
        models.map(Models::usb).map_err(ToString::to_string)
    }

    fn find(&self, usb: UsbId) -> Result<Option<Arc<dyn Plugged>>, String> {
        let models = self.models.clone().map_err(|wrong| wrong.to_string())?;
        let mut all = models.descriptions().into_iter();
        let model = all.find(|model| model.usb.contains(&usb));
        Ok(model.map(|model| {
            let one: Arc<dyn Plugged> = Arc::new(OnePlugged {
                models,
                usb,
                model,
                known: Arc::default(),
            });
            one
        }))
    }
}

impl<F: Brand> OnePlugged<F> {
    fn lights(&self) -> bool {
        self.model.groups.contains(&Group::ColorFrame)
    }

    fn lighting(&self) -> Part {
        let zone = |id: &str, label: &str, untried| Zone {
            id: id.into(),
            label: label.into(),
            untried,
        };
        let tried = self.model.zones.iter();
        let mut zones: Vec<Zone> = tried.map(|one| zone(&one.id, &one.label, false)).collect();
        if !self.model.untried.is_empty() {
            let untried = self.model.untried.iter();
            zones.extend(untried.map(|one| zone(&one.id, &one.label, true)));
            zones.sort_by_key(|zone| F::ZONES.iter().position(|id| *id == zone.id));
        }
        let effect = |id, colors, brightness| Effect {
            id,
            colors,
            brightness,
        };
        Part::Lighting {
            v: 1,
            scope: Scope::Profile,
            zones,
            effects: vec![
                effect(EffectName::Color, 1, true),
                effect(EffectName::Off, 0, false),
            ],
        }
    }
}

impl<F: Brand> Plugged for OnePlugged<F> {
    fn about(&self) -> Found {
        let lights = self.lights();
        let software = of_the_maker(&self.model.software).map(|program| Software {
            name: program.name.into(),
            stays: program.stays,
        });
        Found {
            key: self.model.id.clone(),
            family: F::NAME.into(),
            maker: self.model.maker.clone(),
            name: self.model.name.clone(),
            kind: match self.model.shape {
                Shape::Keyboard => Kind::Keyboard,
                Shape::Mouse => Kind::Mouse,
                Shape::LightingController => Kind::LightingController,
            },
            usb: format!("{:04x}:{:04x}", self.usb.vendor, self.usb.product),
            access: if lights { Access::Write } else { Access::Read },
            software,
            parts: lights.then(|| self.lighting()).into_iter().collect(),
        }
    }

    fn takes(&self, wanted: &Wanted) -> Result<(), Fail> {
        if !self.lights() {
            let why = "Commander only reads this device";
            return Err(Fail::new(Code::NotAllowed, why));
        }
        let wrong = |why: String| Err(Fail::new(Code::BadArgs, &why));
        let looks = match looks(wanted) {
            Ok(looks) => looks,
            Err(why) => return wrong(why),
        };
        for (at, (id, _)) in looks.iter().enumerate() {
            if !self.model.zones.iter().any(|zone| zone.id == *id) {
                return wrong(format!("no zone {id}"));
            }
            if looks.iter().skip(at + 1).any(|(other, _)| other == id) {
                return wrong(format!("zone {id} is there twice"));
            }
        }
        Ok(())
    }

    fn save_takes(&self) -> Option<Duration> {
        None
    }

    fn silence(&self) -> Duration {
        F::PACE.pause + F::PACE.within + SILENCE
    }

    fn collections(&self) -> &[Collection] {
        &self.model.collections
    }

    fn hold(&self, lease: Lease, life: Life) -> Box<dyn Device> {
        Box::new(OneDevice {
            models: self.models.clone(),
            lease: lease.tells_of_each_end(Arc::new(move || life.beats())),
            lights: self.lights(),
            zones: self
                .model
                .zones
                .iter()
                .map(|zone| zone.id.clone())
                .collect(),
            leaves_unnamed: self.model.shape == Shape::LightingController,
            known: self.known.clone(),
            session: None,
        })
    }
}

fn looks(wanted: &Wanted) -> Result<Vec<(&str, Look)>, String> {
    let [PartWanted::Lighting { zones }] = wanted.parts.as_slice() else {
        return Err("expected lighting, once, and nothing else".into());
    };
    let looks = zones.iter().map(|zone| Ok((zone.id.as_str(), look(zone)?)));
    looks.collect()
}

fn look(zone: &ZoneWanted) -> Result<Look, String> {
    match (zone.effect, zone.colors.as_slice(), zone.brightness) {
        (EffectName::Color, [color], brightness) => Ok(Look::One {
            color: Color {
                red: color.red,
                green: color.green,
                blue: color.blue,
            },
            brightness: brightness.map_or(FULL, wire::Percent::get),
        }),
        (EffectName::Off, [], None) => Ok(Look::Off),
        (effect @ (EffectName::Color | EffectName::Off), ..) => Err(format!(
            "zone {} has the wrong colors or brightness for {effect}",
            zone.id
        )),
    }
}

impl<F: Brand> OneDevice<F> {
    fn known(&self) -> MutexGuard<'_, Known> {
        self.known.lock().unwrap_or_else(PoisonError::into_inner)
    }

    fn opens(&self, stop: &Stop) -> Result<May<F>, Halt> {
        if let Some(no) = self.known().no.clone() {
            return Err(no);
        }
        if let Some(who) = self.lease.still_in_use() {
            return Err(held(who));
        }
        let opened = Session::open(&self.models, &self.lease, stop, Arc::new(|_| {}));
        let mut session = opened.map_err(not_opened)?;
        if !self.lights && self.known().firmware.is_some() {
            return Ok(May::Read(session));
        }
        let firmware = session.begin().map_err(while_reading::<F>)?;
        let connected = session.connected();
        let may = session.unlock();
        let only_read = self.lights && matches!(may, May::Read(_));
        let mut known = self.known();
        known.firmware = Some(firmware);
        known.connected = connected;
        known.no_changes = only_read.then_some(Reason::Firmware {});
        drop(known);
        Ok(may)
    }
}

impl<F: Brand> Device for OneDevice<F> {
    fn open(&mut self, stop: &Stop) -> Result<(), Halt> {
        self.close();
        let opened = self.opens(stop);
        if let Err(halt) = &opened
            && matches!(halt.what, What::Refused(_, Until::PluggedInAgain))
        {
            self.known().no = Some(halt.clone());
        }
        self.session = Some(opened?);
        Ok(())
    }

    fn look(&mut self) -> Result<(), Halt> {
        let looked = match &mut self.session {
            Some(May::Read(session)) => session.look(),
            Some(May::Write(session)) => session.look(),
            None => return Err(not_open()),
        };
        looked.map_err(while_reading::<F>)
    }

    fn show(&mut self, wanted: &Wanted) -> Result<(), Halt> {
        let Some(May::Write(session)) = &mut self.session else {
            return Err(not_open());
        };
        let looks = looks(wanted).map_err(|why| Halt {
            what: What::Refused(Vec::new(), Until::OtherSettings),
            why,
        })?;
        let unnamed = (!self.leaves_unnamed).then_some(Look::Off);
        let look = |zone: &str| {
            let named = looks.iter().find(|(id, _)| *id == zone);
            named.map(|(_, look)| *look).or(unnamed)
        };
        let every = self.zones.iter();
        let every = every.filter_map(|zone| Some((zone.as_str(), look(zone)?)));
        let every: Vec<(&str, Look)> = every.collect();
        session.show(&every).map_err(while_coloring::<F>)
    }

    fn save(&mut self, _: &Wanted) -> Result<Outcome, Halt> {
        Err(not_open())
    }

    fn close(&mut self) {
        self.session = None;
    }

    fn values(&self) -> Values {
        let known = self.known();
        let connected = known.connected.clone().filter(|_| self.lights);
        let lighting = connected.map(|zones| PartNow::Lighting { zones });
        Values {
            firmware: known.firmware.clone(),
            parts: lighting.into_iter().collect(),
            no_changes: known.no_changes.clone(),
        }
    }
}

fn halt(what: What, why: &str) -> Halt {
    Halt {
        what,
        why: why.into(),
    }
}

fn not_open() -> Halt {
    halt(What::Silent, "the device isn't open for this")
}

fn held(who: InUse) -> Halt {
    let why = format!("{who:?}");
    let reasons = match who {
        InUse::Programs(names) => names
            .into_iter()
            .map(|name| Reason::MakerSoftware { name: name.into() })
            .collect(),
        InUse::UnknownPrograms(_) => Vec::new(),
        InUse::WindowsLighting | InUse::MaybeWindowsLighting | InUse::UnknownLighting(_) => {
            vec![Reason::WindowsLighting {}]
        }
    };
    halt(What::Held(reasons), &why)
}

fn not_opened(why: NoSession) -> Halt {
    let text = format!("{why:?}");
    let refused = |reason, until| halt(What::Refused(vec![reason], until), &text);
    match why {
        NoSession::Model(_) => refused(Reason::Shape {}, Until::PluggedInAgain),
        NoSession::Device(why) => match why {
            NotOpened::InUse(who) => held(who),
            NotOpened::Failed(Failure::Busy) => halt(What::Held(Vec::new()), &text),
            NotOpened::TwoAlike => refused(Reason::TwoAlike {}, Until::LookedAgain),
            NotOpened::OtherShape | NotOpened::AnotherDevice | NotOpened::UnknownSoftware => {
                refused(Reason::Shape {}, Until::LookedAgain)
            }
            NotOpened::NotConnected
            | NotOpened::CannotBeRead
            | NotOpened::AlreadyOpen
            | NotOpened::Failed(_) => halt(What::Silent, &text),
        },
    }
}

fn while_reading<F: Brand>(trouble: Trouble<F::Wrong>) -> Halt {
    with_the_device::<F>(&trouble).unwrap_or_else(|| {
        let until = Until::PluggedInAgain;
        let what = What::Refused(vec![Reason::NotIdentified {}], until);
        halt(what, &format!("{trouble:?}"))
    })
}

fn while_coloring<F: Brand>(trouble: Trouble<F::Wrong>) -> Halt {
    with_the_device::<F>(&trouble).unwrap_or_else(|| {
        let what = What::Refused(Vec::new(), Until::OtherSettings);
        halt(what, &format!("{trouble:?}"))
    })
}

fn with_the_device<F: Brand>(trouble: &Trouble<F::Wrong>) -> Option<Halt> {
    let what = match trouble {
        Trouble::Send(SendError::InUse(who)) => return Some(held(who.clone())),
        Trouble::Send(SendError::Failed(Failure::Gone)) => What::Lost,
        Trouble::Send(SendError::Stopped | SendError::TooLate) => What::Stopped,
        Trouble::Send(
            SendError::NoAnswer
            | SendError::CutShort
            | SendError::TooManyInputs
            | SendError::Failed(_),
        ) => What::Silent,
        Trouble::Answer(no) if F::is_busy(*no) || F::is_no_answer_yet(*no) => What::Silent,
        Trouble::Send(SendError::Refused(_) | SendError::OtherLength | SendError::WaitTooLong)
        | Trouble::Answer(_)
        | Trouble::NoPart(_) => return None,
    };
    Some(halt(what, &format!("{trouble:?}")))
}
