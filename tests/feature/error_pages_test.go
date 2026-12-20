package feature_test

import (
	"errors"
	"strconv"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/web"

	"app/tests"
)

func TestErrorPages(t *testing.T) {
	for _, area := range []string{"shop", "admin"} {
		t.Run(area, func(t *testing.T) {
			newClient, path := tests.New, "/missing-page/example"
			if area == "admin" {
				newClient, path = tests.NewAdmin, "/admin/missing-page/example"
			}
			client := newClient(t)
			client.Get(path).AssertStatus(404).AssertHeader("X-Robots-Tag", "noindex, nofollow").AssertHeader("Cache-Control", "no-store").
				AssertInertia("Error").AssertProp("errorArea", area).
				AssertProp("errorMethod", "GET").AssertProp("error.status", 404)
			client.GetJSON(path).AssertStatus(404).AssertDontSee("errorArea")
		})
	}
}

type failureRoutes struct{}

func (failureRoutes) Install(_ testing.TB, options *laravel.Options) {
	options.Routes.Web = func(router *routing.Router, _ *config.Config) {
		router.Get("/admin/failure", func(*web.Request) *web.Response { return web.Fail(errors.New("private database detail")) })
		for _, status := range []int{400, 401, 403, 404, 405, 410, 413, 419, 422, 429, 500, 502, 503, 504} {
			router.Get("/admin/status/"+strconv.Itoa(status), func(*web.Request) *web.Response {
				res := web.Abort(status)
				if status == 503 || status == 429 {
					res.WithHeader("Retry-After", "30")
				}
				return res
			})
		}
		router.Post("/admin/save", func(*web.Request) *web.Response { return web.Fail(errors.New("private payment detail")) })
		router.Get("/admin/denied", func(*web.Request) *web.Response { return web.Abort(403) })
	}
}

func TestAdminErrorReference(t *testing.T) {
	client := tests.NewAdmin(t, failureRoutes{}, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	client.WithHeader("X-Request-Id", "admin-test-42").Get("/admin/failure").AssertStatus(500).AssertDontSee("private database detail").
		AssertInertia("Error").AssertProp("errorReference", "admin-test-42").AssertProp("errorArea", "admin")
	client.Get("/admin/denied").AssertStatus(403).AssertInertia("Error").AssertPropMissing("errorReference")
}

type beforeInertia struct{}

func (beforeInertia) Install(t testing.TB, options *laravel.Options) {
	failureRoutes{}.Install(t, options)
	options.Middleware = nil
}

func TestStandaloneErrorPages(t *testing.T) {
	client := tests.NewAdmin(t, beforeInertia{}, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	client.Get("/admin/failure").AssertStatus(500).AssertSee("Servizio temporaneamente non disponibile").AssertDontSee("private database detail").AssertDontSee("data-page")
	client.Get("/admin/denied").AssertStatus(403).AssertSee("Richiesta non completata").AssertDontSee("data-page")
}

func TestAdminErrorStatusAndRetry(t *testing.T) {
	client := tests.NewAdmin(t, failureRoutes{}, laraveltest.Env(map[string]string{"APP_DEBUG": "false"}))
	for _, status := range []int{400, 401, 403, 404, 405, 410, 413, 419, 422, 429, 500, 502, 503, 504} {
		path := "/admin/status/" + strconv.Itoa(status)
		response := client.Get(path).AssertStatus(status)
		if status == 429 || status == 503 {
			response.AssertHeader("Retry-After", "30")
		}
		response.AssertInertia("Error").AssertProp("error.status", status).AssertProp("errorArea", "admin")
	}
	client.WithHeader("X-Inertia", "true").Post("/admin/save", nil).AssertStatus(500).AssertDontSee("private payment detail").
		AssertJSONPath("props.errorMethod", "POST").AssertJSONPath("props.errorArea", "admin")
}
