package locales

import (
	"embed"
	"encoding/json"
	"maps"
	"slices"
)

//go:embed *.json
var Files embed.FS

var names = func() map[string]string {
	data, err := Files.ReadFile("registry.json")
	if err != nil {
		panic(err)
	}
	var result map[string]string
	if err = json.Unmarshal(data, &result); err != nil {
		panic(err)
	}
	return result
}()

func Codes() []string        { return slices.Sorted(maps.Keys(names)) }
func Known(code string) bool { _, ok := names[code]; return ok }
