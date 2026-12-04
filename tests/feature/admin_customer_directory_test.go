package feature_test

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/factory"

	"app/database/factories"
	"app/models"
	"app/tests"
)

func TestAdminCustomerDirectoryCombinesFiltersSortsAndRemembersPageSize(t *testing.T) {
	admin := tests.NewAdmin(t)
	const directory = "/admin/catalog/customers"
	admin.Get(directory + "?email=privato").AssertRedirect("/admin/login")
	owner := admin.Create(factories.User.State(factories.Admin))
	admin = admin.ActingAs(&owner)
	ctx := admin.Context()

	makeGroup := func(italian, english string) int64 {
		t.Helper()
		id, err := db.Table("customer_groups").InsertGetID(ctx, db.Values{"name_it": italian, "name_en": english})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	partners := makeGroup("Zeta Professionisti", "Alpha Partners")
	clients := makeGroup("Alfa Clienti", "Zulu Clients")

	insert := func(first, last, email string, group int64, kind string, active bool) int64 {
		t.Helper()
		now := time.Now()
		id, err := db.Table("customers").InsertGetID(ctx, db.Values{
			"first_name": first, "last_name": last, "email": email, "group_id": group, "customer_type": kind,
			"active": active, "password": "unused-fixture-hash", "created_at": now, "updated_at": now,
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	ids := make([]int64, 0, 11)
	for i := 1; i <= 11; i++ {
		ids = append(ids, insert("Sofia", "Rossi", fmt.Sprintf("sofia_%02d@clienti.test", i), partners, "business", true))
	}
	other := insert("Sofia", "Rossi", "sofiaA@clienti.test", clients, "business", true)
	insert("Sofia", "Rossi", "sofiaB@clienti.test", partners, "private", true)
	insert("Sofia", "Rossi", "sofiaC@clienti.test", partners, "business", false)
	insert("Sofia", "Rossi", "sofiaD@altro.test", partners, "business", true)
	insert("Marta", "Rossi", "marta@clienti.test", partners, "business", true)
	unnamed := insert("", "", "storico@altro.test", clients, "private", false)

	query := fmt.Sprintf("?name=SOFIA+ROSSI&email=CLIENTI.TEST&group=%d&kind=business&state=active&sort=name&dir=desc&per_page=10", partners)
	page := admin.Get(directory+query).AssertInertia("Admin/Customers/Index").
		AssertHeader("Cache-Control", "no-store").AssertHeader("Referrer-Policy", "no-referrer").
		AssertProp("customers.total", 11).AssertProp("customers.data.0.id", ids[10]).AssertProp("customers.data.9.id", ids[1]).
		AssertProp("customers.data.0.group", "Zeta Professionisti").AssertPropMissing("customers.data.0.password")
	next, err := url.Parse(page.Prop[string]("customers.next_page_url"))
	if err != nil {
		t.Fatal(err)
	}
	for key, expected := range map[string]string{
		"name": "SOFIA ROSSI", "email": "CLIENTI.TEST", "group": fmt.Sprint(partners), "kind": "business", "state": "active",
		"sort": "name", "dir": "desc", "per_page": "10", "page": "2",
	} {
		if got := next.Query().Get(key); got != expected {
			t.Fatalf("parametro %s nella paginazione: %q, atteso %q", key, got, expected)
		}
	}
	admin.Get(next.RequestURI()).AssertProp("customers.data.0.id", ids[0])
	admin.Get(directory+query+"&page=9223372036854775807").AssertProp("customers.current_page", 2)
	admin.Get(directory+"?email=sofia_&sort=email&dir=asc").AssertProp("customers.total", 11).
		AssertProp("filters.per_page", "10").AssertProp("customers.data.0.id", ids[0])
	admin.Get(directory+"?email=%25").AssertProp("customers.total", 0)
	admin.Get(directory+"?name=STORICO").AssertProp("customers.data.0.id", unnamed)
	admin.Get(directory+"?q=storico%40altro.test").AssertProp("customers.data.0.id", unnamed)
	admin.Get(directory+"?email=@clienti.test&kind=business&state=active&sort=group").AssertProp("customers.data.0.id", other)
	admin.Get(directory+"?group=-4&sort=unknown&dir=up&per_page=500&kind=staff&state=unknown&name="+strings.Repeat("x", 121)).
		AssertUnprocessable().AssertProp("customers.total", 0).AssertProp("filters.per_page", "10").
		AssertProp("filterIssues.group.0", "Scegli un gruppo cliente valido.").
		AssertProp("filterIssues.sort.0", "Scegli una colonna valida per l’ordinamento.").
		AssertProp("filterIssues.kind.0", "Scegli Privato o Azienda.").
		AssertProp("filterIssues.per_page.0", "Scegli un numero di clienti per pagina disponibile.").
		AssertProp("filterIssues.name.0", "Usa al massimo 120 caratteri.")
	admin.Get(directory).AssertProp("filters.per_page", "10")

	admin.PostJSON("/admin/settings/roles", map[string]any{"name": "Lettura rubrica", "permissions": []string{"customers.read"}}).
		AssertRedirect("/admin/settings/roles")
	roleID := catalogID(t, admin, "admin_roles", "name", "Lettura rubrica")
	employee := admin.Create(factories.User.State(func(_ *factory.Faker, user *models.User) {
		user.IsAdmin, user.AdminActive, user.AdminRoleID, user.AdminLocale = true, true, &roleID, "en"
	}))
	viewer := admin.NewBrowser().ActingAs(&employee)
	viewer.Get(directory+"?email=@clienti.test&kind=business&state=active&sort=group").
		AssertProp("adminLocale", "en").AssertProp("customers.data.0.id", ids[0]).
		AssertProp("customers.data.0.group", "Alpha Partners").AssertProp("filters.per_page", "20")
	viewer.Get(directory + "/new").AssertForbidden()
}
