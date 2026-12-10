use app::models::Tag;

#[test]
fn names_are_split_lowercased_deduplicated_and_sorted() {
    assert_eq!(
        Tag::normalize_names(["Go, svelte", "go", " ", "Rust"]),
        ["go", "rust", "svelte"]
    );
}

#[test]
fn no_names_give_an_empty_list() {
    assert!(Tag::normalize_names(Vec::<String>::new()).is_empty());
}

#[test]
fn tabs_newlines_and_repeated_commas_separate_names() {
    assert_eq!(Tag::normalize_names(["a\tb\nc,,d"]), ["a", "b", "c", "d"]);
}

#[test]
fn names_over_the_length_limit_are_dropped() {
    let too_long = "a".repeat(65);
    let longest = "b".repeat(64);

    assert_eq!(Tag::normalize_names([&too_long, &longest]), [longest.as_str()]);
}
