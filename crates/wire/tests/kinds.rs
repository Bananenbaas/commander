// SPDX-License-Identifier: GPL-2.0-or-later

use serde_json::{Map, Value, json};
use wire::{
    About, Access, CallName, Code, Control, EffectName, EventName, Kind, Level, Outcome, PartName,
    PartNow, PartWanted, ReasonName, Scope, Side, State, Thread, Why, limits,
};

const KINDS: &str = include_str!("../cases/kinds.json");

macro_rules! words {
    ($list:ident) => {
        words(&$list::ALL.iter().map(|one| one.word()).collect::<Vec<_>>())
    };
}

fn words(list: &[&str]) -> Value {
    json!(list)
}

fn about(about: About) -> &'static str {
    match about {
        About::Program => "program",
        About::Unit => "unit",
        About::Use => "use",
    }
}

fn calls() -> Value {
    let calls = CallName::ALL.iter().map(|call| {
        let from = match call.from() {
            Side::Go => "go",
            Side::Rust => "rust",
        };
        let line = json!({
            "from": from,
            "about": about(call.about()),
            "within": call.within().get(),
        });
        (call.word().to_string(), line)
    });
    Value::Object(calls.collect::<Map<_, _>>())
}

fn events() -> Value {
    let events = EventName::ALL.iter().map(|event| {
        let abouts: Vec<_> = event.abouts().iter().map(|one| about(*one)).collect();
        (event.word().to_string(), json!(abouts))
    });
    Value::Object(events.collect::<Map<_, _>>())
}

#[test]
fn the_lists_in_the_file_are_the_lists_in_the_code() {
    let from_the_code = json!({
        "license": "SPDX-License-Identifier: GPL-2.0-or-later",
        "limits": {
            "protocol": limits::PROTOCOL,
            "line": limits::LINE,
            "end": limits::END,
            "number": limits::NUMBER,
            "units": limits::UNITS,
            "open_calls": limits::OPEN_CALLS,
            "presses": limits::PRESSES,
            "logs": limits::LOGS,
            "piece": limits::PIECE,
            "pieces": limits::PIECES,
            "within": limits::WITHIN,
            "depth": limits::DEPTH,
        },
        "calls": calls(),
        "events": events(),
        "codes": words!(Code),
        "states": words!(State),
        "reasons": words!(ReasonName),
        "parts": words!(PartName),
        "parts_now": words(PartNow::NAMES),
        "parts_wanted": words(PartWanted::NAMES),
        "stop": words!(Why),
        "outcomes": words!(Outcome),
        "levels": words!(Level),
        "threads": words!(Thread),
        "access": words!(Access),
        "kinds": words!(Kind),
        "scopes": words!(Scope),
        "effects": words!(EffectName),
        "controls": words!(Control),
    });
    let file: Value = serde_json::from_str(KINDS).unwrap();
    assert_eq!(file, from_the_code);
}

#[test]
fn every_name_has_a_good_case() {
    let good = include_str!("../cases/good.jsonl");
    let calls = CallName::ALL.iter().map(|c| format!("\"call\":\"{c}\""));
    let events = EventName::ALL.iter().map(|e| format!("\"event\":\"{e}\""));
    let parts = PartName::ALL.iter().map(|p| format!("\"part\":\"{p}\""));
    let reasons = ReasonName::ALL
        .iter()
        .map(|r| format!("\"reason\":\"{r}\""));
    let outcomes = Outcome::ALL.iter().map(|o| format!("\"outcome\":\"{o}\""));
    let all = calls.chain(events).chain(parts);
    for word in all.chain(reasons).chain(outcomes) {
        assert!(good.contains(&word), "no good case has {word}");
    }
}
