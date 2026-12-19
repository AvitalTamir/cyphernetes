package main

import (
	"regexp"
	"sort"
	"strings"
)

type CyphernetesCompleter struct{}

func (c *CyphernetesCompleter) Do(line []rune, pos int) ([][]rune, int) {
	var suggestions [][]rune
	lineStr := string(line[:pos])
	if len(lineStr) < 1 {
		return suggestions, 0
	}

	words := strings.Fields(lineStr)
	var lastWord string
	if len(words) > 0 {
		lastWord = words[len(words)-1]
		prefix := strings.ToLower(lastWord)
		resourceKindIdentifierRegex := regexp.MustCompile(`(\(\w+:\w+$|\)->\(\w+:\w+$)`)
		if resourceKindIdentifierRegex.MatchString(lastWord) {
			var identifier string
			if strings.Contains(lastWord, ")->") {
				parts := strings.Split(lastWord, ")->")
				identifier = strings.SplitAfter(parts[len(parts)-1], ":")[1]
			} else {
				identifier = strings.SplitAfter(lastWord, ":")[1]
			}
			for _, kind := range getResourceKinds() {
				if strings.HasPrefix(kind, identifier) {
					suggestion := kind[len(identifier):]
					suggestions = append(suggestions, []rune(suggestion))
				}
			}
		} else if isJSONPathContext(lineStr, pos, lastWord) {
			identifier := strings.Split(lastWord, ".")[0]
			kind := getKindForIdentifier(lineStr, identifier)
			if kind == "" || executor == nil {
				return nil, len(lastWord)
			}
			description, err := executor.Describe(kind)
			matchedWord := strings.Replace(lastWord, identifier, "$", 1)
			if err == nil {
				currentLevelSuggestions := make(map[string]bool)
				for _, node := range description.Fields {
					node = "$." + node
					if strings.HasPrefix(node, matchedWord) {
						fullPath := strings.TrimPrefix(node[len(matchedWord):], ".")
						parts := strings.Split(fullPath, ".")
						if len(parts) > 0 {
							suggestion := parts[0]
							if len(parts) > 1 {
								suggestion += "."
							}
							if suggestion == "" {
								suggestions = append(suggestions, []rune("."))
								break
							}
							currentLevelSuggestions[suggestion] = true
						}
					}
				}

				var sortedSuggestions []string
				for suggestion := range currentLevelSuggestions {
					sortedSuggestions = append(sortedSuggestions, suggestion)
				}
				sort.Strings(sortedSuggestions)

				filteredSuggestions := make([]string, 0, len(sortedSuggestions))
				suggestionMap := make(map[string]bool)

				for _, suggestion := range sortedSuggestions {
					if strings.HasSuffix(suggestion, ".") {
						suggestionMap[strings.TrimSuffix(suggestion, ".")] = true
					}
					if strings.HasSuffix(suggestion, "[].") {
						suggestionMap[strings.TrimSuffix(suggestion, "[].")] = true
					}
				}

				for _, suggestion := range sortedSuggestions {
					if !strings.HasSuffix(suggestion, ".") && suggestionMap[suggestion] {
						continue
					}
					filteredSuggestions = append(filteredSuggestions, suggestion)
				}

				for _, suggestion := range filteredSuggestions {
					suggestions = append(suggestions, []rune(suggestion))
				}
			}
		} else if isMacroContext(lineStr) {
			macros := getMacros()
			for _, macro := range macros {
				macro = ":" + macro
				if strings.HasPrefix(macro, prefix) {
					suggestion := macro[len(prefix):]
					suggestions = append(suggestions, []rune(suggestion))
				}
			}
		} else {
			keywords := []string{"match", "where", "return", "set", "delete", "create", "as", "sum", "count", "in", "contains"}
			for _, k := range keywords {
				if strings.HasPrefix(k, prefix) {
					suggestion := k[len(prefix):]
					suggestions = append(suggestions, []rune(suggestion))
				}
			}
		}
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
	regex := regexp.MustCompile(`\((\w+):([\w.-]+)`)
	for _, match := range regex.FindAllStringSubmatch(line, -1) {
		if match[1] == identifier {
			return match[2]
		}
	}
	return ""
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

func isJSONPathContext(line string, pos int, lastWord string) bool {
	regex := regexp.MustCompile(`(?i)(return|set|where)(\s+.*)(,|$)`)
	matches := regex.FindAllStringSubmatchIndex(line, -1)
	for _, match := range matches {
		wordRegex := regexp.MustCompile(`\w+\.|\$\.\w+\.|\$\.\w+\.(\w)|\w+\.(\w+)`)
		if wordRegex.MatchString(lastWord) {
			if pos > match[2] && ((pos == len(line) && len(line) > 20) || pos < match[3]) {
				return true
			}
		}
	}
	return false
}
