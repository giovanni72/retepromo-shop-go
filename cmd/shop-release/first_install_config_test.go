package main

import (
	"testing"

	"go.laravel.com/config"
)

func TestInstallLocalSSR(t *testing.T) {
	for _, tc := range []struct {
		name   string
		values map[string]string
		want   bool
	}{
		{"standalone", map[string]string{}, false},
		{"central", map[string]string{"INERTIA_SSR": "true"}, true},
		{"new SaaS node", map[string]string{"SHOPS_ENABLED": "true", "INERTIA_SSR": "false"}, true},
		{"disabled", map[string]string{"SHOPS_ENABLED": "true", "SHOPS_RUNTIME": `{"*":{"ssr":false}}`}, false},
		{"domain", map[string]string{"SHOPS_ENABLED": "true", "SHOPS_RUNTIME": `{"*":{"ssr":false},"one.test":{"ssr":true}}`}, true},
		{"manual", map[string]string{"SHOPS_ENABLED": "true", "SHOPS_SSR_AUTOSTART": "false"}, false},
		{"external", map[string]string{"SHOPS_ENABLED": "true", "INERTIA_SSR_URL": "http://127.0.0.1:13715"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := installLocalSSR(config.NewEnv(tc.values))
			if err != nil || got != tc.want {
				t.Fatalf("installLocalSSR = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
}
