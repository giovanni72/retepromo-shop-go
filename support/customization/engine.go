package customization

import "context"

type State string

const (
	Absent       State = "absent"
	Disabled     State = "disabled"
	Ready        State = "ready"
	Incompatible State = "incompatible"
	Unreachable  State = "unreachable"
)

type Engine interface {
	Minimum(context.Context, int64) (*int, error)
	Offers(context.Context, int64, int) ([]Offer, error)
}

// Configurator holds exactly one provider. Its zero value is an uninstalled package.
type Configurator struct {
	state  State
	engine Engine
}

func New(mode string) Configurator {
	switch mode {
	case "", "absent":
		return Configurator{}
	case "embedded":
		return Configurator{Ready, embedded{}}
	case "disabled":
		return Configurator{state: Disabled}
	case "unreachable":
		return Configurator{state: Unreachable}
	default:
		return Configurator{state: Incompatible}
	}
}

func (c Configurator) State() State {
	if c.state == "" {
		return Absent
	}
	return c.state
}

func (c Configurator) Active() Engine { return c.engine }

type embedded struct{}
