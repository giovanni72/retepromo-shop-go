// Package mockups owns the order proposal workflow of the configurator.
package mockups

import p "app/internal/configprotocol"

func Policy() *p.MockupPolicy {
	return &p.MockupPolicy{
		Editable:     []string{"to_prepare", "revision", "awaiting_confirmation"},
		Reopenable:   []string{"confirmed", "awaiting_confirmation"},
		MinimumNotes: 5, MaximumNotes: 2000,
	}
}
