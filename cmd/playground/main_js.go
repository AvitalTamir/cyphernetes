//go:build js && wasm

// The playground runs the Go engine in a browser worker. It has no API client.
package main

import (
	"encoding/json"
	"fmt"
	"syscall/js"

	"github.com/avitaltamir/cyphernetes/pkg/core"
	"github.com/avitaltamir/cyphernetes/pkg/provider/manifest"
)

func run(yaml, query string) (core.QueryResult, error) {
	ast, err := core.ParseReadOnly(query)
	if err != nil {
		return core.QueryResult{}, err
	}
	p, err := manifest.Parse([]byte(yaml))
	if err != nil {
		return core.QueryResult{}, err
	}
	q, err := core.NewQueryExecutor(p)
	if err != nil {
		return core.QueryResult{}, err
	}
	return q.Execute(ast, "")
}

func failure(err any) string {
	data, _ := json.Marshal(map[string]string{"error": fmt.Sprint(err)})
	return string(data)
}

func main() {
	js.Global().Set("cyphernetesQuery", js.FuncOf(func(_ js.Value, args []js.Value) (out any) {
		// A bad input should not kill the worker and lose the editor state.
		defer func() {
			if err := recover(); err != nil {
				out = failure(err)
			}
		}()
		result, err := run(args[0].String(), args[1].String())
		if err != nil {
			return failure(err)
		}
		data, err := json.Marshal(result)
		if err != nil {
			return failure(err)
		}
		return string(data)
	}))
	select {}
}
