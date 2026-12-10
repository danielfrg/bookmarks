use super::lexer::{Kind, Token, lex};
use super::{Expr, SyntaxError};

/// Parses a search query. An empty query, or one that lexes to nothing (such as "#"), is `None`.
pub fn parse(query: &str) -> Result<Option<Expr>, SyntaxError> {
    let mut parser = Parser {
        tokens: lex(query),
        index: 0,
    };
    if parser.tokens.len() == 1 {
        return Ok(None);
    }

    let expr = parser.or()?;
    if parser.current().kind != Kind::End {
        return Err(parser.unexpected());
    }

    Ok(Some(expr))
}

struct Parser {
    tokens: Vec<Token>,
    index: usize,
}

impl Parser {
    fn or(&mut self) -> Result<Expr, SyntaxError> {
        let mut left = self.and()?;
        while self.current().kind == Kind::Or {
            self.advance();
            left = Expr::Or(Box::new(left), Box::new(self.and()?));
        }

        Ok(left)
    }

    fn and(&mut self) -> Result<Expr, SyntaxError> {
        let mut left = self.not()?;
        loop {
            match self.current().kind {
                Kind::And => self.advance(),
                // Adjacent operands are an implicit AND...
                Kind::Term | Kind::Phrase | Kind::Tag | Kind::Keyword | Kind::LeftParen | Kind::Not => {}
                _ => return Ok(left),
            }
            left = Expr::And(Box::new(left), Box::new(self.not()?));
        }
    }

    fn not(&mut self) -> Result<Expr, SyntaxError> {
        if self.current().kind != Kind::Not {
            return self.primary();
        }
        self.advance();

        Ok(Expr::Not(Box::new(self.not()?)))
    }

    fn primary(&mut self) -> Result<Expr, SyntaxError> {
        let token = self.current().clone();
        let expr = match token.kind {
            Kind::Term => Expr::Term {
                text: token.value,
                phrase: false,
            },
            Kind::Phrase => Expr::Term {
                text: token.value,
                phrase: true,
            },
            Kind::Tag => Expr::Tag(token.value.to_lowercase()),
            Kind::Keyword => Expr::Keyword(token.value.to_lowercase()),
            Kind::LeftParen => {
                self.advance();
                let inner = self.or()?;
                if self.current().kind != Kind::RightParen {
                    return Err(SyntaxError {
                        message: format!("expected ')' but found {}", describe(self.current())),
                        position: self.current().position,
                    });
                }
                inner
            }
            _ => return Err(self.unexpected()),
        };
        self.advance();

        Ok(expr)
    }

    fn current(&self) -> &Token {
        &self.tokens[self.index]
    }

    fn advance(&mut self) {
        if self.index < self.tokens.len() - 1 {
            self.index += 1;
        }
    }

    fn unexpected(&self) -> SyntaxError {
        SyntaxError {
            message: format!("unexpected {}", describe(self.current())),
            position: self.current().position,
        }
    }
}

fn describe(token: &Token) -> String {
    match token.kind {
        Kind::End => "end of query".to_owned(),
        Kind::Tag => format!("'#{}'", token.value),
        Kind::Keyword => format!("'!{}'", token.value),
        Kind::Phrase => "quoted phrase".to_owned(),
        _ => format!("'{}'", token.value),
    }
}
