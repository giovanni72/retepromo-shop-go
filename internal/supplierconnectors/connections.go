package supplierconnectors

import (
	"app/internal/supplierconnectors/camac"
	"app/internal/supplierconnectors/gor"
	"app/internal/supplierconnectors/koala"
	"bytes"
	"context"
	"encoding/json"
	"net/url"

	"regexp"
	"slices"
	"strconv"
	"strings"
)

type Config struct {
	API      string              `json:"api"`
	Portal   string              `json:"portal"`
	Protocol string              `json:"protocol"`
	Host     string              `json:"host"`
	Port     int                 `json:"port"`
	Paths    map[string]string   `json:"paths"`
	Sources  map[string][]string `json:"sources"`
}

var Code = regexp.MustCompile(`^[a-z][a-z0-9_-]{1,39}$`)
var hostName = regexp.MustCompile(`^[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)*\.[a-zA-Z]{2,63}$`)

func HTTPS(raw string) bool {
	u, e := url.Parse(raw)
	return len(raw) <= 512 && e == nil && u.Scheme == "https" && u.User == nil && hostName.MatchString(u.Host) && !strings.ContainsAny(raw, "?#\\")
}
func (c Config) Valid(id string) bool {
	if !Code.MatchString(id) || c.Portal != "" && !HTTPS(c.Portal) || c.API != "" && !HTTPS(c.API) && !(id == "socim" && c.API == koala.Remotes[id].Endpoint) {
		return false
	}
	if src, ok := koala.Remotes[id]; ok {
		if endpoint := c.Endpoint(koala.Channel(id)); endpoint != "" && endpoint != src.Endpoint {
			return false
		}
	}
	if gor.Supported(id) && (c.API != "" && c.API != gor.Lookup(id).Endpoint || c.Protocol != "" || c.Portal != "" || len(c.Sources) > 0) {
		return false
	}
	if id == "camac" && (c.API != "" || c.Protocol != "" || len(c.Sources) > 0 || c.Portal != "" && c.Portal != CamacPortal) {
		return false
	}
	if id == "socim" && c.Portal != "" && c.Portal != SocimPortal {
		return false
	}
	if id == "innova" && c.Portal != "" && c.Portal != InnovaPortal {
		return false
	}
	if c.Protocol == "" {
		if c.Host != "" || c.Port != 0 || len(c.Paths) > 0 {
			return false
		}
	} else if !slices.Contains([]string{"sftp", "ftps", "ftp"}, c.Protocol) || len(c.Host) > 253 || !hostName.MatchString(c.Host) || c.Port < 1 || c.Port > 65535 {
		return false
	}
	for k, p := range c.Paths {
		if !slices.Contains([]string{"catalog", "prices", "stock", "images"}, k) || len(p) > 512 || strings.ContainsAny(p, "\r\n\x00") || strings.Contains(p, "..") {
			return false
		}
	}
	for k, v := range c.Sources {
		if !slices.Contains([]string{"catalog", "prices", "stock", "images", "variants", "pdf", "arrivals", "descriptions"}, k) || len(v) > 4 {
			return false
		}
		for i, s := range v {
			if slices.Contains(v[:i], s) || !(s == "file" || s == "api" && c.API != "" || s == "portal" && c.Portal != "" || s == "transfer" && c.Protocol != "") {
				return false
			}
		}
	}
	return true
}

const InnovaPortal = "https://www.innovativewear.com/users/sign_in"
const CamacPortal = "https://action-wear.com/customer/account/login/"

type Probe struct {
	Supplier, Channel, Endpoint string
	Credentials                 map[string]string
}

func (c Config) Endpoint(channel string) string {
	switch channel {
	case "portal":
		return c.Portal
	case "api", "stock", "prices":
		return c.API
	case "transfer":
		if c.Protocol != "" {
			return c.Protocol + "://" + c.Host + ":" + strconv.Itoa(c.Port)
		}
	}
	return ""
}
func Fields(id, channel string) []string {
	if id == "socim" && channel == "portal" {
		return []string{"portal_user", "portal_password"}
	}
	if src, ok := koala.Remotes[id]; ok && koala.Channel(id) == channel {
		return src.Keys
	}
	if gor.Supported(id) {
		if channel == "api" {
			return []string{"api_user", "api_password"}
		}
		return nil
	}
	switch channel {
	case "portal":
		return []string{"portal_user", "portal_password", "customer", "company"}
	case "transfer":
		if id != "camac" {
			return []string{"transfer_user", "transfer_password", "private_key", "passphrase"}
		}
	case "api":
		if id == "camac" {
			return []string{"catalog"}
		}
		return []string{"catalog", "api_user", "api_password"}
	case "stock":
		return []string{"stock"}
	case "prices":
		if id != "camac" {
			return []string{"prices"}
		}
	}
	return nil
}

const Unavailable = "unavailable"

func Check(ctx context.Context, p Probe, policy []byte) string {
	if !Code.MatchString(p.Supplier) || len(Fields(p.Supplier, p.Channel)) == 0 {
		return Unavailable
	}
	if _, ok := koala.Remotes[p.Supplier]; ok && p.Supplier != "siggi" && p.Channel == koala.Channel(p.Supplier) {
		if p.Supplier == "basic" || p.Supplier == "toptex" {
			return Unavailable
		}
		b, e := remoteStock(ctx, p)
		if e == nil {
			if _, e = koala.Stock(p.Supplier, bytes.NewReader(b)); e == nil {
				return "ok"
			}
		}
		return "failed"
	}
	if gor.Supported(p.Supplier) {
		b, e := GorFetch(ctx, GorRequest{Access: p})
		if e == nil {
			if _, e = gor.Stock(p.Supplier, bytes.NewReader(b)); e == nil {
				return "ok"
			}
		}
		return "failed"
	}
	if p.Supplier == "camac" && (p.Channel == "api" || p.Channel == "stock") {
		op, key := "brands", "catalog"
		if p.Channel == "stock" {
			op, key = "stock", "stock"
		}
		b, e := camac.Fetch(ctx, camac.Request{Operation: op, Token: p.Credentials[key]})
		if e == nil {
			if op == "brands" {
				v, e := camac.Labels(b)
				if e == nil && len(v) > 0 {
					return "ok"
				}
			} else {
				v, e := camac.Stock(b)
				if e == nil && len(v) > 0 {
					return "ok"
				}
			}
		}
		return "failed"
	}
	if p.Supplier == "innova" && p.Channel == "transfer" && p.Endpoint == InnovaFTP {
		if _, e := download(ctx, p, "check"); e == nil {
			return "ok"
		}
		return "failed"
	}
	if p.Channel == "portal" {
		if p.Supplier == "socim" {
			if socimLogin(ctx, p, session(socimHost)) {
				return "ok"
			}
			return "failed"
		}
		if !(p.Supplier == "innova" && p.Endpoint == InnovaPortal || p.Supplier == "camac" && p.Endpoint == CamacPortal) {
			return Unavailable
		}
		if portal(ctx, p) {
			return "ok"
		}
		return "failed"
	}
	// Only the module operator can authorize outbound destinations and SSH keys.
	var pins map[string]map[string]string
	if json.Unmarshal(policy, &pins) != nil || p.Endpoint == "" || pins[p.Supplier][p.Channel] != p.Endpoint {
		return Unavailable
	}
	if p.Channel == "transfer" {
		if strings.HasPrefix(p.Endpoint, "ftp://") {
			return Unavailable
		}
		if transfer(ctx, p, pins[p.Supplier]["host_key"]) {
			return "ok"
		}
	} else if HTTPS(p.Endpoint) && api(ctx, p) {
		return "ok"
	}
	return "failed"
}
