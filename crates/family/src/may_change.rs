// SPDX-License-Identifier: GPL-2.0-or-later

use model::{Description, Family, Support, UsbId};

use crate::Brand;

pub type Allowed = (&'static str, &'static [&'static str]);

const WITH_THE_TESTER: &str = "any, with the tester";
const ANY: &str = "any";

pub(crate) fn not_on_the_list<F: Brand>(
    list: &[Allowed],
    model: &Description<F>,
) -> Option<String> {
    let listed = |id: &str, on: &str| {
        let mut known = list.iter();
        known.any(|(known, firmware)| *known == id && firmware.contains(&on))
    };
    let mut colored = colored(model).into_iter();
    let (id, on) = colored.find(|(id, on)| !on.iter().all(|one| listed(id, one)))?;
    Some(format!(
        "this file lets Commander send colors to {id}, and the list MAY_BE_SENT_COLORS in \
         crates/family-{}/src/may_change.rs doesn't have that yet. If somebody saw the colors \
         work, or if it is for the tester, make the line there (\"{id}\", &{on:?})",
        F::NAME
    ))
}

pub fn colored<F: Family>(model: &Description<F>) -> Vec<(String, Vec<String>)> {
    let only_reads = model.groups.iter().all(|&group| F::only_reads(group));
    let on = match model.support {
        Support::Listed => vec![WITH_THE_TESTER.into()],
        Support::Reported | Support::Tested if only_reads => return Vec::new(),
        Support::Reported => model.firmware.clone(),
        Support::Tested => vec![ANY.into()],
    };
    let name = |id: &UsbId| format!("{:04x}:{:04x}", id.vendor, id.product);
    model.usb.iter().map(|id| (name(id), on.clone())).collect()
}
