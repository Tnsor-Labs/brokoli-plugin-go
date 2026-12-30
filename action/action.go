// Package action is the part of the Brokoli plugin protocol that a node type
// of kind action needs: a step that starts something elsewhere, waits for it
// without a process where the server can, and stops it when it is not wanted
// any more.
package action

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// Request is the first line on stdin.
type Request struct {
	Config      json.RawMessage       `json:"config"`
	Connections map[string]Connection `json:"connections"`
	Run         Run                   `json:"run"`
	Waited      *struct {
		State json.RawMessage `json:"state"`
		Since time.Time       `json:"since"`
	} `json:"waited"`
}

// Run is the attempt that a call belongs to.
type Run struct {
	ID         string `json:"id"`
	PipelineID string `json:"pipeline_id"`
	NodeID     string `json:"node_id"`
	Attempt    int    `json:"attempt"`
	Key        string `json:"idempotency_key"`
	CanWait    bool   `json:"can_wait"`
}

// Connection is a saved connection.
type Connection struct {
	Host     string         `json:"host"`
	Port     int            `json:"port"`
	Login    string         `json:"login"`
	Password string         `json:"password"`
	Extra    map[string]any `json:"extra"`
}

// Connection is the saved connection with this id.
func (r *Request) Connection(id string) (Connection, error) {
	connection, ok := r.Connections[id]
	if !ok {
		return connection, fmt.Errorf("the server did not send the connection %q: this plugin needs Brokoli 0.34.2 or later", id)
	}
	return connection, nil
}

// Step is what a node type does.
type Step interface {
	// Look goes on with the step and says whether it is done, or else what it
	// waits for. It does not wait itself: it is called again until the step is
	// done, perhaps in another process with the state that this one left.
	Look(ctx context.Context, out *Output) (done bool, message string, err error)
	// State is what Look and Stop need the next time, for json.
	State() any
	// Stop leaves nothing of this attempt running.
	Stop(ctx context.Context) error
}

// Open makes the step of a request: from the state of an earlier look, or
// from nothing when state is nil.
type Open func(req *Request, state json.RawMessage) (Step, error)

const (
	// maxInterval is how long a step waits at most between two looks. Servers
	// forget what nobody asks about, some of them after ten minutes.
	maxInterval = 30 * time.Second
	minInterval = 2 * time.Second
	// How soon a look follows another in the same process, and for how long
	// when nothing changes.
	again    = 200 * time.Millisecond
	patience = 5 * time.Second
	// The server gives a plugin five seconds after a SIGTERM.
	stopWithin = 4 * time.Second
)

// Main runs a command of the protocol for the step that open makes.
func Main(command string, open Open) error {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	in := bufio.NewReader(os.Stdin)
	line, err := in.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return fmt.Errorf("the request on stdin: %w", err)
	}
	// The input is not used, and has to be read: the server is writing it.
	if _, err := io.Copy(io.Discard, in); err != nil {
		return err
	}
	out := NewOutput(os.Stdout)
	defer out.Flush()
	if command == "stop" {
		return stop(ctx, &req, open)
	}
	return run(ctx, &req, open, out)
}

func stop(ctx context.Context, req *Request, open Open) error {
	step, err := open(req, req.state())
	if err != nil {
		return err
	}
	return step.Stop(ctx)
}

func (r *Request) state() json.RawMessage {
	if r.Waited == nil {
		return nil
	}
	return r.Waited.State
}

func run(ctx context.Context, req *Request, open Open, out *Output) error {
	began := time.Now()
	if req.Waited != nil && !req.Waited.Since.IsZero() {
		began = req.Waited.Since
	}
	step, err := open(req, req.state())
	if err != nil {
		return err
	}
	// Most of what is short is over within the first call. One that comes back
	// looks once, and stays only when its state has changed.
	var until time.Time
	if req.Waited == nil {
		until = time.Now().Add(patience)
	}
	for {
		before := state(step)
		done, message, err := step.Look(ctx, out)
		if err != nil || ctx.Err() != nil {
			// The rest of the time is for the step's own mess: neither a failed
			// attempt nor a cancelled one may leave a job behind.
			last, cancel := context.WithTimeout(context.WithoutCancel(ctx), stopWithin)
			defer cancel()
			if stopErr := step.Stop(last); stopErr != nil {
				out.Log("warn", "could not stop what this step had started: "+stopErr.Error())
			}
			if ctx.Err() != nil {
				return errors.New("stopped")
			}
			return err
		}
		if done {
			return nil
		}
		if !bytes.Equal(before, state(step)) {
			until = time.Now().Add(patience)
		}
		pause := again
		if time.Now().After(until) {
			pause = interval(time.Since(began))
			if req.Run.CanWait {
				return out.wait(pause, step.State(), message)
			}
			out.Log("info", message)
		}
		select {
		case <-ctx.Done():
		case <-time.After(pause):
		}
	}
}

func state(step Step) []byte {
	b, _ := json.Marshal(step.State()) // a wait with it says what is wrong with it
	return b
}

// interval grows with the time a step has waited, so that a short job is not
// held up and a long one does not fill the history of the run.
func interval(waited time.Duration) time.Duration {
	return min(max(waited/5, minInterval), maxInterval)
}

// Output writes the lines of the protocol.
type Output struct{ w *bufio.Writer }

// NewOutput writes to w.
func NewOutput(w io.Writer) *Output { return &Output{bufio.NewWriter(w)} }

// Flush sends what is still buffered.
func (o *Output) Flush() error { return o.w.Flush() }

// Field is one column of a record.
type Field struct {
	Name  string
	Value any
}

// Record writes a row. Its fields keep their order, which is the order of the
// columns.
func (o *Output) Record(fields ...Field) error {
	var row bytes.Buffer
	row.WriteByte('{')
	for i, f := range fields {
		if i > 0 {
			row.WriteByte(',')
		}
		name, err := json.Marshal(f.Name)
		if err != nil {
			return err
		}
		value, err := json.Marshal(f.Value)
		if err != nil {
			return err
		}
		row.Write(name)
		row.WriteByte(':')
		row.Write(value)
	}
	row.WriteByte('}')
	return o.line(map[string]any{"type": "record", "data": json.RawMessage(row.Bytes())})
}

// Log writes to the log of the run, at once.
func (o *Output) Log(level, message string) {
	_ = o.line(map[string]any{"type": "log", "level": level, "message": message})
	_ = o.Flush()
}

func (o *Output) wait(d time.Duration, state any, message string) error {
	return o.line(map[string]any{"type": "wait", "seconds": d.Seconds(), "state": state, "message": message})
}

func (o *Output) line(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if _, err := o.w.Write(append(b, '\n')); err != nil {
		return err
	}
	return nil
}
