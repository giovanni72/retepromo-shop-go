package services

import (
	"context"
	"time"

	"app/internal/shopmodules"
	"app/support/storecontent"
)

func (c *CentralCatalog) InformationTemplates(ctx context.Context) ([]storecontent.Template, error) {
	if c == nil {
		return nil, shopmodules.ErrCentral
	}
	if c.Upstream != nil {
		return c.Upstream.InformationTemplates(ctx)
	}
	if c.remote != nil {
		var list []storecontent.Template
		err := c.call(ctx, catalogRequest{Action: "information_templates"}, &list)
		return list, err
	}
	if c.Context == nil {
		return nil, shopmodules.ErrCentral
	}
	central, done := c.read(ctx)
	defer done()
	return storecontent.LatestTemplates(central)
}

func (s *Services) InformationTemplates(ctx context.Context) ([]storecontent.Template, bool) {
	if s.Network != nil {
		list, err := storecontent.LatestTemplates(ctx)
		if err == nil {
			return list, false
		}
		return storecontent.BaseTemplates(), true
	}
	if !s.Managed {
		return storecontent.BaseTemplates(), false
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	list, err := s.Central.InformationTemplates(ctx)
	if err != nil || len(list) != len(storecontent.Definitions) {
		return storecontent.BaseTemplates(), true
	}
	for i, t := range list {
		if t.Kind != storecontent.Definitions[i].Kind || t.Version < 1 || !storecontent.ValidTemplate(t.Body) || !storecontent.ValidTemplate(t.BodyEN) {
			return storecontent.BaseTemplates(), true
		}
	}
	return list, false
}
