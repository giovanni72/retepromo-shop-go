# 11 · Suite, copertura e integrazione continua

[Indice](README.md) · Risultati locali del commit 3d0306d

| Verifica | Esito |
|---|---|
| go test -count=1 -coverprofile=cover.out -v ./... | 29 pacchetti con esito ok, 339 nomi di test principali distinti superati, 17 salti condizionali |
| go test -race -count=1 ./... | 29 pacchetti ok, nessuna segnalazione del detector |
| go vet ./... e go mod verify | Superati |
| npm ls --depth=0, npm run types:check e npm run check | Superati, 330 file formattati correttamente e 310 controllati senza avvisi o errori |
| npm run build:ssr e npm run build:configurator | Superati nella copia completa |
| node --test tests/*.test.mjs | 34 superati, zero salti |
| python3 -m unittest discover -s scripts | 9 superati |

Il log principale ha 340 righe PASS di primo livello perché TestShopNetwork compare nel processo padre e nel figlio. I 17 salti comprendono 8 Koala, 4 CentralImport, 2 legati al laboratorio condiviso, esportazione popup, migrazione e pilota. Gli script dedicati hanno recuperato i primi 14 e una seconda suite con POPUP_FIXTURES ha esportato le pagine. La migrazione passa in avanti solo nella controprova. Il ciclo pilota completo rimane subordinato alla compilazione della base indipendente.

## Copertura delle istruzioni Go

Seconda esecuzione con `go test -count=1 -coverpkg=./... -coverprofile=full.out -v ./...` e directory temporanea POPUP_FIXTURES. Profilo aggregato con go tool cover -func, **63,2%**. Raggruppamento per percorso contando una volta ogni blocco del profilo e considerandolo coperto se eseguito almeno una volta.

| Area | Istruzioni eseguite / totali | Quota |
|---|---:|---:|
| Tutta l’app | 20.708 / 32.767 | 63,2% |
| support/cart | 652 / 734 | 88,8% |
| database/migrations | 1.132 / 1.288 | 87,9% |
| modules/product-configurator/mockups | 151 / 175 | 86,3% |
| support/checkout | 1.997 / 2.496 | 80,0% |
| handlers/admin | 6.242 / 8.171 | 76,4% |
| support/adminaccess | 274 / 367 | 74,7% |
| support/paymentgateways/stripe | 171 / 232 | 73,7% |
| internal/shopmodules | 672 / 1.113 | 60,4% |
| internal/shops | 516 / 2.193 | 23,5% |

La percentuale non comprende le esecuzioni separate degli script e non misura rami o requisiti. I processi figli possono sfuggire alla raccolta. Prima di scrivere altri test sulla rete, distinguere percorsi scoperti e prove esterne non conteggiate.

## AUD-11-01 · Controlli fuori dal flusso automatico

Il [workflow SaaS](../../.github/workflows/saas.yml) è configurato per push, pull request, avvio manuale e 03:17 UTC. Esegue typecheck, Node, SSR, vet, Go, modulo centrale, piano rete e recupero. TestShopNetwork è richiamato dalla suite. I tre comandi che hanno fallito in A, configurator-base.sh, configurator-migration.sh e configurator-availability.mjs, non sono lanciati esplicitamente né dalla suite ordinaria nelle condizioni del workflow.

**Proposta B.** Rendere ripetibili prima i tre controlli. Poi aggiungere build indipendente e browser alle verifiche di modifica del configuratore, migrazione su PostgreSQL dedicato alla verifica di release. Pianificare race, Koala e misure Linux separatamente. La verifica riguarda il file locale. Nessuna esecuzione remota consultata o modificata.
