package shopmodules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"regexp"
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
	API    int               `json:"api"`
	UI     int               `json:"ui"`
	Schema int               `json:"schema"`
	Rules  int               `json:"rules,omitempty"`
	JS     string            `json:"js_sha256"`
	CSS    string            `json:"css_sha256"`
	Assets map[string]string `json:"assets,omitempty"`
}

var positionAsset = regexp.MustCompile(`^[0-9]{3}\.(webp|jpg|png)$`)

func (c ExtensionContract) compatible(d Descriptor) bool {
	if c.Descriptor != d || c.API != 1 || c.Schema != 1 || !releasefeed.ValidDigest(c.JS) || !releasefeed.ValidDigest(c.CSS) {
		return false
	}
	switch c.UI {
	case 1:
		return len(c.Assets) == 0 && (c.Rules == 0 || c.Rules == p.Version)
	case 2:
		return len(c.Assets) == 0 && c.Rules == p.Version
	case 3:
		if c.Rules != p.Version || c.Assets["admin.js"] == "" || c.Assets["admin.css"] == "" {
			return false
		}
		for name, sum := range c.Assets {
			if (name != "admin.js" && name != "admin.css" && !positionAsset.MatchString(name)) || !releasefeed.ValidDigest(sum) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

func ServeConfigurator(ctx context.Context, socket, token, digest string, contract ExtensionContract, js, css []byte, assets map[string][]byte, evaluate func(p.Request) p.Result) error {
	if !releasefeed.ValidDigest(digest) || !contract.compatible(contract.Descriptor) || contract.JS != Digest(js) || contract.CSS != Digest(css) || len(js) == 0 || len(css) == 0 || len(js) > maxAsset || len(css) > maxAsset {
		return ErrContract
	}
	mux := http.NewServeMux()
	for name, sum := range contract.Assets {
		data := assets[name]
		if len(data) == 0 || len(data) > maxAsset || Digest(data) != sum {
			return ErrContract
		}
		mux.HandleFunc("GET /"+name, func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(data) })
	}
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
			result := evaluate(in)
			// Older hosts reject unknown JSON fields in the rules response.
			if result.NativeSupported {
				w.Header().Set("X-Configurator-HTML", "2")
			}
			_ = json.NewEncoder(w).Encode(result)
		})
	}
	mux.HandleFunc("GET /languages", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"locales": []string{"it", "en", "fr", "de", "es"}, "dictionary": "configurator", "custom": true})
	})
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

// ProbeDeployment checks the executable and all signed assets before traffic reopens.
// Keep routine readiness checks inexpensive.
func (c *ConfiguratorClient) ProbeDeployment(ctx context.Context) error {
	info, err := c.contract(ctx)
	if err != nil {
		return err
	}
	names := []string{"pilot.js", "pilot.css"}
	for name := range info.Assets {
		names = append(names, name)
	}
	for _, name := range names {
		if _, err := c.readAsset(ctx, info, name); err != nil {
			return err
		}
	}
	if info.UI >= 2 {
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
	return c.SurfaceAsset(ctx, name, false)
}

// UI 1 and 2 serve one bundle on both surfaces. Only the authenticated route
// may select the separate administration bundle in UI 3.
func (c *ConfiguratorClient) SurfaceAsset(ctx context.Context, name string, admin bool) ([]byte, error) {
	if name != "pilot.js" && name != "pilot.css" && !positionAsset.MatchString(name) {
		return nil, ErrContract
	}
	info, err := c.contract(ctx)
	if err != nil {
		return nil, err
	}
	if admin && info.UI == 3 {
		switch name {
		case "pilot.js":
			name = "admin.js"
		case "pilot.css":
			name = "admin.css"
		}
	}
	return c.readAsset(ctx, info, name)
}

func (c *ConfiguratorClient) readAsset(ctx context.Context, info ExtensionContract, name string) ([]byte, error) {
	expected := info.Assets[name]
	switch name {
	case "pilot.js":
		expected = info.JS
	case "pilot.css":
		expected = info.CSS
	}
	if expected == "" {
		return nil, ErrContract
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
	if info.Rules != p.Version || info.UI < 2 {
		return ErrContract
	}
	return nil
}

func (c *ConfiguratorClient) Evaluate(ctx context.Context, in p.Request) (p.Result, error) {
	if in.Native != nil && len(in.Native.Phrases) > 0 {
		// Older modules reject unknown fields. Only send the dictionary after negotiation.
		body, err := c.get(ctx, "languages")
		var support struct {
			Locales    []string
			Dictionary string
			Custom     bool
		}
		if err == nil {
			err = decodeJSON(body, 4096, &support)
			body.Close()
		}
		if err != nil || support.Dictionary != "configurator" || !support.Custom {
			page := *in.Native
			page.Phrases = nil
			in.Native = &page
		}
	}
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
	out.NativeSupported = response.Header.Get("X-Configurator-HTML") == "2"
	return out, nil
}
