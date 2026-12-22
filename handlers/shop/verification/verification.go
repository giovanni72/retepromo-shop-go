package verification

import (
	"context"
	"net/url"
	"strconv"
	"time"

	"go.laravel.com/auth"
	"go.laravel.com/inertia"
	"go.laravel.com/lang"
	"go.laravel.com/mail"
	"go.laravel.com/urls"
	"go.laravel.com/web"

	"app/handlers/authforms"
	"app/mails"
	"app/models"
	"app/support/customerrecords"
	"app/support/shoplocale"
)

func Create(r *web.Request) *web.Response {
	if models.CurrentCustomer(r).EmailVerifiedAt != nil {
		return shoplocale.Redirect(r, "dashboard")
	}
	return authforms.Page(r, "Shop/Auth/VerifyEmail", inertia.Props{"email": models.CurrentCustomer(r).Email})
}

func Store(r *web.Request) *web.Response {
	version := r.URL.Query().Get("version")
	currentVersion := models.CurrentCustomer(r).AccessVersion
	if version != strconv.FormatInt(currentVersion, 10) && (version != "" || currentVersion != 0) {
		return web.Fail(auth.ErrInvalidVerificationLink)
	}
	if _, err := auth.VerifyEmail[models.Customer](r); err != nil {
		return web.Fail(err)
	}
	return customerrecords.RedirectAfterAccountAccess(r)
}

func Resend(r *web.Request) *web.Response {
	customer := models.CurrentCustomer(r)
	if customer.EmailVerifiedAt != nil {
		return shoplocale.Redirect(r, "dashboard")
	}
	if err := SendLink(r, customer); err != nil {
		return web.Fail(err)
	}
	return shoplocale.Redirect(r, "verification.notice").With("status",
		lang.Get(r, "We sent you a new verification link."))
}

func SendLink(r *web.Request, customer *models.Customer) error {
	return auth.SendVerificationLinkWith(r, customer, func(ctx context.Context, customer *models.Customer, link string) error {
		original, err := url.Parse(link)
		if err != nil {
			return err
		}
		path := shoplocale.For(ctx).Path(shoplocale.Current(ctx), original.EscapedPath())
		query := original.Query()
		expires, err := strconv.ParseInt(query.Get("expires"), 10, 64)
		if err != nil {
			return err
		}
		query.Del("signature")
		query.Del("expires")
		query.Set("version", strconv.FormatInt(customer.AccessVersion, 10))
		link, err = urls.TemporarySignedURLUntil(ctx, path, time.Unix(expires, 0), query)
		if err != nil {
			return err
		}
		layout, err := mails.LoadLayout(ctx)
		if err != nil {
			return err
		}
		return mail.To(customer).Queue(ctx, mails.CustomerVerification{Layout: layout, URL: link, Locale: shoplocale.Current(ctx), English: shoplocale.Current(ctx) == "en"})
	})
}
