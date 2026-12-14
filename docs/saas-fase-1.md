# Fase 1 · Inventario e confini del negozio

> Documento storico della fase 1. Per l'architettura SaaS attiva e la separazione dei database consulta la [guida alla piattaforma](guida-piattaforma-saas.md).

Riferimento iniziale 4cb298c. L'inventario descrive responsabilità e percorsi da convertire. Non certifica ancora l'isolamento tra database. In questa fase la sola configurazione avviabile è `SHOP_MODE=single`, predefinita anche senza la variabile. Il bootstrap rifiuta `saas` senza registro e i valori sconosciuti prima di servire richieste o elaborare code.

## Decisione di isolamento

Il middleware globale associa alla richiesta un'identità per valore e l'origine canonica ricavata da APP_URL. Non prende ID, database o percorsi dagli header. La vetrina e l'admin devono mantenere la stessa identità nel passaggio tra le due applicazioni. Il contesto non deve contenere password, URL di connessione o oggetti mutabili condivisi. Le query devono continuare a ricevere il contesto corrente, inclusa l'eventuale transazione. L'origine per generare link fuori da HTTP continua a provenire dalla configurazione dell'applicazione.

In Laravel Go 0.3.0 db.Open e DB.Context consentono query dinamiche. Cambiare il solo contesto SQL lascia però configurazione, sessioni, chiavi e servizi costruiti all'avvio associati all'applicazione originale. In fase 2 selezionare **prima** del kernel una coppia vetrina/admin configurata per il negozio, nello stesso processo. Usare configurazioni separate in memoria senza cambiare l'ambiente del processo. Verificare che due coppie possano convivere e chiudersi senza interferire con worker e attività differite. Conteggiare entrambi i pool nel budget, con riuso, limite e rilascio dopo l'ultima richiesta. Vietare l'accesso diretto alle applicazioni interne fuori dal risolutore.

## Inventario operativo

| Area e punti di ingresso | Stato e rischio da coprire nella fase successiva |
| --- | --- |
| main.go, bootstrap/app.go, bootstrap/surfaces.go, routes/shop.go | Un solo APP_URL, TrustHosts ignorato dal framework in local e testing. Risolvere host verificato, stato e revisione del negozio prima di ShopBare, API, Policy, setup, asset e admin. Consentire proxy solo dalle origini già fidate. Dominio ignoto 404, non pronto 503, identità discordante 421. |
| models, support/adminaccess, customerrecords, customerregistration, adminsetup | ID utenti numerici locali. Distinguere clienti e amministratori anche a parità di ID. Isolare APP_KEY, SHOP_APP_KEY, chiavi precedenti, firme, reset, inviti, login persistente e revoche. Riservare il primo proprietario all'invito della piattaforma. |
| bootstrap/surfaces.go, support/cart/request.go | Cookie shop e admin distinti, più retepromo_guest_cart. Conservare cookie host-only e verificare replay tra domini, compreso passaggio ospite/account. Separare tabelle e prefissi delle due superfici, namespace per rate limit e lock esterni. |
| database/migrations, database/schema, support/storecontent, fiscal, regional | store_identity singola per DB. Mantenere il vincolo. Separare migrazioni piattaforma/catalogo/negozio. Controllare anche DB_WRITE_URL, DB_READ_HOSTS, connessioni nominate, cache e coda per evitare eredità dal DB di servizio. |
| services/services.go, support/appsecrets, mails, listeners | SMTP e connettori costruiti da Env. Separare cifratura, mittenti, URL di recupero e notifiche. Non condividere client mutabili con credenziali differenti. Le mail amministrative oggi passano anche dal worker shop. |
| jobs/koala.go, commands/schedule.go, support/catalogimport | KoalaImport contiene JobID e MediaSlot. Il job non identifica il negozio. Distinguere import centrale e lavori locali. Contestualizzare retry, lock, cursori e deduplicazione. Pianificare per negozio pulizia carrelli, ricevute, metodi e riconciliazione pagamenti, recupero import e manutenzione media. |
| routes/api.go, handlers/webhooks, support/paymentgateways, checkout | Il percorso identifica il provider. Selezionare prima negozio e credenziali, poi verificare firma e appartenenza della transazione. Idempotenza per negozio e provider. Mantenere la riconciliazione degli ordini esistenti anche durante sospensioni. |
| support/media, bootstrap/surfaces.go, handlers/admin/media | catalog_media usa CATALOG_MEDIA_ROOT e lock PostgreSQL. Radici private distinte per negozio. Separare originali condivisi, loghi, avatar, documenti e file cliente. Nessun pruning locale sull'archivio comune. |
| services/module_inventory.go, internal/shopmodules, support/moduleinstall, support/appupdates | Installazione, supervisore e versione sono di macchina. Riservare installazione e aggiornamenti alla piattaforma. Applicare licenze per negozio anche in API, moduli, job e accesso diretto agli asset. |
| support/errorjournal, support/operationlog, cmd/shop-recovery, internal/deploymentdb | Isolare consultazione eventi, errori e backup. Verificare negozio, chiavi, schema, media e riferimenti centrali prima del ripristino. Rinnovare sessioni e riconciliare code e pagamenti prima di riaprire. |
| resources/js, bootstrap SSR, support/storefront/policy.go | Il renderer comune riceve proprietà della pagina. Nessun costo riservato sulla vetrina. Testare richieste interlacciate con brand, URL e carrelli differenti. Cache e invalidazioni devono includere negozio, lingua e revisione. |

## Dipendenze del catalogo

1. **Acquisizione.** support/koalasource e koalaimport leggono impostazioni locali e normalizzano prezzo, IVA, SKU e stock in catalogimport. Salvare costo originario, valuta e precisione prima della conversione al formato vendita. Non identificare i prodotti per nome.
2. **Identità.** catalog_products ha model e slug univoci, catalog_variants ha SKU univoco. Opzioni, immagini, attributi, categorie, correlati e colori derivati dipendono da ID locali. Conservare questi ID per le offerte, aggiungere una mappa stabile sorgente/fornitore/ID con gestione esplicita delle collisioni.
3. **Lettura.** support/storefront/listing.go usa una transazione repeatable read per risultati e faccette. Mantenere una proiezione locale indicizzabile delle offerte selezionate con revisione pubblicata. support/catalog/navigation.go usa ID media locali. Separare gli URL condivisi e caricare i dettagli comuni in blocchi. Sostituire le revisioni solo dopo import completo.
4. **Vendita.** support/cart/cart.go legge price_cents e stock da prodotto o variante. price_observation, coupon, sconti di gruppo, preventivo, stampa, bozze e conferma devono usare la stessa revisione commerciale. support/checkout/stock.go registra addebiti, resi e cancellazioni. Distinguere scorte proprie da disponibilità indicativa del fornitore prima di delegare la conferma.
5. **Continuità.** La disattivazione blocca nuove vendite senza eliminare collegamenti storici. Conservare snapshot di riga e documenti dell'ordine. In caso di dati mancanti o revisione incoerente impedire nuove conferme, senza svuotare il catalogo.

## Verifiche ripetibili

- Test mirati con `go test ./bootstrap ./support/tenancy` e `go test -race ./support/tenancy`.
- Suite completa con `go test ./...` e `go vet ./...`. Usare un PostgreSQL di prova con diritto di creare il database di test.
- Per aggiornare l'inventario cercare nei sorgenti Go, esclusi i test, i riferimenti a db.Table, db.From, db.Select, db.Exec, db.Transaction, catalog_products, catalog_variants, config.From, Env, Cache, Lock e Queue. Includere il codice SQL e i comandi esterni al server HTTP.
- Il passaggio alla fase 2 richiede ancora prove con database e credenziali distinti. I test del contesto da soli non autorizzano l'apertura ai negozianti.
