package services

import (
	"context"

	laravel "go.laravel.com"
	"go.laravel.com/config"

	"app/internal/koalaprotocol"
	"app/internal/shopmodules"
	"app/mails"
	"app/support/appupdates"
	"app/support/customization"
	"app/support/errorjournal"
	"app/support/koalasource"
	"app/support/paymentgateways"
)

type Services struct {
	Configurator       customization.Configurator
	PaymentGateways    map[string]paymentgateways.Gateway
	SMTP               mails.SMTPStore
	Koala              koalasource.Store
	Updates            appupdates.Catalog
	ErrorJournal       *errorjournal.Journal
	ModuleKoala        *shopmodules.KoalaClient
	ModuleConfigurator *shopmodules.ConfiguratorClient
	ModuleError        error
	moduleRoot         string
	moduleEntries      []shopmodules.Entry
	paymentModules     []string
}

func New(env *config.Env, app *laravel.App) Services {
	moduleRoot := env.String(shopmodules.RootEnv, "")
	mode := env.String("SHOP_CONFIGURATOR", "auto")
	services := Services{
		Configurator:    customization.New(mode),
		PaymentGateways: map[string]paymentgateways.Gateway{},
		SMTP:            mails.NewSMTPStore(env), Updates: appupdates.New(env), moduleRoot: moduleRoot,
		ErrorJournal: errorjournal.New(env),
	}
	if moduleRoot != "" {
		services.ModuleError = services.loadModules(moduleRoot, env.String("PLATFORM_STORE_ID", "") != "")
	} else if gateway := embeddedStripe(env); gateway != nil {
		services.PaymentGateways[shopmodules.Stripe] = gateway
	}
	if (mode == "module" || mode == "auto" || mode == "") && services.ModuleConfigurator != nil {
		services.Configurator = customization.External(services.ModuleConfigurator)
	}
	var connector koalaprotocol.Connector
	if services.ModuleKoala != nil {
		connector = services.ModuleKoala
	}
	services.Koala = koalasource.NewStore(env, connector)
	return services
}

func (s *Services) loadModules(root string, store bool) error {
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		// Only the stateless configurator can use a shared installation.
		if store && entry.ID != shopmodules.Configurator {
			continue
		}
		s.moduleEntries = append(s.moduleEntries, entry)
		capability := shopmodules.Capability(entry.ID)
		if !entry.Enabled && capability != shopmodules.PaymentGateway {
			continue
		}
		if _, err := shopmodules.VerifyEntry(root, entry); err != nil {
			continue
		}
		if capability == shopmodules.PaymentGateway {
			s.paymentModules = append(s.paymentModules, entry.ID)
		}
		if !entry.Enabled {
			continue
		}
		switch capability {
		case shopmodules.PaymentGateway:
			if client, err := shopmodules.NewPaymentClient(root, entry); err == nil {
				s.PaymentGateways[entry.ID] = client
			}
		case shopmodules.ProductExtension:
			s.ModuleConfigurator, _ = shopmodules.NewConfiguratorClient(root, entry)
		case shopmodules.CatalogSource:
			s.ModuleKoala, _ = shopmodules.NewKoalaClient(root, entry)
		}
	}
	return nil
}

func (s *Services) PaymentModules() []string {
	return s.paymentModules
}

func (s *Services) ModulesReady(ctx context.Context) bool {
	if s.ModuleError != nil {
		return false
	}
	var policy shopmodules.Readiness
	if s.moduleRoot != "" && !shopmodules.Offline(ctx) {
		policy, _ = shopmodules.LoadReadiness(s.moduleRoot)
	}
	for _, entry := range s.moduleEntries {
		if entry.Enabled && policy.Required(entry) && !s.moduleReady(ctx, entry) {
			return false
		}
	}
	return true
}

func (s *Services) moduleReady(ctx context.Context, entry shopmodules.Entry) bool {
	switch shopmodules.Capability(entry.ID) {
	case shopmodules.PaymentGateway:
		module, _ := s.PaymentGateways[entry.ID].(*shopmodules.PaymentClient)
		return module != nil && module.Version() == entry.Version && (shopmodules.Offline(ctx) || module.Ready(ctx) == nil)
	case shopmodules.ProductExtension:
		module := s.ModuleConfigurator
		if module == nil || !module.Matches(entry) {
			return false
		}
		if shopmodules.Offline(ctx) {
			return true
		}
		if s.Configurator.External() {
			return module.RulesReady(ctx) == nil
		}
		return module.Ready(ctx) == nil
	case shopmodules.CatalogSource:
		module := s.ModuleKoala
		return module != nil && module.Version() == entry.Version && (shopmodules.Offline(ctx) || module.Ready(ctx) == nil)
	default:
		return false
	}
}

func (s *Services) CheckoutGateway(ctx context.Context, provider string) paymentgateways.Gateway {
	gateway := s.PaymentGateways[provider]
	module, native := gateway.(*shopmodules.PaymentClient)
	if native && module.Ready(ctx) != nil {
		return nil
	}
	return gateway
}

func From(ctx context.Context) *Services {
	return laravel.ServicesOf[*Services](ctx)
}

func (s *Services) ConfiguratorState(ctx context.Context) customization.State {
	if s.Configurator.External() {
		if s.ModuleConfigurator == nil {
			return customization.Unreachable
		}
		if err := s.ModuleConfigurator.RulesReady(ctx); err != nil {
			if err == shopmodules.ErrContract {
				return customization.Incompatible
			}
			return customization.Unreachable
		}
	}
	return s.Configurator.State()
}

func (s *Services) ConfiguratorViews() *shopmodules.Extension {
	if s.Configurator.Active() == nil || s.ModuleConfigurator == nil {
		return nil
	}
	ext := s.ModuleConfigurator.Extension()
	return &ext
}

func (s *Services) ProductExtension(ctx context.Context) *shopmodules.Extension {
	if s.ModuleConfigurator == nil || s.Configurator.Active() != nil || !s.ModuleConfigurator.Pilot(ctx) {
		return nil
	}
	ext := s.ModuleConfigurator.Extension()
	return &ext
}
