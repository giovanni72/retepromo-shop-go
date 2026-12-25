package supplierconnectors

import (
	"app/internal/supplierconnectors/koala"
	"bytes"
	"encoding/json"
	"net/url"
	"strconv"
	"strings"
)

type topRequest func(string, map[string]string, string) ([]byte, error)

func topExport(in FileRequest, send topRequest) ([]byte, error) {
	p := in.Access
	if !koala.ValidTopPage(in.Brand, in.Page) {
		return nil, remoteError
	}
	b, e := send(p.Endpoint+"/authenticate", map[string]string{"username": p.Credentials["api_user"], "password": p.Credentials["api_password"]}, "")
	var auth struct{ Token string }
	if e != nil || json.Unmarshal(b, &auth) != nil || auth.Token == "" || strings.ContainsAny(auth.Token, "\r\n") {
		return nil, remoteError
	}
	get := func(path string, q url.Values) ([]byte, error) {
		return send(p.Endpoint+"/"+path+"?"+q.Encode(), nil, auth.Token)
	}
	b, e = get("products/all", url.Values{"brand": {in.Brand}, "lang": {"it"}, "usage_right": {"b2b_b2c"}, "page_number": {strconv.Itoa(in.Page)}, "page_size": {"3"}})
	var page topPage
	if e != nil || json.Unmarshal(b, &page) != nil || !page.valid(in.Page, 3) {
		return nil, remoteError
	}
	var data struct {
		Products []json.RawMessage `json:"products"`
		Prices   []json.RawMessage `json:"prices"`
		Stock    []json.RawMessage `json:"stock"`
		Total    int               `json:"total_count"`
		Page     int               `json:"page_number"`
	}
	data.Total, data.Page = page.Total, in.Page
	seen := map[string]bool{}
	remaining := 48<<20 - len(b)
	for _, raw := range page.Items {
		var item struct{ CatalogReference, Brand, SaleState string }
		if json.Unmarshal(raw, &item) != nil || item.Brand != in.Brand || item.CatalogReference == "" || seen[item.CatalogReference] {
			return nil, remoteError
		}
		seen[item.CatalogReference] = true
		if item.SaleState == "discontinued_item" {
			continue
		}
		data.Products = append(data.Products, raw)
		for _, path := range []string{"products/price", "products/inventory"} {
			target := &data.Prices
			if path == "products/inventory" {
				target = &data.Stock
			}
			total := 0
			for n := 1; n <= 100; n++ {
				b, e = get(path, url.Values{"catalog_reference": {item.CatalogReference}, "page_number": {strconv.Itoa(n)}, "page_size": {"1000"}})
				remaining -= len(b)
				if e != nil || remaining < 0 {
					return nil, remoteError
				}
				var result topPage
				var rows []json.RawMessage
				last := true
				if n == 1 && json.Unmarshal(b, &rows) == nil && len(rows) > 0 {
					if len(rows) > 1000 {
						return nil, remoteError
					}
				} else if json.Unmarshal(b, &result) != nil {
					return nil, remoteError
				} else if result.SKU != "" && n == 1 {
					rows = []json.RawMessage{b}
				} else {
					if !result.valid(n, 1000) || result.Total > 100000 || n > 1 && total != result.Total {
						return nil, remoteError
					}
					total = result.Total
					rows = result.Items
					last = n*1000 >= total
				}
				for _, row := range rows {
					var ref struct{ CatalogReference string }
					if json.Unmarshal(row, &ref) != nil || ref.CatalogReference != item.CatalogReference {
						return nil, remoteError
					}
				}
				*target = append(*target, rows...)
				if last {
					break
				}
			}
		}
	}
	b, e = json.Marshal(data)
	if e != nil || len(b) > 64<<20 {
		return nil, remoteError
	}
	if _, e = koala.List("toptex", bytes.NewReader(b), ""); e != nil {
		return nil, remoteError
	}
	return b, nil
}

type topPageNumber int

func (n *topPageNumber) UnmarshalJSON(data []byte) error {
	var raw json.Number
	if json.Unmarshal(data, &raw) != nil {
		return remoteError
	}
	value, e := strconv.ParseInt(string(raw), 10, 32)
	if e != nil || value < 1 {
		return remoteError
	}
	*n = topPageNumber(value)
	return nil
}

type topPage struct {
	SKU   string
	Items []json.RawMessage
	Total int           `json:"total_count"`
	Page  topPageNumber `json:"page_number"`
	Size  topPageNumber `json:"page_size"`
}

func (p topPage) valid(n, size int) bool {
	return int(p.Page) == n && int(p.Size) == size && p.Total > 0 && len(p.Items) > 0 && len(p.Items) == min(size, p.Total-(n-1)*size)
}
