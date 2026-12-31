// SPDX-License-Identifier: GPL-2.0-or-later

#![allow(clippy::unwrap_used, clippy::indexing_slicing)]

use family::{Brand, Models, NoChecks, colored, fits};
use family_nzxt::{Nzxt, descriptions};
use hid::of_the_maker;
use model::{Family, UsbId, read};
use sim::nzxt::TOYS;

const FILE: &str = "1e71-ff01.toml";

fn assert_refused(was: &str, now: &str, line: usize, what: &str) {
    let good = TOYS[0].1.replace("\r\n", "\n");
    assert!(good.contains(was), "{was}");
    let text = good.replacen(was, now, 1);
    let wrong = read::<Nzxt>(&[(FILE, &text)]).unwrap_err();
    assert_eq!((wrong.line(), wrong.what()), (Some(line), what), "{now}");
}

#[test]
fn the_list_has_what_the_model_files_give_and_nothing_else() {
    let now: Vec<_> = descriptions().unwrap().iter().flat_map(colored).collect();
    let listed = Nzxt::MAY_BE_SENT_COLORS.iter().map(|(id, firmware)| {
        let firmware = firmware.iter().map(|one| one.to_string());
        (id.to_string(), firmware.collect())
    });
    let listed: Vec<(String, Vec<String>)> = listed.collect();
    assert_eq!(now, listed);
    let more = TOYS[0].1.replace("1e71:ff01", "1e71:2012");
    let more = more.replace("[\"1.5.0\"]", "[\"1.5.0\", \"1.5.1\"]");
    let files = [("1e71-2012.toml", &*more)];
    assert!(fits::<Nzxt>(&files, Nzxt::MAY_BE_SENT_COLORS).is_err());
}

#[test]
fn only_the_channels_that_were_seen_have_a_zone() {
    let all = descriptions().unwrap().into_iter();
    let known = all.filter(|model| [0x2012, 0x201f].contains(&model.usb[0].product));
    let seen = known.map(|model| {
        let zones: Vec<_> = model
            .zones
            .iter()
            .map(|zone| (zone.id.clone(), zone.rows, zone.columns))
            .collect();
        (model.usb[0].product, model.variant.channels, zones)
    });
    let seen: Vec<_> = seen.collect();
    let three = [(0, "channel-1"), (1, "channel-2"), (2, "channel-3")];
    let three = three.map(|(row, id)| (id.to_string(), (row, row), (0, 39)));
    assert_eq!(
        seen,
        [(0x2012, 3, three.to_vec()), (0x201f, 6, three.to_vec())]
    );
}

#[test]
fn a_channel_that_nobody_tried_is_told_as_one() {
    let untried = |product: u16| {
        let mut all = descriptions().unwrap().into_iter();
        let model = all.find(|model| model.usb[0].product == product).unwrap();
        let untried = model.untried.into_iter();
        untried
            .map(|one| (one.id, one.label))
            .collect::<Vec<(String, String)>>()
    };
    let one = |number: u8| (format!("channel-{number}"), format!("RGB {number}"));
    assert_eq!(untried(0x201f), [one(4), one(5), one(6)]);
    assert_eq!(untried(0x2012), []);
}

#[test]
fn every_channel_of_a_controller_is_in_its_file_once() {
    for model in descriptions().unwrap() {
        let zones = model.zones.iter().map(|zone| zone.id.as_str());
        let mut ids: Vec<&str> = zones
            .chain(model.untried.iter().map(|one| one.id.as_str()))
            .collect();
        ids.sort_unstable();
        let channels = usize::from(model.variant.channels);
        assert_eq!(ids, Nzxt::ZONES[..channels], "{}", model.id);
    }
}

#[test]
fn a_controller_has_one_to_six_channels() {
    let what = "expected `channels` to be a number from 1 to 6";
    for channels in ["0", "7", "255"] {
        let now = format!("channels = {channels}");
        assert_refused("channels = 3", &now, 14, what);
    }
    let outside = "expected the first and the last, the first one not above the last one, and \
                   nothing above 1, as this device has 2 rows";
    assert_refused("channels = 3", "channels = 2", 38, outside);
}

#[test]
fn a_zone_is_the_channel_of_its_name_with_all_its_lights() {
    let rows = "expected `rows` to be the number of the channel less one, twice, such as [0, 0] \
                for `channel-1`";
    let columns = "expected `columns` to be [0, 39], as a channel always gets all its lights";
    for now in ["[1, 1]", "[2, 2]", "[0, 1]", "[0, 2]"] {
        assert_refused("rows = [0, 0]", &format!("rows = {now}"), 26, rows);
    }
    for now in ["[0, 19]", "[20, 39]", "[0, 38]", "[1, 39]"] {
        assert_refused(
            "columns = [0, 39]",
            &format!("columns = {now}"),
            27,
            columns,
        );
    }
    let swapped = TOYS[0].1.replace("[1, 1]", "[a, a]");
    let swapped = swapped
        .replace("[0, 0]", "[1, 1]")
        .replace("[a, a]", "[0, 0]");
    let wrong = read::<Nzxt>(&[(FILE, &swapped)]).unwrap_err();
    assert_eq!((wrong.line(), wrong.what()), (Some(26), rows));
}

#[test]
fn a_channel_and_a_software_are_words_that_nzxt_has() {
    let zones = "this family has no zone with that `id`, expected one of `channel-1`, \
                 `channel-2`, `channel-3`, `channel-4`, `channel-5`, `channel-6`";
    assert_refused("\"channel-2\"", "\"channel-7\"", 30, zones);
    let software = "this family has no `software` with that name, expected one of `nzxt-cam`";
    assert_refused("\"nzxt-cam\"", "\"razer-synapse\"", 7, software);
    assert_refused(
        "channels = 3",
        "chanels = 3",
        15,
        "unknown key `chanels`, expected `channels`",
    );
}

#[test]
fn every_software_of_nzxt_has_its_programs() {
    for software in Nzxt::SOFTWARE {
        assert!(of_the_maker(software).is_some(), "{software}");
    }
}

#[test]
fn a_controller_without_a_file_has_no_checks() {
    let models = Models::<Nzxt>::built_in().unwrap();
    for product in [0x2020, 0x300c, 0x3012, 0xff01] {
        let usb = UsbId {
            vendor: Nzxt::VENDOR,
            product,
        };
        assert_eq!(models.checks(usb).err(), Some(NoChecks::NoModel));
    }
}
