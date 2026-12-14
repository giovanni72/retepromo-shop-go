package koalaprotocol

import (
	"encoding/json"
	"regexp"
	"strings"
)

var hexCode = regexp.MustCompile(`^#([0-9a-f]{3}|[0-9a-f]{6})$`)

// ColorLook keeps up to three valid hex codes; Koala also stores texture file names here, which are skipped.
func ColorLook(raw string) []string {
	var entries []string
	if json.Unmarshal([]byte(raw), &entries) != nil {
		return nil
	}
	hex := []string{}
	for _, entry := range entries {
		entry = strings.ToLower(strings.TrimRight(strings.TrimSpace(entry), ";"))
		if !hexCode.MatchString(entry) {
			continue
		}
		if len(entry) == 4 {
			entry = string([]byte{'#', entry[1], entry[1], entry[2], entry[2], entry[3], entry[3]})
		}
		if hex = append(hex, entry); len(hex) == 3 {
			break
		}
	}
	return hex
}
