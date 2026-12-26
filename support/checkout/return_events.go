package checkout

import (
	"context"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/config"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/mail"

	"app/mails"
	"app/models"
)

type ReturnEvent struct {
	ID        int64     `json:"id"`
	ReturnID  int64     `json:"return_id"`
	Action    string    `json:"action"`
	Body      string    `json:"body"`
	Actor     string    `json:"actor"`
	Internal  bool      `json:"internal"`
	Photo     bool      `json:"photo"`
	CreatedAt time.Time `json:"created_at"`
}

func ReturnHistory(ctx context.Context, ids []int64, staff bool) ([]ReturnEvent, error) {
	if len(ids) == 0 {
		return []ReturnEvent{}, nil
	}
	q := ReturnEvents.WhereIn("return_id", ids).Select("id", "return_id", "action", "body", "internal", "created_at").SelectRaw("photo IS NOT NULL AS photo")
	if !staff {
		q = q.WhereEq("internal", false).SelectRaw("CASE WHEN actor='Cliente' AND admin_id IS NULL THEN 'Cliente' ELSE 'Negozio' END AS actor")
	} else {
		q = q.Select("actor")
	}
	return q.OrderBy("id").Get[ReturnEvent](ctx)
}

func recordReturnEvent(ctx context.Context, o Order, id int64, admin *models.User, action, body string, internal bool, photo []byte) (int64, error) {
	v := db.Values{"return_id": id, "action": action, "body": body, "internal": internal || action == "review", "created_at": date.Now(ctx), "actor": "Negozio"}
	customer := admin == nil && (action == "open" || action == "message" || action == "withdraw")
	if customer {
		v["actor"] = "Cliente"
	}
	if admin != nil {
		v["actor"], v["admin_id"] = admin.Name, admin.ID
	}
	if len(photo) > 0 {
		v["photo"] = photo
	}
	event, err := ReturnEvents.InsertGetID(ctx, v)
	if err != nil || internal {
		return event, err
	}
	p, err := LoadReturnPolicy(ctx)
	if err != nil || !p.Notify {
		return event, err
	}
	settings, err := LoadNotificationSettings(ctx)
	if err != nil {
		return event, err
	}
	title := fmt.Sprintf("Pratica RES-%04d · Ordine %s", id, o.Reference)
	if (!customer || action == "open") && action != "review" && o.Snapshot.V.Email != "" {
		s := o.Snapshot.V
		payload, err := buildNotification(ctx, o, mails.ReturnNotice, s.CustomerLocale(settings.Locale), mail.Addr(s.Email, s.Name))
		if err != nil {
			return event, err
		}
		payload.Notice.StatusSubject = title
		payload.Notice.StatusBody = body
		if err := enqueueNotice(ctx, o, mails.ReturnNotice, "", event, payload); err != nil {
			return event, err
		}
	}
	if customer || action == "review" || action == "confirmed" || action == "failed" {
		recipients := settings.Recipients.V
		if strings.TrimSpace(p.Recipients) != "" {
			recipients = strings.Split(p.Recipients, "\n")
		}
		for _, email := range recipients {
			email = strings.TrimSpace(email)
			if email == "" {
				continue
			}
			payload := notificationPayload{Recipient: mail.Addr(email), Locale: settings.Locale, Notice: &mails.OrderNotice{Kind: mails.ReturnNotice, OrderID: o.ID, OrderReference: o.Reference, Locale: settings.Locale, StatusSubject: title, StatusBody: body, DetailURL: fmt.Sprintf("%s/admin/returns/%d", strings.TrimRight(config.From(ctx).App.URL, "/"), id)}}
			if err := enqueueNotice(ctx, o, mails.ReturnNotice, email, event, payload); err != nil {
				return event, err
			}
		}
	}
	return event, nil
}
