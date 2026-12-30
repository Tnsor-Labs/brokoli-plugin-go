// Package config reads the config of a node. A value that was filled in from a
// parameter is a text, whatever its type should be, and when a pipeline is
// validated it still is a reference such as ${param.size}.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Text is a text, or a number or true written without quotes.
type Text string

// UnmarshalJSON takes any value that is not an object or a list.
func (t *Text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) != nil {
		if b[0] == '{' || b[0] == '[' {
			return fmt.Errorf("%s is not a text", b)
		}
		s = string(b)
	}
	*t = Text(s)
	return nil
}

// Number is a whole number. It is 0 for a reference.
type Number int

// UnmarshalJSON takes a number, also as a text.
func (n *Number) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if IsReference(s) || s == "" || s == "null" {
		return nil
	}
	i, err := strconv.Atoi(s)
	if err != nil {
		return fmt.Errorf("%s is not a whole number", b)
	}
	*n = Number(i)
	return nil
}

// Flag is true or false. It is false for a reference.
type Flag bool

// UnmarshalJSON takes true or false, also as a text.
func (f *Flag) UnmarshalJSON(b []byte) error {
	switch s := strings.Trim(string(b), `"`); {
	case s == "true":
		*f = true
	case s != "false" && s != "" && s != "null" && !IsReference(s):
		return fmt.Errorf("%s is not true or false", b)
	}
	return nil
}

// IsReference reports whether s has a part that is not filled in yet.
func IsReference(s string) bool { return strings.Contains(s, "${") }

// OneOf reports whether value is allowed, or may be once it is filled in.
func OneOf(value string, allowed ...string) bool {
	return slices.Contains(allowed, value) || IsReference(value)
}

// The host's own settings of a node are in its config too.
var hostSettings = []string{"timeout", "max_retries", "retry_delay", "retry_backoff", "pool", "execution", "connections"}

// Decode reads a config and refuses a setting that it does not have, which
// would otherwise be ignored.
func Decode(raw json.RawMessage, into any) error {
	var settings map[string]json.RawMessage
	if err := json.Unmarshal(raw, &settings); err != nil {
		return fmt.Errorf("the config of the step: %w", err)
	}
	for _, name := range hostSettings {
		delete(settings, name)
	}
	rest, err := json.Marshal(settings)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(rest))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("the config of the step: %s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

// Restore reads the state that a step left when it began to wait, if it did.
func Restore(state json.RawMessage, into any) error {
	if len(state) == 0 {
		return nil
	}
	if err := json.Unmarshal(state, into); err != nil {
		return fmt.Errorf("the state of the last look: %w", err)
	}
	return nil
}
