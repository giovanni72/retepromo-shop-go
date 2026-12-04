package authforms

import (
	"go.laravel.com/inertia"
	"go.laravel.com/web"
)

func Page(r *web.Request, page string, props inertia.Props) *web.Response {
	if props == nil {
		props = inertia.Props{}
	}
	props["csrfToken"] = r.Session().Token()
	inertia.EncryptHistory(r)
	return inertia.Render(page, props).WithHeader("Cache-Control", "no-store")
}

func OldText(r *web.Request, field string) string {
	value, _ := r.Session().OldInput(field)
	text, _ := value.(string)
	return text
}
