package main

import "testing"

func TestLocalPreviewBackupScope(t *testing.T) {
	for _, tc := range []struct {
		channel, origin string
		allowed         bool
	}{
		{"preview", "http://localhost:8000", true},
		{"stable", "http://localhost:8000", false},
		{"preview", "https://shop.example.org", false},
		{"preview", "http://localhost:8000@example.org", false},
		{"preview", "", false},
	} {
		if localPreview(tc.channel, tc.origin) != tc.allowed {
			t.Errorf("%s %s", tc.channel, tc.origin)
		}
	}
}
