package camac

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Request struct {
	Operation string
	Token     string
	Brand     string
	Page      int
	Path      string
}

const store = "https://action-wear.com"
const stockHost = "https://api.action-wear.com"
const MediaBase = store + "/media/catalog/product"
const PageSize = 250

var brandCode = regexp.MustCompile("^[0-9]{1,14}$")
var mediaPath = regexp.MustCompile("^/[a-zA-Z0-9_./-]+$")
var ErrConnection = errors.New("servizio Camac non raggiungibile")
var ErrCredential = errors.New("credenziali Camac non accettate")

func Fetch(ctx context.Context, in Request) ([]byte, error) {
	client := &http.Client{Timeout: 120 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return fetch(ctx, client, in)
}

func fetch(ctx context.Context, client *http.Client, in Request) ([]byte, error) {
	const products = store + "/rest/it/V1/products"
	token := strings.TrimSpace(in.Token)
	if token == "" && in.Operation != "image" {
		return nil, ErrCredential
	}
	var endpoint string
	limit := MaxBytes
	switch in.Operation {
	case "brands":
		endpoint = products + "/attributes/mgs_brand/options"
	case "options":
		switch in.Path {
		case "camac_tessuto", "camac_fit", "camac_certificazione":
		default:
			return nil, errors.New("attributo sconosciuto")
		}
		endpoint = products + "/attributes/" + in.Path + "/options"
	case "catalog":
		if !brandCode.MatchString(in.Brand) || in.Page < 1 || in.Page > 5000 {
			return nil, errors.New("marchio o pagina non validi")
		}
		q := url.Values{}
		const filter = "searchCriteria[filter_groups][0][filters][0]"
		q.Set(filter+"[field]", "mgs_brand")
		q.Set(filter+"[value]", in.Brand)
		q.Set(filter+"[condition_type]", "eq")
		q.Set("searchCriteria[sortOrders][0][field]", "sku")
		q.Set("searchCriteria[sortOrders][0][direction]", "ASC")
		q.Set("searchCriteria[pageSize]", strconv.Itoa(PageSize))
		q.Set("searchCriteria[currentPage]", strconv.Itoa(in.Page))
		endpoint = products + "?" + q.Encode()
	case "base":
		if !baseCode.MatchString(in.Path) {
			return nil, errors.New("modello non valido")
		}
		endpoint = products + "/" + in.Path
	case "image":
		if !mediaPath.MatchString(in.Path) || strings.Contains(in.Path, "..") {
			return nil, errors.New("percorso immagine non valido")
		}
		endpoint = MediaBase + in.Path
		token = ""
		limit = 16 << 20
	case "stock":
		raw, err := get(ctx, client, stockHost+"/rest/it/V1/stockall?output=json&compress=1", token, 16384)
		if err != nil {
			return nil, err
		}
		var link string
		bad := errors.New("esportazione Camac non valida o scaduta")
		if json.Unmarshal(raw, &link) != nil {
			return nil, bad
		}
		base, query, _ := strings.Cut(link, "?")
		switch base {
		case stockHost + "/rest/V1/export-download":
			params, err := url.ParseQuery(query)
			expires, _ := strconv.ParseInt(params.Get("expires"), 10, 64)
			if err != nil || params.Get("file") != "export/stock/export_stockall.json.zip" || params.Get("signature") == "" || expires <= time.Now().Unix() {
				return nil, bad
			}
			for _, values := range params {
				if len(values) != 1 {
					return nil, bad
				}
			}
			token = ""
		case stockHost + "/storage/export/stock/export_stockall.json.zip":
		default:
			return nil, bad
		}
		endpoint = link
	default:
		return nil, errors.New("operazione Camac sconosciuta")
	}
	return get(ctx, client, endpoint, token, limit)
}

func get(ctx context.Context, client *http.Client, endpoint, token string, limit int) ([]byte, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, ErrConnection
	}
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
		r.Header.Set("Accept", "application/json")
	}
	res, err := client.Do(r)
	if err != nil {
		return nil, ErrConnection
	}
	defer res.Body.Close()
	if res.StatusCode == 401 || res.StatusCode == 403 {
		return nil, ErrCredential
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("Camac HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, int64(limit)+1))
	if err != nil || len(b) == 0 || len(b) > limit {
		return nil, errors.New("risposta Camac vuota, incompleta o troppo grande")
	}
	return b, nil
}
