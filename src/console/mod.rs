mod import_legacy;
mod start;

use laravel::schedule::{self, Schedule};

#[schedule::tasks]
fn schedule(_schedule: &mut Schedule) {}
