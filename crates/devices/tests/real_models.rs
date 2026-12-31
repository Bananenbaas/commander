// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use common::bench::Bench;
use common::code;
use family_razer::{Group, descriptions};
use hid::of_the_maker;
use serde_json::{Value, json};
use sim::razer::with_collection;

const U1: (&str, u64) = ("u1", 1);

fn numbers(firmware: &str) -> [u8; 2] {
    let (first, second) = firmware.split_once('.').unwrap();
    [first, second].map(|part| part.parse().unwrap())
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

#[test]
fn every_real_model_works_as_its_file_says() {
    let all = descriptions().unwrap();
    assert!(!all.is_empty());
    for model in all {
        let gets = model.groups.contains(&Group::ColorFrame);
        let firmware = model.firmware.first().map_or("9.9", String::as_str);
        for usb in model.usb {
            let device = with_collection(usb, &model.collections[0], numbers(firmware)).unwrap();
            let mut bench = Bench::with_real_models(std::slice::from_ref(&device));
            let found = &bench.found()["data"];
            fits_the_window(found);
            assert_eq!(found["key"], model.id);
            assert_eq!(found["maker"], model.maker);
            assert_eq!(
                found["software"]["name"],
                of_the_maker(&model.software).unwrap().name
            );
            assert_eq!(found["access"], if gets { "write" } else { "read" });
            let ids: Vec<&str> = model.zones.iter().map(|zone| zone.id.as_str()).collect();
            let zones = found["parts"][0]["zones"].as_array();
            let told = zones.map(|all| all.iter().map(|zone| zone["id"].as_str().unwrap()));
            assert_eq!(told.map(Iterator::collect), gets.then_some(ids.clone()));

            bench.uses(U1);
            assert_eq!(bench.ready("u1", None)["data"]["firmware"], firmware);
            let zone = |id: &&str| json!({"id": id, "effect": "color", "colors": ["#ff0000"]});
            let zones: Vec<Value> = ids.iter().map(zone).collect();
            let wanted = json!({"rev": 1, "parts": [{"part": "lighting", "zones": zones}]});
            let id = bench.apply(U1, wanted);
            if gets {
                bench.ready("u1", Some(1));
                assert!(bench.answer(id)["result"].is_object());
                let frame = usize::from(model.variant.frame.rows()) + 1;
                assert_eq!(device.sent().len(), 1 + frame);
            } else {
                assert_eq!(code(&bench.answer(id)), "not_allowed");
                assert_eq!(device.sent().len(), 1);
            }
        }
    }
}
