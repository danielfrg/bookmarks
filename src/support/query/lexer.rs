#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(super) enum Kind {
    Term,
    Phrase,
    Tag,
    Keyword,
    And,
    Or,
    Not,
    LeftParen,
    RightParen,
    End,
}

#[derive(Clone, Debug)]
pub(super) struct Token {
    pub kind: Kind,
    pub value: String,
    /// Character offset in the trimmed query.
    pub position: usize,
}

/// Tokenizes a query leniently: a lone "#" or "!" is dropped, an unclosed quote runs to the end of
/// the input, and a bare word stops at any of `( ) " ' # !`. The last token is always `Kind::End`.
pub(super) fn lex(query: &str) -> Vec<Token> {
    let chars: Vec<char> = query.trim().chars().collect();
    let mut tokens = Vec::new();
    let mut index = 0;

    while index < chars.len() {
        if chars[index].is_whitespace() {
            index += 1;
            continue;
        }

        let start = index;
        match chars[index] {
            '(' => {
                tokens.push(token(Kind::LeftParen, "(", start));
                index += 1;
            }
            ')' => {
                tokens.push(token(Kind::RightParen, ")", start));
                index += 1;
            }
            quote @ ('"' | '\'') => {
                index += 1;
                let mut phrase = String::new();
                while index < chars.len() && chars[index] != quote {
                    if chars[index] != '\\' {
                        phrase.push(chars[index]);
                        index += 1;
                        continue;
                    }
                    index += 1;
                    if let Some(&escaped) = chars.get(index) {
                        phrase.push(match escaped {
                            'n' => '\n',
                            't' => '\t',
                            'r' => '\r',
                            other => other,
                        });
                        index += 1;
                    }
                }
                if index < chars.len() {
                    index += 1;
                }
                tokens.push(token(Kind::Phrase, phrase, start));
            }
            sigil @ ('#' | '!') => {
                index += 1;
                let name = take_while(&chars, &mut index, |c| !c.is_whitespace() && !"()\"'".contains(c));
                if !name.is_empty() {
                    let kind = if sigil == '#' { Kind::Tag } else { Kind::Keyword };
                    tokens.push(token(kind, name, start));
                }
            }
            _ => {
                let word = take_while(&chars, &mut index, |c| !c.is_whitespace() && !"()\"'#!".contains(c));
                let kind = match word.to_lowercase().as_str() {
                    "and" => Kind::And,
                    "or" => Kind::Or,
                    "not" => Kind::Not,
                    _ => Kind::Term,
                };
                tokens.push(token(kind, word, start));
            }
        }
    }

    tokens.push(token(Kind::End, "", chars.len()));

    tokens
}

fn token(kind: Kind, value: impl Into<String>, position: usize) -> Token {
    Token {
        kind,
        value: value.into(),
        position,
    }
}

fn take_while(chars: &[char], index: &mut usize, keep: impl Fn(char) -> bool) -> String {
    let start = *index;
    while *index < chars.len() && keep(chars[*index]) {
        *index += 1;
    }

    chars[start..*index].iter().collect()
}
