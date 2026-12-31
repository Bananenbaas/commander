// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;
use std::sync::Arc;
use std::time::Instant;

use model::UsbId;

use crate::Devices;
pub use crate::line::{Course, Line};
pub use crate::transfer::{Handed, run};

pub fn devices(system: Arc<dyn System>) -> Devices {
    Devices::on(system)
}

pub fn devices_of_one_program(system: Arc<dyn System>, name: &str) -> Result<Devices, NotAlone> {
    Devices::alone_on(system, name)
}

pub type Waker = dyn Fn() + Send + Sync;

pub trait System: Send + Sync {
    fn list(&self, wanted: &[UsbId]) -> Result<Vec<Listed>, Failure>;

    fn open(&self, place: &Place) -> Result<Box<dyn Handle>, Failure>;

    fn hold(&self, name: &str) -> Result<Box<dyn Held>, NotAlone>;

    fn programs(&self) -> Result<Vec<String>, Failure>;

    fn lighting(&self, of: Option<&Place>) -> Result<Setting, Failure>;
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Setting {
    NotSet,
    Off,
    On,
}

pub trait Held: Send + Sync {}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum NotAlone {
    OtherCopy,
    Failed(Failure),
}

pub trait Handle: Send {
    fn start(&mut self, transfer: Transfer) -> Result<Box<dyn Running + '_>, Failure>;

    fn describe(&self) -> Option<(UsbId, Reports)>;

    fn waker(&self) -> Arc<Waker>;

    fn close(self: Box<Self>) -> Result<(), Failure>;
}

pub trait Running {
    fn wait(&mut self, until: Option<Instant>) -> Waited;

    fn cancel(&mut self);
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Transfer {
    Output(Vec<u8>),
    FeatureOut(Vec<u8>),
    FeatureIn { number: u8, length: usize },
    Input { length: usize },
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Waited {
    Ended(Ended),
    NotYet,
    CantWait(Failure),
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub enum Ended {
    Done(Vec<u8>),
    Canceled,
    Failed(Failure),
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Failure {
    Gone,
    Busy,
    NotAllowed,
    Refused,
    NoAnswer,
    CutOff,
    NotSupported,
    Unreadable,
    Code(u32),
}

#[derive(Clone, PartialEq, Eq)]
pub struct Place(String);

impl Place {
    pub fn new(text: String) -> Self {
        Self(text)
    }

    pub fn text(&self) -> &str {
        &self.0
    }
}

impl fmt::Debug for Place {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("<path>")
    }
}

#[derive(Clone, PartialEq, Eq, PartialOrd, Ord)]
pub struct Body(String);

impl Body {
    pub fn new(text: String) -> Self {
        Self(text)
    }
}

impl fmt::Debug for Body {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str("<device>")
    }
}

#[derive(Clone, Debug, PartialEq, Eq, PartialOrd, Ord)]
pub struct Spot {
    usb: UsbId,
    behind: Option<(Body, u8)>,
}

impl From<UsbId> for Spot {
    fn from(usb: UsbId) -> Self {
        Self { usb, behind: None }
    }
}

impl Spot {
    pub fn behind(receiver: &Listed, slot: u8) -> Option<Self> {
        let body = receiver.body.clone()?;
        Some(Self {
            usb: receiver.usb,
            behind: Some((body, slot)),
        })
    }

    pub fn usb(&self) -> UsbId {
        self.usb
    }

    pub(crate) fn slot(&self) -> Option<u8> {
        self.behind.as_ref().map(|(_, slot)| *slot)
    }

    pub(crate) fn shares_a_device_with(&self, other: &Self) -> bool {
        let bodies = self.behind.as_ref().zip(other.behind.as_ref());
        self.usb == other.usb && bodies.is_none_or(|((ours, _), (theirs, _))| ours == theirs)
    }

    pub(crate) fn may_have(&self, one: &Listed) -> bool {
        one.usb == self.usb && self.behind.is_some() && one.body.is_none()
    }

    pub(crate) fn has(&self, one: &Listed) -> bool {
        let body = self.behind.as_ref().map(|(body, _)| body);
        one.usb == self.usb && (body.is_none() || body == one.body.as_ref())
    }
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Listed {
    place: Place,
    pub body: Option<Body>,
    pub usb: UsbId,
    pub interface: Option<u8>,
    pub number: Option<u8>,
    pub reports: Option<Reports>,
}

impl Listed {
    pub fn new(place: Place, usb: UsbId, spot: (Option<u8>, Option<u8>)) -> Self {
        let (interface, number) = spot;
        Self {
            place,
            body: None,
            usb,
            interface,
            number,
            reports: None,
        }
    }

    pub(crate) fn place(&self) -> &Place {
        &self.place
    }
}

#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub struct Reports {
    pub usage: (u16, u16),
    pub input: u16,
    pub output: u16,
    pub feature: u16,
    pub feature_numbers: Vec<u8>,
}
