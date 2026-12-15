package services

import (
	"context"
	"slices"
	"strings"

	"app/internal/releaseagent"
	"app/internal/shopmodules"
)

type ModuleStatus struct {
	PricingEngine bool                                `json:"pricing_engine,omitempty"`
	Extension     *shopmodules.Extension              `json:"extension,omitempty"`
	ID            string                              `json:"id"`
	Version       string                              `json:"version,omitempty"`
	State         string                              `json:"state"`
	Actions       []releaseagent.ModuleProposal       `json:"actions,omitempty"`
	Required      *bool                               `json:"required,omitempty"`
	Readiness     *releaseagent.ModuleReadinessChange `json:"readiness,omitempty"`
}

type ConfiguratorImpact struct {
	Carts  int64 `json:"carts"`
	Groups int64 `json:"groups"`
}

type ModuleInventory struct {
	ConfiguratorImpact *ConfiguratorImpact           `json:"configuratorImpact,omitempty"`
	Retry              *releaseagent.ModuleRetry     `json:"retry,omitempty"`
	Installation       string                        `json:"installation,omitempty"`
	Registry           string                        `json:"registry"`
	Modules            []ModuleStatus                `json:"modules"`
	Job                *releaseagent.ModuleJob       `json:"job,omitempty"`
	Packages           bool                          `json:"packages,omitempty"`
	Publishers         *releaseagent.PublisherStatus `json:"publishers,omitempty"`
	ReadinessError     bool                          `json:"readinessError,omitempty"`
}

func (s *Services) ModuleInventory(ctx context.Context, owner bool) ModuleInventory {
	inventory := ModuleInventory{Registry: "ready", Modules: []ModuleStatus{
		{ID: shopmodules.Stripe, State: "not_installed"},
		{ID: shopmodules.Koala, State: "not_installed"},
		{ID: shopmodules.Configurator, State: "not_installed"},
		{ID: shopmodules.CentralCatalog, State: "not_installed"},
	}}
	if s.moduleRoot == "" {
		inventory.Registry = "unconfigured"
		if s.PaymentGateways[shopmodules.Stripe] != nil {
			inventory.Modules[0].State = "embedded"
		}
		return inventory
	}
	entries, err := shopmodules.Load(s.moduleRoot)
	if err != nil {
		inventory.Registry = "invalid"
		for i := range inventory.Modules {
			inventory.Modules[i].State = "unknown"
		}
		return inventory
	}
	var supervisor releaseagent.ModuleStatus
	if s.Updates.Socket != "" {
		supervisor, _ = releaseagent.ReadModuleStatus(ctx, s.Updates.Socket)
		inventory.Job = supervisor.Job
		inventory.Packages = owner && supervisor.Packages && supervisor.Accepting
		if owner {
			inventory.Publishers = supervisor.Publishers
			inventory.Retry = supervisor.Retry
		}
	}
	policy, policyErr := shopmodules.LoadReadiness(s.moduleRoot)
	inventory.ReadinessError = policyErr != nil
	slices.SortFunc(entries, func(a, b shopmodules.Entry) int { return strings.Compare(a.ID, b.ID) })
	for _, entry := range entries {
		status := s.moduleStatus(ctx, entry)
		required := policy.Required(entry)
		status.Required = &required
		if owner && supervisor.Accepting && supervisor.Manages(entry.ID) {
			status.Actions = availableModuleActions(entry)
			if policyErr == nil {
				status.Readiness = &releaseagent.ModuleReadinessChange{
					ID: entry.ID, Digest: entry.Digest, Installation: entry.InstallationID(), Required: &required,
				}
			}
		}
		i := slices.IndexFunc(inventory.Modules, func(module ModuleStatus) bool { return module.ID == entry.ID })
		if i >= 0 {
			inventory.Modules[i] = status
		} else {
			inventory.Modules = append(inventory.Modules, status)
		}
	}
	return inventory
}

func (s *Services) moduleStatus(ctx context.Context, entry shopmodules.Entry) ModuleStatus {
	status := ModuleStatus{ID: entry.ID, Version: entry.Version, State: "disabled"}
	if !entry.Enabled {
		return status
	}
	status.State = "unavailable"
	if s.moduleReady(ctx, entry) {
		status.State = "ready"
		if entry.ID == shopmodules.Configurator && s.Configurator.External() {
			status.PricingEngine = true
		} else if entry.ID == shopmodules.Configurator && s.ModuleConfigurator.Pilot(ctx) {
			ext := s.ModuleConfigurator.Extension()
			status.Extension = &ext
		}
	}
	return status
}

func availableModuleActions(entry shopmodules.Entry) []releaseagent.ModuleProposal {
	actions := []string{releaseagent.ModuleRemove}
	if entry.Enabled {
		actions = []string{releaseagent.ModuleRestart, releaseagent.ModuleDisable}
	} else if shopmodules.Capability(entry.ID) != shopmodules.PaymentGateway || entry.Settings != nil {
		actions = []string{releaseagent.ModuleEnable, releaseagent.ModuleRemove}
	}
	proposals := make([]releaseagent.ModuleProposal, len(actions))
	for i, action := range actions {
		proposals[i] = releaseagent.ModuleProposal{ID: entry.ID, Action: action, Digest: entry.Digest, Enabled: entry.Enabled}
	}
	return proposals
}
