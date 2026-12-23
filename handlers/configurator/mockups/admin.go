package mockups

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"go.laravel.com/lang"
	"image"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"

	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/validation"
	"go.laravel.com/web"

	"app/models"
	"app/support/adminaccess"
	"app/support/catalog"
	"app/support/checkout"
	"app/support/media"
)

type change struct {
	Channel  string      `json:"channel"`
	Notes    string      `json:"notes"`
	Confirm  bool        `json:"confirm"`
	Action   string      `json:"action"`
	Version  *int64      `json:"version"`
	Revision *int64      `json:"revision"`
	File     *web.Upload `json:"file"`
	Caption  string      `json:"caption"`
	FileID   int64       `json:"file_id"`
}

func Store(r *web.Request) *web.Response {
	id, err := r.PathInt("order")
	if err != nil {
		return web.Fail(err)
	}
	var input change
	if err := r.BindInto(&input); err != nil {
		return web.Fail(err)
	}
	required := adminaccess.MockupsManage
	switch input.Action {
	case "confirm":
		required = adminaccess.MockupsApprove
	case "upload", "remove", "send", "reopen":
	default:
		return web.Abort(http.StatusUnprocessableEntity)
	}
	if err := adminaccess.Require(r, required); err != nil {
		return web.Fail(err)
	}
	var content []byte
	if input.Action == "upload" {
		input.Caption = strings.TrimSpace(input.Caption)
		var invalid validation.Errors
		catalog.CheckText(r, &invalid, "mockup", input.Caption, 500, false, false)
		if len(invalid) > 0 {
			return web.InvalidErrors(invalid)
		}
		content, err = readFile(r, input.File)
		if err != nil {
			return web.Fail(err)
		}
	}
	rules, err := policy(r)
	if err != nil {
		return web.Abort(http.StatusServiceUnavailable)
	}
	actor := models.CurrentUser(r).Name
	err = db.Transaction(r, func(ctx context.Context) error {
		if _, err := adminaccess.CheckActor(ctx, required); err != nil {
			return err
		}
		if err := lockEnabled(ctx); err != nil {
			return err
		}
		p, err := proposals().WhereEq("m.order_id", id).WhereEq("o.status", "placed").
			WhereRaw("o.display_status_id <> (SELECT id FROM shop_order_statuses WHERE role='completed')").LockForUpdate().First[Proposal](ctx)
		if err != nil {
			return err
		}
		if input.Version == nil || input.Revision == nil || *input.Version != p.Version || *input.Revision != p.Revision {
			return catalog.Invalid("mockup", lang.Get(r, "The proposal has changed. Reload the order."))
		}
		if p.State == "none" || (input.Action != "reopen" && (p.State == "confirmed" || !slices.Contains(rules.Editable, p.State))) {
			return catalog.Invalid("mockup", lang.Get(r, "Action unavailable for this status."))
		}
		files := db.Table("order_mockup_files")
		state := "to_prepare"
		if p.State == "revision" {
			state = p.State
		}
		var message string
		switch input.Action {
		case "confirm":
			settings, err := checkout.LoadSettings(ctx)
			if err != nil {
				return err
			}
			if !settings.OrderRules.V.ManualApproval {
				return catalog.Invalid("mockup", lang.Get(r, "External confirmation is disabled in settings."))
			}
			if !input.Confirm || !slices.Contains([]string{"Email", "WhatsApp", "Telefono", "Di persona", "Altro"}, input.Channel) {
				return catalog.Invalid("mockup", lang.Get(r, "Select the channel and confirm approval."))
			}
			if len(p.Files.V) == 0 {
				return catalog.Invalid("mockup", lang.Get(r, "Attach the approved proof before confirming."))
			}
			notes := strings.TrimSpace(input.Notes)
			var invalid validation.Errors
			catalog.CheckText(ctx, &invalid, "mockup", notes, 1500, true, true)
			if len(invalid) > 0 {
				return catalog.Invalid("mockup", lang.Get(r, "Enter a valid note of up to 1500 characters."))
			}
			operator := fmt.Sprintf("%s (#%d)", actor, models.CurrentUser(r).ID)
			return p.record(ctx, operator, "Conferma manuale tramite "+input.Channel+" · "+notes, "confirmed", "", "")
		case "send":
			return p.invite(ctx, actor)
		case "upload":
			err = files.Insert(ctx, db.Values{"order_id": id, "revision": p.Revision, "filename": input.File.Name, "caption": input.Caption, "content": content})
			message = "Allegato " + input.File.Name
		case "remove":
			var count int64
			count, err = files.WhereEq("order_id", id).WhereEq("revision", p.Revision).WhereEq("id", input.FileID).Delete(ctx)
			if err == nil && count != 1 {
				return catalog.Invalid("mockup", lang.Get(r, "Attachment not found."))
			}
			message = "Allegato rimosso"
		case "reopen":
			if !slices.Contains(rules.Reopenable, p.State) {
				return catalog.Invalid("mockup", lang.Get(r, "The proposal is already being prepared."))
			}
			message = "Proposta riaperta"
		default:
			return catalog.Invalid("mockup", lang.Get(r, "Invalid action."))
		}
		if err != nil {
			return err
		}
		return p.record(ctx, actor, message, state, "", p.Notes)
	})
	if err != nil {
		return web.Fail(err)
	}
	inertia.Flash(r, "toast", lang.Get(r, "Mockup updated."))
	return web.RedirectRoute("orders.show", "order", id)
}

func readFile(ctx context.Context, file *web.Upload) ([]byte, error) {
	invalid := catalog.Invalid("mockup", lang.Get(ctx, "Upload a valid PDF, JPG, PNG or WebP file up to 10 MB."))
	if file == nil || file.Size <= 0 || file.Size > media.MaxDocumentBytes || media.CheckFileName(ctx, file.Name) != nil {
		return nil, invalid
	}
	source, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer source.Close()
	data, err := io.ReadAll(io.LimitReader(source, media.MaxDocumentBytes+1))
	if err != nil {
		return nil, err
	}
	types := map[string]string{".pdf": "application/pdf", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".webp": "image/webp"}
	kind := types[strings.ToLower(path.Ext(file.Name))]
	if int64(len(data)) != file.Size || kind != http.DetectContentType(data) || !completeFile(data, kind) {
		return nil, invalid
	}
	return data, nil
}

// Check the container without expanding a print-resolution image into memory.
func completeFile(data []byte, kind string) bool {
	if kind == "application/pdf" {
		return bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF"))
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
		return false
	}
	switch kind {
	case "image/png":
		return bytes.HasSuffix(data, []byte("IEND\xaeB\x60\x82"))
	case "image/jpeg":
		return bytes.HasSuffix(data, []byte{0xff, 0xd9})
	case "image/webp":
		return len(data) >= 12 && int(binary.LittleEndian.Uint32(data[4:8])) == len(data)-8
	}
	return false
}
