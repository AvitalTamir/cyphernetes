package main

import (
	"net/http/httptest"
	"net/url"
	"reflect"
	"strconv"
	"testing"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
	"github.com/gin-gonic/gin"
)

func TestAutocompleteUsesActiveProvider(t *testing.T) {
	p, err := manifest.Parse([]byte(`apiVersion: v1
kind: Pod
metadata: {name: web}
spec: {nodeName: worker, containers: [{name: web, image: nginx}]}
status: {phase: Running}`))
	if err != nil {
		t.Fatal(err)
	}
	old := executor
	defer func() { executor = old }()
	executor, err = core.NewQueryExecutor(p)
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	setupAPIRoutes(router, "", "")
	autocomplete := func(query string) string {
		return "/api/autocomplete?query=" + url.QueryEscape(query) + "&position=" + strconv.Itoa(len([]rune(query)))
	}
	for path, want := range map[string]string{
		"/api/convert-resource-name?name=po":                          `{"singular":"pods"}`,
		autocomplete("MATCH (p:podt"):                                 `{"suggestions":["emplates"]}`,
		autocomplete("MATCH (p:Podt"):                                 `{"suggestions":["emplates"]}`,
		autocomplete("MATCH (p:Pod) RETURN p."):                       `{"suggestions":["apiVersion","kind","metadata.","spec.","status."]}`,
		autocomplete("match (p: pod)\nreturn p.spec."):                `{"suggestions":["containers[*].","nodeName"]}`,
		autocomplete("MATCH (p:Pod) RETURN p.metadata.name"):          `{"suggestions":["space"]}`,
		autocomplete("MATCH (p:Pod) RETURN p.status.phase"):           `{"suggestions":[]}`,
		autocomplete("MATCH (p:Pod) RETURN p.spec.containers["):       `{"suggestions":["*]."]}`,
		autocomplete("MATCH (p:Pod) RETURN p.spec.containers[0].im"):  `{"suggestions":["age"]}`,
		autocomplete("MATCH (p:Pod) RETURN p.spec.containers[*]."):    `{"suggestions":["image","name"]}`,
		autocomplete("MATCH (p:Pod {name: 'café'}) RETURN p.status."): `{"suggestions":["phase"]}`,
		autocomplete("MATCH (p:po) RETURN p.spec.no"):                 `{"suggestions":["deName"]}`,
	} {
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 200 || w.Body.String() != want {
			t.Errorf("%s returned %d %s, expected %s", path, w.Code, w.Body, want)
		}
	}
}

func TestCyphernetesCompleterDo(t *testing.T) {
	completer := &CyphernetesCompleter{}

	tests := []struct {
		name     string
		input    string
		pos      int
		expected []string
		length   int
	}{
		{
			name:     "Empty input",
			input:    "",
			pos:      0,
			expected: []string{},
			length:   0,
		},
		{
			name:     "Keyword suggestion",
			input:    "mat",
			pos:      3,
			expected: []string{"ch"},
			length:   3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			suggestions, length := completer.Do([]rune(tt.input), tt.pos)

			// Convert [][]rune to []string for easier comparison
			gotSuggestions := make([]string, len(suggestions))
			for i, s := range suggestions {
				gotSuggestions[i] = string(s)
			}

			if !reflect.DeepEqual(gotSuggestions, tt.expected) {
				t.Errorf("Expected suggestions %v, but got %v", tt.expected, gotSuggestions)
			}

			if length != tt.length {
				t.Errorf("Expected length %d, but got %d", tt.length, length)
			}
		})
	}
}

func TestIsMacroContext(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected bool
	}{
		{"Macro context", ":getpo", true},
		{"Not macro context", "MATCH (n:Pod)", false},
		{"Empty string", "", false},
		{"Colon only", ":", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := isMacroContext(tt.input)
			if result != tt.expected {
				t.Errorf("Expected %v, but got %v", tt.expected, result)
			}
		})
	}
}

func TestGetKindForIdentifier(t *testing.T) {
	tests := []struct {
		name       string
		line       string
		identifier string
		expected   string
	}{
		{"Simple case", "MATCH (p:Pod)", "p", "Pod"},
		{"Latest binding", "MATCH (p:Service) RETURN p; MATCH (p:Pod) /* a; b */ RETURN p.", "p", "Pod"},
		{"Multiple identifiers", "MATCH (p:Pod), (d:Deployment)", "d", "Deployment"},
		{"No match", "MATCH (p:Pod)", "x", ""},
		{"Empty line", "", "p", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getKindForIdentifier(tt.line, tt.identifier)
			if result != tt.expected {
				t.Errorf("Expected %q, but got %q", tt.expected, result)
			}
		})
	}
}

func TestIsJSONPathContext(t *testing.T) {
	for _, tt := range []struct {
		line, lastWord string
		expected       bool
	}{
		{"RETURN p.met", "p.met", true},
		{"MATCH (p:Pod)", "Pod", false},
		{"", "", false},
		{"SET p.metadata.name", "p.metadata.name", true},
		{"WHERE p.metadata.name", "p.metadata.name", true},
	} {
		if got := isJSONPathContext(tt.line, tt.lastWord); got != tt.expected {
			t.Errorf("isJSONPathContext(%q, %q) = %t, want %t", tt.line, tt.lastWord, got, tt.expected)
		}
	}
}

// Mock structures and functions

type MockMacroManager struct {
	Macros map[string]*Macro
}

func (m *MockMacroManager) AddMacro(macro *Macro, overwrite bool) {
	m.Macros[macro.Name] = macro
}

func (m *MockMacroManager) ExecuteMacro(name string, args []string) ([]string, error) {
	return nil, nil
}

func (m *MockMacroManager) LoadMacrosFromFile(filename string) error {
	return nil
}

func (m *MockMacroManager) LoadMacrosFromString(name, content string) error {
	return nil
}
