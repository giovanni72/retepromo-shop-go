package catalog

import (
	"context"
	"regexp"
	"strings"
	"unicode/utf8"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

type SearchAlias struct {
	Alias string `json:"alias"`
	Term  string `json:"term"`
}

type SearchDictionary struct {
	Revision int64                  `json:"revision"`
	Entries  db.JSON[[]SearchAlias] `json:"entries"`
}

func Dictionary(ctx context.Context) (SearchDictionary, error) {
	return db.SelectOne[SearchDictionary](ctx, "SELECT revision, entries FROM store_search_dictionary WHERE id=1")
}

var searchPhrase = regexp.MustCompile(`^[\pL\pN][\pL\pN &'’-]*$`)

func SearchPhrase(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func ValidAliases(entries []SearchAlias) bool {
	if len(entries) > 200 {
		return false
	}
	aliases := map[string]bool{}
	for _, e := range entries {
		if aliases[e.Alias] || e.Alias == e.Term || !searchPhrase.MatchString(e.Alias) || !searchPhrase.MatchString(e.Term) ||
			utf8.RuneCountInString(e.Alias) > 48 || utf8.RuneCountInString(e.Term) > 48 ||
			len(strings.Fields(e.Alias)) > 5 || len(strings.Fields(e.Term)) > 5 {
			return false
		}
		aliases[e.Alias] = true
	}
	for _, e := range entries {
		if aliases[e.Term] {
			return false
		}
	}
	return true
}

type SearchMiss struct {
	Term string `json:"term"`
	Hits int64  `json:"hits"`
	Last string `json:"last"`
}

var contactDigits = regexp.MustCompile(`(\pN[^\pN]*){6}`)

func ReportableSearch(raw string) string {
	term := SearchPhrase(raw)
	if n := utf8.RuneCountInString(term); n < 3 || n > 64 || !searchPhrase.MatchString(term) || contactDigits.MatchString(term) || len(strings.Fields(term)) > 6 {
		return ""
	}
	return term
}

// Only the normalized query is counted. No customer, session, IP or request metadata.
func CountSearchMiss(ctx context.Context, term string) error {
	if term = ReportableSearch(term); term == "" {
		return nil
	}
	day := date.Now(ctx).UTC().Format("2006-01-02")
	_, err := db.Exec(ctx, `WITH expired AS (DELETE FROM store_search_misses WHERE day < ?::date-29)
 INSERT INTO store_search_misses(day,term) SELECT ?::date,? WHERE
 (SELECT count(*) FROM store_search_misses WHERE day=?::date)<2000 OR
 EXISTS(SELECT FROM store_search_misses WHERE day=?::date AND term=?)
 ON CONFLICT(day,term) DO UPDATE SET hits=store_search_misses.hits+1`, day, day, term, day, day, term)
	return err
}

func SearchMisses(ctx context.Context) ([]SearchMiss, error) {
	return db.Select[SearchMiss](ctx, `SELECT term,sum(hits)::bigint AS hits,to_char(max(day),'YYYY-MM-DD') AS last
 FROM store_search_misses WHERE day>=?::date-29 GROUP BY term ORDER BY hits DESC,last DESC,term LIMIT 50`, date.Now(ctx).UTC().Format("2006-01-02"))
}
