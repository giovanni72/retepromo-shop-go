package sessions

import (
	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	return authforms.Page(r, "Shop/Auth/Login", inertia.Props{"oldEmail": authforms.OldText(r, "email")})
}

func Store(r *web.Request) *web.Response {
	form, err := r.Validate[authforms.Login]()
	if err != nil {
		return web.Fail(err)
	}

	if err := form.CountAttempt(r); err != nil {
		return web.Fail(err)
	}
	user, err := auth.Validate[models.Customer](r, form.Email, form.Password)
	if err != nil {
		return web.Fail(err)
	}
	if user == nil {
		return web.Invalid("email", shoplocale.Text(r, "Email o password non valide.", "The email or password is incorrect."))
	}

	if err := customerrecords.Login(r, user); err != nil {
		return web.Fail(err)
	}

	form.ClearAttempts(r)
	return customerrecords.RedirectAfterAccountAccess(r)
}

func Destroy(r *web.Request) *web.Response {
	return customerrecords.Logout(r)
}
