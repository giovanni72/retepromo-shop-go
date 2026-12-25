package koala

import "strings"

func ValidTopPage(brand string, page int) bool {
	return page >= 1 && page <= 100000 && len(brand) <= 150 && strings.TrimSpace(brand) != "" && strings.IndexFunc(brand, func(r rune) bool { return r < 32 || r == 127 }) < 0
}

type Remote struct {
	Endpoint string
	Keys     []string
}

var Remotes = map[string]Remote{
	"toptex":      {"https://api.toptex.io/v3", []string{"api_user", "api_password", "catalog"}},
	"siggi":       {"sftp://data.siggigroup.it:22", []string{"transfer_user", "transfer_password"}},
	"basic":       {"https://webapi-basic.sys-web.it/Basic.WebAPI/api/Basic/Disponibilita", []string{"catalog"}},
	"portwest":    {"https://d11ak7fd9ypfb7.cloudfront.net/marketing_files/simple_soh/simpleSOH20.csv", nil},
	"silicon":     {"https://feed.siliconsrl.it/articoli-listino-full.xml", nil},
	"torregrossa": {"https://www.grafichetorregrossa.it/api/v1/stocks", []string{"catalog"}},
	"sipec":       {"https://www.sipec.com/d/api-rivenditori/download-database/disponibilita/", []string{"catalog"}},
	"stricker":    {"https://ws.stricker-europe.com/downloads/v1SSL/file", []string{"catalog"}},
	"makito":      {"https://print.makito.es/user/xml/allstockgroupedfile.php", []string{"catalog"}},
	"promit":      {"https://webservice.promitspa.it/dispo", []string{"api_user", "catalog"}},
	"silan":       {"https://www.silanpromozioni.com/media/feed/silan_stock_price_full.csv", []string{"api_user", "api_password"}},
	"james_ross":  {"https://api.jamesross.it/api/v1/stocks", []string{"api_user", "api_password"}},
	"imaco":       {"https://api.portale.imacosrl.com/dat/api", []string{"api_user", "api_password"}},
	"socim":       {"https://b2b.socim.it:9696", []string{"api_user", "api_password", "company", "customer"}},
	"sols":        {"ftp://transfer.sols-italia.it:21", []string{"transfer_user", "transfer_password"}},
	"rossini":     {"ftp://ftp.rossini1969.it:21", []string{"transfer_user", "transfer_password"}},
}

var BasicBrands = map[string]string{"A": "ATLANTIS HEADWEAR", "BSC": "CLOTHES FOR PRINTING", "FRUIT": "FRUIT", "GM": "GENERAL MARKETING", "JHK": "JHK T-SHIRT", "MAT": "MATTERHORN", "POP": "MERCHANDISING", "ROC": "ROC NEIGE", "RUSS": "RUSSELL", "STD": "STEDMAN", "WT": "WORKTEAM"}

var OnlineCatalogs = map[string]bool{"basic": true, "makito": true, "torregrossa": true, "james_ross": true, "sipec": true, "stricker": true, "silicon": true, "promit": true}

func Channel(id string) string {
	if id == "siggi" || id == "rossini" || id == "sols" {
		return "transfer"
	}
	return "api"
}
