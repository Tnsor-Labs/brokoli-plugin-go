package actiontest

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/Tnsor-Labs/brokoli-plugin-go/action"
)

// counter is done after three looks.
type counter struct{ n, looks int }

func (c *counter) State() any                 { return c.n }
func (c *counter) Stop(context.Context) error { return nil }
func (c *counter) Look(_ context.Context, out *action.Output) (bool, string, error) {
	c.n++
	c.looks++
	if c.n > 9 {
		return false, "", errors.New("too far")
	}
	out.Log("info", "looked")
	return c.n == 3, "more", out.Record(action.Field{Name: "looks", Value: c.looks})
}

func TestAttempt(t *testing.T) {
	open := func(req *action.Request, state json.RawMessage) (action.Step, error) {
		c := new(counter)
		if state != nil {
			return c, json.Unmarshal(state, &c.n)
		}
		return c, nil
	}
	for stays, want := range map[bool][]string{false: {`{"looks":1}`, `{"looks":1}`, `{"looks":1}`}, true: {`{"looks":1}`, `{"looks":2}`, `{"looks":3}`}} {
		a := New(t, open, action.Connection{}, nil)
		a.Stays = stays
		if err := a.Finish(); err != nil || !slices.Equal(a.Records(), want) || len(a.Logs()) != 3 || len(a.Waited) != 3 {
			t.Errorf("stays %v: %v, %q, %q", stays, err, a.Records(), a.Waited)
		}
		a.State, a.step = json.RawMessage("9"), nil
		if err := a.Finish(); err == nil {
			t.Error("the error of a look is not returned")
		}
	}
}
