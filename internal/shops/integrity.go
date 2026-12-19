package shops

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type Finding struct {
	ID     string   `json:"id"`
	Domain string   `json:"domain"`
	Step   string   `json:"step"`
	Issues []string `json:"issues"`
}

// Only take an inventory. Other registries can share the PostgreSQL cluster.
func (n *Network) Integrity(ctx context.Context) ([]Finding, error) {
	rows, err := n.registry.Query(ctx, `WITH ids AS (
 SELECT id FROM public.managed_shops UNION SELECT datname::text FROM pg_database WHERE datname ~ '^shop_[a-f0-9]{24}$'
 UNION SELECT rolname::text FROM pg_roles WHERE rolname ~ '^shop_[a-f0-9]{24}$'
 UNION SELECT shop_id FROM public.managed_provisioning WHERE shop_id IS NOT NULL AND state<>'completed')
 SELECT i.id,coalesce(s.domain,p.domain,''),coalesce(p.step,''),s.id IS NOT NULL,d.oid IS NOT NULL,r.oid IS NOT NULL,
 coalesce(d.datdba=r.oid,false),coalesce(s.removal<>'' ,false),coalesce(p.finished_at IS NULL AND p.shop_id IS NOT NULL,false)
 FROM ids i LEFT JOIN public.managed_shops s ON i.id=s.id LEFT JOIN pg_database d ON d.datname::text=i.id
 LEFT JOIN pg_roles r ON r.rolname::text=i.id LEFT JOIN public.managed_provisioning p ON p.shop_id=i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	out := []Finding{}
	for rows.Next() {
		var f Finding
		var registered, database, role, owner, removing, running bool
		if err := rows.Scan(&f.ID, &f.Domain, &f.Step, &registered, &database, &role, &owner, &removing, &running); err != nil {
			return nil, err
		}
		seen[f.ID] = true
		if !identifier.MatchString(f.ID) {
			f.Issues = append(f.Issues, "Identificativo non valido")
		} else if removing || running {
			continue
		} else if !registered {
			if database {
				f.Issues = append(f.Issues, "Database fuori registro")
			}
			if role {
				f.Issues = append(f.Issues, "Ruolo fuori registro")
			}
			if _, e := os.Lstat(filepath.Join(n.root, f.ID)); !os.IsNotExist(e) {
				f.Issues = append(f.Issues, "Percorso fuori registro")
			}
		} else {
			if !database {
				f.Issues = append(f.Issues, "Database assente")
			}
			if !role {
				f.Issues = append(f.Issues, "Ruolo assente")
			}
			if role && database && !owner {
				f.Issues = append(f.Issues, "Proprietario database diverso")
			}
			dir := filepath.Join(n.root, f.ID)
			if !privateDir(dir) || !privateDir(filepath.Join(dir, "media")) {
				f.Issues = append(f.Issues, "Directory privata o media da verificare")
			}
		}
		if len(f.Issues) > 0 {
			out = append(out, f)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(n.root)
	if err != nil {
		return nil, err
	}
	for _, e := range entries {
		if id := e.Name(); identifier.MatchString(id) && !seen[id] {
			issue := "Percorso fuori registro"
			if e.IsDir() {
				if children, err := os.ReadDir(filepath.Join(n.root, id)); err == nil && len(children) > 0 && !slices.ContainsFunc(children, func(e os.DirEntry) bool { return e.Name() != "backups" && e.Name() != "error-journal" }) {
					continue
				}
			}
			out = append(out, Finding{ID: id, Issues: []string{issue}})
		}
	}
	slices.SortStableFunc(out, func(a, b Finding) int { return strings.Compare(a.ID, b.ID) })
	return out, nil
}
func privateDir(path string) bool {
	info, err := os.Lstat(path)
	return err == nil && info.IsDir() && info.Mode().Perm()&0077 == 0
}
