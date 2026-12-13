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
}

func New(mode string) Configurator {
	switch mode {
	case "", "absent", "auto":
		return Configurator{}
	case "disabled":
		return Configurator{state: Disabled}
	case "unreachable", "module":
		return Configurator{state: Unreachable}
	default:
		return Configurator{state: Incompatible}
	}
}

func External(engine Engine) Configurator {
	return Configurator{state: Ready, engine: engine}
}

func (c Configurator) External() bool { return c.engine != nil }

func (c Configurator) State() State {
	if c.state == "" {
		return Absent
	}
	return c.state
}

func (c Configurator) Active() Engine { return c.engine }
