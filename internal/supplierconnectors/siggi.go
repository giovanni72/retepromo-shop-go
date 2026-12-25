package supplierconnectors

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"io"
	"net"
	"regexp"
	"strings"
	"time"

	"app/internal/supplierconnectors/koala"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

var siggiFilename = regexp.MustCompile(`(?i)^FTDB2X[0-9A-Z._-]*\.CSV$`)

func siggiLatest(names []string, today string) string {
	var latest, current string
	for _, n := range names {
		if !siggiFilename.MatchString(n) || strings.Contains(n, "..") {
			continue
		}
		if n > latest {
			latest = n
		}
		if strings.HasPrefix(strings.ToUpper(n), "FTDB2X"+today) && n > current {
			current = n
		}
	}
	if current != "" {
		return current
	}
	return latest
}

func siggiValid(data []byte) bool {
	if len(data) == 0 || bytes.Contains(data, []byte{0}) || bytes.HasPrefix(bytes.TrimSpace(data), []byte("<")) {
		return false
	}
	for _, sep := range []rune{';', ',', '\t', '|'} {
		rd := csv.NewReader(bytes.NewReader(data))
		rd.Comma = sep
		header, e := rd.Read()
		if e != nil || len(header) < 2 {
			continue
		}
		count := 0
		for {
			_, e = rd.Read()
			if e != nil {
				break
			}
			count++
		}
		if e == io.EOF && count > 0 {
			return true
		}
	}
	return false
}

func SiggiFile(ctx context.Context, p Probe, policy []byte) ([]byte, error) {
	var pins map[string]map[string]string
	if p.Supplier != "siggi" || p.Channel != "transfer" || p.Endpoint != koala.Remotes["siggi"].Endpoint || json.Unmarshal(policy, &pins) != nil || pins["siggi"]["transfer"] != p.Endpoint || pins["siggi"]["host_key"] == "" {
		return nil, remoteError
	}
	user, pass := p.Credentials["transfer_user"], p.Credentials["transfer_password"]
	if user == "" || pass == "" {
		return nil, remoteError
	}
	addr := strings.TrimPrefix(p.Endpoint, "sftp://")
	dial := net.Dialer{Timeout: 10 * time.Second}
	conn, e := dial.DialContext(ctx, "tcp", addr)
	if e != nil {
		return nil, remoteError
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(90 * time.Second))
	cc, ch, requests, e := ssh.NewClientConn(conn, addr, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password(pass)}, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		if ssh.FingerprintSHA256(key) != pins["siggi"]["host_key"] {
			return remoteError
		}
		return nil
	}})
	if e != nil {
		return nil, remoteError
	}
	client := ssh.NewClient(cc, ch, requests)
	defer client.Close()
	fs, e := sftp.NewClient(client)
	if e != nil {
		return nil, remoteError
	}
	defer fs.Close()
	items, e := fs.ReadDir("/")
	if e != nil {
		return nil, remoteError
	}
	sizes := map[string]int64{}
	names := []string{}
	for _, f := range items {
		if f.Mode().IsRegular() {
			names = append(names, f.Name())
			sizes[f.Name()] = f.Size()
		}
	}
	loc, e := time.LoadLocation("Europe/Rome")
	if e != nil {
		return nil, remoteError
	}
	name := siggiLatest(names, time.Now().In(loc).Format("20060102"))
	size := sizes[name]
	if name == "" || size <= 0 || size > 48<<20 {
		return nil, remoteError
	}
	file, e := fs.Open("/" + name)
	if e != nil {
		return nil, remoteError
	}
	defer file.Close()
	raw, e := io.ReadAll(io.LimitReader(file, size+1))
	if e != nil || int64(len(raw)) != size || !siggiValid(raw) {
		return nil, remoteError
	}
	return raw, nil
}
