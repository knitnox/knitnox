package engine

import (
	"encoding/json"
	"strings"
)

// Small helpers shared by the built-in tools.

// parseArgs reads a tool call's arguments. It returns "" when they fit, or a
// sentence for the model saying what was wrong.
func parseArgs(raw json.RawMessage, into any) string {
	if len(raw) == 0 {
		return ""
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return "Error: arguments did not match the tool's schema: " + err.Error()
	}
	return ""
}

// oneLine puts a text on one line of at most n characters.
func oneLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	if s == "" {
		return "(nothing)"
	}
	return s
}

func clipText(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…[truncated]"
	}
	return s
}
