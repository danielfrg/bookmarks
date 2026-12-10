use std::fs;

// The database lives on NFS, where WAL does not work. Tests run on an in-memory database, so this
// guards the URL the app is configured with instead of asking the connection...
#[test]
fn the_configured_database_uses_rollback_journaling() {
    let example = fs::read_to_string(concat!(env!("CARGO_MANIFEST_DIR"), "/.env.example")).unwrap();

    let url = example
        .lines()
        .find_map(|line| line.strip_prefix("DATABASE_URL="))
        .expect(".env.example sets DATABASE_URL");

    assert!(url.starts_with("sqlite:"), "{url}");
    assert!(url.contains("journal_mode=delete"), "{url}");
    assert!(url.contains("busy_timeout="), "{url}");
}
