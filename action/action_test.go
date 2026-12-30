package action

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// fake is a step that is done at a time of its own.
type fake struct {
	doneAt  time.Time
	state   func() string
	fails   error
	looks   int
	stopped int
	last    string
}

func (f *fake) Look(context.Context, *Output) (bool, string, error) {
	f.looks++
	if f.state != nil {
		f.last = f.state()
	}
	return !time.Now().Before(f.doneAt), "waiting", f.fails
}
func (f *fake) State() any { return f.last }
func (f *fake) Stop(ctx context.Context) error {
	f.stopped++
	return ctx.Err() // of a time of its own, not of the cancelled call
}

func request(canWait bool, waited time.Duration) *Request {
	r := &Request{Run: Run{CanWait: canWait}}
	if waited > 0 {
		r.Waited = &struct {
			State json.RawMessage `json:"state"`
			Since time.Time       `json:"since"`
		}{json.RawMessage(`{}`), time.Now().Add(-waited)}
	}
	return r
}

func TestRun(t *testing.T) {
	for name, c := range map[string]struct {
		canWait bool
		waited  time.Duration // since the first call, 0: this is it
		takes   time.Duration
		state   func(began time.Time) string
		want    time.Duration // how long the call lasts
		waits   float64       // the seconds it asks for, 0: it is done
	}{
		"a short one ends in the first call":  {canWait: true, takes: 3 * time.Second, want: 3 * time.Second},
		"a long one is waited for elsewhere":  {canWait: true, takes: time.Hour, want: 5200 * time.Millisecond, waits: 2},
		"it comes back and looks once":        {canWait: true, waited: time.Minute, takes: time.Hour, waits: 12},
		"not more seldom than this":           {canWait: true, waited: time.Hour, takes: time.Hour, waits: 30},
		"a host that cannot wait has it wait": {takes: 10 * time.Minute, want: 10 * time.Minute},
		"it stays while something moves": {canWait: true, waited: time.Minute, takes: 8 * time.Second, want: 8 * time.Second,
			state: func(began time.Time) string { return time.Since(began).String() }},
	} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				began := time.Now()
				step := &fake{doneAt: began.Add(c.takes)}
				if c.state != nil {
					step.state = func() string { return c.state(began) }
				}
				var b bytes.Buffer
				out := NewOutput(&b)
				if err := run(t.Context(), request(c.canWait, c.waited), func(*Request, json.RawMessage) (Step, error) { return step, nil }, out); err != nil {
					t.Fatal(err)
				}
				_ = out.Flush()
				if took := time.Since(began); took < c.want || took > c.want+30*time.Second && c.want < time.Minute || took > c.want+time.Minute {
					t.Errorf("it took %s, want %s", took, c.want)
				}
				var last struct {
					Type    string
					Seconds float64
					State   *string
				}
				lines := strings.Split(strings.TrimSpace(b.String()), "\n")
				_ = json.Unmarshal([]byte(lines[len(lines)-1]), &last)
				if (last.Type == "wait") != (c.waits > 0) || last.Seconds < c.waits || last.Seconds > c.waits+2 {
					t.Errorf("it says %s, want a wait of %gs", b.String(), c.waits)
				}
				if last.Type == "wait" && (last.State == nil || *last.State != step.last) {
					t.Errorf("the state is %v", last.State)
				}
				if step.stopped != 0 {
					t.Error("it was stopped")
				}
			})
		})
	}
}

func TestWhatFailsOrIsCancelledIsStopped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		broken := errors.New("it broke")
		step := &fake{fails: broken, doneAt: time.Now().Add(time.Hour)}
		open := func(*Request, json.RawMessage) (Step, error) { return step, nil }
		if err := run(t.Context(), request(true, 0), open, NewOutput(&bytes.Buffer{})); !errors.Is(err, broken) || step.stopped != 1 {
			t.Errorf("%v, stopped %d times", err, step.stopped)
		}

		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		step = &fake{doneAt: time.Now().Add(time.Hour)}
		var b bytes.Buffer
		out := NewOutput(&b)
		if err := run(ctx, request(false, 0), open, out); err == nil || err.Error() != "stopped" || step.stopped != 1 {
			t.Errorf("%v, stopped %d times", err, step.stopped)
		}
		if strings.Contains(b.String(), "could not stop") {
			t.Error("the time to stop was over before it began")
		}
	})
}

func TestARecordKeepsTheOrderOfItsColumns(t *testing.T) {
	var b bytes.Buffer
	out := NewOutput(&b)
	if err := out.Record(Field{"z", json.Number("9007199254740993")}, Field{"a", nil}, Field{`q"`, "x"}); err != nil {
		t.Fatal(err)
	}
	_ = out.Flush()
	if want := `"data":{"z":9007199254740993,"a":null,"q\"":"x"}`; !strings.Contains(b.String(), want) {
		t.Errorf("%s has no %s", b.String(), want)
	}
}
