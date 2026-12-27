package products

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"go.laravel.com/auth"
	"go.laravel.com/cache"
	"go.laravel.com/db"
	"go.laravel.com/inertia"
	"go.laravel.com/web"

	"app/internal/shopmodules"
	"app/models"
	"app/services"
	"app/support/adminaccess"
	"app/support/catalog"
)

type RemoInstructions struct{}
type InstructionInterpretation struct{}
type InstructionCheck struct{}
type InstructionSimulation struct{}

func instructionRevision(ctx context.Context) (int64, error) {
	return db.SelectOne[int64](ctx, "SELECT coalesce(max(id),0) FROM admin_remo_instructions")
}

func instructionOptions(ctx context.Context) (instructionTargets, error) {
	var t instructionTargets
	var err error
	t.Leaves, err = catalog.ActiveCategoryLeaves(ctx)
	if err == nil && services.From(ctx).ConfiguratorReady(ctx) {
		t.Codes, err = printCodes(ctx)
	}
	return t, err
}

func (RemoInstructions) Index(r *web.Request) *web.Response {
	book, revision, err := currentInstructions(r)
	if err != nil {
		return web.Fail(err)
	}
	targets, err := instructionOptions(r)
	if err != nil {
		return web.Fail(err)
	}
	versions, err := db.Select[instructionVersion](r, `SELECT id,section,document,author,created_at FROM
 (SELECT *,row_number() OVER (PARTITION BY section ORDER BY id DESC) AS position FROM admin_remo_instructions) v
 WHERE position <= 20 ORDER BY id DESC`)
	if err != nil {
		return web.Fail(err)
	}
	type historyItem struct {
		instructionVersion
		Text    string `json:"text"`
		Enabled bool   `json:"enabled"`
	}
	history := []historyItem{}
	for _, v := range versions {
		var doc instructionDocument
		if err = json.Unmarshal([]byte(v.Document), &doc); err != nil {
			return web.Fail(err)
		}
		history = append(history, historyItem{v, doc.Text, doc.Enabled})
	}
	stale := map[matchKind]bool{}
	for section, doc := range book {
		stale[section] = slices.ContainsFunc(doc.Rules, func(rule instructionRule) bool { return !targets.valid(rule) })
	}
	return inertia.Render("Admin/Settings/RemoInstructions", inertia.Props{"book": book, "revision": revision, "history": history, "targets": targets, "stale": stale})
}

type instructionDraft struct {
	Section  matchKind `json:"section"`
	Text     string    `json:"text"`
	Enabled  bool      `json:"enabled"`
	Revision int64     `json:"revision"`
}

func (d instructionDraft) input() (shopmodules.InstructionInput, bool) {
	in := shopmodules.InstructionInput{Section: string(d.Section)}
	if d.Revision < 0 || (d.Section != generalMatch && d.Section != categoryMatch && d.Section != printMatch) || utf8.RuneCountInString(d.Text) > 4000 {
		return in, false
	}
	for line := range strings.SplitSeq(d.Text, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			in.Lines = append(in.Lines, line)
		}
	}
	return in, !d.Enabled && len(in.Lines) == 0 || in.Valid()
}
func instructionKey(r *web.Request, stage, token string) string {
	return "remo:instructions:" + adminaccess.SessionBinding(r, models.CurrentUser(r)) + ":" + stage + ":" + token
}

type pendingInstructions struct {
	Draft instructionDraft
	Key   string
}

// This response is consumed by the trusted coordinator, like CategoryAnalysis.
func (InstructionInterpretation) Store(r *web.Request) *web.Response {
	draft, err := r.Bind[instructionDraft]()
	if err != nil {
		return web.Fail(err)
	}
	in, ok := draft.input()
	if r.URL.Path != "/admin/remo/instructions/interpret" || !ok || !draft.Enabled {
		return web.Abort(422)
	}
	revision, err := instructionRevision(r)
	if err != nil {
		return web.Fail(err)
	}
	if draft.Revision != revision {
		return web.Abort(409)
	}
	settings, err := preferences(r)
	if err != nil {
		return web.Fail(err)
	}
	if !settings.Enabled {
		return web.Abort(403)
	}
	prompt := shopmodules.InstructionPrompt{Input: in, Token: rand.Text(), Key: rand.Text(), Model: settings.Model}
	if err = cache.Put(r, instructionKey(r, "compile", prompt.Token), pendingInstructions{draft, prompt.Key}, reviewLifetime); err != nil {
		return web.Fail(err)
	}
	return web.JSON(prompt)
}

type checkedInstructions struct {
	Section  matchKind           `json:"section"`
	Revision int64               `json:"revision"`
	Document instructionDocument `json:"document"`
}

func (InstructionCheck) Store(r *web.Request) *web.Response {
	request, err := r.Bind[struct {
		Draft  instructionDraft              `json:"draft"`
		Result shopmodules.InstructionResult `json:"result"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	draft, result := request.Draft, request.Result
	in, ok := draft.input()
	if !ok || len(result.Token) > 64 {
		return web.Abort(422)
	}
	revision, err := instructionRevision(r)
	if err != nil {
		return web.Fail(err)
	}
	if draft.Revision != revision {
		return web.Abort(409)
	}
	doc := instructionDocument{Text: draft.Text, Enabled: draft.Enabled}
	if draft.Enabled {
		pending, found, err := cache.Pull[pendingInstructions](r, instructionKey(r, "compile", result.Token))
		if err != nil {
			return web.Fail(err)
		}
		if !found || pending.Key == "" || pending.Draft != draft || !in.Accepts(result.Plan) || !hmac.Equal([]byte(result.Proof), []byte(result.Plan.Proof(pending.Key))) {
			return web.Abort(409)
		}
		targets, err := instructionOptions(r)
		if err != nil {
			return web.Fail(err)
		}
		rules, issues := targets.bind(in, result.Plan)
		if len(issues) > 0 {
			return web.JSON(map[string]any{"issues": issues, "rules": rules})
		}
		doc.Rules = rules
	}
	token := rand.Text()
	if err = cache.Put(r, instructionKey(r, "checked", token), checkedInstructions{draft.Section, revision, doc}, reviewLifetime); err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"token": token, "rules": doc.Rules})
}

func readChecked(r *web.Request, token string) (checkedInstructions, *web.Response) {
	if token == "" || len(token) > 64 {
		return checkedInstructions{}, web.Abort(422)
	}
	checked, found, err := cache.Get[checkedInstructions](r, instructionKey(r, "checked", token))
	if err != nil {
		return checked, web.Fail(err)
	}
	if !found {
		return checked, web.Abort(409)
	}
	return checked, nil
}

func (RemoInstructions) Update(r *web.Request) *web.Response {
	input, err := r.Bind[struct {
		Token string `json:"token"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	checked, failure := readChecked(r, input.Token)
	if failure != nil {
		return failure
	}
	data, err := json.Marshal(checked.Document)
	if err != nil {
		return web.Fail(err)
	}
	var revision int64
	err = db.Transaction(r, func(ctx context.Context) error {
		role, err := adminaccess.CheckActor(ctx, adminaccess.ProductsRead)
		if err != nil {
			return err
		}
		if !role.Owner() {
			return auth.Allow(false)
		}
		enabled, err := db.Table("admin_remo_settings").WhereEq("singleton", true).LockForUpdate().Value[bool](ctx, "enabled")
		if err != nil {
			return err
		}
		current, err := instructionRevision(ctx)
		if err != nil {
			return err
		}
		if current != checked.Revision || !enabled && checked.Document.Enabled {
			return errReviewChanged
		}
		if checked.Document.Enabled {
			targets, err := instructionOptions(ctx)
			if err != nil {
				return err
			}
			for _, rule := range checked.Document.Rules {
				if !targets.valid(rule) {
					return errReviewChanged
				}
			}
		}
		revision, err = db.Table("admin_remo_instructions").InsertGetID(ctx, db.Values{"section": string(checked.Section), "document": string(data), "author": models.CurrentUser(r).Name})
		return err
	})
	if errors.Is(err, errReviewChanged) {
		return web.Abort(409)
	}
	if err != nil {
		return web.Fail(err)
	}
	return web.JSON(map[string]any{"revision": revision})
}

func (InstructionSimulation) Store(r *web.Request) *web.Response {
	in, err := r.Bind[struct {
		Token  string    `json:"token"`
		Area   matchKind `json:"area"`
		Search string    `json:"search"`
	}]()
	if err != nil {
		return web.Fail(err)
	}
	if (in.Area != printMatch && in.Area != categoryMatch) || len(in.Search) > 300 {
		return web.Abort(422)
	}
	book, revision, err := currentInstructions(r)
	if err != nil {
		return web.Fail(err)
	}
	if in.Token != "" {
		checked, failure := readChecked(r, in.Token)
		if failure != nil {
			return failure
		}
		if revision != checked.Revision {
			return web.Abort(409)
		}
		if checked.Section != generalMatch && checked.Section != in.Area {
			return web.Abort(422)
		}
		book[checked.Section] = checked.Document
	}
	batch := matchBatch{Instructions: revision, Area: in.Area, Draft: in.Token}
	var rows []matchReview
	var next int64
	f := filters{Search: in.Search, MissingCategory: in.Area == categoryMatch}
	names := map[int64]string{}
	if in.Area == printMatch {
		if !services.From(r).ConfiguratorReady(r) {
			return web.Abort(409)
		}
		codes, err := printCodes(r)
		if err != nil {
			return web.Fail(err)
		}
		batch.Codes = codes
		for _, c := range codes {
			names[c.ID] = c.Code + " · " + c.Name
		}
		f.PrintCodeID = -1
		rows, next, err = printReviewRows(r, productScope(f, ""), 0, codes, book, nil)
		if err != nil {
			return web.Fail(err)
		}
	} else {
		leaves, err := catalog.ActiveCategoryLeaves(r)
		if err != nil {
			return web.Fail(err)
		}
		batch.Leaves = leaves
		for _, leaf := range leaves {
			names[leaf.ID] = leaf.Path
		}
		rows, next, err = categoryReviewRows(r, productScope(f, ""), 0, leaves, book, nil)
		if err != nil {
			return web.Fail(err)
		}
	}
	label := func(ids []int64) string {
		var labels []string
		for _, id := range ids {
			labels = append(labels, names[id])
		}
		return strings.Join(labels, " + ")
	}
	type sample struct {
		ID     int64  `json:"id"`
		Visual bool   `json:"visual,omitempty"`
		Name   string `json:"name"`
		Model  string `json:"model"`
		Before string `json:"before"`
		After  string `json:"after"`
		Note   string `json:"note"`
		Reason string `json:"reason"`
	}
	visual := []sample{}
	affected := []sample{}
	others := []sample{}
	for _, row := range rows {
		ids := row.Categories
		if row.CodeID > 0 {
			ids = []int64{row.CodeID}
		}
		entry := sample{row.ID, row.Visual, row.Name, row.Model, label(ids), label(ids), row.Instruction, row.Reason}
		if row.Instruction != "" {
			entry.Before = label(row.Standard)
			if row.Visual {
				visual = append(visual, entry)
				if len(visual) <= 20 {
					batch.Products = append(batch.Products, row.matchProposal)
				}
			} else {
				affected = append(affected, entry)
			}
		} else {
			others = append(others, entry)
		}
	}
	token := ""
	if len(visual) > 0 {
		token = rand.Text()
		if err := cache.Put(r, instructionKey(r, "simulation", token), batch, reviewLifetime); err != nil {
			return web.Fail(err)
		}
	}
	samples := append(append(visual, affected...), others...)
	return web.JSON(map[string]any{"total": len(rows), "token": token, "visual": len(visual), "affected": len(affected) + len(visual), "more": next > 0, "rows": samples[:min(len(samples), 20)]})
}
