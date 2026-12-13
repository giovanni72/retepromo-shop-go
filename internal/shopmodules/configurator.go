package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	p "app/internal/configprotocol"
	"app/internal/releasefeed"
)

const Configurator = "product-configurator"
const ProductExtension = "product-extension"
const DigestEnv = "SHOP_MODULE_DIGEST"
const maxAsset = 2 << 20

var ErrContract = errors.New("configuratore incompatibile: controlla le versioni di API, interfaccia e schema e le risorse del pacchetto")

type ExtensionContract struct {
	Descriptor
	API    int    `json:"api"`
	UI     int    `json:"ui"`
	Schema int    `json:"schema"`
	Rules  int    `json:"rules,omitempty"`
	JS     string `json:"js_sha256"`
	CSS    string `json:"css_sha256"`
}

func (c ExtensionContract) compatible(d Descriptor) bool {
	return c.Descriptor == d && (c.Rules == 0 || c.Rules == p.Version) && c.API == 1 && (c.UI == 1 || c.UI == 2 && c.Rules == p.Version) && c.Schema == 1 && releasefeed.ValidDigest(c.JS) && releasefeed.ValidDigest(c.CSS)
}

func ServeConfigurator(ctx context.Context, socket, token, digest string, contract ExtensionContract, js, css []byte, evaluate func(p.Request) p.Result) error {
	if !releasefeed.ValidDigest(digest) || !contract.compatible(contract.Descriptor) || contract.JS != Digest(js) || contract.CSS != Digest(css) || len(js) == 0 || len(css) == 0 || len(js) > maxAsset || len(css) > maxAsset {
		return ErrContract
	}
	mux := http.NewServeMux()
	if contract.Rules == p.Version {
		if evaluate == nil {
			return ErrContract
		}
		mux.HandleFunc("POST /evaluate", func(w http.ResponseWriter, r *http.Request) {
			var in p.Request
			if decodeJSON(r.Body, maxMessage, &in) != nil {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(evaluate(in))
		})
	}
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { _ = json.NewEncoder(w).Encode(contract) })
	mux.HandleFunc("GET /pilot.js", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(js) })
	mux.HandleFunc("GET /pilot.css", func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(css) })
	return serve(ctx, socket, token, authorizeModule(token, digest, mux), 3*time.Second, 2*time.Second)
}

type ConfiguratorClient struct {
	entry  Entry
	token  string
	client *http.Client
}

func NewConfiguratorClient(root string, entry Entry) (*ConfiguratorClient, error) {
	token, err := Token(root, Configurator)
	if err != nil {
		return nil, err
	}
	return &ConfiguratorClient{entry, token, unixClient(Socket(root, Configurator), time.Second)}, nil
}

func (c *ConfiguratorClient) Matches(entry Entry) bool {
	return c.entry.Digest == entry.Digest && c.entry.Version == entry.Version
}

func (c *ConfiguratorClient) get(ctx context.Context, path string) (io.ReadCloser, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://module/"+path, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set(scopeHeader, c.entry.Digest)
	response, err := c.client.Do(request)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, ErrUnavailable
	}
	return response.Body, nil
}

func (c *ConfiguratorClient) contract(ctx context.Context) (ExtensionContract, error) {
	var info ExtensionContract
	body, err := c.get(ctx, "health")
	if err != nil {
		return info, err
	}
	defer body.Close()
	d := Descriptor{ID: Configurator, Version: c.entry.Version, Protocol: Protocol, Capability: ProductExtension}
	if decodeJSON(body, 4096, &info) != nil || !info.compatible(d) {
		return info, ErrContract
	}
	return info, nil
}

// ProbeDeployment checks the executable and both signed assets before traffic reopens.
// Keep routine readiness checks inexpensive.
func (c *ConfiguratorClient) ProbeDeployment(ctx context.Context) error {
	info, err := c.contract(ctx)
	if err != nil {
		return err
	}
	for _, name := range []string{"pilot.js", "pilot.css"} {
		if _, err := c.Asset(ctx, name); err != nil {
			return err
		}
	}
	if info.UI == 2 {
		result, err := c.Evaluate(ctx, p.Request{Operation: "select", Runs: []p.Run{{Quantity: 1}}})
		if err != nil {
			return err
		}
		if len(result.Selections) != 1 || result.Issue != nil {
			return ErrContract
		}
	}
	return nil
}

func (c *ConfiguratorClient) Pilot(ctx context.Context) bool {
	info, err := c.contract(ctx)
	return err == nil && info.UI == 1
}

func (c *ConfiguratorClient) Ready(ctx context.Context) error {
	_, err := c.contract(ctx)
	return err
}

type Extension struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

func (c *ConfiguratorClient) Extension() Extension { return Extension{c.entry.Version, c.entry.Digest} }

func (c *ConfiguratorClient) Asset(ctx context.Context, name string) ([]byte, error) {
	if name != "pilot.js" && name != "pilot.css" {
		return nil, ErrContract
	}
	info, err := c.contract(ctx)
	if err != nil {
		return nil, err
	}
	expected := info.JS
	if name == "pilot.css" {
		expected = info.CSS
	}
	body, err := c.get(ctx, name)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, maxAsset+1))
	if err != nil || len(data) == 0 || len(data) > maxAsset || Digest(data) != expected {
		return nil, ErrContract
	}
	return data, nil
}

const maxMessage = 8 << 20

var ErrConfigurator = errors.New("motore del configuratore non disponibile")

func (c *ConfiguratorClient) RulesReady(ctx context.Context) error {
	info, err := c.contract(ctx)
	if err != nil {
		return err
	}
	if info.Rules != p.Version || info.UI != 2 {
		return ErrContract
	}
	return nil
}

func (c *ConfiguratorClient) Evaluate(ctx context.Context, in p.Request) (p.Result, error) {
	data, err := json.Marshal(in)
	if err != nil || len(data) > maxMessage {
		return p.Result{}, ErrContract
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://module/evaluate", bytes.NewReader(data))
	if err != nil {
		return p.Result{}, err
	}
	request.Header.Set("Authorization", "Bearer "+c.token)
	request.Header.Set(scopeHeader, c.entry.Digest)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.client.Do(request)
	if err != nil {
		return p.Result{}, ErrConfigurator
	}
	defer response.Body.Close()
	var out p.Result
	if response.StatusCode != http.StatusOK || decodeJSON(response.Body, maxMessage, &out) != nil || out.Version != p.Version {
		return p.Result{}, ErrContract
	}
	return out, nil
}
