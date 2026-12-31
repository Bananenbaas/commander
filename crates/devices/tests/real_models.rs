// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use common::bench::Bench;
use common::code;
use family::{Brand, Group, Look, Models, packets_of};
use family_nzxt::Nzxt;
use family_razer::Razer;
use hid::of_the_maker;
use model::{Description, UsbId};
use serde_json::{Value, json};
use sim::Pretend;

const U1: (&str, u64) = ("u1", 1);

fn numbers<const N: usize>(firmware: &str) -> Option<[u8; N]> {
    let numbers = firmware.split('.').map(|part| part.parse().ok());
    numbers.collect::<Option<Vec<u8>>>()?.try_into().ok()
}
fn fits_the_window(found: &Value) {
    let short = |text: &Value| {
        let text = text.as_str().unwrap();
        text.chars().count() <= 64 && !text.chars().any(char::is_control)
    };
    let few = |list: &Value| list.as_array().unwrap().len() <= 32;
    assert!(found["key"].as_str().unwrap().contains('-'), "{found}");
    for key in ["key", "name", "maker", "family", "kind"] {
        assert!(short(&found[key]), "{key} in {found}");
    }
    assert!(short(&found["software"]["name"]), "{found}");
    assert!(found["software"]["stays"].is_boolean(), "{found}");
    assert!(few(&found["parts"]), "{found}");
    for part in found["parts"].as_array().unwrap() {
        assert!(few(&part["zones"]) && few(&part["effects"]), "{found}");
        for zone in part["zones"].as_array().unwrap() {
            assert!(short(&zone["id"]) && short(&zone["label"]), "{found}");
        }
    }
}

fn works_as_its_file_says<F: Brand>(
    model: &Description<F>,
    usb: UsbId,
    firmware: &str,
    device: &Pretend,
) {
    let gets = model.groups.contains(&Group::ColorFrame);
    let needed = F::questions(model.variant).into_iter();
    let asked = 1 + needed.skip(1).filter(|(one, _)| F::is_needed(*one)).count();
    let mut bench = Bench::with_real_models(std::slice::from_ref(device));
    let found = &bench.found()["data"];
    fits_the_window(found);
    assert_eq!(found["key"], model.id);
    assert!(model.id.starts_with(&format!("{}-", F::NAME)));
    assert_eq!(found["family"], F::NAME);
    assert_eq!(found["maker"], model.maker);
    let usb = format!("{:04x}:{:04x}", usb.vendor, usb.product);
    assert_eq!(found["usb"], usb);
    let program = of_the_maker(&model.software).unwrap();
    assert_eq!(found["software"]["name"], program.name);
    assert_eq!(found["access"], if gets { "write" } else { "read" });
    let ids: Vec<&str> = model.zones.iter().map(|zone| zone.id.as_str()).collect();
    let zones = found["parts"][0]["zones"].as_array();
    let told = zones.map(|all| {
        let tried = all.iter().filter(|zone| zone["untried"] != true);
        tried.map(|zone| zone["id"].as_str().unwrap())
    });
    assert_eq!(told.map(Iterator::collect), gets.then_some(ids.clone()));

    bench.uses(U1);
    assert_eq!(bench.ready("u1", None)["data"]["firmware"], firmware);
    let zone = |id: &&str| json!({"id": id, "effect": "off"});
    let zones: Vec<Value> = ids.iter().map(zone).collect();
    let wanted = json!({"rev": 1, "parts": [{"part": "lighting", "zones": zones}]});
    let id = bench.apply(U1, wanted);
    if gets {
        bench.ready("u1", Some(1));
        assert!(bench.answer(id)["result"].is_object());
        let dark: Vec<(&str, Look)> = ids.iter().map(|id| (*id, Look::Off)).collect();
        let dark = packets_of(model, &dark).unwrap();
        assert_eq!(device.sent()[asked..], dark);
    } else {
        assert_eq!(code(&bench.answer(id)), "not_allowed");
        assert_eq!(device.sent().len(), asked);
    }
}

fn every_model_works<F: Brand>(
    for_a_listed_one: &str,
    pretend: impl Fn(&Description<F>, UsbId, &str) -> Option<Pretend>,
) {
    let all = Models::<F>::built_in().unwrap().descriptions();
    assert!(!all.is_empty());
    for model in all {
        let firmware = model
            .firmware
            .first()
            .map_or(for_a_listed_one, String::as_str);
        for &usb in &model.usb {
            let device = pretend(&model, usb, firmware).unwrap();
            works_as_its_file_says(&model, usb, firmware, &device);
        }
    }
}

#[test]
fn every_real_model_of_razer_works_as_its_file_says() {
    every_model_works::<Razer>("9.9", |model, usb, firmware| {
        sim::razer::with_collection(usb, &model.collections[0], numbers(firmware)?)
    });
}

#[test]
fn every_real_model_of_nzxt_works_as_its_file_says() {
    every_model_works::<Nzxt>("9.9.9", |model, usb, firmware| {
        let channels = vec![sim::nzxt::FAN; model.variant.channels.into()];
        let numbers = numbers(firmware)?;
        sim::nzxt::with_collection(usb, &model.collections[0], numbers, &channels)
    });
}
