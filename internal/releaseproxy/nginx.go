package releaseproxy

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"app/internal/maintenance"
)

type Fragments struct {
	HTTP        string
	Server      string
	Maintenance string
}

func (c *Config) Nginx(directory string) (Fragments, error) {
	if directory != filepath.Clean(directory) || !pathPattern.MatchString(directory) || overlaps(c.settings.GateDirectory, directory) {
		return Fragments{}, errors.New("serve un percorso Nginx assoluto separato dalla directory del gate")
	}
	ns := c.namespace
	authority, origin := c.origin.Host, c.origin.String()
	if c.Network {
		authority = "$http_host"
		origin = "https://$http_host"
	}
	var http bytes.Buffer
	fmt.Fprintf(&http, "map \"$realip_remote_addr|$ssl_server_name|$request_method|$http_x_retepromo_update_probe|$uri\" $%s_probe {\n    default 0;\n", ns)
	routes := make([]string, len(probeRoutes))
	for index, route := range probeRoutes {
		routes[index] = route.path
	}
	host := strings.ReplaceAll(c.origin.Hostname(), ".", "[.]")
	fmt.Fprintf(&http, "    \"~^(?:127[.]0[.]0[.]1|::1)[|](?i:%s)[|]GET[|]%s[|](?:%s)$\" 1;\n",
		host, c.token, strings.Join(routes, "|"))
	fmt.Fprintf(&http, "}\nmap \"$%s_probe:$http_x_retepromo_release_challenge\" $%s_challenge {\n    default \"\";\n    \"~^1:([a-f0-9]{32})$\" $1;\n}\n", ns, ns)
	fmt.Fprintf(&http, `map "$request_method:$http_x_inertia" $%[1]s_location {
    default "";
    "~^(GET|HEAD):true$" "%[2]s$request_uri";
    "~:true$" "%[2]s/";
}
`, ns, origin)

	policy, err := maintenance.ContentSecurityPolicy()
	if err != nil {
		return Fragments{}, err
	}
	port := c.origin.Port()
	if port == "" {
		port = "443"
	}

	server := fmt.Sprintf(`open_file_cache off;
set $%[1]s_block 1;
if (-f "%[2]s") { set $%[1]s_block 0; }
if ($%[1]s_probe) { set $%[1]s_block 0; }
if ($%[1]s_block) { return 418; }

recursive_error_pages on;
error_page 418 502 504 = @%[1]s_unavailable;
location @%[1]s_unavailable {
    error_page 503 =503 @%[1]s_maintenance;
    add_header %[4]s %[5]s always;
    add_header %[6]s "1" always;
    add_header Cache-Control "no-store" always;
    add_header Retry-After "120" always;
    add_header X-Robots-Tag "noindex, nofollow" always;
    add_header Vary X-Inertia always;
    add_header X-Inertia-Location $%[1]s_location always;
    if ($%[1]s_location != "") { return 409; }
    return 503;
}
location @%[1]s_maintenance {
    root "%[3]s";
    try_files /maintenance.html =503;
    default_type text/html;
    charset utf-8;
    add_header %[4]s %[5]s always;
    add_header %[6]s "1" always;
    add_header Cache-Control "no-store" always;
    add_header Retry-After "120" always;
    add_header X-Robots-Tag "noindex, nofollow" always;
    add_header Vary X-Inertia always;
    add_header X-Content-Type-Options nosniff always;
    add_header Referrer-Policy no-referrer always;
    add_header Content-Security-Policy "%[7]s" always;
}

location / {
    proxy_pass %[8]s;
    proxy_http_version 1.1;
    proxy_intercept_errors off;
    proxy_cache off;
    proxy_set_header Host %[9]s;
    proxy_set_header Connection "";
    proxy_set_header Forwarded "";
    proxy_set_header X-Forwarded-For $remote_addr;
    proxy_set_header X-Forwarded-Proto https;
    proxy_set_header X-Forwarded-Host %[9]s;
    proxy_set_header X-Forwarded-Port %[10]s;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header %[11]s "";
    proxy_set_header %[12]s $%[1]s_challenge;
    proxy_set_header %[13]s "";
    proxy_hide_header %[4]s;
    proxy_hide_header %[6]s;
    add_header %[4]s %[5]s always;
    client_max_body_size 12m;
    location = /admin/suppliers {
        client_max_body_size 193m;
        proxy_pass %[8]s;
    }
    location = /admin/modules/packages {
        client_max_body_size 131136k;
        proxy_pass %[8]s;
    }
    location ~ ^/(?:(?:it|en)/)?cart/configurations/?$ {
        client_max_body_size 26m;
        proxy_pass %[8]s;
    }
    proxy_connect_timeout 5s;
    proxy_read_timeout 60s;
    proxy_send_timeout 60s;
}
`, ns, c.Marker(), directory, gatewayHeader, gatewayVersion, maintenanceHeader, policy,
		c.upstream.String(), authority, port, tokenHeader, ChallengeHeader, ProofHeader)
	return Fragments{HTTP: http.String(), Server: server, Maintenance: maintenance.Page}, nil
}
