package catalog

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"go.laravel.com/db"
)

// CategoryLeaf belongs to the current database. An inactive ancestor excludes the entire branch.
type CategoryLeaf struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Path string `json:"path"`
}

func ActiveCategoryLeaves(ctx context.Context) ([]CategoryLeaf, error) {
	return db.Select[CategoryLeaf](ctx, `WITH RECURSIVE tree AS (
 SELECT id, name, name::text AS path FROM catalog_categories WHERE active AND parent_id IS NULL
 UNION ALL
 SELECT c.id,c.name,p.path || ' / ' || c.name FROM catalog_categories c JOIN tree p ON p.id=c.parent_id WHERE c.active
 ) SELECT id,name,path FROM tree t WHERE NOT EXISTS (SELECT 1 FROM catalog_categories c WHERE c.parent_id=t.id)
 ORDER BY lower(path),id`)
}

func categoryWords(s string) string {
	fields := strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	text := " " + strings.Join(fields, " ") + " "
	// M and L next to each other are common in size lists, not evidence of long sleeves.
	for _, pair := range [][2]string{
		{"per lei", "donna"}, {"per lui", "uomo"}, {"femminile", "donna"}, {"maschile", "uomo"}, {"bimbi", "bambino"}, {"bimbo", "bambino"},
		{"t shirts", "tshirt"}, {"t shirt", "tshirt"}, {"tshirts", "tshirt"}, {"tee shirt", "tshirt"}, {"tee", "tshirt"},
		{"magliette", "tshirt"}, {"maglietta", "tshirt"}, {"short sleeve", "manica corta"}, {"long sleeve", "manica lunga"},
		{"longsleeve", "manica lunga"}, {"shortsleeve", "manica corta"}, {"m c", "manica corta"}, {"maniche", "manica"}, {"short sleeves", "manica corta"}, {"long sleeves", "manica lunga"}, {"3 4 sleeve", "manica tre quarti"}, {"manica a 3 4", "manica tre quarti"}, {"manica a tre quarti", "manica tre quarti"},
		{"corte", "corta"}, {"lunghe", "lunga"}, {"full zip", "zip lunga"}, {"mezza zip", "zip corta"},
		{"half zip", "zip corta"}, {"zip intera", "zip lunga"}, {"zip integrale", "zip lunga"},
		{"mens", "uomo"}, {"men", "uomo"}, {"man", "uomo"}, {"uomini", "uomo"}, {"ladies", "donna"}, {"girl", "bambino"}, {"boy", "bambino"}, {"ladie s", "donna"}, {"lady", "donna"}, {"women", "donna"}, {"woman", "donna"}, {"womens", "donna"}, {"donne", "donna"},
		{"girls", "bambino"}, {"boys", "bambino"}, {"youth", "bambino"}, {"ragazzo", "bambino"}, {"ragazza", "bambino"}, {"ragazzi", "bambino"}, {"ragazze", "bambino"}, {"kids", "bambino"}, {"kid", "bambino"}, {"children", "bambino"}, {"junior", "bambino"}, {"bambini", "bambino"}, {"bambina", "bambino"}, {"bambine", "bambino"},
		{"hooded", "cappuccio"}, {"hoodie", "felpe cappuccio"}, {"sweatshirt", "felpe"}, {"sweat", "felpe"}, {"felpa", "felpe"},
		{"camicia", "camicie"}, {"shirt", "camicie"}, {"shorts", "pantaloncini"}, {"trousers", "pantaloni"},
		{"giubbotto", "giubbotti"}, {"jacket", "giubbotti"}, {"giacca", "giubbotti"}, {"fleece", "pile"}, {"micropile", "pile"},
		{"smanicato", "gilet"}, {"smanicata", "gilet"}, {"vest", "gilet"}, {"bodywarmer", "gilet"}, {"canotta", "canotte"},
		{"cardigan", "maglieria"}, {"pullover", "maglieria"}, {"maglione", "maglieria"}, {"maglioni", "maglieria"},
		{"penna", "penne"}, {"matita", "matite"}, {"borraccia", "borracce"}, {"zaino", "zaini"}, {"tazza", "tazze"},
		{"mug", "tazze"}, {"ombrello", "ombrelli"}, {"sacca", "sacche"}, {"borsa", "borse"}, {"termica", "termiche"},
		{"quaderno", "quaderni"}, {"agenda", "agende"}, {"chiavetta", "chiavette"}, {"calendario", "calendari"},
	} {
		text = strings.ReplaceAll(text, " "+pair[0]+" ", " "+pair[1]+" ")
	}
	return strings.TrimSpace(text)
}

func containsTerm(text string, options ...string) bool {
	for _, option := range options {
		if strings.Contains(" "+text+" ", " "+option+" ") {
			return true
		}
	}
	return false
}

func audiences(text string) []string {
	var found []string
	for _, audience := range []string{"uomo", "donna", "bambino"} {
		if containsTerm(text, audience) {
			found = append(found, audience)
		}
	}
	return found
}

func productCategoryKeys(title, body string) ([]string, string) {
	text := title + " " + body
	has := func(words ...string) bool { return containsTerm(text, words...) }
	if title == "" || has("senza cappuccio", "senza zip", "senza scomparto", "non adatto", "custodia per", "ricambio per") ||
		containsTerm(title, "tappo per", "tappi per", "coperchio per", "accessori per", "supporto per", "ricambio", "refill") {
		return nil, "Caratteristiche da verificare"
	}
	var keys []string
	switch {
	case containsTerm(title, "scatola", "scatole", "confezione per", "astuccio per", "box per"):
		keys = []string{"scatole e confezioni regalo"}
	case containsTerm(title, "porta borracce", "portaborraccia", "portaborracce"):
		if !has("tracolla") {
			return nil, "Verifica il tipo di porta borraccia"
		}
		keys = []string{"marsupi e tracolle"}
	case containsTerm(title, "borse termiche", "borsone termico", "cooler bag"):
		keys = []string{"borse termiche"}
	case containsTerm(title, "shopper", "sacche con cordini", "sacche a strozzo", "drawstring bag") || (has("zaini", "sacche") && has("cordini", "strozzo")):
		switch {
		case has("tnt", "t n t", "tessuto non tessuto"):
			keys = []string{"shopper e sacche in tnt"}
		case has("cotone", "cotton"):
			keys = []string{"shopper e sacche in cotone"}
		case has("poliestere", "polyester"):
			keys = []string{"shopper e sacche in poliestere"}
		case has("carta"):
			keys = []string{"shopper e sacche in carta"}
		default:
			keys = []string{"shopper"}
		}
	case containsTerm(title, "zaini", "borse", "backpack", "custodia", "custodie"):
		if has("porta pc", "portapc", "porta laptop", "porta notebook", "scomparto pc", "scomparto per pc", "scomparto laptop", "scomparto per laptop", "laptop backpack", "laptop bag") {
			keys = []string{"zaini borse e custodie porta pc"}
		} else if containsTerm(title, "zaini", "backpack") && !has("laptop", "pc", "notebook") {
			keys = []string{"zaini"}
		} else if has("pc", "notebook", "laptop") {
			return nil, "Verifica lo scomparto per PC"
		}
	case containsTerm(title, "penne", "pen", "biro"):
		switch {
		case has("set", "parure", "astuccio"):
			return nil, "Verifica se si tratta di un set"
		case has("roller", "stilografica"):
			keys = []string{"penne roller e stilografiche"}
		case has("riciclato", "riciclata", "bambu", "bambù", "sughero", "legno"):
			keys = []string{"penne in materiali riciclati e naturali"}
		case has("plastica", "abs") && has("metallo", "alluminio", "acciaio"):
			return nil, "Materiali del fusto da verificare"
		case has("plastica", "abs"):
			keys = []string{"penne in plastica"}
		case has("metallo", "alluminio", "acciaio"):
			keys = []string{"penne in metallo"}
		default:
			keys = []string{"penne"}
		}
	case containsTerm(title, "neonato", "neonata", "bavaglino", "bavaglio", "bib") ||
		containsTerm(title, "baby") && !containsTerm(title, "baby blue", "baby pink"):
		keys = []string{"prima infanzia"}
	default:
		garment, reason := garmentKeys(title, body)
		if reason != "" {
			return nil, reason
		}
		keys = garment
	}
	return keys, ""
}

var garmentFamilies = []string{"tshirt", "polo", "camicie", "felpe", "maglieria", "giubbotti", "pantaloncini", "pantaloni", "canotte", "gilet", "softshell", "pile"}

func garmentKeys(title, body string) ([]string, string) {
	text := title + " " + body
	has := func(words ...string) bool { return containsTerm(text, words...) }
	var family string
	for _, source := range []string{title, body} {
		for _, key := range garmentFamilies {
			if containsTerm(source, key) {
				family = key
				break
			}
		}
		if family != "" {
			break
		}
	}
	if family == "" {
		return nil, ""
	}
	if has("lavoro", "workwear", "alta visibilità", "ignifugo", "dpi") {
		return []string{family + " da lavoro"}, ""
	}
	if containsTerm(title, "gilet") {
		family = "gilet"
	} else if containsTerm(title, "softshell") {
		family = "softshell"
	}
	people := audiences(text)
	if has("unisex") && !slices.Contains(people, "bambino") {
		people = []string{"uomo", "donna"}
	} else if len(people) > 1 {
		return nil, "Destinatari discordanti"
	}
	if len(people) == 0 {
		people = []string{""}
	}
	var keys []string
	for _, person := range people {
		suffix := ""
		if person != "" {
			suffix = " " + person
		}
		switch family {
		case "tshirt", "polo", "camicie":
			short, long := has("manica corta"), has("manica lunga")
			threeQuarter := has("manica tre quarti", "manica 3 4")
			if (short && long) || (threeQuarter && (short || long)) {
				return nil, "Manica da verificare"
			}
			key := family + suffix
			if threeQuarter {
				key += " manica tre quarti"
			} else if short {
				key += " manica corta"
			} else if long {
				key += " manica lunga"
			}
			keys = append(keys, key)
		case "felpe":
			if has("zip lunga") && has("zip corta") {
				return nil, "Lunghezza della zip da verificare"
			}
			if has("zip lunga") {
				keys = append(keys, "felpe con zip lunga"+suffix)
			} else if has("zip corta") {
				keys = append(keys, "felpe con zip corta"+suffix)
			} else if has("zip") {
				return nil, "Lunghezza della zip non dichiarata"
			}
			if has("cappuccio") {
				keys = append(keys, "felpe con cappuccio"+suffix)
			} else if !has("zip") && has("girocollo", "crew neck", "crewneck") {
				keys = append(keys, "felpe girocollo"+suffix)
			} else if !has("zip") {
				keys = append(keys, "felpe"+suffix)
			}
		case "gilet":
			keys = append(keys, "gilet e smanicati"+suffix)
			for _, fabric := range []string{"softshell", "pile"} {
				if has(fabric) {
					keys = append(keys, fabric+suffix)
				}
			}
		default:
			keys = append(keys, family+suffix)
		}
	}
	return keys, ""
}
