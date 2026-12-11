package query

import (
	"fmt"
	"strings"
)

// Parse parses a search query. An empty query, or one that lexes to nothing (such as "#"), is nil.
func Parse(query string) (Expr, error) {
	p := parser{tokens: lex(query)}
	if len(p.tokens) == 1 {
		return nil, nil
	}

	expr, err := p.or()
	if err != nil {
		return nil, err
	}
	if p.current().kind != endToken {
		return nil, p.unexpected()
	}

	return expr, nil
}

type parser struct {
	tokens []token
	index  int
}

func (p *parser) or() (Expr, error) {
	left, err := p.and()
	if err != nil {
		return nil, err
	}

	for p.current().kind == orToken {
		p.advance()
		right, err := p.and()
		if err != nil {
			return nil, err
		}
		left = Or{Left: left, Right: right}
	}

	return left, nil
}

func (p *parser) and() (Expr, error) {
	left, err := p.not()
	if err != nil {
		return nil, err
	}

	for {
		switch p.current().kind {
		case andToken:
			p.advance()
		// Adjacent operands are an implicit AND...
		case termToken, phraseToken, tagToken, keywordToken, leftParenToken, notToken:
		default:
			return left, nil
		}

		right, err := p.not()
		if err != nil {
			return nil, err
		}
		left = And{Left: left, Right: right}
	}
}

func (p *parser) not() (Expr, error) {
	if p.current().kind != notToken {
		return p.primary()
	}
	p.advance()

	inner, err := p.not()
	if err != nil {
		return nil, err
	}

	return Not{Inner: inner}, nil
}

func (p *parser) primary() (Expr, error) {
	token := p.current()

	var expr Expr
	switch token.kind {
	case termToken:
		expr = Term{Text: token.value}
	case phraseToken:
		expr = Term{Text: token.value, Phrase: true}
	case tagToken:
		expr = Tag{Name: strings.ToLower(token.value)}
	case keywordToken:
		expr = Keyword{Name: strings.ToLower(token.value)}
	case leftParenToken:
		p.advance()
		inner, err := p.or()
		if err != nil {
			return nil, err
		}
		if p.current().kind != rightParenToken {
			return nil, &SyntaxError{
				Message:  fmt.Sprintf("expected ')' but found %s", describe(p.current())),
				Position: p.current().position,
			}
		}
		expr = inner
	default:
		return nil, p.unexpected()
	}
	p.advance()

	return expr, nil
}

func (p *parser) current() token {
	return p.tokens[p.index]
}

func (p *parser) advance() {
	if p.index < len(p.tokens)-1 {
		p.index++
	}
}

func (p *parser) unexpected() *SyntaxError {
	return &SyntaxError{
		Message:  "unexpected " + describe(p.current()),
		Position: p.current().position,
	}
}

func describe(token token) string {
	switch token.kind {
	case endToken:
		return "end of query"
	case tagToken:
		return fmt.Sprintf("'#%s'", token.value)
	case keywordToken:
		return fmt.Sprintf("'!%s'", token.value)
	case phraseToken:
		return "quoted phrase"
	default:
		return fmt.Sprintf("'%s'", token.value)
	}
}
