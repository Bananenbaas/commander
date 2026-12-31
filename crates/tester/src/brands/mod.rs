// SPDX-License-Identifier: GPL-2.0-or-later

mod nzxt;
mod razer;

use family::{Brand, Models};
use hid::Devices;
use model::{Description, Shape, UsbId, WrongFile};

use crate::dry::{self, Stopped};
use crate::job::Job;
use crate::plan;
use crate::run::Run;
use crate::screen::End;

pub trait Tried: Brand {
    const START_AGAIN: Option<&'static str> = None;

    fn question_name(question: Self::Question) -> String;

    fn fact(question: Self::Question, reading: &Self::Reading) -> String;

    fn wrong(no: Self::Wrong) -> String;

    fn is_said(no: Self::Wrong) -> bool;

    fn is_refusal(no: Self::Wrong) -> bool;

    fn way_back(shape: Shape) -> String;
}

pub struct Tested(Box<dyn OneBrand>);

pub(crate) trait OneBrand {
    fn names(&self) -> Result<Vec<String>, WrongFile>;

    fn usb(&self) -> Result<Vec<UsbId>, WrongFile>;

    fn choices(&self, is_there: &dyn Fn(&UsbId) -> bool)
    -> Result<Vec<Box<dyn Chosen>>, WrongFile>;

    fn dry(&self, say: &mut dyn FnMut(&str)) -> Result<(), Stopped>;
}

pub(crate) trait Chosen {
    fn label(&self) -> &str;

    fn kind(&self) -> &'static str;

    fn test(&mut self, run: &mut Run, devices: &Devices) -> Result<(), End>;

    fn after(&self) -> Vec<String>;

    fn details(&self) -> Vec<String>;

    fn summary(&self) -> String;
}

struct Known<F: Brand>(Result<Models<F>, WrongFile>);

struct Choice<F: Tried> {
    job: Job<F>,
    models: Models<F>,
}

impl Tested {
    pub fn of<F: Tried>(models: Result<Models<F>, WrongFile>) -> Self {
        Self(Box::new(Known(models)))
    }

    pub(crate) fn brand(&self) -> &dyn OneBrand {
        &*self.0
    }
}

impl<F: Brand> Known<F> {
    fn descriptions(&self) -> Result<Vec<Description<F>>, WrongFile> {
        let models = self.0.as_ref().map_err(Clone::clone)?;
        Ok(models.descriptions())
    }
}

impl<F: Tried> OneBrand for Known<F> {
    fn names(&self) -> Result<Vec<String>, WrongFile> {
        Ok(self.descriptions()?.iter().map(plan::name).collect())
    }

    fn usb(&self) -> Result<Vec<UsbId>, WrongFile> {
        self.0.as_ref().map(Models::usb).map_err(Clone::clone)
    }

    fn choices(
        &self,
        is_there: &dyn Fn(&UsbId) -> bool,
    ) -> Result<Vec<Box<dyn Chosen>>, WrongFile> {
        let models = self.0.clone()?;
        let all = models.descriptions().into_iter();
        let chosen = all.filter_map(|model| {
            let usb = model.usb.iter().copied().find(is_there)?;
            let one: Box<dyn Chosen> = Box::new(Choice {
                job: Job::new(model, usb),
                models: models.clone(),
            });
            Some(one)
        });
        Ok(chosen.collect())
    }

    fn dry(&self, say: &mut dyn FnMut(&str)) -> Result<(), Stopped> {
        let models = self.0.as_ref().map_err(|_| Stopped)?;
        let all = models.descriptions();
        all.iter()
            .try_for_each(|model| dry::one(models, model, say))
    }
}

impl<F: Tried> Chosen for Choice<F> {
    fn label(&self) -> &str {
        &self.job.label
    }

    fn kind(&self) -> &'static str {
        self.job.kind()
    }

    fn test(&mut self, run: &mut Run, devices: &Devices) -> Result<(), End> {
        run.test(&mut self.job, &self.models, devices)
    }

    fn after(&self) -> Vec<String> {
        self.job.after()
    }

    fn details(&self) -> Vec<String> {
        self.job.details()
    }

    fn summary(&self) -> String {
        self.job.summary()
    }
}
