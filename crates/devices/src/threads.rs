// SPDX-License-Identifier: GPL-2.0-or-later

use std::any::Any;
use std::panic::{AssertUnwindSafe, catch_unwind};
use std::thread::Builder;

pub fn caught<T>(work: impl FnOnce() -> T) -> Result<T, String> {
    catch_unwind(AssertUnwindSafe(work)).map_err(|panic| text(panic.as_ref()))
}

fn text(panic: &(dyn Any + Send)) -> String {
    let fixed = panic.downcast_ref::<&str>().map(ToString::to_string);
    let made = || panic.downcast_ref::<String>().cloned();
    fixed.or_else(made).unwrap_or_else(|| "a panic".into())
}

pub fn start(
    name: &str,
    work: impl FnOnce() + Send + 'static,
    failed: impl FnOnce(String) + Send + 'static,
) -> Result<(), String> {
    let thread = Builder::new().name(name.into()).spawn(move || {
        if let Err(why) = caught(work) {
            failed(why);
        }
    });
    let started = thread.map_err(|why| format!("no thread for the {name}: {why}"));
    started.map(drop)
}
