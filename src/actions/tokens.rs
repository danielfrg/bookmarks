use laravel::model::{create, update};
use laravel::prelude::*;
use laravel::str;
use laravel::time::Timestamp;
use sha2::{Digest, Sha256};

use crate::models::ApiToken;

const MARKER: &str = "bk_";
const SECRET_LENGTH: usize = 43;
const PREFIX_LENGTH: usize = 8;

pub struct Created {
    pub token: ApiToken,
    /// The full token. It exists only here: the database keeps its hash.
    pub plaintext: String,
}

pub async fn create(name: &str) -> laravel::Result<Created> {
    let secret = str::random(SECRET_LENGTH);
    let plaintext = format!("{MARKER}{secret}");

    let token = create!(ApiToken {
        name,
        token_hash: hash(&plaintext),
        prefix: &secret[..PREFIX_LENGTH],
        created_at: laravel::now(),
    })
    .await?;

    Ok(Created { token, plaintext })
}

/// The token `plaintext` belongs to, if it is current. Records its use, at most once a minute.
pub async fn verify(plaintext: &str) -> laravel::Result<Option<ApiToken>> {
    if plaintext.is_empty() {
        return Ok(None);
    }
    let Some(mut token) = ApiToken::first_where(ApiToken::token_hash.eq(hash(plaintext))).await? else {
        return Ok(None);
    };

    let now = laravel::now();
    let a_minute_ago: Timestamp = (&now - 1.minute()).into();
    if token.last_used_at.is_none_or(|used| used <= a_minute_ago) {
        update!(token { last_used_at: now }).await?;
    }

    Ok(Some(token))
}

fn hash(plaintext: &str) -> String {
    hex::encode(Sha256::digest(plaintext))
}
