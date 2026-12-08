package koalaconnector

import (
	"context"
	"errors"
	"io"
	"net"
	"net/url"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"app/internal/koalaprotocol"
)

var transfers = make(chan struct{}, 2)

func (*Connector) Download(ctx context.Context, f koalaprotocol.FileServer, sourcePath string) ([]byte, error) {
	if !koalaprotocol.ValidImagePath(sourcePath) {
		return nil, koalaprotocol.ErrFTPImageInvalid
	}
	root := strings.TrimPrefix(f.RootDirectory, "/")
	if !strings.HasPrefix(f.RootDirectory, "/") || (root != "" && !koalaprotocol.ValidPath(root)) ||
		(f.TLSMode != "required" && f.TLSMode != "implicit" && f.TLSMode != "disabled") ||
		f.TimeoutSeconds < 1 || f.TimeoutSeconds > 60 || strings.ContainsAny(f.Username+f.Password, "\r\n\x00") {
		return nil, koalaprotocol.ErrFTPRead
	}
	select {
	case transfers <- struct{}{}:
		defer func() { <-transfers }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, (time.Duration(f.TimeoutSeconds)+2)*time.Second)
	defer cancel()
	scheme := "ftp"
	if f.TLSMode == "implicit" {
		scheme = "ftps"
	}
	resource := "/" + strings.TrimSuffix(f.RootDirectory, "/") + "/" + sourcePath
	parts := strings.Split(resource, "/")
	for i, part := range parts {
		parts[i] = url.PathEscape(part)
	}
	route := url.URL{Scheme: scheme, Host: net.JoinHostPort(f.Host, strconv.Itoa(f.Port)), Path: resource, RawPath: strings.Join(parts, "/")}
	params := []string{"--disable", "--config", "-", "--silent", "--globoff", "--noproxy", "*", "--proto", "=ftp,ftps", "--path-as-is",
		"--max-filesize", strconv.Itoa(koalaprotocol.MaxImageBytes), "--connect-timeout", "8", "--ftp-skip-pasv-ip", "--max-time", strconv.Itoa(f.TimeoutSeconds)}
	if f.TLSMode == "required" {
		params = append(params, "--ssl-reqd")
	}
	if !f.Passive {
		params = append(params, "--ftp-port", "-")
	}
	cmd := exec.CommandContext(ctx, "curl", params...)
	quote := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	cmd.Stdin = strings.NewReader("url = \"" + quote.Replace(route.String()) + "\"\nuser = \"" + quote.Replace(f.Username+":"+f.Password) + "\"\n")
	pipe, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil, koalaprotocol.ErrFTPRead
	}
	raw, readErr := io.ReadAll(io.LimitReader(pipe, koalaprotocol.MaxImageBytes+1))
	if readErr != nil || len(raw) > koalaprotocol.MaxImageBytes {
		cancel()
		_ = cmd.Wait()
		return nil, koalaprotocol.ErrFTPImageInvalid
	}
	if err := cmd.Wait(); err != nil {
		var status *exec.ExitError
		if errors.As(err, &status) {
			switch status.ExitCode() {
			case 63:
				return nil, koalaprotocol.ErrFTPImageInvalid
			case 78:
				return nil, koalaprotocol.ErrFTPFileMissing
			}
		}
		return nil, koalaprotocol.ErrFTPRead
	}
	if len(raw) == 0 {
		return nil, koalaprotocol.ErrFTPImageInvalid
	}
	return raw, nil
}
