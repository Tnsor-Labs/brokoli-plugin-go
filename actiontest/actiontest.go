// Package actiontest plays the server for the tests of a step.
package actiontest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Tnsor-Labs/brokoli-plugin-go/action"
)

// Attempt is one attempt at a node. Each look is made by a new step from the
// state that the last one left, as if it were a new process, unless Stays is
// set.
type Attempt struct {
	Request *action.Request
	State   json.RawMessage
	Waited  []string // what it said that it waits for
	Stays   bool     // one step makes all looks, as when it cannot wait

	t    testing.TB
	open action.Open
	step action.Step
	out  bytes.Buffer
}

var attempts atomic.Int64

// New is an attempt at a node with this config, which names the connection
// "test" in its conn_id.
func New(t testing.TB, open action.Open, connection action.Connection, config map[string]any) *Attempt {
	t.Helper()
	settings := map[string]any{"conn_id": "test"}
	for name, value := range config {
		settings[name] = value
	}
	raw, err := json.Marshal(settings)
	if err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%s:%d:%d", t.Name(), time.Now().UnixNano(), attempts.Add(1))
	return &Attempt{t: t, open: open, Request: &action.Request{
		Config: raw, Connections: map[string]action.Connection{"test": connection},
		Run: action.Run{ID: "run", NodeID: "node", Key: key, CanWait: true},
	}}
}

// Step is the step as a new process has it.
func (a *Attempt) Step() action.Step {
	a.t.Helper()
	if a.Stays && a.step != nil {
		return a.step
	}
	step, err := a.open(a.Request, a.State)
	if err != nil {
		a.t.Fatal(err)
	}
	a.step = step
	return step
}

// Look looks once.
func (a *Attempt) Look() (done bool, err error) {
	a.t.Helper()
	step, out := a.Step(), action.NewOutput(&a.out)
	done, message, err := step.Look(a.t.Context(), out)
	_ = out.Flush()
	state, stateErr := json.Marshal(step.State())
	if stateErr != nil {
		a.t.Fatal(stateErr)
	}
	if a.State = state; message != "" {
		a.Waited = append(a.Waited, message)
	}
	return done, err
}

// Finish looks until the step is done or fails, for two minutes at most.
func (a *Attempt) Finish() error {
	a.t.Helper()
	for deadline := time.Now().Add(2 * time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if done, err := a.Look(); done || err != nil {
			return err
		}
	}
	a.t.Fatalf("not done after two minutes: %q", a.Waited)
	return nil
}

// Records are the rows that the step wrote, and Logs its messages.
func (a *Attempt) Records() []string { return a.lines("record") }

// Logs are the messages that the step wrote.
func (a *Attempt) Logs() []string { return a.lines("log") }

func (a *Attempt) lines(kind string) (found []string) {
	a.t.Helper()
	for line := range strings.Lines(a.out.String()) {
		var l struct {
			Type, Message string
			Data          json.RawMessage
		}
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			a.t.Fatal(err)
		}
		if l.Type == kind {
			found = append(found, string(l.Data)+l.Message)
		}
	}
	return found
}
