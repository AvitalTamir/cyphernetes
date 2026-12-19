package core

import "strings"

// SplitMode separates a leading EXPLAIN or WATCH, skipping whitespace and comments.
func SplitMode(input string) (mode, query string) {
	lexer := NewLexer(input)
	first := lexer.NextToken()
	if first.Type == IDENT {
		mode = strings.ToUpper(first.Literal)
		if mode == "EXPLAIN" || mode == "WATCH" {
			return mode, strings.TrimSpace(input[lexer.s.Pos().Offset:])
		}
	}
	return "", input
}
