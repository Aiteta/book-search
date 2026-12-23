package stage

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// Str decodes a JSON string (or a number, as text); "" otherwise.
func Str(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return ""
	}
	switch raw[0] {
	case '"':
		var s string
		if json.Unmarshal(raw, &s) == nil {
			return strings.TrimSpace(s)
		}
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return string(raw)
	case '{':
		// {"type": "/type/text", "value": "..."}
		var v struct {
			Value json.RawMessage `json:"value"`
		}
		if json.Unmarshal(raw, &v) == nil {
			return Str(v.Value)
		}
	}
	return ""
}

// Int decodes a JSON number or numeric string; 0 otherwise.
func Int(raw json.RawMessage) int {
	s := Str(raw)
	if s == "" {
		return 0
	}
	if i := strings.IndexByte(s, '.'); i >= 0 {
		s = s[:i]
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return n
}

// Strs decodes an array of strings, skipping other values. A bare string gives one item.
func Strs(raw json.RawMessage) []string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	if raw[0] != '[' {
		if s := Str(raw); s != "" {
			return []string{s}
		}
		return nil
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	out := make([]string, 0, len(items))
	for _, it := range items {
		if s := Str(it); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Ref is {"key": "..."}.
type Ref struct {
	Key string `json:"key"`
}

// Refs decodes [{"key": ...}] leniently.
func Refs(raw json.RawMessage) []string {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []string
	for _, it := range items {
		var r Ref
		if json.Unmarshal(it, &r) == nil && r.Key != "" {
			out = append(out, r.Key)
		}
	}
	return out
}

// Ints decodes an array of integers leniently.
func Ints(raw json.RawMessage) []int64 {
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return nil
	}
	var out []int64
	for _, it := range items {
		if n := Int(it); n != 0 {
			out = append(out, int64(n))
		}
	}
	return out
}

// JoinSubjects stores a string list as one text value separated by U+001F.
func JoinSubjects(ss []string) string { return strings.Join(ss, "\x1f") }

// SplitSubjects reverses JoinSubjects.
func SplitSubjects(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\x1f")
}
