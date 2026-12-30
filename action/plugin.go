package action

import (
	"encoding/json"
	"fmt"
	"os"
)

// Plugin is a plugin whose node types are all of kind action.
type Plugin struct {
	Name, Version, Description string
	Types                      []Type
	// Open makes a step from a request, which does not name its node type.
	Open Open
	// Problem is what is wrong with the config of a node before it runs, or nil.
	Problem func(nodeType string, config json.RawMessage) error
}

// Type is a node type of a plugin.
type Type struct{ Type, DisplayName, Description string }

// Main answers the command that the server gives, and exits with 1 on an error.
func (p Plugin) Main() {
	command := ""
	if len(os.Args) > 1 {
		command = os.Args[len(os.Args)-1]
	}
	if err := p.answer(command); err != nil {
		emit(map[string]any{"type": "error", "message": err.Error()})
		os.Exit(1)
	}
}

func (p Plugin) answer(command string) error {
	switch command {
	case "spec":
		emit(p.spec())
		return nil
	case "check":
		emit(map[string]any{"type": "status", "status": "ok"})
		return nil
	case "validate":
		return p.validate()
	case "run", "stop":
		return Main(command, p.Open)
	}
	return fmt.Errorf("unknown command %q", command)
}

func (p Plugin) spec() map[string]any {
	types := make([]any, len(p.Types))
	for i, t := range p.Types {
		types[i] = map[string]any{"type": t.Type, "kind": "action", "display_name": t.DisplayName, "description": t.Description, "connections": true, "validates": true}
	}
	return map[string]any{"protocol_version": 1, "name": p.Name, "version": p.Version, "description": p.Description, "node_types": types}
}

func (p Plugin) validate() error {
	var request struct {
		Nodes []struct {
			ID     string          `json:"id"`
			Type   string          `json:"type"`
			Config json.RawMessage `json:"config"`
		} `json:"nodes"`
	}
	if err := json.NewDecoder(os.Stdin).Decode(&request); err != nil {
		return err
	}
	for _, n := range request.Nodes {
		if err := p.Problem(n.Type, n.Config); err != nil {
			emit(map[string]any{"type": "problem", "node_id": n.ID, "message": err.Error()})
		}
	}
	return nil
}

func emit(v any) { _ = json.NewEncoder(os.Stdout).Encode(v) }
