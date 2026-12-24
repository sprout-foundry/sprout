//go:build darwin && arm64 && cgo

package localmodel

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
)

// marshalArgsInOrder encodes parsed tool-call arguments with their keys in
// the order the model wrote them, so a restored turn can render the call
// as generated. Keys missing from order follow, sorted.
func marshalArgsInOrder(args map[string]interface{}, order []string) string {
	keys := append([]string(nil), order...)
	var rest []string
	for k := range args {
		if !containsKey(order, k) {
			rest = append(rest, k)
		}
	}
	sort.Strings(rest)
	keys = append(keys, rest...)

	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, err := json.Marshal(args[k])
		if err != nil {
			vb = []byte("null")
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.String()
}

func containsKey(keys []string, k string) bool {
	for _, x := range keys {
		if x == k {
			return true
		}
	}
	return false
}

// argsInOrder decodes a tool call's JSON arguments, returning the top-level
// keys in the order they appear.
func argsInOrder(raw string) ([]string, map[string]interface{}, bool) {
	dec := json.NewDecoder(strings.NewReader(raw))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, nil, false
	}
	var keys []string
	args := map[string]interface{}{}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, nil, false
		}
		k, ok := tok.(string)
		if !ok {
			return nil, nil, false
		}
		var v interface{}
		if err := dec.Decode(&v); err != nil {
			return nil, nil, false
		}
		if _, seen := args[k]; !seen {
			keys = append(keys, k)
		}
		args[k] = v
	}
	return keys, args, true
}
