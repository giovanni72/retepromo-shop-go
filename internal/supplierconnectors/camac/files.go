package camac

import (
	"archive/zip"
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

const MaxBytes = 64 << 20
const Prefix = "CMC-"

var decimal = regexp.MustCompile("^[0-9]{1,8}([.,][0-9]{1,6})?$")

// Preserve four decimal places from the wholesale list. Conversion to cents
// happens only at the central catalogue boundary.
func Net(s string) (int64, error) {
	s = strings.TrimSpace(s)
	if !decimal.MatchString(s) {
		return 0, errors.New("prezzo netto non valido")
	}
	whole, fraction, _ := strings.Cut(strings.ReplaceAll(s, ",", "."), ".")
	n, _ := strconv.ParseInt(whole+(fraction + "00000")[:5], 10, 64)
	if n < 5 {
		return 0, errors.New("prezzo netto nullo")
	}
	return (n + 5) / 10, nil
}

func PriceList(data []byte) (map[string]int64, error) {
	if len(data) > 192<<20 {
		return nil, errors.New("listino troppo grande")
	}
	return ReadPriceList(bytes.NewReader(data))
}
func ReadPriceList(src io.Reader) (map[string]int64, error) {
	reader := bufio.NewReaderSize(src, 65536)
	head, err := reader.ReadSlice('\n')
	if err != nil {
		return nil, errors.New("intestazione CSV non valida")
	}
	head = bytes.TrimPrefix(head, []byte{239, 187, 191})
	r := csv.NewReader(io.MultiReader(bytes.NewReader(bytes.Clone(head)), reader))
	if bytes.Count(head, []byte(";")) > bytes.Count(head, []byte(",")) {
		r.Comma = ';'
	}
	headers, err := r.Read()
	if err != nil {
		return nil, errors.New("intestazione CSV non valida")
	}
	sku, price := -1, -1
	for i, h := range headers {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "sku":
			if sku >= 0 {
				return nil, errors.New("colonna SKU duplicata")
			}
			sku = i
		case "prezzo unita", "prezzo unità":
			if price >= 0 {
				return nil, errors.New("colonna prezzo duplicata")
			}
			price = i
		}
	}
	if sku < 0 || price < 0 {
		return nil, errors.New("servono le colonne sku e prezzo unita")
	}
	result := map[string]int64{}
	for line := 2; ; line++ {
		row, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("CSV non valido alla riga %d", line)
		}
		code := strings.Clone(strings.ToUpper(strings.TrimSpace(row[sku])))
		raw := strings.TrimSpace(row[price])
		if code != "" && decimal.MatchString(raw) && strings.Trim(raw, "0.,") == "" {
			continue
		}
		value, err := Net(raw)
		if code == "" || err != nil {
			return nil, fmt.Errorf("SKU o prezzo non valido alla riga %d", line)
		}
		key := Prefix + code
		if prev, ok := result[key]; ok && prev != value {
			return nil, fmt.Errorf("prezzi discordanti per %s", key)
		}
		result[key] = value
	}
	if len(result) == 0 {
		return nil, errors.New("listino vuoto")
	}
	return result, nil
}

func Stock(data []byte) (map[string]int64, error) {
	return StockRows(data, nil)
}
func StockRows(data []byte, invalid *[]string) (map[string]int64, error) {
	return ReadStock(bytes.NewReader(data), int64(len(data)), invalid)
}
func ReadStock(src io.ReaderAt, size int64, invalid *[]string) (map[string]int64, error) {
	if size > MaxBytes {
		return nil, errors.New("archivio troppo grande")
	}
	z, err := zip.NewReader(src, size)
	if err != nil {
		return nil, errors.New("ZIP Camac non valido")
	}
	var rows map[string]int64
	for _, f := range z.File {
		if f.Name != "export_stockall.json" {
			continue
		}
		if rows != nil || f.UncompressedSize64 > 128<<20 {
			return nil, errors.New("archivio ambiguo o troppo grande")
		}
		file, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer file.Close()
		rows, err = parseRows(io.LimitReader(file, (128<<20)+1), invalid)
		if err != nil {
			return nil, err
		}
	}
	if invalid != nil {
		for _, sku := range *invalid {
			delete(rows, sku)
		}
	}
	if len(rows) == 0 {
		return nil, errors.New("disponibilità Camac assenti")
	}
	return rows, nil
}

func parseRows(r io.Reader, invalid *[]string) (map[string]int64, error) {
	d := json.NewDecoder(r)
	d.UseNumber()
	object := func() bool { t, e := d.Token(); return e == nil && t == json.Delim('{') }
	bad := errors.New("formato disponibilità Camac non valido")
	if !object() {
		return nil, bad
	}
	var rows map[string]int64
	for d.More() {
		key, err := d.Token()
		if err != nil {
			return nil, bad
		}
		if key != "tabular" {
			var skip json.RawMessage
			if d.Decode(&skip) != nil {
				return nil, bad
			}
			continue
		}
		if rows != nil || !object() {
			return nil, bad
		}
		rows = map[string]int64{}
		for d.More() {
			k, e := d.Token()
			var row struct {
				SKU       string
				Available any
			}
			if e != nil || d.Decode(&row) != nil || row.SKU != k || strings.TrimSpace(row.SKU) == "" {
				return nil, bad
			}
			sku := Prefix + strings.ToUpper(strings.TrimSpace(row.SKU))
			if _, ok := rows[sku]; ok {
				return nil, fmt.Errorf("SKU duplicato %s", sku)
			}
			raw := strings.TrimSuffix(strings.TrimSpace(fmt.Sprint(row.Available)), "+")
			n, e := strconv.ParseUint(raw, 10, 31)
			if e != nil || n > 999999 {
				if invalid != nil {
					*invalid = append(*invalid, sku)
					rows[sku] = -1
					continue
				}
				return nil, fmt.Errorf("quantità non valida per %s", sku)
			}
			rows[sku] = int64(n)
		}
		if _, err = d.Token(); err != nil {
			return nil, bad
		}
	}
	if _, err := d.Token(); err != nil || d.Decode(new(any)) != io.EOF {
		return nil, bad
	}
	return rows, nil
}
