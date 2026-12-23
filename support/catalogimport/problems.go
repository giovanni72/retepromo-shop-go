package catalogimport

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"go.laravel.com/lang"
)

// Workers save problems in Italian, before anyone knows who will read them.
var savedProblems = []struct {
	saved *regexp.Regexp
	key   string
}{
	{regexp.MustCompile(`Trasferimento interrotto\. Nuovo tentativo programmato\.`), "Transfer interrupted. A new attempt is scheduled."},
	{regexp.MustCompile(`Trasferimento interrotto dopo tre tentativi\.`), "Transfer stopped after three attempts."},
	{regexp.MustCompile(`La galleria è limitata alle prime 12 immagini\.`), "The gallery is limited to the first 12 images."},
	{regexp.MustCompile(`Immagini assenti o non valide nella sorgente Koala \((\d+)\)`), "Images missing or invalid in the Koala source (%s)"},
	{regexp.MustCompile(`Il marchio locale del lotto non è più attivo\.`), "The local brand of this batch is no longer active."},
	{regexp.MustCompile(`Quota media insufficiente\. Elimina definitivamente file dal cestino o richiedi più spazio\.`), "Not enough media space. Permanently delete files from the trash or request more space."},
	{regexp.MustCompile(`Quota media non verificabile\. Riprova o contatta il gestore del negozio\.`), "The media space could not be checked. Try again or contact the store operator."},
	{regexp.MustCompile(`Prezzo del prodotto sorgente non valido\.`), "The source product price is not valid."},
	{regexp.MustCompile(`Giacenza, minimo o multiplo del prodotto sorgente non validi\.`), "The stock, minimum or multiple of the source product is not valid."},
	{regexp.MustCompile(`La descrizione sorgente supera 16000 caratteri\.`), "The source description exceeds 16000 characters."},
	{regexp.MustCompile(`Un prodotto configurabile richiede da 1 a 2000 varianti\.`), "A configurable product requires between 1 and 2000 variants."},
	{regexp.MustCompile(`Tipo di prodotto Koala non supportato\.`), "Koala product type not supported."},
	{regexp.MustCompile(`SKU, prezzo o giacenza di una variante sorgente non validi\.`), "The SKU, price or stock of a source variant is not valid."},
	{regexp.MustCompile(`Il marchio sorgente contiene campi non validi\.`), "The source brand contains invalid fields."},
	{regexp.MustCompile(`Più marchi locali corrispondono al nome Koala\.`), "Several local brands match the Koala name."},
	{regexp.MustCompile(`L’indirizzo del marchio Koala è già usato nel catalogo\.`), "The Koala brand address is already used in the catalogue."},
	{regexp.MustCompile(`La categoria Koala (\d+) compare più volte`), "Koala category %s appears more than once"},
	{regexp.MustCompile(`La categoria Koala (\d+) contiene campi non validi`), "Koala category %s contains invalid fields"},
	{regexp.MustCompile(`Un ciclo coinvolge la categoria Koala (\d+)`), "A loop involves Koala category %s"},
	{regexp.MustCompile(`La categoria Koala (\d+) dipende dalla categoria mancante (\d+)`), "Koala category %s depends on missing category %s"},
	{regexp.MustCompile(`La categoria Koala (\d+) supera i (\d+) livelli`), "Koala category %s exceeds %s levels"},
	{regexp.MustCompile(`L’indirizzo della categoria Koala (\d+) è già usato nel catalogo\.`), "The URL of Koala category %d is already in use in the catalogue."},
	{regexp.MustCompile(`Abilita il modulo Importazione Koala per leggere la sorgente\.`), "Enable the Koala Import module to read the source."},
	{regexp.MustCompile(`Sorgente Koala non disponibile\. Verifica database, credenziali e TLS\.`), "Koala source unavailable. Check the database, credentials and TLS."},
	{regexp.MustCompile(`Lingua sorgente assente o ambigua\. Controlla i codici IT ed EN nella tabella ko_language\.`), "Source language missing or ambiguous. Check the IT and EN codes in the ko_language table."},
	{regexp.MustCompile(`La sorgente supera il limite di 1000 marchi\.`), "The source exceeds the limit of 1000 brands."},
	{regexp.MustCompile(`La sorgente supera il limite di 1000 categorie\.`), "The source exceeds the limit of 1000 categories."},
	{regexp.MustCompile(`La sorgente supera il limite di 20000 colori dei marchi\.`), "The source exceeds the limit of 20000 brand colours."},
	{regexp.MustCompile(`Per importare un nuovo marchio serve il permesso di scrittura sui marchi\.`), "Importing a new brand requires write permission for brands."},
	{regexp.MustCompile(`Controlla il marchio locale\. Il nome è ambiguo o l’indirizzo è già in uso\.`), "Check the local brand. The name is ambiguous or the address is already in use."},
}

// Problem translates a saved import problem, which may join several sentences.
func Problem(ctx context.Context, saved string) string {
	for _, problem := range savedProblems {
		match := problem.saved.FindStringSubmatchIndex(saved)
		if match == nil {
			continue
		}
		var values []any
		for i := 2; i < len(match); i += 2 {
			values = append(values, saved[match[i]:match[i+1]])
		}
		text := lang.Get(ctx, problem.key)
		if len(values) > 0 {
			text = fmt.Sprintf(strings.ReplaceAll(text, "%d", "%s"), values...)
		}
		saved = saved[:match[0]] + text + saved[match[1]:]
	}
	return saved
}
