use app::support::query::{Expr, SyntaxError, parse};

fn canonical(query: &str) -> String {
    parse(query)
        .unwrap_or_else(|error| panic!("parse({query:?}): {error}"))
        .map(|expr| expr.to_string())
        .unwrap_or_default()
}

fn term(text: &str) -> Expr {
    Expr::Term {
        text: text.to_owned(),
        phrase: false,
    }
}

#[test]
fn queries_parse_to_their_canonical_form() {
    let cases = [
        ("", ""),
        ("   ", ""),
        ("programming", "programming"),
        ("programming and books", "(and programming books)"),
        ("programming or books", "(or programming books)"),
        ("not programming", "(not programming)"),
        (
            "programming or books and streaming",
            "(or programming (and books streaming))",
        ),
        ("not programming and books", "(and (not programming) books)"),
        ("a and b and c", "(and (and a b) c)"),
        ("a or b or c", "(or (or a b) c)"),
        ("not not a", "(not (not a))"),
        ("(a)", "a"),
        ("((a))", "a"),
        ("(a or b) and c", "(and (or a b) c)"),
        (
            "a and (b or c) and not client-side",
            "(and (and a (or b c)) (not client-side))",
        ),
        ("a AND b OR c", "(or (and a b) c)"),
        ("a AND b OR c NOT d", "(or (and a b) (and c (not d)))"),
        ("a AND b OR c AND NOT d", "(or (and a b) (and c (not d)))"),
        ("123 and 456", "(and 123 456)"),
        ("test@example.com and file.txt", "(and test@example.com file.txt)"),
        ("https://example.com/foo/bar", "https://example.com/foo/bar"),
        (
            "https://github.com or https://gitlab.com",
            "(or https://github.com https://gitlab.com)",
        ),
        ("android and notification", "(and android notification)"),
        ("android notarization", "(and android notarization)"),
        // Phrases.
        (r#""good and bad""#, r#""good and bad""#),
        (r#"'hello world'"#, r#""hello world""#),
        (r#""good and bad" or programming"#, r#"(or "good and bad" programming)"#),
        (
            r#"programming and not "bad practices""#,
            r#"(and programming (not "bad practices"))"#,
        ),
        (
            r#"("good morning" or "good evening") and coffee"#,
            r#"(and (or "good morning" "good evening") coffee)"#,
        ),
        (r#""say \"hello\"""#, r#""say \"hello\"""#),
        (r#"'don\'t worry'"#, r#""don't worry""#),
        (r#""a\nb""#, r#""a\nb""#),
        (r#""a\qb""#, r#""aqb""#),
        (r#""unclosed quote"#, r#""unclosed quote""#),
        (r#"'!unread and !untagged'"#, r#""!unread and !untagged""#),
        // Tags and keywords.
        ("#python", "#python"),
        ("#Machine-Learning", "#machine-learning"),
        ("#Go !UNREAD", "(and #go !unread)"),
        ("not #x", "(not #x)"),
        ("#frontend or #backend", "(or #frontend #backend)"),
        (
            "(#frontend or #backend) and javascript",
            "(and (or #frontend #backend) javascript)",
        ),
        ("!unread and !untagged", "(and !unread !untagged)"),
        ("not !unread", "(not !unread)"),
        (
            r#""machine learning" and #python"#,
            r#"(and "machine learning" #python)"#,
        ),
        ("Hello #Tag", "(and Hello #tag)"),
        // Lone # and ! are dropped.
        ("#", ""),
        ("# ", ""),
        ("!", ""),
        ("python # and django", "(and python django)"),
        // Implicit AND.
        ("python machine learning", "(and (and python machine) learning)"),
        ("tutorial #python", "(and tutorial #python)"),
        (
            r#""deep learning" #python tutorial"#,
            r#"(and (and "deep learning" #python) tutorial)"#,
        ),
        (
            "python tutorial or java guide",
            "(or (and python tutorial) (and java guide))",
        ),
        ("a or b c", "(or a (and b c))"),
        ("not deprecated tutorial", "(and (not deprecated) tutorial)"),
        (
            "python tutorial not deprecated",
            "(and (and python tutorial) (not deprecated))",
        ),
        ("(python tutorial) or java", "(or (and python tutorial) java)"),
        (
            "machine learning and (python or r) tutorial #beginner",
            "(and (and (and (and machine learning) (or python r)) tutorial) #beginner)",
        ),
        (
            "frontend and (react or vue or angular) and not jquery",
            "(and (and frontend (or (or react vue) angular)) (not jquery))",
        ),
        // Terms split at special characters.
        ("foo#bar", "(and foo #bar)"),
        ("foo(bar)", "(and foo bar)"),
        ("  a   and    b  ", "(and a b)"),
    ];

    for (query, expected) in cases {
        assert_eq!(canonical(query), expected, "parse({query:?})");
    }
}

#[test]
fn empty_queries_are_none() {
    for query in ["", "  \t\n", "#", "!"] {
        assert_eq!(parse(query), Ok(None), "parse({query:?})");
    }
}

#[test]
fn the_tree_has_the_expected_shape() {
    assert_eq!(
        parse("#Go !UNREAD"),
        Ok(Some(Expr::And(
            Box::new(Expr::Tag("go".into())),
            Box::new(Expr::Keyword("unread".into()))
        )))
    );
    assert_eq!(
        parse(r#"a or "b c""#),
        Ok(Some(Expr::Or(
            Box::new(term("a")),
            Box::new(Expr::Term {
                text: "b c".into(),
                phrase: true
            })
        )))
    );
    assert_eq!(parse("not #x"), Ok(Some(Expr::Not(Box::new(Expr::Tag("x".into()))))));
}

#[test]
fn terms_keep_their_case() {
    assert_eq!(parse("API"), Ok(Some(term("API"))));
}

#[test]
fn malformed_queries_report_what_and_where() {
    let cases = [
        ("(a and b", "expected ')' but found end of query", 8),
        ("a and b)", "unexpected ')'", 7),
        ("()", "unexpected ')'", 1),
        ("and", "unexpected 'and'", 0),
        ("a and", "unexpected end of query", 5),
        ("a and or b", "unexpected 'or'", 6),
        ("not", "unexpected end of query", 3),
        ("a or", "unexpected end of query", 4),
        ("  (a", "expected ')' but found end of query", 2),
    ];

    for (query, message, position) in cases {
        assert_eq!(
            parse(query),
            Err(SyntaxError {
                message: message.to_owned(),
                position
            }),
            "parse({query:?})"
        );
    }

    assert_eq!(
        parse("(a").unwrap_err().to_string(),
        "expected ')' but found end of query at position 2"
    );
}

#[test]
fn positions_count_characters_not_bytes() {
    assert_eq!(parse("é )").unwrap_err().position, 2);
}
