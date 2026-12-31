// SPDX-License-Identifier: GPL-2.0-or-later

use std::collections::BTreeMap;
use std::fmt::Write as _;
use std::io::{self, Write as _};
use std::sync::Mutex;
use std::sync::atomic::{AtomicBool, AtomicU64, AtomicUsize, Ordering::SeqCst};
use std::thread;
use std::time::{Duration, Instant};

use wire::{Nothing, Order, Reason, State, Use, Why};

use crate::search_tests::{Check, Search, count, holds};
use crate::threads::caught;
use crate::world_tests::Chance;

const STEPS: usize = 5_000_000;
const OF_A_SEED: usize = 5000;
const TOLD: usize = 70;

impl Search {
    pub fn ends_well(&mut self) -> Check {
        self.pc.trouble = 0;
        (self.list_hangs, self.nobody_reads) = (false, false);
        self.tells(|| "-- from here all goes well".into());
        for hand in self.hands.values_mut() {
            hand.hangs = false;
        }
        for thing in &mut self.pc.things {
            thing.plugs(0, true);
            thing.plugs(1, false);
            thing.held = None;
        }
        if self.ending.is_none() && self.ready {
            self.is_ready_again()?;
        }
        if self.ending.is_none() {
            let stop = wire::Stop { why: Why::Quit };
            self.calls(Order::Stop(stop), None)?;
        }
        self.goes_well(5)?;
        holds!(self.over, "the program doesn't end when all goes well");
        Ok(())
    }

    fn is_ready_again(&mut self) -> Check {
        self.wakes()?;
        self.goes_well(7)?;
        let used = |search: &Self| -> Vec<Use> {
            let used = search.units.iter().filter(|(_, known)| known.used);
            let of = used.map(|(&unit, known)| Use {
                unit,
                r#gen: count(known.r#gen),
            });
            of.collect()
        };
        for of in used(self) {
            self.starts_anew(Some(of.unit));
            self.calls(Order::Resume(Nothing {}), Some(of))?;
            self.units.get_mut(&of.unit).unwrap().paused = false;
            self.saves_or_applies(of, false)?;
        }
        self.goes_well(45)?;
        for of in used(self) {
            let known = &self.units[&of.unit];
            if known.kept.is_none() && !known.only_read {
                self.saves_or_applies(of, false)?;
            }
        }
        self.goes_well(5)?;
        for of in used(self) {
            let known = &self.units[&of.unit];
            let said = known.said.as_ref().ok_or("a use without a status")?;
            let right = said.rev == known.wanted || known.only_read;
            let ready = said.state == State::Ready && right;
            let refused = said.reasons == [Reason::NotIdentified {}];
            let stuck = self.pc.thing(known.usb).left_open > 0;
            let done = ready || refused || stuck || said.state == State::Failed;
            holds!(done, "{} doesn't get well again: {said:?}", of.unit);
        }
        let waits: Vec<&u64> = self.calls.keys().collect();
        holds!(waits.is_empty(), "calls {waits:?} wait for nothing");
        Ok(())
    }
}

struct Found {
    seed: u64,
    steps: usize,
    why: String,
    said: Vec<String>,
}

fn lives(seed: u64, told: bool) -> Result<usize, Found> {
    let mut steps = 0;
    let mut chance = Chance(seed.wrapping_mul(0x9e37_79b9_7f4a_7c15) | 1);
    while steps < OF_A_SEED {
        let length = 20 + chance.below(1500);
        let mut search = Search::new(chance, told);
        let lived = caught(|| {
            for _ in 0..length {
                if !search.over {
                    search.step()?;
                }
            }
            if search.over {
                Ok(())
            } else {
                search.ends_well()
            }
        });
        if let Err(why) = lived.unwrap_or_else(|why| Err(format!("a panic: {why}"))) {
            let said = search.said.take().unwrap_or_default();
            let said = said[said.len().saturating_sub(TOLD)..].to_vec();
            steps += search.steps;
            return Err(Found {
                seed,
                steps,
                why,
                said,
            });
        }
        steps += search.steps;
        chance = search.chance;
    }
    Ok(steps)
}

fn searches(from: u64, most: usize, until: Option<Instant>, first: bool) -> (usize, Vec<Found>) {
    let (seeds, steps) = (AtomicU64::new(from), AtomicUsize::new(0));
    let (found, over) = (Mutex::new(Vec::new()), AtomicBool::new(false));
    let threads = thread::available_parallelism().map_or(4, usize::from);
    thread::scope(|scope| {
        for _ in 0..threads {
            scope.spawn(|| {
                while !over.load(SeqCst)
                    && steps.load(SeqCst) < most
                    && until.is_none_or(|until| Instant::now() < until)
                {
                    match lives(seeds.fetch_add(1, SeqCst), false) {
                        Ok(more) => drop(steps.fetch_add(more, SeqCst)),
                        Err(one) => {
                            over.fetch_or(first, SeqCst);
                            steps.fetch_add(one.steps, SeqCst);
                            found.lock().unwrap().push(one);
                        }
                    }
                }
            });
        }
    });
    (steps.into_inner(), found.into_inner().unwrap())
}

fn tells(found: &[Found]) -> String {
    let mut kinds: BTreeMap<String, Vec<u64>> = BTreeMap::new();
    for one in found {
        let words = one.why.split(' ');
        let words = words.filter(|word| !word.contains(char::is_numeric));
        let kind: Vec<&str> = words.take(12).collect();
        kinds.entry(kind.join(" ")).or_default().push(one.seed);
    }
    let mut text = String::new();
    for (kind, seeds) in &kinds {
        let seed = seeds.iter().min().unwrap();
        writeln!(text, "{} times: {kind} (seed {seed})", seeds.len()).unwrap();
    }
    for seeds in kinds.values() {
        let seed = *seeds.iter().min().unwrap();
        if let Err(one) = lives(seed, true) {
            let said = one.said.join("\n");
            write!(text, "\nseed {seed}: {}\n{said}\n", one.why).unwrap();
        }
    }
    text
}

#[test]
fn whatever_happens_next_the_rules_are_kept() {
    let (steps, found) = searches(1, STEPS, None, true);
    assert!(found.is_empty(), "after {steps} steps:\n{}", tells(&found));
    assert!(steps >= STEPS);
}

#[test]
#[ignore = "it takes as many seconds as COMMANDER_SEARCH says"]
fn a_long_search() {
    let seconds = std::env::var("COMMANDER_SEARCH").unwrap().parse().unwrap();
    let from = std::env::var("COMMANDER_SEED").map_or(1, |seed| seed.parse().unwrap());
    let until = Instant::now() + Duration::from_secs(seconds);
    let (steps, found) = searches(from, usize::MAX, Some(until), false);
    writeln!(io::stderr(), "{steps} steps, {} went wrong", found.len()).unwrap();
    assert!(found.is_empty(), "{}", tells(&found));
}
