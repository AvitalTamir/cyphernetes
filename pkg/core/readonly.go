package core

import (
	"fmt"
	"strings"
)

// ParseReadOnly accepts a single query against the caller's provider.
// IN would select a different provider from the process-wide context cache.
func ParseReadOnly(query string) (*Expression, error) {
	ast, err := ParseQuery(strings.TrimSuffix(strings.TrimSpace(query), ";"))
	if err != nil {
		return nil, err
	}
	if len(ast.Contexts) != 0 {
		return nil, fmt.Errorf("IN cannot switch contexts in a read-only query")
	}
	for _, clause := range ast.Clauses {
		switch clause.(type) {
		case *MatchClause, *ReturnClause:
		default:
			return nil, fmt.Errorf("read-only queries only support MATCH and RETURN")
		}
	}
	return ast, nil
}
