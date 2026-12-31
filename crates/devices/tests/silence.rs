// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

mod common;

use std::time::Duration;

use common::bench::Bench;
use common::toy::Toy;
use common::until;

const U1: (&str, u64) = ("u1", 1);

fn hangs_while_it_opens(silence: Option<Duration>) -> Bench {
    let mut bench = Bench::new(&[Toy::plug()]);
    if let Some(silence) = silence {
        bench.toy.may_be_silent(silence);
    }
    bench.found();
    bench.toy.hangs_in("open");
    bench.uses(U1);
    until("it opens", || bench.toy.did() == ["open"]);
    bench
}

fn says_nothing_for(bench: &mut Bench, time: Duration) {
    bench.later(time);
    let id = bench.tells_all("ping");
    loop {
        let line = bench.go.hears();
        if line["id"] == id {
            return;
        }
        assert_ne!(line["data"]["state"], "silent", "{line}");
    }
}

#[test]
fn a_device_counts_as_silent_after_a_second_or_after_the_time_its_maker_gives() {
    for (silence, waits, more) in [(None, 900, 200), (Some(Duration::from_secs(4)), 3500, 700)] {
        let mut bench = hangs_while_it_opens(silence);
        says_nothing_for(&mut bench, Duration::from_millis(waits));
        bench.later(Duration::from_millis(more));
        bench.state("u1", "silent");
        bench.toy.goes_on();
    }
}
