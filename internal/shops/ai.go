package shops

import (
	"context"
	"slices"

	"app/internal/shopmodules"
)

type AISettings struct {
	Model    string `json:"model"`
	Version  int64  `json:"version"`
	Revision int64  `json:"revision"`
}

// Only the central registry holds the binding. The worker never receives tenant credentials.
func (n *Network) AISettings(ctx context.Context, domain, ref string) (AISettings, error) {
	return n.aiSettings(ctx, domain, ref, nil, 0)
}

func (n *Network) SaveAI(ctx context.Context, domain, ref string, next AISettings, actor int64) (AISettings, error) {
	if actor <= 0 || !(shopmodules.AIInput{Model: next.Model}).Valid() {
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
	current := AISettings{Revision: s.Revision}
	if err = conn.QueryRow(ctx, "SELECT ai_model,ai_version FROM public.managed_shops WHERE id=$1", s.ID).Scan(&current.Model, &current.Version); err != nil {
		return AISettings{}, err
	}
	if next == nil {
		return current, nil
	}
	if current.Version != next.Version || current.Revision != next.Revision {
		return AISettings{}, ErrRevision
	}
	tag, err := conn.Exec(ctx, `WITH changed AS (
 UPDATE public.managed_shops SET ai_model=$1,ai_version=ai_version+1
 WHERE id=$2 AND module_revision=$3 AND ai_version=$4 AND 'ai-assistant'=ANY(modules)
 AND removal='' AND hold='' AND node_id='local' RETURNING domain)
 INSERT INTO public.managed_activity(domain,actor,action,detail)
 SELECT domain,$5,'Assistente AI',$6 FROM changed`, next.Model, s.ID, s.Revision, current.Version, actor, current.Model+" → "+next.Model)
	if err != nil {
		return AISettings{}, err
	}
	if tag.RowsAffected() != 1 {
		return AISettings{}, ErrRevision
	}
	next.Version++
	return *next, nil
}
