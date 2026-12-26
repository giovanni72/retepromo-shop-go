package shops

import (
	"context"
	"slices"

	"app/internal/shopmodules"
	"github.com/jackc/pgx/v5"
)

type AISettings struct {
	Scope    string                      `json:"inference_id"`
	Policy   shopmodules.InferencePolicy `json:"policy"`
	Model    string                      `json:"model"`
	Version  int64                       `json:"version"`
	Revision int64                       `json:"revision"`
}

// Only the central registry holds the binding. The worker never receives tenant credentials.
func (n *Network) AISettings(ctx context.Context, domain, ref string) (AISettings, error) {
	return n.aiSettings(ctx, domain, ref, nil, 0)
}

func (n *Network) SaveAI(ctx context.Context, domain, ref string, next AISettings, actor int64) (AISettings, error) {
	if actor <= 0 || !next.Policy.Valid() || !(shopmodules.AIInput{Model: next.Model}).Valid() {
		return AISettings{}, ErrDomain
	}
	return n.aiSettings(ctx, domain, ref, &next, actor)
}

func (n *Network) aiSettings(ctx context.Context, domain, ref string, next *AISettings, actor int64) (AISettings, error) {
	n.management.RLock()
	defer n.management.RUnlock()
	defer n.lockDomain(domain)()
	s, conn, err := n.managed(ctx, domain, ref)
	if err != nil {
		return AISettings{}, err
	}
	defer conn.Close(context.Background())
	if s.Removal != "" || !slices.Contains(s.Modules, shopmodules.Assistant) {
		return AISettings{}, ErrDomain
	}
	current := AISettings{Revision: s.Revision, Scope: s.ID}
	if err = conn.QueryRow(ctx, "SELECT ai_model,ai_version,ai_policy FROM public.managed_shops WHERE id=$1", s.ID).Scan(&current.Model, &current.Version, &current.Policy); err != nil {
		return AISettings{}, err
	}
	current.Policy = current.Policy.Defaults()
	if next == nil {
		return current, nil
	}
	if current.Version != next.Version || current.Revision != next.Revision {
		return AISettings{}, ErrRevision
	}
	tag, err := conn.Exec(ctx, `WITH changed AS (
 UPDATE public.managed_shops SET ai_model=$1,ai_policy=$7,ai_version=ai_version+1
 WHERE id=$2 AND module_revision=$3 AND ai_version=$4 AND 'ai-assistant'=ANY(modules)
 AND removal='' AND hold='' AND node_id='local' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action,detail)
 SELECT domain,$5,'Assistente AI',$6 FROM changed`, next.Model, s.ID, s.Revision, current.Version, actor, current.Model+" → "+next.Model, next.Policy.Defaults())
	if err != nil {
		return AISettings{}, err
	}
	if tag.RowsAffected() != 1 {
		return AISettings{}, ErrRevision
	}
	next.Version++
	next.Scope = s.ID
	next.Policy = next.Policy.Defaults()
	return *next, nil
}

// CatalogAI is outside the DNS namespace and never resolves to a tenant.
const CatalogAI = "@catalog"

func (n *Network) CatalogAISettings(ctx context.Context) (AISettings, error) {
	var current AISettings
	if n.registry == nil {
		return current, ErrDomain
	}
	err := n.registry.QueryRow(ctx, `SELECT model,version,ai_policy FROM public.managed_catalog_ai WHERE singleton`).Scan(&current.Model, &current.Version, &current.Policy)
	current.Scope = CatalogAI
	current.Policy = current.Policy.Defaults()
	if current.Version == 0 && (shopmodules.AIInput{Model: n.catalogModel}).Valid() {
		current.Model = n.catalogModel
	}
	return current, err
}

func (n *Network) SaveCatalogAI(ctx context.Context, next AISettings, actor int64) (AISettings, error) {
	if actor <= 0 || !next.Policy.Valid() || next.Revision != 0 || !(shopmodules.AIInput{Model: next.Model}).Valid() {
		return AISettings{}, ErrDomain
	}
	conn, err := pgx.Connect(ctx, n.provision.String())
	if err != nil {
		return AISettings{}, err
	}
	defer conn.Close(context.Background())
	tag, err := conn.Exec(ctx, `WITH changed AS (
 UPDATE public.managed_catalog_ai SET model=$1,ai_policy=$5,version=version+1 WHERE singleton AND version=$2 RETURNING model)
 INSERT INTO public.managed_activity(domain,actor,action,detail) SELECT $3,$4,'Assistente AI',model FROM changed`, next.Model, next.Version, CatalogAI, actor, next.Policy.Defaults())
	if err != nil {
		return AISettings{}, err
	}
	if tag.RowsAffected() != 1 {
		return AISettings{}, ErrRevision
	}
	next.Version++
	next.Scope = CatalogAI
	next.Policy = next.Policy.Defaults()
	return next, nil
}

// AICommand contains no credentials. The node hosting the store probes its own
// inference worker and checks the binding again before returning any output.
type AICommand struct {
	Operation string
	Settings  AISettings
	Product   string
}
type AIResult struct {
	Stats    *shopmodules.InferenceStats `json:"stats,omitempty"`
	Settings AISettings
	Output   shopmodules.AIOutput
}

func (n *Network) RunAI(ctx context.Context, a Administration, actor int64) (AIResult, error) {
	if a.AI == nil || actor <= 0 {
		return AIResult{}, ErrDomain
	}
	if a.Node != "" && a.Node != "local" {
		a.Action = "ai"
		reply, err := n.Administer(ctx, a, actor)
		if err == ErrRevision {
			return AIResult{}, ErrRevision
		}
		if err != nil || reply.AI == nil {
			return AIResult{}, ErrNode
		}
		return *reply.AI, nil
	}
	if a.Generation != 0 {
		return AIResult{}, ErrDomain
	}
	return n.runLocalAI(ctx, a.Domain, a.Reference, *a.AI, actor)
}

func (n *Network) runLocalAI(ctx context.Context, domain, ref string, cmd AICommand, actor int64) (AIResult, error) {
	var result AIResult
	catalog := domain == CatalogAI && ref == ""
	read := func() (AISettings, error) {
		if catalog {
			return n.CatalogAISettings(ctx)
		}
		return n.AISettings(ctx, domain, ref)
	}
	current, err := read()
	if err != nil {
		return result, err
	}
	if cmd.Operation == "load" {
		result.Settings = current
		return result, nil
	}
	if cmd.Operation == "stats" {
		if n.SearchClient == nil {
			return result, shopmodules.ErrAI
		}
		client := n.SearchClient(ctx)
		if client == nil {
			return result, shopmodules.ErrAI
		}
		stats, e := client.Stats(ctx, current.Scope)
		if e != nil {
			return result, e
		}
		if latest, e := read(); e != nil || latest != current {
			return result, ErrRevision
		}
		result.Stats = &stats
		return result, nil
	}
	if current.Version != cmd.Settings.Version || current.Revision != cmd.Settings.Revision {
		return result, ErrRevision
	}
	if n.SearchClient == nil {
		return result, ErrDomain
	}
	client := n.SearchClient(ctx)
	if client == nil {
		return result, shopmodules.ErrAI
	}
	in := shopmodules.AIInput{Scope: current.Scope, Policy: current.Policy}
	switch cmd.Operation {
	case "save":
		if cmd.Settings.Policy == (shopmodules.InferencePolicy{}) {
			cmd.Settings.Policy = current.Policy
		}
		if !cmd.Settings.Policy.Valid() {
			return result, ErrDomain
		}
		in.Model = cmd.Settings.Model
		in.Policy = cmd.Settings.Policy
	case "preview":
		if cmd.Product == "" {
			return result, ErrDomain
		}
		in.Model, in.Product = current.Model, cmd.Product
	default:
		return result, ErrDomain
	}
	if !in.Valid() {
		return result, ErrDomain
	}
	out, err := client.Generate(ctx, in)
	if err != nil || n.SearchClient(ctx) != client {
		return result, shopmodules.ErrAI
	}
	if cmd.Operation == "preview" {
		if latest, e := read(); e != nil || latest != current {
			return result, ErrRevision
		}
		result.Output = out
	} else if catalog {
		result.Settings, err = n.SaveCatalogAI(ctx, cmd.Settings, actor)
	} else {
		result.Settings, err = n.SaveAI(ctx, domain, ref, cmd.Settings, actor)
	}
	return result, err
}
