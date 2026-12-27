package products

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/support/catalog"
)

type CategoryVision struct{}
type PrintVision struct{}
type InstructionVision struct{}

func (CategoryVision) Store(r *web.Request) *web.Response    { return categoryMatch.vision(r) }
func (PrintVision) Store(r *web.Request) *web.Response       { return printMatch.vision(r) }
func (InstructionVision) Store(r *web.Request) *web.Response { return generalMatch.vision(r) }

type visualDetail struct {
	Feature  string `json:"feature"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence"`
	Reused   bool   `json:"reused"`
}
type visualReview struct {
	IDs        []int64        `json:"ids"`
	After      string         `json:"after"`
	Note       string         `json:"note"`
	Reason     string         `json:"reason"`
	Photos     int            `json:"photos"`
	Details    []visualDetail `json:"details"`
	Resolution string         `json:"resolution,omitempty"`
}
type visionRequest struct {
	ID          int64
	Fingerprint string
	Conditions  []string
}
type pendingVision struct{ shopmodules.VisionPrompt }

func (*pendingVision) Error() string { return "visual observation requested" }

type visualChoice struct {
	Product int64
	IDs     []int64
	Profile string
	Photos  string
	Model   string
}

func (kind matchKind) vision(r *web.Request) *web.Response {
	settings, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled {
		return web.Abort(403)
	}
	input, err := r.Bind[struct {
		Token   string `json:"token"`
		Product int64  `json:"product"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if input.Token == "" || len(input.Token) > 64 || input.Product < 1 {
		return web.Abort(422)
	}
	simulation := kind == generalMatch
	key := kind.reviewKey(r, input.Token, false)
	if simulation {
		key = instructionKey(r, "simulation", input.Token)
	}
	batch, found, err := cache.Get[matchBatch](r, key)
	if err != nil {
		return web.Fail(err)
	}
	if !found {
		return web.Abort(409)
	}
	if simulation {
		kind = batch.Area
	}
	idx := slices.IndexFunc(batch.Products, func(p matchProposal) bool { return p.ID == input.Product })
	if idx < 0 || !batch.Products[idx].Visual || batch.Products[idx].Blocked || batch.Products[idx].Manual {
		return web.Abort(422)
	}
	book, revision, err := currentInstructions(r)
	if err != nil {
		return web.Fail(err)
	}
	if revision != batch.Instructions {
		return web.Abort(409)
	}
	if simulation && batch.Draft != "" {
		checked, failure := readChecked(r, batch.Draft)
		if failure != nil {
			return failure
		}
		if checked.Revision != revision {
			return web.Abort(409)
		}
		book[checked.Section] = checked.Document
	}
	pending := batch.Products[idx]
	source, options, failure := kind.analysisSource(r, batch, pending, simulation)
	if failure != nil {
		return failure
	}
	var service shopmodules.VisionExchange
	if !service.Decode(r.Header.Get(shopmodules.VisionHeader)) {
		return web.Abort(503)
	}
	model := settings.Model
	if model == "" {
		model = service.DefaultModel
	}
	if model == "" {
		return web.Abort(412)
	}
	photos, err := categoryPhotos(r, input.Product)
	if err != nil {
		return web.Fail(err)
	}
	matcher := book.matcher(kind, instructionTargets{Leaves: batch.Leaves, Codes: batch.Codes})
	data := shopmodules.VisionInput{Name: source.Name, Details: source.details(), Photos: photos}
	result, err := matcher.inspect(r, service, model, data, source, pending, kind == printMatch, key)
	var prompt *pendingVision
	if errors.As(err, &prompt) {
		return web.JSON(prompt.VisionPrompt).WithStatus(202)
	}
	if errors.Is(err, errReviewChanged) {
		return web.Abort(409)
	}
	if err != nil {
		return web.Fail(err)
	}
	latest, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	current, err := instructionRevision(r)
	if err != nil {
		return web.Fail(err)
	}
	if latest != settings || revision != current {
		return web.Abort(409)
	}
	labels := []string{}
	for _, id := range result.IDs {
		index := slices.IndexFunc(options, func(o catalog.CategoryLeaf) bool { return o.ID == id })
		if index < 0 {
			return web.Abort(409)
		}
		labels = append(labels, options[index].Path)
	}
	result.After = strings.Join(labels, " + ")
	if !simulation && len(result.IDs) > 0 {
		result.Resolution = rand.Text()
		choice := visualChoice{Product: source.ID, IDs: result.IDs, Model: model, Profile: service.Profile, Photos: photoFingerprint(photos)}
		if err := cache.Put(r, key+":vision:"+result.Resolution, choice, reviewLifetime); err != nil {
			return web.Fail(err)
		}
	}
	return web.JSON(result)
}

// Only the catalogue can turn observations into destinations. The resolution
// is bound to the original batch and supports rules that set two categories.
func (kind matchKind) resolveChoices(r *web.Request, b *matchBatch, input matchApproval) *web.Response {
	var settings *RemoSettings
	var profile shopmodules.VisionExchange
	for _, choice := range input.Selected {
		if choice.Resolution == "" {
			continue
		}
		if choice.Override != 0 || len(choice.Resolution) > 64 {
			return web.Abort(422)
		}
		v, ok, err := cache.Get[visualChoice](r, kind.reviewKey(r, input.Token, false)+":vision:"+choice.Resolution)
		if err != nil {
			return web.Fail(err)
		}
		if settings == nil {
			s, err := preferences(r)
			if err != nil {
				return web.Fail(err)
			}
			if !profile.Decode(r.Header.Get(shopmodules.VisionHeader)) {
				return web.Abort(409)
			}
			if s.Model == "" {
				s.Model = profile.DefaultModel
			}
			settings = &s
		}
		i := slices.IndexFunc(b.Products, func(row matchProposal) bool { return row.ID == choice.Product && row.Visual })
		if !ok || i < 0 || v.Product != choice.Product || len(v.IDs) == 0 || v.Model != settings.Model || v.Profile != profile.Profile {
			return web.Abort(409)
		}
		photos, err := categoryPhotos(r, choice.Product)
		if err != nil {
			return web.Fail(err)
		}
		if len(photos) == 0 || v.Photos != photoFingerprint(photos) {
			return web.Abort(409)
		}
		if kind == printMatch {
			b.Products[i].CodeID = v.IDs[0]
		} else {
			b.Products[i].Categories = v.IDs
		}
	}
	return nil
}

func photoFingerprint(photos [][]byte) string {
	return visionFingerprint("", "", shopmodules.VisionInput{Photos: photos})
}

func visionFingerprint(profile, model string, data shopmodules.VisionInput) string {
	hash := sha256.New()
	for _, s := range []string{profile, model, data.Name, data.Details} {
		fmt.Fprintf(hash, "%d:%s", len(s), s)
	}
	for _, photo := range data.Photos {
		fmt.Fprintf(hash, "%d:", len(photo))
		hash.Write(photo)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

func (m instructionMatcher) inspect(ctx context.Context, service shopmodules.VisionExchange, model string, data shopmodules.VisionInput, source categorySource, pending matchProposal, printing bool, key string) (visualReview, error) {
	result := visualReview{Photos: len(data.Photos)}
	fingerprint := visionFingerprint(service.Profile, model, data)
	facts := map[string]shopmodules.Observation{}
	var details []visualDetail
	if len(data.Photos) > 0 {
		cached, err := db.Select[visualDetail](ctx, "SELECT feature,verdict,evidence FROM admin_remo_vision WHERE product_id=? AND fingerprint=?", source.ID, fingerprint)
		if err != nil {
			return result, err
		}
		for _, item := range cached {
			item.Reused = true
			details = append(details, item)
		}
	}
	for {
		row := matchReview{Reason: "Regola standard del catalogo"}
		if printing && len(pending.Baseline) > 0 {
			row.CodeID = pending.Baseline[0]
		} else {
			row.Categories = pending.Baseline
		}
		needed := m.resolve(&row, source, printing, facts)
		if len(needed) == 0 {
			result.IDs = row.destinations()
			result.Note, result.Reason = row.Instruction, row.Reason
			if len(result.IDs) == 0 && !row.Manual {
				result.Reason = "Nessuna destinazione univoca"
			}
			return result, nil
		}
		data.Conditions = nil
		for _, feature := range needed {
			i := slices.IndexFunc(details, func(d visualDetail) bool { return d.Feature == feature })
			if i >= 0 {
				item := details[i]
				facts[feature] = shopmodules.Observation{Verdict: item.Verdict, Evidence: item.Evidence}
				result.Details = append(result.Details, item)
			} else {
				data.Conditions = append(data.Conditions, feature)
			}
		}
		if len(data.Conditions) == 0 {
			continue
		}
		result.Note = row.Instruction
		if len(data.Photos) == 0 {
			return result.uncertain(data.Conditions, "Nessuna foto leggibile per questa istruzione"), nil
		}
		if !data.Valid() {
			return result.uncertain(data.Conditions, "Troppi dettagli da verificare insieme o dati non adatti all’analisi"), nil
		}
		if service.Ticket == "" {
			ticket := rand.Text()
			if err := cache.Put(ctx, key+":request:"+ticket, visionRequest{source.ID, fingerprint, data.Conditions}, 2*time.Minute); err != nil {
				return result, err
			}
			return result, &pendingVision{shopmodules.VisionPrompt{Ticket: ticket, Model: model, Input: data}}
		}
		verification, ok, err := cache.Pull[visionRequest](ctx, key+":request:"+service.Ticket)
		if err != nil {
			return result, err
		}
		if !ok || verification.ID != source.ID || verification.Fingerprint != fingerprint || !slices.Equal(verification.Conditions, data.Conditions) {
			return result, errReviewChanged
		}
		if service.Answer == nil || !data.Accepts(*service.Answer) {
			return result.uncertain(data.Conditions, "Analisi visiva non disponibile. Riprova o verifica a mano."), nil
		}
		observed := *service.Answer
		service.Ticket = ""
		for i, o := range observed.Observations {
			feature := data.Conditions[i]
			facts[feature] = o
			result.Details = append(result.Details, visualDetail{feature, o.Verdict, o.Evidence, false})
			if o.Verdict == "unknown" {
				continue
			}
			_, err = db.Exec(ctx, `INSERT INTO admin_remo_vision(product_id,feature,fingerprint,verdict,evidence)
   SELECT id,?,?,?,? FROM catalog_products WHERE id=? AND revision=?
   ON CONFLICT(product_id,feature) DO UPDATE SET fingerprint=excluded.fingerprint,verdict=excluded.verdict,evidence=excluded.evidence,observed_at=now()`, feature, fingerprint, o.Verdict, o.Evidence, source.ID, source.Revision)
			if err != nil {
				return result, err
			}
		}
	}
}

func (v visualReview) uncertain(conditions []string, reason string) visualReview {
	v.Reason = reason
	for _, c := range conditions {
		v.Details = append(v.Details, visualDetail{Feature: c, Verdict: "unknown", Evidence: reason})
	}
	return v
}
