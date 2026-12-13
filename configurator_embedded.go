//go:build configurator_embedded

package main

import (
	"app/internal/shopmodules"
	"app/modules/product-configurator/rules"
	"app/services"
	"app/support/customization"
	"embed"
)

//go:embed modules/product-configurator/assets/pilot.js modules/product-configurator/assets/pilot.css
var transitionAssets embed.FS

func init() {
	customization.RegisterEmbedded(rules.Evaluate)
	services.EmbeddedAssets = map[string][]byte{}
	for _, name := range []string{"pilot.js", "pilot.css"} {
		data, err := transitionAssets.ReadFile("modules/product-configurator/assets/" + name)
		if err != nil {
			panic(err)
		}
		services.EmbeddedAssets[name] = data
	}
	services.EmbeddedViews = &shopmodules.Extension{Version: "embedded", Digest: shopmodules.Digest(append(services.EmbeddedAssets["pilot.js"], services.EmbeddedAssets["pilot.css"]...))}
}
