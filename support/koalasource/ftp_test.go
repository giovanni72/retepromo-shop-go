package koalasource

import "testing"

func TestKoalaFTPImagePathsStayInsideTheSourceFolder(t *testing.T) {
	for _, path := range []string{"catalog/sigle/foto #1.png", "base/Dettaglio à.webp", "fronte.JPG"} {
		if !ValidImagePath(path) {
			t.Errorf("valid source path rejected: %q", path)
		}
	}
	for _, path := range []string{
		"/front.png", "catalog/../front.png", "catalog/.hidden/front.png", "catalog//front.png", "catalog/%2e%2e/front.png",
		"catalog\\front.png", "catalog/a\n/front.png", "https://elsewhere.test/front.png", "catalog/front.svg", "",
	} {
		if ValidImagePath(path) {
			t.Errorf("invalid source path accepted: %q", path)
		}
	}
}
