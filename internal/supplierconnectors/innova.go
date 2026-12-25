package supplierconnectors

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/textproto"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/html"
)

const InnovaFTP = "ftp://ftp.innovaspa.it:21"
const innovaSite = "https://www.innovativewear.com"

var unavailable = errors.New("Risorsa Innova non disponibile")
var files = map[string]string{"stock": "InnovaCSV.csv", "colors": "CodiciMarcheColori.csv", "descriptions": "CaratteristicheArticoliVarianti.csv"}

type InnovaRequest struct {
	Access         Probe
	Resource, Path string
}

func download(ctx context.Context, p Probe, resource string) ([]byte, error) {
	u, v := p.Credentials["transfer_user"], p.Credentials["transfer_password"]
	endpoint, path := InnovaFTP, files[resource]
	switch p.Supplier {
	case "innova":
	case "rossini", "sols":
		if resource != "stock" && resource != "check" {
			return nil, unavailable
		}
		if p.Supplier == "rossini" {
			endpoint, path = "ftp://ftp.rossini1969.it:21", "dispo.csv"
		} else {
			endpoint, path = "ftp://transfer.sols-italia.it:21", "export_complete.csv"
		}
	default:
		return nil, unavailable
	}
	if p.Channel != "transfer" || p.Endpoint != endpoint || u == "" || v == "" || strings.ContainsAny(u+v, "\r\n\x00") || resource != "check" && path == "" {
		return nil, unavailable
	}
	d := net.Dialer{Timeout: 8 * time.Second}
	conn, e := d.DialContext(ctx, "tcp4", strings.TrimPrefix(endpoint, "ftp://"))
	if e != nil {
		return nil, unavailable
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(60 * time.Second))
	c := textproto.NewConn(conn)
	defer c.Close()
	command := func(code int, format string, args ...any) (string, error) {
		if e := c.PrintfLine(format, args...); e != nil {
			return "", e
		}
		_, msg, e := c.ReadResponse(code)
		return msg, e
	}
	if _, _, e = c.ReadResponse(220); e != nil {
		return nil, unavailable
	}
	if _, e = command(331, "USER %s", u); e != nil {
		return nil, unavailable
	}
	if _, e = command(230, "PASS %s", v); e != nil {
		return nil, unavailable
	}
	if resource == "check" {
		return nil, nil
	}
	if _, e = command(200, "TYPE I"); e != nil {
		return nil, unavailable
	}
	msg, e := command(227, "PASV")
	if e != nil {
		return nil, unavailable
	}
	// Never use the host from PASV. Only the original control peer is allowed.
	_, address, _ := strings.Cut(msg, "(")
	address, _, _ = strings.Cut(address, ")")
	fields := strings.Split(address, ",")
	if len(fields) != 6 {
		return nil, unavailable
	}
	hi, e1 := strconv.ParseUint(fields[4], 10, 8)
	lo, e2 := strconv.ParseUint(fields[5], 10, 8)
	port := hi*256 + lo
	if e1 != nil || e2 != nil || port < 1024 {
		return nil, unavailable
	}
	data, e := d.DialContext(ctx, "tcp4", net.JoinHostPort(conn.RemoteAddr().(*net.TCPAddr).IP.String(), strconv.Itoa(int(port))))
	if e != nil {
		return nil, unavailable
	}
	defer data.Close()
	data.SetDeadline(time.Now().Add(50 * time.Second))
	if _, e = command(1, "RETR %s", path); e != nil {
		return nil, unavailable
	}
	b, e := io.ReadAll(io.LimitReader(data, (48<<20)+1))
	if e != nil || len(b) == 0 || len(b) > 48<<20 {
		return nil, unavailable
	}
	if _, _, e = c.ReadResponse(226); e != nil {
		return nil, unavailable
	}
	return b, nil
}

type Innova struct {
	mu       sync.Mutex
	client   *http.Client
	until    time.Time
	identity [32]byte
	article  string
	photos   map[string]string
}

var imageCode = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.+-]{0,64}$`)
var photo = regexp.MustCompile(`product_photo_download\?[^"'<>]*?\bid=([0-9]+)`)
var numeric = regexp.MustCompile(`^[0-9]+$`)

func photoIDs(body []byte) map[string]string {
	m := photo.FindSubmatch(body)
	if len(m) != 2 {
		return nil
	}
	urls := map[string]string{"": innovaSite + "/product_photo_download?id=" + string(m[1])}
	z := html.NewTokenizer(strings.NewReader(string(body)))
	for {
		k := z.Next()
		if k == html.ErrorToken {
			return urls
		}
		if k != html.StartTagToken && k != html.SelfClosingTagToken {
			continue
		}
		var color, id string
		for _, a := range z.Token().Attr {
			switch a.Key {
			case "data-color":
				color = strings.ToUpper(strings.TrimSpace(a.Val))
			case "data-fid1":
				id = strings.TrimSpace(a.Val)
			}
		}
		if color != "" && numeric.MatchString(id) {
			urls[color] = urls[""] + "&color=" + id
		}
	}
}
func (i *Innova) get(ctx context.Context, target string, limit int64) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, "GET", target, nil)
	if e != nil {
		return nil, unavailable
	}
	req.Header.Set("Referer", innovaSite+"/")
	res, e := i.client.Do(req)
	if e != nil {
		return nil, unavailable
	}
	defer res.Body.Close()
	if res.StatusCode != 200 || res.Request.URL.Path == "/users/sign_in" {
		return nil, unavailable
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if e != nil || int64(len(b)) > limit || len(b) == 0 {
		return nil, unavailable
	}
	return b, nil
}
func (i *Innova) Fetch(ctx context.Context, r InnovaRequest) ([]byte, error) {
	p := r.Access
	if r.Resource != "image" {
		return download(ctx, p, r.Resource)
	}
	code, color, _ := strings.Cut(r.Path, ":")
	if p.Supplier != "innova" || p.Channel != "portal" || p.Endpoint != InnovaPortal || !imageCode.MatchString(code) || len(color) > 64 {
		return nil, unavailable
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	id := sha256.Sum256([]byte(fmt.Sprintf("%q:%q", p.Credentials["portal_user"], p.Credentials["portal_password"])))
	if i.client == nil || id != i.identity || time.Now().After(i.until) {
		client := session(innovaSite)
		if !login(ctx, p, client) {
			return nil, unavailable
		}
		i.client, i.identity, i.until, i.article = client, id, time.Now().Add(10*time.Minute), ""
	}
	if i.article != code {
		b, e := i.get(ctx, innovaSite+"/vendita/"+strings.ToLower(code), 4<<20)
		if e != nil {
			i.client = nil
			return nil, e
		}
		i.article, i.photos = code, photoIDs(b)
	}
	target := i.photos[color]
	if target == "" {
		return nil, unavailable
	}
	b, e := i.get(ctx, target, 16<<20)
	if e != nil || !strings.HasPrefix(http.DetectContentType(b), "image/") {
		return nil, unavailable
	}
	return b, nil
}
