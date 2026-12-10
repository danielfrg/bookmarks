use laravel::inertia;
use laravel::prelude::*;

use crate::actions::netscape;
use crate::http::requests::NetscapeFile;

pub async fn store(Valid(input): Valid<NetscapeFile>) -> laravel::Result<Redirect> {
    let imported = netscape::import(&input.contents().await?).await?;

    inertia::flash("imported", imported)?;

    Ok(Redirect::to("/settings/import-export"))
}
