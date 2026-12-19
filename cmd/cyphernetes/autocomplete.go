package main

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

type CyphernetesCompleter struct{}

var (
	kindPrefix  = regexp.MustCompile(`\(\s*\w+\s*:\s*(\w+)$`)
	kindBinding = regexp.MustCompile(`\(\s*(\w+)\s*:\s*([\w.-]+)`)
	fieldClause = regexp.MustCompile(`(?i)\b(return|set|where)\s`)
	arrayIndex  = regexp.MustCompile(`\[\d*\]`)
)

func (c *CyphernetesCompleter) Do(line []rune, pos int) ([][]rune, int) {
	lineStr := string(line[:pos])
	lastWord := lineStr[strings.LastIndexAny(lineStr, " \t\r\n,")+1:]
	if lastWord == "" {
		return nil, 0
	}

	options := make(map[string]bool)
	if match := kindPrefix.FindStringSubmatch(lineStr); match != nil {
		prefix := strings.ToLower(match[1])
		for _, kind := range getResourceKinds() {
			if strings.HasPrefix(strings.ToLower(kind), prefix) {
				options[kind[len(prefix):]] = true
			}
		}
	} else if isJSONPathContext(lineStr, lastWord) {
		identifier, path, _ := strings.Cut(lastWord, ".")
		kind := getKindForIdentifier(lineStr, identifier)
		if kind == "" || executor == nil {
			return nil, len(lastWord)
		}
		description, err := executor.Describe(kind)
		if err != nil {
			return nil, len(lastWord)
		}
		// Match both schema arrays and typed indexes using Cyphernetes wildcard syntax.
		path = arrayIndex.ReplaceAllString(path, "[*]")
		for _, field := range description.Fields {
			rest, ok := strings.CutPrefix(strings.ReplaceAll(field, "[]", "[*]"), path)
			if !ok {
				continue
			}
			next, _, nested := strings.Cut(rest, ".")
			if nested {
				next += "."
			}
			options[next] = true
		}
		// Prefer the traversable path over its bare parent.
		for suffix := range options {
			if options[suffix+"."] || options[suffix+"[*]."] {
				delete(options, suffix)
			}
		}
	} else {
		prefix := strings.ToLower(lastWord)
		if isMacroContext(lineStr) {
			for _, macro := range getMacros() {
				if name := ":" + macro; strings.HasPrefix(name, prefix) {
					options[name[len(prefix):]] = true
				}
			}
		} else {
			for _, keyword := range []string{"match", "where", "return", "set", "delete", "create", "as", "sum", "count", "in", "contains"} {
				if suffix, ok := strings.CutPrefix(keyword, prefix); ok {
					options[suffix] = true
				}
			}
		}
	}

	delete(options, "")
	var suggestions [][]rune
	for _, suffix := range slices.Sorted(maps.Keys(options)) {
		suggestions = append(suggestions, []rune(suffix))
	}
	return suggestions, len(lastWord)
}

func isMacroContext(line string) bool {
	regex := regexp.MustCompile(`^:\w+$`)
	return regex.MatchString(line)
}

func getMacros() []string {
	loadMacros()
	macros := []string{}
	for _, macro := range macroManager.Macros {
		macros = append(macros, macro.Name)
	}
	return macros
}

func getKindForIdentifier(line string, identifier string) string {
	var kind string
	for _, match := range kindBinding.FindAllStringSubmatch(line, -1) {
		if match[1] == identifier {
			kind = match[2]
		}
	}
	return kind
}

func getResourceKinds() []string {
	if executor == nil {
		return nil
	}
	if p, ok := executor.Provider().(interface{ GetKnownResourceKinds() []string }); ok {
		return p.GetKnownResourceKinds()
	}
	return nil
}

func isJSONPathContext(line, lastWord string) bool {
	return strings.Contains(lastWord, ".") && fieldClause.MatchString(line)
}
