// SPDX-License-Identifier: GPL-2.0-or-later

use std::cell::RefCell;
use std::marker::PhantomData;

use model::{Cell, Collection, Family, Model, NotTried, Rights, UsbId};

use crate::makers::{self, Effect, Rule};
use crate::{Packet, Spot};

pub trait Gate {
    type Family: Family;
    type Firmware: AsRef<str> + ?Sized;

    fn look(&self, packet: &Packet) -> Option<Need<<Self::Family as Family>::Group>>;
}

pub trait Guarded: Family {
    type Gate: Gate<Family = Self>;
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Need<G> {
    pub group: G,
    pub cells: Vec<Cell>,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Refused {
    AnotherDevice,
    NotOpenForTheMaker,
    ChangesSomething,
    OnlyAsks,
    NotOnTheFamilysList,
    BeyondTheModel,
}

#[derive(Debug)]
pub enum ReadOnly {}

#[derive(Debug)]
pub enum ReadWrite {}

#[derive(Debug)]
pub enum Asking {}

#[derive(Debug)]
pub enum Changing {}

#[derive(Debug)]
pub struct Cleared<G, E> {
    packet: Packet,
    usb: UsbId,
    by: PhantomData<fn() -> (G, E)>,
}

impl<G, E> Cleared<G, E> {
    pub fn packet(&self) -> &Packet {
        &self.packet
    }

    pub fn usb(&self) -> UsbId {
        self.usb
    }
}

#[derive(Debug)]
pub struct Checks<G: Gate, M> {
    rule: RefCell<Box<dyn Rule>>,
    gate: G,
    model: Model<G::Family>,
    rights: Rights<G::Family>,
    spot: Spot,
    mode: PhantomData<fn() -> M>,
}

#[derive(Debug)]
pub enum Unlocked<G: Gate> {
    ReadOnly(Checks<G, ReadOnly>),
    ReadWrite(Checks<G, ReadWrite>),
}

impl<G: Gate> Checks<G, ReadOnly> {
    pub fn new(gate: G, model: Model<G::Family>, spot: impl Into<Spot>) -> Result<Self, Refused>
    where
        G::Family: Guarded<Gate = G>,
    {
        let spot = spot.into();
        if !model.description().usb.contains(&spot.usb()) {
            return Err(Refused::AnotherDevice);
        }
        Ok(Self {
            rule: RefCell::new(makers::rule(spot.usb().vendor, spot.slot())),
            rights: Rights::of(&model, None),
            gate,
            model,
            spot,
            mode: PhantomData,
        })
    }

    pub fn unlock(self, firmware: &str) -> Unlocked<G> {
        let rights = Rights::of(&self.model, Some(firmware));
        if rights.only_read() {
            return Unlocked::ReadOnly(self);
        }
        Unlocked::ReadWrite(self.with(rights))
    }

    pub fn try_out(
        self,
        group: <G::Family as Family>::Group,
    ) -> Result<Checks<G, ReadWrite>, NotTried> {
        let rights = Rights::try_out(&self.model, group)?;
        Ok(self.with(rights))
    }

    fn with(self, rights: Rights<G::Family>) -> Checks<G, ReadWrite> {
        Checks {
            rule: self.rule,
            gate: self.gate,
            model: self.model,
            rights,
            spot: self.spot,
            mode: PhantomData,
        }
    }
}

impl<G: Gate, M> Checks<G, M> {
    pub(crate) fn spot(&self) -> &Spot {
        &self.spot
    }

    pub(crate) fn model(&self) -> &Model<G::Family> {
        &self.model
    }

    pub(crate) fn collections(&self) -> &[Collection] {
        &self.model.description().collections
    }

    pub fn question(&self, packet: &Packet) -> Result<Cleared<G, Asking>, Refused> {
        match self.open(packet)? {
            (finished, Effect::Asks) => self.clear(finished, Effect::Asks),
            (_, Effect::Changes) => Err(Refused::ChangesSomething),
        }
    }

    pub(crate) fn came_in(&self, sent: Option<&Packet>, report: &[u8]) {
        self.rule.borrow_mut().came_in(sent, report);
    }

    pub(crate) fn forget(&self) {
        self.rule.borrow_mut().forget();
    }

    fn open(&self, packet: &Packet) -> Result<(Packet, Effect), Refused> {
        let finished = self.rule.borrow_mut().finish(packet);
        finished.ok_or(Refused::NotOpenForTheMaker)
    }

    fn clear<E>(&self, packet: Packet, effect: Effect) -> Result<Cleared<G, E>, Refused> {
        let need = self.gate.look(&packet);
        let need = need.ok_or(Refused::NotOnTheFamilysList)?;
        if effect == Effect::Changes && G::Family::only_reads(need.group) {
            return Err(Refused::NotOnTheFamilysList);
        }
        if !self.rights.allow(need.group, &need.cells) {
            return Err(Refused::BeyondTheModel);
        }
        Ok(Cleared {
            packet,
            usb: self.spot.usb(),
            by: PhantomData,
        })
    }
}

impl<G: Gate> Checks<G, ReadWrite> {
    pub fn change(&self, packet: &Packet) -> Result<Cleared<G, Changing>, Refused> {
        match self.open(packet)? {
            (_, Effect::Asks) => Err(Refused::OnlyAsks),
            (finished, Effect::Changes) => self.clear(finished, Effect::Changes),
        }
    }
}
