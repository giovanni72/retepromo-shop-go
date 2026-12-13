package customization

import (
	"context"

	p "app/internal/configprotocol"
)

type State string

const (
	Absent       State = "absent"
	Disabled     State = "disabled"
	Ready        State = "ready"
	Incompatible State = "incompatible"
	Unreachable  State = "unreachable"
)

type Engine interface {
	Evaluate(context.Context, p.Request) (p.Result, error)
}

type Configurator struct {
	state  State
	engine Engine
	remote bool
}

func New(mode string) Configurator {
	switch mode {
	case "", "absent":
		return Configurator{}
	case "embedded":
		if evaluateEmbedded == nil {
			return Configurator{state: Incompatible}
		}
		return Configurator{state: Ready, engine: embedded{}}
	case "disabled":
		return Configurator{state: Disabled}
	case "unreachable", "module":
		return Configurator{state: Unreachable}
	default:
		return Configurator{state: Incompatible}
	}
}

func External(engine Engine) Configurator {
	return Configurator{state: Ready, engine: engine, remote: true}
}

func (c Configurator) External() bool { return c.remote }

func (c Configurator) State() State {
	if c.state == "" {
		return Absent
	}
	return c.state
}

func (c Configurator) Active() Engine { return c.engine }

// Registered only by the optional transition build and the reference tests.
var evaluateEmbedded func(p.Request) p.Result

func RegisterEmbedded(fn func(p.Request) p.Result) { evaluateEmbedded = fn }

type embedded struct{}

func (embedded) Evaluate(_ context.Context, in p.Request) (p.Result, error) {
	return evaluateEmbedded(in), nil
}
