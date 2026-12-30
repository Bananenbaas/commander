// SPDX-License-Identifier: GPL-2.0-or-later

use std::fmt;

use serde::de::IgnoredAny;
use serde::{Deserialize, Serialize};
use serde_json::value::{RawValue, to_raw_value};

use crate::events::{Event, Report, Subject};
use crate::numbers::{Count, Unit, Use, Within};
use crate::object::{is_too_deep, names, object_there, parse, there};
use crate::orders::{Hello, Order};
use crate::{About, CallName, Code, EventName, limits};

const DETAIL: usize = 300;

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum Side {
    Go,
    Rust,
}

#[derive(Clone, Debug, PartialEq)]
pub enum Message {
    Call(Call),
    Answer(Answer),
    Event(Event),
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Call {
    pub id: Count,
    pub of: Option<Use>,
    pub within: Within,
    pub order: Order,
}

#[derive(Clone, Debug)]
pub struct Answer {
    pub id: Option<Count>,
    pub result: Result<Box<RawValue>, Fail>,
}

#[derive(Clone, Debug, Deserialize, Eq, PartialEq, Serialize)]
#[serde(deny_unknown_fields)]
pub struct Fail {
    pub code: Code,
    pub detail: String,
}

#[derive(Clone, Debug, Eq, PartialEq)]
pub struct Refused {
    pub id: Option<Count>,
    pub fail: Fail,
    pub is_error: bool,
}

#[derive(Clone, Copy, Debug, Eq, PartialEq)]
pub enum NotWritten {
    TooLong,
    AboutSomethingElse,
    Failed,
}

#[derive(Default, Deserialize, Serialize)]
#[serde(default, deny_unknown_fields)]
struct Keys {
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    id: Option<Count>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    call: Option<String>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    event: Option<String>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    unit: Option<Unit>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    r#gen: Option<Count>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    within: Option<Within>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    n: Option<Count>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    args: Option<Box<RawValue>>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    data: Option<Box<RawValue>>,
    #[serde(deserialize_with = "there", skip_serializing_if = "Option::is_none")]
    result: Option<Box<RawValue>>,
    #[serde(
        deserialize_with = "object_there",
        skip_serializing_if = "Option::is_none"
    )]
    error: Option<Fail>,
}

impl PartialEq for Answer {
    fn eq(&self, other: &Self) -> bool {
        let text = |answer: &Self| answer.result.clone().map(|raw| raw.get().to_string());
        self.id == other.id && text(self) == text(other)
    }
}

impl Fail {
    pub fn new(code: Code, detail: &str) -> Self {
        let cut = detail.get(..detail.floor_char_boundary(DETAIL));
        Self {
            code,
            detail: cut.unwrap_or_default().to_string(),
        }
    }
}

impl fmt::Display for Fail {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "{}: {}", self.code, self.detail)
    }
}

impl Answer {
    pub fn to<T: Serialize>(id: Option<Count>, result: &T) -> Self {
        let result = to_raw_value(result);
        Self {
            id,
            result: result.map_err(|why| Fail::new(Code::Failed, &why.to_string())),
        }
    }

    pub fn read<'a, T: Deserialize<'a>>(&'a self) -> Result<T, Fail> {
        let result = self.result.as_ref().map_err(Fail::clone)?;
        parse(result.get()).map_err(|why| bad(&why.to_string()))
    }
}

pub fn read(line: &[u8], from: Side) -> Result<Message, Refused> {
    let whole = |fail| Refused {
        id: None,
        fail,
        is_error: false,
    };
    let text = std::str::from_utf8(line).map_err(|why| whole(bad(&why.to_string())))?;
    if is_too_deep(text) {
        let detail = format!("the line goes deeper than {}", limits::DEPTH);
        return Err(whole(bad(&detail)));
    }
    let keys = parse::<Keys>(text).map_err(|why| bad(&why.to_string()));
    keys.and_then(|keys| keys.message(from))
        .map_err(|fail| Refused {
            id: call_number(text),
            fail,
            is_error: is_error(text),
        })
}

fn is_error(text: &str) -> bool {
    let names = names(text);
    let there = |name: &str| names.iter().filter(|other| *other == name).count();
    there("error") > 0 && there("call") != 1
}

fn bad(detail: &str) -> Fail {
    Fail::new(Code::BadArgs, detail)
}

fn call_number(text: &str) -> Option<Count> {
    #[derive(Deserialize)]
    struct Only {
        id: Count,
        #[serde(rename = "call")]
        _call: IgnoredAny,
    }
    parse::<Only>(text).ok().map(|only| only.id)
}

impl Keys {
    fn message(mut self, from: Side) -> Result<Message, Fail> {
        match (self.call.take(), self.event.take()) {
            (Some(_), Some(_)) => Err(bad("a call and an event in one line")),
            (Some(call), None) => {
                let known = CallName::parse(&call).filter(|name| name.from() == from);
                let unknown = || Fail::new(Code::NotAllowed, &format!("no call {call}"));
                self.into_call(known.ok_or_else(unknown)?)
            }
            (None, Some(event)) => {
                if from == Side::Go {
                    return Err(Fail::new(Code::NotAllowed, "events come from Rust only"));
                }
                let known = EventName::parse(&event);
                self.into_event(known.ok_or_else(|| bad(&format!("no event {event}")))?)
            }
            (None, None) => self.into_answer(),
        }
    }

    fn only(&self, may: &[&str]) -> Result<(), Fail> {
        let there = [
            ("id", self.id.is_some()),
            ("unit", self.unit.is_some()),
            ("gen", self.r#gen.is_some()),
            ("within", self.within.is_some()),
            ("n", self.n.is_some()),
            ("args", self.args.is_some()),
            ("data", self.data.is_some()),
            ("result", self.result.is_some()),
            ("error", self.error.is_some()),
        ];
        let extra = there
            .iter()
            .find(|(name, there)| *there && !may.contains(name));
        extra.map_or(Ok(()), |(name, _)| {
            Err(bad(&format!("{name} doesn't belong here")))
        })
    }

    fn into_call(self, name: CallName) -> Result<Message, Fail> {
        self.only(&["id", "unit", "gen", "within", "args"])?;
        let id = self.id.ok_or_else(|| missing("id"))?;
        let within = self.within.ok_or_else(|| missing("within"))?;
        let of = match (name.about(), self.unit, self.r#gen) {
            (About::Program, None, None) => None,
            (About::Use, Some(unit), Some(r#gen)) => Some(Use { unit, r#gen }),
            (About::Program | About::Unit | About::Use, _, _) => return Err(about(name.word())),
        };
        let args = self.args.ok_or_else(|| missing("args"))?;
        let order = Order::read(name, args.get()).map_err(|why| {
            let other = Hello::other_protocol(args.get()).filter(|_| name == CallName::Hello);
            other.map_or_else(|| bad(&why.to_string()), other_protocol)
        })?;
        if let Order::Hello(hello) = &order
            && hello.protocol != limits::PROTOCOL
        {
            return Err(other_protocol(hello.protocol));
        }
        Ok(Message::Call(Call {
            id,
            of,
            within,
            order,
        }))
    }

    fn into_event(self, name: EventName) -> Result<Message, Fail> {
        self.only(&["unit", "gen", "n", "data"])?;
        let subject = match (self.unit, self.r#gen, self.n) {
            (None, None, None) => Subject::Program,
            (Some(unit), None, Some(n)) => Subject::Unit(unit, n),
            (Some(unit), Some(r#gen), Some(n)) => Subject::Use(Use { unit, r#gen }, n),
            _ => return Err(about(name.word())),
        };
        if !name.abouts().contains(&subject.about()) {
            return Err(about(name.word()));
        }
        let data = self.data.ok_or_else(|| missing("data"))?;
        let report = Report::read(name, data.get()).map_err(|why| bad(&why.to_string()))?;
        Ok(Message::Event(Event { subject, report }))
    }

    fn into_answer(self) -> Result<Message, Fail> {
        self.only(&["id", "result", "error"])?;
        let result = match (self.result, self.error) {
            (Some(result), None) if self.id.is_some() => Ok(result),
            (None, Some(error)) => Err(error),
            (Some(_), None) => return Err(missing("id")),
            (Some(_), Some(_)) => return Err(bad("a result and an error in one line")),
            (None, None) => return Err(bad("no call, event, result, or error")),
        };
        Ok(Message::Answer(Answer {
            id: self.id,
            result,
        }))
    }
}

fn missing(key: &str) -> Fail {
    bad(&format!("{key} is missing"))
}

fn about(name: &str) -> Fail {
    bad(&format!(
        "{name} has the wrong keys out of unit, gen, and n"
    ))
}

fn other_protocol(other: u32) -> Fail {
    let ours = limits::PROTOCOL;
    Fail::new(
        Code::Protocol,
        &format!("protocol {other}, and this is {ours}"),
    )
}

impl Subject {
    fn about(&self) -> About {
        match self {
            Self::Program => About::Program,
            Self::Unit(..) => About::Unit,
            Self::Use(..) => About::Use,
        }
    }
}

impl Message {
    pub fn write(&self) -> Result<Vec<u8>, NotWritten> {
        let keys = self.keys()?;
        let mut line = serde_json::to_vec(&keys).map_err(|_| NotWritten::Failed)?;
        if line.len() > limits::LINE {
            return Err(NotWritten::TooLong);
        }
        line.push(b'\n');
        Ok(line)
    }

    fn keys(&self) -> Result<Keys, NotWritten> {
        let failed = |_| NotWritten::Failed;
        match self {
            Self::Call(call) => {
                let name = call.order.name();
                if (name.about() == About::Use) != call.of.is_some() {
                    return Err(NotWritten::AboutSomethingElse);
                }
                Ok(Keys {
                    id: Some(call.id),
                    call: Some(name.to_string()),
                    unit: call.of.map(|of| of.unit),
                    r#gen: call.of.map(|of| of.r#gen),
                    within: Some(call.within),
                    args: Some(call.order.body().map_err(failed)?),
                    ..Keys::default()
                })
            }
            Self::Answer(answer) => Ok(Keys {
                id: answer.id,
                result: answer.result.clone().ok(),
                error: answer.result.clone().err(),
                ..Keys::default()
            }),
            Self::Event(event) => {
                let name = event.report.name();
                if !name.abouts().contains(&event.subject.about()) {
                    return Err(NotWritten::AboutSomethingElse);
                }
                let (unit, r#gen, n) = match event.subject {
                    Subject::Program => (None, None, None),
                    Subject::Unit(unit, n) => (Some(unit), None, Some(n)),
                    Subject::Use(of, n) => (Some(of.unit), Some(of.r#gen), Some(n)),
                };
                Ok(Keys {
                    event: Some(name.to_string()),
                    unit,
                    r#gen,
                    n,
                    data: Some(event.report.body().map_err(failed)?),
                    ..Keys::default()
                })
            }
        }
    }
}
