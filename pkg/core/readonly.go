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
	if err := validateReadOnly(ast); err != nil {
		return nil, err
	}
	return ast, nil
}

func validateReadOnly(ast *Expression) error {
	if ast == nil || len(ast.Clauses) == 0 {
		return fmt.Errorf("empty query")
	}
	if len(ast.Contexts) != 0 {
		return fmt.Errorf("IN cannot switch contexts in a read-only query")
	}
	for _, clause := range ast.Clauses {
		switch clause.(type) {
		case *MatchClause, *ReturnClause:
		default:
			return fmt.Errorf("read-only queries only support MATCH and RETURN")
		}
	}
	return nil
}
