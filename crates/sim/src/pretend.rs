// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::VecDeque;
use std::fmt;
use std::sync::{Arc, Condvar, Mutex, MutexGuard, PoisonError};
use std::time::{Duration, Instant};

use hid::border::{Body, Ended, Failure, Handle, Listed, Place, Reports, Transfer};
use hid::{Kind, Packet};
use model::UsbId;

use crate::handle::Open;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Fault {
    Unplugged,
    Busy,
    Fails(Failure),
    UnpluggedAs(Failure),
    ShortAnswer,
    ChangedAnswer,
    OldAnswer,
    NoAnswer,
    DoneWhenCanceled,
    CancelNeverEnds,
}

#[derive(Clone, Copy, Debug)]
pub enum Early {
    AnswerBefore,
    Says(fn(&[u8]) -> Vec<u8>),
}

#[derive(Clone, Copy, Debug)]
pub enum Until {
    Reads(usize),
    Passed(Duration),
    Never,
}

struct Late {
    packet: Option<usize>,
    until: Until,
    early: Early,
}

const LAMP_ARRAY: (u16, u16) = (0x59, 0x01);
const LAMP_INTERFACE: u8 = 9;

#[derive(Clone)]
pub struct Pretend(Arc<Shared>);

pub(crate) struct Shared {
    state: Mutex<State>,
    pub(crate) changed: Condvar,
}

type Answers = Arc<Mutex<dyn FnMut(&[u8]) -> Vec<u8> + Send>>;

pub(crate) struct State {
    usb: UsbId,
    interface: u8,
    reports: Reports,
    opens_as: Option<(UsbId, Reports)>,
    answers: Answers,
    faults: Vec<(usize, Fault)>,
    steps: usize,
    sent: Vec<Packet>,
    answering: bool,
    answer: Vec<u8>,
    answer_before: Vec<u8>,
    late: Vec<Late>,
    asked_at: Option<Instant>,
    reads: usize,
    inputs: VecDeque<Vec<u8>>,
    lamps: Option<Option<Reports>>,
    gone: bool,
    connection: usize,
    busy: bool,
    pub(crate) let_go: bool,
    pub(crate) cant_wait: bool,
    pub(crate) slow_to_close: bool,
    pub(crate) fails_to_close: bool,
    pub(crate) open: usize,
    pub(crate) cancels: usize,
}

pub(crate) enum Going {
    Ended(Ended),
    UntilCanceled(Ended),
    UntilLetGo(Vec<u8>),
    UntilInput,
}

impl Pretend {
    pub fn new(usb: UsbId, interface: u8, reports: Reports) -> Self {
        let state = State {
            usb,
            interface,
            opens_as: Some((usb, reports.clone())),
            reports,
            answers: Arc::new(Mutex::new(<[u8]>::to_vec)),
            faults: Vec::new(),
            steps: 0,
            sent: Vec::new(),
            answering: false,
            answer: Vec::new(),
            answer_before: Vec::new(),
            late: Vec::new(),
            asked_at: None,
            reads: 0,
            inputs: VecDeque::new(),
            lamps: None,
            gone: false,
            connection: 0,
            busy: false,
            let_go: false,
            cant_wait: false,
            slow_to_close: false,
            fails_to_close: false,
            open: 0,
            cancels: 0,
        };
        Self(Arc::new(Shared {
            state: Mutex::new(state),
            changed: Condvar::new(),
        }))
    }

    pub fn reports(&self) -> Reports {
        self.0.state().reports.clone()
    }

    pub fn handle(&self) -> Result<Box<dyn Handle>, Failure> {
        self.open()
    }

    pub fn answers(&self, answers: impl FnMut(&[u8]) -> Vec<u8> + Send + 'static) {
        self.0.state().answers = Arc::new(Mutex::new(answers));
    }

    pub fn fault_at(&self, step: usize, fault: Fault) {
        self.0.state().faults.push((step, fault));
    }

    pub fn late_at(&self, packet: usize, until: Until, early: Early) {
        self.is_late(Some(packet), until, early);
    }

    pub fn late(&self, until: Until, early: Early) {
        self.is_late(None, until, early);
    }

    fn is_late(&self, packet: Option<usize>, until: Until, early: Early) {
        self.0.state().late.push(Late {
            packet,
            until,
            early,
        });
    }

    pub fn says(&self, input: &[u8]) {
        self.0.state().inputs.push_back(input.to_vec());
        self.0.changed.notify_all();
    }

    pub fn unplug(&self) {
        self.0.state().gone = true;
        self.0.changed.notify_all();
    }

    pub fn plug_in(&self) {
        let mut state = self.0.state();
        state.connection += 1;
        state.gone = false;
    }

    pub fn opens_as(&self, described: Option<(UsbId, Reports)>) {
        self.0.state().opens_as = described;
    }

    pub fn busy_to_open(&self, busy: bool) {
        self.0.state().busy = busy;
    }

    pub fn cant_wait(&self) {
        self.0.state().cant_wait = true;
    }

    pub fn slow_to_close(&self) {
        self.0.state().slow_to_close = true;
    }

    pub fn fails_to_close(&self) {
        self.0.state().fails_to_close = true;
    }

    pub fn let_go(&self) {
        self.0.state().let_go = true;
        self.0.changed.notify_all();
    }

    pub fn sent(&self) -> Vec<Packet> {
        self.0.state().sent.clone()
    }

    pub fn steps(&self) -> usize {
        self.0.state().steps
    }

    pub fn cancels(&self) -> usize {
        self.0.state().cancels
    }

    pub fn open_handles(&self) -> usize {
        self.0.state().open
    }

    pub fn has_lamps(&self) {
        self.0.state().lamps = Some(Some(Reports {
            usage: LAMP_ARRAY,
            ..Reports::default()
        }));
    }

    pub fn hides_its_lamps(&self) {
        self.0.state().lamps = Some(None);
    }

    pub(crate) fn usb(&self) -> UsbId {
        self.0.state().usb
    }

    pub(crate) fn listed(&self, place: &str) -> Vec<Listed> {
        let state = self.0.state();
        if state.gone {
            return Vec::new();
        }
        let body = Some(Body::new(place.into()));
        let entry = |place: String, interface, reports: Option<Reports>| {
            let mut listed = Listed::new(Place::new(place), state.usb, (Some(interface), None));
            listed.body.clone_from(&body);
            listed.reports = reports;
            listed
        };
        let itself = Some(state.reports.clone());
        let mut all = vec![entry(place.into(), state.interface, itself)];
        if let Some(lamps) = state.lamps.clone() {
            all.push(entry(format!("{place} lamps"), LAMP_INTERFACE, lamps));
        }
        all
    }

    pub(crate) fn open(&self) -> Result<Box<dyn Handle>, Failure> {
        let mut state = self.0.state();
        if state.gone {
            return Err(Failure::Gone);
        }
        if state.busy {
            return Err(Failure::Busy);
        }
        state.open += 1;
        let connection = state.connection;
        drop(state);
        Ok(Box::new(Open::new(self.0.clone(), connection)))
    }
}

impl fmt::Debug for Pretend {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.debug_struct("Pretend").finish_non_exhaustive()
    }
}

impl Shared {
    pub(crate) fn state(&self) -> MutexGuard<'_, State> {
        self.state.lock().unwrap_or_else(PoisonError::into_inner)
    }

    pub(crate) fn begin(
        &self,
        connection: usize,
        transfer: Transfer,
    ) -> Result<(Going, Option<Vec<u8>>), Failure> {
        let (feature, question) = match &transfer {
            Transfer::FeatureOut(bytes) => (true, Some(bytes.clone())),
            Transfer::FeatureIn { .. } => (true, None),
            Transfer::Output(_) | Transfer::Input { .. } => (false, None),
        };
        let mut state = self.state();
        if state.connection != connection {
            return Err(Failure::Gone);
        }
        if feature && state.answering {
            return Err(Failure::Busy);
        }
        let going = state.begin(transfer)?;
        state.answering |= question.is_some();
        Ok((going, question))
    }

    pub(crate) fn answer(&self, question: &[u8]) {
        let answers = self.state().answers.clone();
        let answer = answers.lock().unwrap_or_else(PoisonError::into_inner)(question);
        let mut state = self.state();
        state.answer_before = std::mem::replace(&mut state.answer, answer);
        state.answering = false;
    }
}

impl State {
    pub(crate) fn describe(&self, connection: usize) -> Option<(UsbId, Reports)> {
        let there = !self.gone && self.connection == connection;
        self.opens_as.clone().filter(|_| there)
    }

    fn begin(&mut self, transfer: Transfer) -> Result<Going, Failure> {
        let step = self.steps;
        self.steps += 1;
        let fault = self.faults.iter().find(|(at, _)| *at == step);
        let fault = fault.map(|&(_, fault)| fault);
        self.gone |= fault == Some(Fault::Unplugged);
        if self.gone {
            return Err(Failure::Gone);
        }
        match fault {
            Some(Fault::Busy) => return Err(Failure::Busy),
            Some(Fault::Fails(failure)) => return Err(failure),
            Some(Fault::UnpluggedAs(failure)) => {
                self.gone = true;
                return Err(failure);
            }
            _ => {}
        }
        let feature = matches!(
            transfer,
            Transfer::FeatureOut(_) | Transfer::FeatureIn { .. }
        );
        let ended = self.goes(transfer, fault);
        Ok(match (fault, ended) {
            (Some(Fault::CancelNeverEnds), Some(Ended::Done(bytes))) => Going::UntilLetGo(bytes),
            (Some(Fault::CancelNeverEnds), _) => Going::UntilLetGo(Vec::new()),
            (Some(Fault::NoAnswer), _) if feature => Going::Ended(Ended::Failed(Failure::NoAnswer)),
            (Some(Fault::NoAnswer), _) => Going::UntilCanceled(Ended::Canceled),
            (Some(Fault::DoneWhenCanceled), Some(ended)) => Going::UntilCanceled(ended),
            (_, Some(ended)) => Going::Ended(ended),
            (_, None) => Going::UntilInput,
        })
    }

    fn goes(&mut self, transfer: Transfer, fault: Option<Fault>) -> Option<Ended> {
        let answer = match transfer {
            Transfer::Output(bytes) => {
                self.take(Kind::Output, &bytes);
                bytes
            }
            Transfer::FeatureOut(bytes) => {
                self.take(Kind::Feature, &bytes);
                (self.asked_at, self.reads) = (Some(Instant::now()), 0);
                return Some(Ended::Done(bytes));
            }
            Transfer::FeatureIn { number, length } => {
                let early = if fault == Some(Fault::OldAnswer) {
                    Some(Early::AnswerBefore)
                } else {
                    self.early()
                };
                self.reads += 1;
                let answer = match early {
                    Some(Early::AnswerBefore) => self.answer_before.clone(),
                    Some(Early::Says(says)) => says(self.sent.last().map_or(&[], Packet::bytes)),
                    None => self.answer.clone(),
                };
                match into_room(&answer, number, length) {
                    Ok(answer) => answer,
                    Err(failure) => return Some(Ended::Failed(failure)),
                }
            }
            Transfer::Input { .. } => self.inputs.pop_front()?,
        };
        Some(Ended::Done(damaged(answer, fault)))
    }

    fn early(&self) -> Option<Early> {
        let last = self.sent.len().checked_sub(1);
        let its = |late: &&Late| late.packet.is_none() || late.packet == last;
        let late = self.late.iter().rev().find(its)?;
        let not_yet = match late.until {
            Until::Reads(reads) => self.reads < reads,
            Until::Passed(time) => self.asked_at.is_some_and(|at| at.elapsed() < time),
            Until::Never => true,
        };
        not_yet.then_some(late.early)
    }

    fn take(&mut self, kind: Kind, bytes: &[u8]) {
        self.sent.push(Packet::new(kind, bytes.to_vec()));
    }

    pub(crate) fn input(&mut self) -> Option<Ended> {
        if self.gone {
            return Some(Ended::Failed(Failure::Gone));
        }
        self.inputs.pop_front().map(Ended::Done)
    }
}

fn into_room(answer: &[u8], number: u8, length: usize) -> Result<Vec<u8>, Failure> {
    match answer.first() {
        Some(&first) if first != number => Err(Failure::Refused),
        None if number == 0 => Ok(vec![0]),
        Some(_) | None => Ok(answer.iter().take(length).copied().collect()),
    }
}

fn damaged(mut answer: Vec<u8>, fault: Option<Fault>) -> Vec<u8> {
    let middle = answer.len() / 2;
    if fault == Some(Fault::ShortAnswer) {
        answer.truncate(middle);
    }
    if fault == Some(Fault::ChangedAnswer)
        && let Some(byte) = answer.get_mut(middle)
    {
        *byte ^= 1;
    }
    answer
}
