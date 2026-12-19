package core

import "strings"

// SplitMode separates a leading EXPLAIN, skipping whitespace and comments.
func SplitMode(input string) (mode, query string) {
	lexer := NewLexer(input)
	first := lexer.NextToken()
	if first.Type == IDENT && strings.EqualFold(first.Literal, "EXPLAIN") {
		return "EXPLAIN", strings.TrimSpace(input[lexer.s.Pos().Offset:])
	}
	return "", input
}
