package services

import (
	"context"
	"slices"
	"sync/atomic"

	"app/support/appsecrets"
	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/queue"

	"app/internal/koalaprotocol"
	"app/internal/shopmodules"
	"app/internal/shops"
	"app/internal/supplierconnectors/camac"
	"app/mails"
	"app/support/adminaccess"
	"app/support/appupdates"
	"app/support/customization"
	"app/support/errorjournal"
	"app/support/koalasource"
	"app/support/media"
	"app/support/paymentgateways"
)

type SupplierConnector interface {
	Ready(context.Context) error
	Version() string
	Fetch(context.Context, camac.Request) ([]byte, error)
}
type Services struct {
	SharedPhotos        media.SharedArchive
	TranslationEditor   func(context.Context, string) int64
	CustomerAccess      func(context.Context, string, string, bool) (adminaccess.CustomerAccess, bool)
	CanPreview          func(context.Context, string) bool
	CatalogAssigned     func() bool
	SetupComplete       *atomic.Bool
	Network             *shops.Network
	CentralInstallation bool
	Managed             bool
	OwnerEmail          string
	StoreName           string
	Configurator        customization.Configurator
	PaymentGateways     map[string]paymentgateways.Gateway
	SMTP                mails.SMTPStore
	Koala               koalasource.Store
	KoalaQueue          *queue.Queue
	ManagedShopID       string
	PaymentBridge       string
	Updates             appupdates.Catalog
	ErrorJournal        *errorjournal.Journal
	Suppliers           SupplierConnector
	SupplierKey         *crypt.Encrypter
	ModuleKoala         *shopmodules.KoalaClient
	ModuleCentral       *shopmodules.CentralClient
	Central             *CentralCatalog
	ModuleConfigurator  *shopmodules.ConfiguratorClient
	AISearch            bool
	CommercialAssistant bool
	ModuleAI            *shopmodules.AIClient
	ModuleError         error
	moduleRoot          string
	moduleEntries       []shopmodules.Entry
	paymentModules      []string
}

func New(env *config.Env, app *laravel.App) Services {
	moduleRoot := env.String(shopmodules.RootEnv)
	mode := env.String("SHOP_CONFIGURATOR", "auto")
	shopID := env.String("MANAGED_SHOP")
	services := Services{
		SetupComplete:       new(atomic.Bool),
		CentralInstallation: shopID == "" && env.Bool("SHOPS_ENABLED"),
		SupplierKey:         appsecrets.FromEnv(env, "supplier-credentials:v1"),
		CommercialAssistant: shopID != "" && env.Bool("SHOP_AI_SEARCH") && env.Bool("SHOP_AI_ASSISTANT"),
		AISearch:            shopID != "" && env.Bool("SHOP_AI_SEARCH"),
		ManagedShopID:       shopID, PaymentBridge: env.String("SHOP_PAYMENT_BRIDGE"),
		Managed:    shopID != "",
		OwnerEmail: env.String("SHOP_OWNER_EMAIL"), StoreName: env.String("APP_NAME"),
		Configurator:    customization.New(mode),
		PaymentGateways: map[string]paymentgateways.Gateway{},
		SMTP:            mails.NewSMTPStore(env), Updates: appupdates.New(env), moduleRoot: moduleRoot,
		ErrorJournal: errorjournal.New(env),
	}
	if moduleRoot != "" {
		services.ModuleError = services.loadModules(moduleRoot, env.List("SHOP_ALLOWED_MODULES"))
	} else if gateway := embeddedStripe(env); gateway != nil && !services.Managed {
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

func (s *Services) loadModules(root string, allowed []string) error {
	entries, err := shopmodules.Load(root)
	if err != nil {
		return err
	}
	if s.Managed {
		entries = slices.DeleteFunc(entries, func(e shopmodules.Entry) bool {
			return e.ID == shopmodules.Assistant || !shopmodules.Shared(e.ID) || !slices.Contains(allowed, e.ID)
		})
	}
	s.moduleEntries = entries
	for _, entry := range entries {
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
		case shopmodules.Inference:
			s.ModuleAI, _ = shopmodules.NewAIClient(root, entry)
		case shopmodules.PaymentGateway:
			if client, err := shopmodules.NewPaymentClient(root, entry); err == nil {
				s.PaymentGateways[entry.ID] = client
			}
		case shopmodules.ProductExtension:
			s.ModuleConfigurator, _ = shopmodules.NewConfiguratorClient(root, entry)
		case shopmodules.CatalogImport:
			s.ModuleCentral, _ = shopmodules.NewCentralClient(root, entry)
		case shopmodules.CatalogSource:
			if entry.ID == shopmodules.Suppliers {
				if client, err := shopmodules.NewSupplierClient(root, entry); err == nil {
					s.Suppliers = client
				}
				continue
			}
			s.ModuleKoala, _ = shopmodules.NewKoalaClient(root, entry)
		}
	}
	return nil
}

// Managed shops receive their own client after startup, never the central gateway.
func (s *Services) SetShopStripe(client *shopmodules.PaymentClient) {
	s.setShopPayment(shopmodules.Stripe, client)
}
func (s *Services) SetShopPayPal(client *shopmodules.PaymentClient) {
	s.setShopPayment(shopmodules.PayPal, client)
}
func (s *Services) setShopPayment(id string, client *shopmodules.PaymentClient) {
	if !s.Managed || client == nil {
		return
	}
	if s.PaymentGateways[id] == nil {
		s.paymentModules = append(s.paymentModules, id)
	}
	s.PaymentGateways[id] = client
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
	case shopmodules.Inference:
		return s.ModuleAI != nil && s.ModuleAI.Version() == entry.Version && (shopmodules.Offline(ctx) || s.ModuleAI.Ready(ctx) == nil)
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
	case shopmodules.CatalogImport:
		module := s.ModuleCentral
		return module != nil && module.Version() == entry.Version && (shopmodules.Offline(ctx) || module.Ready(ctx) == nil)
	case shopmodules.CatalogSource:
		if entry.ID == shopmodules.Suppliers {
			return s.Suppliers != nil && s.Suppliers.Version() == entry.Version && (shopmodules.Offline(ctx) || s.Suppliers.Ready(ctx) == nil)
		}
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

func (s *Services) ManagedMedia() bool { return s.ManagedShopID != "" }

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

func (s *Services) ConfiguratorReady(ctx context.Context) bool {
	return s.ConfiguratorViews() != nil && s.ConfiguratorState(ctx) == customization.Ready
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

func (s *Services) ModuleReady(ctx context.Context, id string) bool {
	for _, entry := range s.moduleEntries {
		if entry.ID == id && entry.Enabled {
			return s.moduleReady(ctx, entry)
		}
	}
	return false
}

func (s *Services) CanShare(ctx context.Context, id string) bool {
	return shopmodules.Shared(id) && (id != shopmodules.Configurator || s.Configurator.External()) && s.ModuleReady(ctx, id)
}

func (s *Services) AvailableModules(ctx context.Context) []string {
	ids := []string{}
	for _, entry := range s.moduleEntries {
		if s.CanShare(ctx, entry.ID) {
			ids = append(ids, entry.ID)
		}
	}
	return ids
}

// AIReady rechecks the on-disk switch before dispatch, including during a module restart.
func (s *Services) AIReady(ctx context.Context) bool {
	if s.Managed || s.ModuleAI == nil {
		return false
	}
	entries, err := shopmodules.Load(s.moduleRoot)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if e.ID == shopmodules.Assistant && e.Enabled {
			return slices.ContainsFunc(s.moduleEntries, func(active shopmodules.Entry) bool {
				return active.ID == e.ID && active.Enabled && active.InstallationID() == e.InstallationID() && active.Digest == e.Digest
			}) && s.moduleReady(ctx, e)
		}
	}
	return false
}
