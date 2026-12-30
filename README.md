<p align="center"><a href="https://laravel.com" target="_blank"><img src="https://raw.githubusercontent.com/laravel/art/master/logo-lockup/5%20SVG/2%20CMYK/1%20Full%20Color/laravel-logolockup-cmyk-red.svg" width="400" alt="Laravel Logo"></a></p>

## Retepromo Go SaaS

[Multilingua, inventario e collaudo](docs/multilingua.md) · [Checklist SSR di pre-produzione](docs/rete-operativa.md#checklist-ssr-di-pre-produzione)

Il negozio esistente può gestire altri negozi dal pannello del proprietario.
Ogni dominio o sottodominio riceve un database nuovo e un setup indipendente.
La [guida ai negozi](docs/negozi.md) descrive il setup assistito, la consegna
e l’eliminazione con backup completo, solo database o senza backup.
Da **Negozi → Gestisci moduli** puoi modificare le assegnazioni prima e dopo
la consegna. Ogni negozio può vendere senza moduli aggiuntivi.

La [guida del negozio](docs/guida-negozio.md) copre catalogo, prezzi, checkout,
clienti e ordini. La sezione [Documenti PDF e allegati](docs/guida-negozio.md#documenti-pdf-e-allegati)
spiega come scaricare preventivi, riepiloghi e revisioni e come condividere
una fattura o un documento di trasporto con il cliente.
La [guida all’architettura](docs/architettura.md) indica dove
aggiungere funzioni di base, moduli opzionali e operazioni della rete SaaS.
La [guida al modulo AI](docs/modulo-ai/README.md) descrive il collaudo locale e le
[istruzioni visive di Remo](docs/modulo-ai/README.md#istruzioni-visive) per categorie e codici stampa.
La [guida operativa di rete](docs/rete-operativa.md) descrive il dimensionamento
dei pool, la distribuzione dei domini e il backup e ripristino di un nodo.
Per recuperare un dominio usa [Verifica assegnazione](docs/rete-operativa.md#verifica-assegnazione).
Prima dell’esclusione definitiva dell’origine puoi usare [Annulla trasferimento](docs/rete-operativa.md#trasferimento-e-annullamento).
La [pulizia degli archivi precedenti](docs/rete-operativa.md#archivi-temporanei-dei-trasferimenti)
è automatica dopo 30 giorni e si può controllare con `shop-retention --transfers`.

Il [Catalogo centrale](docs/catalogo-condiviso.md) importa i dati nel database
del negozio e condivide le immagini identiche. Funziona anche senza configuratore
prodotti o Koala. [Stripe per negozio](docs/negozi.md#stripe-per-negozio)
e [PayPal per negozio](docs/paypal.md) usano credenziali dedicate e possono restare inattivi nel centrale.

## RetePromo Shop Go · Installazione locale

Su Ubuntu OrbStack il negozio centrale e il pannello di amministrazione condividono
il database PostgreSQL del centrale. Apri la [vetrina](http://localhost:8000/)
o il [pannello](http://localhost:8000/admin). La [guida operativa](docs/negozio-orbstack.md)
spiega come verificare la release attiva, i moduli e le code.

Lo [staging delle release stabili sulla 9000](docs/staging.md) usa la VM
isolata `rp-staging`, un supervisore dedicato e dati sintetici. Il push Git
lascia invariati sia lo staging sia la preview sulla 8000.

## Demo locale con Docker Compose

Avvia la demo dai sorgenti con Docker e Compose.

```sh
docker compose up --build -d --wait --wait-timeout 180
docker compose exec app demo-shop admin:setup-code
```

Apri `http://127.0.0.1:3300/setup`, inserisci il codice monouso e crea il
proprietario. Seleziona **Carica il catalogo dimostrativo** per provare
prodotti, varianti e immagini in italiano e inglese. Per completare un
ordine, abilita almeno un paese in **Impostazioni → Impostazioni negozio →
Checkout**. Configura per quel paese almeno un metodo in **Vendite → Spedizioni**
e uno in **Vendite → Pagamenti**. Per provare un ordine ospite, attiva
**Consenti ordini senza account** nella scheda **Checkout**. Se la porta 3300
è occupata, imposta `RETEPROMO_DEMO_PORT` prima di avviare Compose.

Compose applica le migrazioni prima di avviare il negozio, con rendering
server, coda e scheduler. La porta della vetrina è esposta solo su loopback.
PostgreSQL e gli altri servizi rimangono nella rete della demo.
`docker compose down` ferma i container e conserva database e immagini nei volumi dedicati.
`docker compose down --volumes` elimina i dati della demo.

### Archivio precompilato

Per preparare un archivio della piattaforma nativa del motore Docker occorre
Python 3.11 o successivo.

```sh
python3 scripts/demo-bundle.py --output /tmp/retepromo-demo.tar.gz
```

Verifica l’archivio con `sha256sum -c retepromo-demo.tar.gz.sha256`
oppure `shasum -a 256 -c retepromo-demo.tar.gz.sha256`. Estrai l’archivio,
entra nella sua directory e verifica `SHA256SUMS` allo stesso modo. Carica quindi
le immagini e avvia la demo.

```sh
docker load --input image.tar
docker compose up -d --wait --wait-timeout 180
docker compose exec app demo-shop admin:setup-code
```

L’archivio include le immagini del negozio, di PostgreSQL e di Nginx, il
manifesto di build e la configurazione Compose. Dopo il caricamento l’avvio
funziona offline, con volumi distinti dalla demo dai sorgenti. Usa Docker
Linux della piattaforma indicata nel manifesto (`linux/arm64` o `linux/amd64`).

## Shop e amministrazione

Per sviluppare dai sorgenti, usa Go 1.27 secondo [go.mod](go.mod), una versione
Node prevista da [package.json](package.json) e PostgreSQL. Installa le
dipendenze frontend con `npm ci`. `npm run dev` avvia un solo server Go per
lo shop e il pannello, oltre a Vite, al worker delle code e allo scheduler.
La porta predefinita deve essere libera. Se usi già la release OrbStack
sulla 8000, evita di avviare un secondo server sulla stessa porta. Visita
`http://localhost:8000/` per lo shop e `http://localhost:8000/admin` per il
pannello.

Per una nuova installazione, copia `.env.example` in `.env`, configura
PostgreSQL ed esegui
`go run . key:generate` e `go run . migrate`. Crea un amministratore, se
necessario, con `go run . admin:create`.

La migrazione `000108_catalog_listing_indexes` abilita `pg_trgm` per la ricerca
parziale su prodotti e SKU. PostgreSQL deve avere l'estensione disponibile.
Se il ruolo delle migrazioni non può crearla, l'amministratore del database
può installarla in anticipo con `CREATE EXTENSION IF NOT EXISTS pg_trgm`.
La migrazione `000109_admin_product_indexes` aggiunge gli indici per ordinare
i prodotti per nome e cercare nel pannello anche tra traduzioni e SKU inattivi.
Entrambe costruiscono gli indici durante la migrazione. Su cataloghi grandi pianifica
l'aggiornamento fuori dalle importazioni perché può bloccare le scritture.

Lo shop e il pannello usano lo stesso indirizzo configurato in `APP_URL`. Gli
account risiedono in `customers` e `users`. Con `SESSION_DRIVER=database` e
`CACHE_STORE=database`, lo shop usa i propri archivi per sessioni e reset. Il
browser usa cookie di sessione distinti e quello amministrativo vale per
`/admin`. La coda email è condivisa e richiede un worker per le consegne.

I client amministrativi che inviano eventi a `/admin/orders/{order}/events`
o modificano lo stato con `PUT /admin/orders/{order}/status/current` devono
inviare `status_revision` e `commercial_revision` dalla scheda visualizzata.
Per le operazioni di evasione servono anche `tracking_revision` e `request_key`.
In caso di revisione superata, ricarica e ricontrolla quantità e stato prima
di confermare di nuovo. Aggiorna insieme il backend e gli asset del pannello.

## Home page di ogni negozio

Dopo le migrazioni `000178_home_pages` e `000179_home_revisions`, apri **Vetrina → Home page**
in `/admin/content/home`. Ogni negozio mantiene la home standard fino alla
prima pubblicazione o all'inizio di una campagna. Il menu e il tema si
gestiscono separatamente. Servono `pages.read` per vedere l'editor,
`pages.write` per salvare e `media.read` per usare immagini della libreria.

1. Parti dalla home attuale, da una pagina vuota o da una copia in **Modelli**.
   Aggiungi sezioni e trascinale oppure usa le frecce. Puoi inserire fino a
   32 sezioni e 96 prodotti nelle sezioni non nascoste, con un massimo di
   24 prodotti per sezione. Il prezzo massimo confronta il prezzo base di
   catalogo prima di promozioni e sconti. Per le varianti usa il minimo tra
   quelle disponibili, o il minimo tra quelle attive se sono tutte esaurite.
   **Richiedi un preventivo** precompila un pulsante modificabile. Inserisci
   il percorso della tua pagina o un indirizzo web come destinazione.
2. Controlla l'anteprima per dispositivo e lingua. Mostra i prezzi ospite e
   ignora le date delle singole sezioni. La vetrina applica le date e i prezzi
   del cliente. Ogni testo mancante usa nell'ordine la lingua principale,
   quella d'origine della sezione e l'italiano.
   La pubblicazione controlla i contenuti nelle lingue attive. Puoi lasciare
   incompleti i testi delle sezioni nascoste. In bozza una destinazione
   incompleta rimane modificabile e il link resta inattivo. Per pubblicare
   occorre completarla. I link pericolosi sono respinti anche in bozza.
   Se nessuna sezione ha contenuti per il dispositivo, resta un collegamento
   al catalogo.
3. Usa **Salva bozza** per riprendere il lavoro in seguito, **Pubblica** per
   cambiare la home permanente o **Programma** per una campagna temporanea.
   Le date usano il fuso orario del dispositivo. Le campagne hanno la precedenza,
   non possono sovrapporsi e alla scadenza torna l'ultima home permanente.
   Almeno una sezione di contenuto deve poter comparire durante il periodo
   di pubblicazione. L’editor aggiorna l’indicazione **In vetrina** all’inizio
   e alla fine delle campagne già caricate.
4. Le bozze sono personali. In caso di conflitto scegli **Salva come bozza
   personale** prima di confrontare le versioni. Il browser tenta il recupero
   delle modifiche dopo una ricarica nella stessa scheda. Salva prima di chiuderla.
5. In **Versioni** apri una copia e pubblicala per ripristinarla. Per correggere
   una campagna attiva o futura scegli **Modifica campagna**. Controlla le
   date precompilate e conferma per sostituirla in un'unica operazione. Eliminare
   una campagna ne annulla anche la programmazione. **Modelli → Ripristina la
   home standard** riattiva le preferenze originali e conserva le campagne.
   Le versioni salvate mantengono in uso le immagini della libreria. Se elimini
   la versione aperta, la copia nell’editor resta disponibile come modifica
   da salvare. Lo storico mostra 20 versioni per pagina. **Elimina versioni
   precedenti** chiede conferma e conserva le 20 più recenti, la home
   permanente, le campagne in corso e future, i modelli e l'ultima bozza.
   Le immagini liberate rimangono in libreria.
6. In **Lingue e traduzioni → Sezioni della home** seleziona la home permanente
   o una campagna, verifica la lingua e pubblica le traduzioni in una nuova
   versione. Servono i permessi di lettura e scrittura su impostazioni e pagine.

Le selezioni di prodotti, categorie e marchi seguono gli ID del negozio
anche dopo la modifica dello slug. La migrazione recupera gli slug storici
ancora disponibili e segnala nell'editor le voci irrisolte. I modelli
condivisi usano gli slug per abbinare il catalogo di destinazione.

Dal centrale il proprietario può condividere fino a 20 modelli. Includono
testi e struttura, senza immagini locali, banner specifici, prodotti manuali,
sezioni nascoste o date. Ogni negozio sceglie quali copiare. Le modifiche
successive al modello centrale lasciano intatte le copie locali.

Per provare il flusso completo esegui `bash tests/home-editor.sh` dopo
`npm run build` con Docker e Playwright disponibili. La prova avvia PostgreSQL
temporaneo e un negozio isolato su una porta locale casuale.

## Libreria media

La libreria amministrativa è disponibile in `/admin/media`. Gli originali e
le miniature risiedono in `storage/app/private/catalog-media`. Puoi usare una
directory o un volume persistente tramite `CATALOG_MEDIA_ROOT`. Il backup
del catalogo comprende sia il database sia questa directory.

Puoi caricare JPEG, PNG e WebP fino a 8 MB e 16 megapixel per file e documenti
fino a 10 MB in PDF, Word, Excel, ZIP, CSV, TSV o testo. I documenti si
scaricano dal pannello con il permesso di lettura della libreria. I selettori
per prodotti, varianti e contenuti mostrano solo le immagini.

Per acquisire file già sul server, inseriscili nella cartella `library` dentro
`CATALOG_MEDIA_ROOT`. Il comando conserva gli originali, ricrea le
sottocartelle nella libreria e registra una copia. Puoi ripeterlo dopo aver
aggiunto nuovi file. Se dallo stesso percorso arriva un contenuto diverso,
viene registrato con un nome distinto quando necessario.

```sh
laravel media:acquire --dry-run
laravel media:acquire
laravel media:acquire --directory Catalogo/Schede --dry-run
```

I comandi `media:acquire`, `media:prune` e `media:build-responsive` usano
un blocco per comando, anche nelle simulazioni e per i singoli file. Con la
cache condivisa, un secondo avvio dello stesso comando viene saltato. Per
distinguerlo da un completamento negli script usa `--isolated=12` (uscita 12).
Il blocco scade dopo un’ora se il processo non lo rilascia.

Lo scheduler ripulisce ogni ora i residui tecnici dello storage che hanno
almeno 24 ore. Gli originali registrati, i file nel cestino e i sorgenti
nella cartella `library` restano disponibili. Usa `laravel media:prune --dry-run`
per vedere quanti residui verrebbero eliminati e quanto spazio occupano.

## Backup e ripristino

Per la rete SaaS usare la [guida Storage Box e recupero PostgreSQL](docs/storage-box.md).
Comprende strategia distribuita, simulazione SFTP su OrbStack, verifica in streaming,
ripristino selettivo e procedure pgBackRest. Le istruzioni locali seguenti sono
per la modalità senza deposito e per gli archivi preesistenti.

Prima di creare un nuovo backup applica la migrazione
`2026_12_12_000107_color_function_dependency`. PostgreSQL registra così la
dipendenza di `public.catalog_color_families` da `public.catalog_hex_family`
anche per il ripristino delle colonne generate con `search_path` vuoto.
Gli archivi già creati conservano la definizione precedente.

`shop-recovery` salva il database del negozio, la sua directory media locale e la
configurazione privata. Per ripristinare la rete SaaS occorre coordinare anche
registro, ruoli, chiavi, database e media dei singoli negozi. Includi separatamente
`SHOPS_ROOT/shared-catalog` se usi il [Catalogo centrale](docs/catalogo-condiviso.md).
Compila lo strumento su macOS o Linux e usa `pg_dump` e
`pg_restore` compatibili con il server. Prepara una directory privata fuori dal
repository e dall’archivio immagini.

```sh
SHOP_RECOVERY_BIN=/percorso/privato/shop-recovery
go build -o "$SHOP_RECOVERY_BIN" ./cmd/shop-recovery
"$SHOP_RECOVERY_BIN" backup --env /percorso/negozio/.env --output /percorso/backup/nuovo
"$SHOP_RECOVERY_BIN" verify /percorso/backup/nuovo
"$SHOP_RECOVERY_BIN" restore --env /percorso/recupero/.env --backup /percorso/backup/nuovo
```

Prima di creare o ripristinare il backup, ferma server, scheduler, worker e
altri client del database per tutta la durata dell’operazione. I comandi leggono
la configurazione dal file `--env` con permessi `0600`. Includi nel file anche
i valori forniti dal servizio. I percorsi immagini relativi partono dalla
directory del file. `DB_WRITE_URL` ha precedenza su `DATABASE_URL`.

Per il recupero prepara un database dedicato e vuoto da `template0` e un nuovo
percorso immagini con directory superiore già esistente. Conserva nel file di
recupero le chiavi e la cifratura della configurazione salvata. Se la fase SQL
fallisce, mantieni fermi i servizi e verifica database e immagini prima di un
nuovo tentativo. Dopo il ripristino esegui `laravel doctor` con la configurazione
di recupero e prova vetrina e ordini con una build compatibile. Riattiva worker,
SMTP e pagamenti dopo aver riconciliato gli eventi esterni alla copia.

Il manifest SHA-256 verifica integrità, struttura e permessi. Usa archivi di
provenienza fidata. Le copie contengono dati cliente e segreti e richiedono
cifratura e accessi ristretti. Conserva separatamente build e asset,
credenziali e ruoli PostgreSQL, TLS ed eventuale stato su servizi esterni.

## Pacchetti applicativi firmati

Prepara gli asset e compila insieme il negozio e il comando di ripristino per
la piattaforma di destinazione. Usa una chiave Ed25519 privata PKCS#8 (PEM) con
permessi `0600`. Conserva la chiave pubblica attendibile separatamente dal
pacchetto. La versione identifica il pacchetto e si sceglie in fase di build.

```sh
npm run build:ssr
RETEPROMO_RELEASE_WORK=/percorso/privato/release
RETEPROMO_RELEASE_VERSION=0.4.0-dev.1
go build -trimpath -ldflags "-X app/internal/buildidentity.version=$RETEPROMO_RELEASE_VERSION" \
  -o "$RETEPROMO_RELEASE_WORK/" . ./cmd/shop-recovery ./cmd/shop-release
"$RETEPROMO_RELEASE_WORK/shop-release" pack --version "$RETEPROMO_RELEASE_VERSION" \
  --app "$RETEPROMO_RELEASE_WORK/app" --recovery "$RETEPROMO_RELEASE_WORK/shop-recovery" \
  --key /percorso/chiavi/privata.pem --output "$RETEPROMO_RELEASE_WORK/candidato.tar.gz"
"$RETEPROMO_RELEASE_WORK/shop-release" verify --archive "$RETEPROMO_RELEASE_WORK/candidato.tar.gz" \
  --key /percorso/chiavi/pubblica.pem
"$RETEPROMO_RELEASE_WORK/shop-release" stage --archive "$RETEPROMO_RELEASE_WORK/candidato.tar.gz" \
  --key /percorso/chiavi/pubblica.pem --releases /percorso/release
```

La preparazione pubblica il candidato in una nuova directory locale e verifica
la firma, la piattaforma e i checksum. `verify --directory` ripete il controllo
sui file estratti. `bin/retepromo build-info` mostra i metadati Go, la versione
visibile nel footer e l’impronta del binario, confrontabile con `binary_sha256`
nella verifica firmata. Le build locali senza versione esplicita mostrano
`dev+` seguito dai primi 12 caratteri dell’impronta.

La directory estratta contiene solo binari, licenza e asset. Fornisci la
configurazione privata e lo storage persistente tramite l’ambiente dei servizi.
Assegna la scrittura delle directory release all’utente che prepara gli aggiornamenti
e dai al processo del negozio accesso in lettura ed esecuzione.
Per SSR imposta `INERTIA_SSR=true` e avvia `node bootstrap/ssr/app.js` dalla
directory della release. Il bundle prodotto da `npm run build:ssr` usa il
[clustering di Inertia](https://laravel.com/inertia/docs/server-side-rendering)
sulla porta interna 13714 in loopback. Avvia un solo processo principale
per release attiva. Il [coordinatore SSR](docs/ottimizzazione-ssr.md) crea un worker per ogni unità di parallelismo
rilevata da Node. Prima di dimensionare la memoria del servizio controlla
`node -p "require('node:os').availableParallelism()"` nello stesso ambiente
e misura il consumo dei worker sotto carico.

`stage` prepara il candidato per la verifica e lascia al gestore del servizio il cambio
della release attiva.

### Catalogo degli aggiornamenti

Firma una distribuzione con i pacchetti già verificati e la chiave Ed25519
usata per i pacchetti. Assegna una sequenza crescente per ciascun canale.
I pacchetti del canale `stable` devono provenire da una revisione pulita e
identificata. Il canale `preview` accetta anche le build di sviluppo.

```sh
"$RETEPROMO_RELEASE_WORK/shop-release" feed --channel preview --sequence 1 \
  --bundle "$RETEPROMO_RELEASE_WORK/candidato.tar.gz" --key /percorso/chiavi/privata.pem \
  --output "$RETEPROMO_RELEASE_WORK/distribution.json"
"$RETEPROMO_RELEASE_WORK/shop-release" verify-feed --channel preview \
  --feed "$RETEPROMO_RELEASE_WORK/distribution.json" --key /percorso/chiavi/pubblica.pem
```

Per mostrare il catalogo nel pannello, rendi disponibile `distribution.json`
via HTTPS e imposta `RELEASE_FEED_URL`, `RELEASE_PUBLIC_KEY` e `RELEASE_CHANNEL`
nell’ambiente del servizio. Il proprietario del negozio può avviare il controllo
da **Aggiornamenti**. L’app conserva l’ultimo esito valido per chiave e canale.
Un cambio di mirror mantiene la stessa sequenza. Un catalogo con una sequenza
inferiore o con contenuti differenti alla stessa sequenza viene rifiutato.

Per preparare il pacchetto della piattaforma indicato dal catalogo, aggiungi
`--feed /percorso/distribution.json --channel preview` al comando `stage`. La
verifica confronta firma, dimensione e impronte del pacchetto, del manifest e
del binario. Il server può continuare a usare la release attiva mentre il
candidato viene preparato.

### Attivazione coordinata

Predisponi su un filesystem locale un percorso di controllo con `releases/` e
`backups/` privata (`0700`). Esegui i comandi con l’utente di deploy, senza
privilegi root. Configura web, coda e scheduler con `RELEASE_CONTROL_ROOT`
uguale al percorso di controllo, directory di lavoro `current` e configurazione
privata esterna. Il file `.env` passato al comando deve includere le stesse
impostazioni dei servizi e il percorso assoluto `CATALOG_MEDIA_ROOT`.

Usa `adopt` per registrare la prima release già migrata e verificata. Prepara
il candidato in `releases/` con `stage --feed`. Prima di fermare i servizi esegui, con lo stesso utente
e PATH dell’attivazione, il controllo seguente. Se fallisce lascia il sito online.

```sh
"$RETEPROMO_RELEASE_WORK/shop-release" check-backup --env /percorso/config/negozio.env
```

Il supervisore lo esegue prima di chiudere il proxy. Verifica i privilegi
di lettura, prova a esportare lo schema e controlla la disponibilità di
`pg_restore`. Con `RELEASE_CONTROL_ROOT` il comando verifica anche la
scrittura e la sincronizzazione del registro in `backups/` (0700) e la
configurazione del deposito, anche per i backup remoti. La disponibilità
del server SFTP va verificata separatamente. Restano necessari il backup
completo a servizi fermi e la sua verifica, perché il controllo online non
prova la copia dei dati e dei media.

Dopo il controllo ferma i servizi, le loro
ripartenze e gli altri client che scrivono in PostgreSQL o nello storage durante
l’operazione. Per selezionare la release, usa l’impronta `sha256` restituita da
`verify-feed`. L’attivazione controlla che versione e sequenza siano successive
nello stesso canale.

```sh
"$RETEPROMO_RELEASE_WORK/shop-release" activate --root /percorso/controllo \
  --candidate /percorso/controllo/releases/release-candidata \
  --env /percorso/config/negozio.env --key /percorso/chiavi/pubblica.pem \
  --feed /percorso/distribution.json --expect IMPONTA_FEED --channel preview
"$RETEPROMO_RELEASE_WORK/shop-release" deployment-status --root /percorso/controllo
```

La procedura verifica la compatibilità dello schema con la release attiva e che
le migrazioni applicate siano un prefisso di quelle del candidato. Crea e
verifica il backup, poi applica le migrazioni mancanti. Dopo
`doctor` e le sonde interne cambia atomicamente `current`. Riavvia i servizi dal
collegamento aggiornato e verifica le risposte HTTP del negozio.

Il blocco di avvio sopravvive alla chiusura del comando. `deployment-status`
mostra la fase e il nome del backup. Il log privato è nella stessa directory,
con suffisso `.log`. `cancel-activation` ripristina l’accesso alla release
precedente finché la migrazione deve ancora iniziare. Se il registro mostra
la nuova release attiva e il blocco è ancora presente, `confirm-activation`
ripete i controlli usando gli stessi argomenti di `activate`. Per un errore nella
fase `migrating` o `switching`, conserva la directory di controllo bloccata. Ripristina il
backup in un nuovo database e in un nuovo archivio immagini, poi verifica la
release precedente con `adopt` in una nuova directory di controllo prima di
riconfigurare i servizi.

### Installazione dal pannello

Su Linux, esegui il supervisore con lo stesso utente delle unità systemd del
negozio. Configura le unità web, coda e scheduler con `WorkingDirectory` su
`current`, `RELEASE_CONTROL_ROOT` e lo stesso file privato di configurazione.
Per il web usa `Type=exec` e `ExecStart` diretto a `current/bin/retepromo serve`.
Configura `RELEASE_UPDATE_SOCKET` con il percorso `control.sock` sotto la
directory di controllo e mantieni il supervisore in un’unità separata.

```sh
"$RETEPROMO_RELEASE_WORK/shop-release" supervise --root /percorso/controllo \
  --env /percorso/config/negozio.env --key /percorso/chiavi/pubblica.pem \
  --feed-url https://aggiornamenti.example/distribution.json --channel stable \
  --web retepromo-web.service --writer retepromo-queue.service \
  --writer retepromo-schedule.service --ssr retepromo-ssr.service \
  --probe http://127.0.0.1:8000
```

Il feed HTTPS serve il pacchetto nella stessa directory di `distribution.json`.
Indica con `--writer` tutte le unità che scrivono dati e con `--ssr` la sola
unità SSR, se presente. Elenca separatamente eventuali cron o client esterni
che scrivono sul database o nello storage e mantienili fermi durante il cambio.

In **Aggiornamenti** il proprietario seleziona la release candidata e invia la
richiesta. Il supervisore ricontrolla il feed e il pacchetto prima di fermare i
servizi. Dopo l’attivazione avvia il web, verifica impronta del processo e sonde
locali e riavvia i servizi che scrivono. In caso di interruzione durante arresto,
attivazione o ripartenza lo stato passa a recupero. Dopo il recupero del registro
di attivazione, `supervise --reconcile` consente di ripetere la verifica e la
ripartenza della release registrata.

### Distribuzione firmata del supervisore

`shop-supervisor` è il launcher da installare tramite un canale amministrativo
attendibile. Usa una chiave Ed25519 dedicata al binario `shop-release`, distinta
dalla chiave delle release del negozio. Sul server servono solo le due chiavi
pubbliche. La versione del supervisore è indipendente dalla versione del negozio.

```sh
go build -trimpath -o "$RETEPROMO_RELEASE_WORK/shop-supervisor" ./cmd/shop-supervisor
RETEPROMO_TARGET_ARCH=arm64
GOOS=linux GOARCH="$RETEPROMO_TARGET_ARCH" CGO_ENABLED=0 go build -trimpath \
  -o "$RETEPROMO_RELEASE_WORK/shop-release" ./cmd/shop-release
GOOS=linux GOARCH="$RETEPROMO_TARGET_ARCH" CGO_ENABLED=0 go build -trimpath \
  -o "$RETEPROMO_RELEASE_WORK/shop-supervisor-linux" ./cmd/shop-supervisor
"$RETEPROMO_RELEASE_WORK/shop-supervisor" pack --version 1.0.0 \
  --engine "$RETEPROMO_RELEASE_WORK/shop-release" \
  --key /percorso/chiavi/supervisore-privata.pem --output /percorso/supervisore.rpsup
"$RETEPROMO_RELEASE_WORK/shop-supervisor" verify --artifact /percorso/supervisore.rpsup \
  --key /percorso/chiavi/supervisore-pubblica.pem
```

Imposta `RETEPROMO_TARGET_ARCH` secondo l’architettura del server (`arm64` o
`amd64`). Sul server installa `shop-supervisor-linux` come `shop-supervisor`.
Prepara una directory separata da quella del negozio e una configurazione JSON
privata del launcher (`0600`). Usa, per esempio, questi campi.

```json
{
  "control_root": "/percorso/controllo-negozio",
  "environment": "/percorso/config/negozio.env",
  "application_key": "/percorso/chiavi/negozio-pubblica.pem",
  "feed_url": "https://aggiornamenti.example/distribution.json",
  "channel": "stable",
  "web": "retepromo-web.service",
  "writers": ["retepromo-queue.service", "retepromo-schedule.service"],
  "ssr": "retepromo-ssr.service",
  "probe": "http://127.0.0.1:8000"
}
```

Per installare il binario verificato, sostituisci `IMPRONTA_MANIFEST` con il
valore `manifest_sha256` mostrato da `verify`. La procedura controlla firma,
piattaforma e avvio del binario e mantiene la versione precedente. Se stai
aggiornando il supervisore, ferma prima la sua unità systemd. Il negozio può
continuare a rispondere durante il cambio del supervisore.

```sh
shop-supervisor install --root /percorso/controllo-supervisore \
  --config /percorso/config/launcher.json --key /percorso/chiavi/supervisore-pubblica.pem \
  --artifact /percorso/supervisore.rpsup --expect IMPRONTA_MANIFEST

shop-supervisor run --root /percorso/controllo-supervisore \
  --config /percorso/config/launcher.json --key /percorso/chiavi/supervisore-pubblica.pem
```

Usa `run` come `ExecStart` dell’unità utente del supervisore. La firma e il
binario installato sono verificati a ogni avvio. `status` mostra la versione
corrente e quella precedente. A supervisore fermo, `rollback` accetta
l’impronta della versione precedente e mantiene il limite della versione più
recente già approvata. Il cambio del supervisore richiede che il negozio abbia
completato eventuali aggiornamenti o procedure di recupero in corso.

### Prima installazione di negozio e supervisore

Predisponi un utente Linux dedicato con il proprio gestore systemd attivo e un
database PostgreSQL UTF-8 vuoto, creato da `template0`. L’utente PostgreSQL
deve poter creare oggetti in `public`. Mantieni l’accesso al database riservato
al negozio durante l’installazione. Conserva `shop-release` e `shop-supervisor`
compilati per il server in percorsi stabili, insieme alle due chiavi pubbliche
ricevute dal canale amministrativo. Per mantenere attivi i servizi anche senza
una sessione aperta, l’amministratore può abilitare la persistenza del gestore
dell’utente con `loginctl enable-linger NOME_UTENTE`.

Prepara il file di configurazione del negozio con permessi `0600` e
assegnazioni `NOME=valore` esplicite, leggibili anche da systemd. Imposta
`APP_KEY`, `APP_URL`, `DATABASE_URL` (oppure `DB_WRITE_URL`) e
`CATALOG_MEDIA_ROOT` con un percorso assoluto, separato, nuovo o vuoto.
Imposta `RELEASE_CONTROL_ROOT` alla directory passata con `--root`,
`RELEASE_UPDATE_SOCKET` al file `control.sock` al suo interno e
`RELEASE_PUBLIC_KEY` al percorso assoluto della chiave del negozio.
Imposta anche `RELEASE_FEED_URL` e `RELEASE_CHANNEL` per gli aggiornamenti
successivi. Il web si avvia in loopback, normalmente su `127.0.0.1:8000`.
Se abiliti `INERTIA_SSR`, installa Node per l’utente del servizio.

Installa anche `shop-module` accanto a `shop-release`, compilato per lo stesso
server. Con `--apply` l’installatore crea le directory private `modules` e
`module-publishers` accanto alla directory di controllo. Aggiunge al file
di ambiente le impostazioni mancanti e registra nel supervisore le unità
systemd di Stripe, PayPal, Importazione Koala, Configuratore prodotti e Catalogo
centrale. Ogni unità parte solo quando il relativo pacchetto è abilitato.

Il proprietario può autorizzare la prima chiave pubblica in **Moduli → Firmatari**
dopo averne verificato l’impronta. Da **Moduli → Pacchetti** può quindi
caricare i pacchetti firmati. Per predisporre i firmatari prima dell’avvio,
imposta `SHOP_MODULE_PUBLISHERS_DIR` su una directory protetta con le chiavi
pubbliche PEM autorizzate. Per riservare la gestione delle chiavi al server,
imposta `SHOP_MODULE_MANAGE_PUBLISHERS=false`. Per usare un percorso diverso
per il registro, imposta `SHOP_MODULE_ROOT` su un percorso nuovo. Il registro
e i firmatari devono essere separati tra loro, dai dati multimediali e dalle
directory di controllo.

Esegui il comando come utente del negozio. Senza `--apply` verifica gli
artefatti, l’impianto e il database e mostra le unità che verranno create.
Per passare all’installazione ripeti lo stesso comando aggiungendo `--apply`.

```sh
shop-release first-install --root /percorso/controllo-negozio \
  --supervisor-root /percorso/controllo-supervisore --env /percorso/negozio.env \
  --archive /percorso/negozio.tar.gz --feed /percorso/distribution.json \
  --expect IMPRONTA_FEED --key /percorso/chiavi/negozio-pubblica.pem \
  --engine /percorso/supervisore.rpsup --engine-expect IMPRONTA_MANIFEST_SUPERVISORE \
  --engine-key /percorso/chiavi/supervisore-pubblica.pem --launcher /percorso/shop-supervisor
```

Le due impronte provengono rispettivamente da `shop-release verify-feed` e
`shop-supervisor verify`. La procedura registra la release, esegue le
migrazioni, installa il supervisore e verifica i servizi e il socket. Installa
le unità web, coda, scheduler, supervisore e controllo di installazione, oltre
a SSR se configurato. Completa la configurazione del negozio prima di aprire
il reverse proxy al pubblico.

Se l’installazione si interrompe, i servizi si fermano e l’avvio resta sospeso.
Conserva `first-install.json`, `first-install.log` e i dati per il recupero.
Per diagnosi consulta anche il journal systemd dell’utente. Il comando di prima
installazione accetta solo un nuovo impianto e un database vuoto.

### Configurazione iniziale dal browser

Dalla directory `current`, usando lo stesso ambiente del servizio, esegui
`bin/retepromo admin:setup-code`. Apri `/setup` e inserisci il codice insieme
ai dati del primo proprietario, al nome del negozio e alle lingue della
vetrina. Il codice vale un’ora e rigenerarlo sostituisce quello precedente.
Al termine accedi a `/admin/login` con il nuovo account.

Il login del pannello e quello della vetrina mantengono contatori separati.
Oltre al limite di dieci richieste al minuto per IP, ogni coppia email e IP
ha cinque tentativi al minuto. L’accesso riuscito azzera il contatore della
coppia. Cambiare lingua non azzera i tentativi.

L’opzione **Carica il catalogo dimostrativo** aggiunge otto prodotti con
categorie, marchi e immagini in libreria. La T-shirt dimostrativa consente di
provare galleria, combinazioni di colore e taglia e immagini delle varianti.
L’opzione è disponibile con un catalogo vuoto. Il comando
`bin/retepromo admin:create` resta disponibile per creare il proprietario da
terminale e chiude la configurazione dal browser.

### Informative essenziali del negozio

Apri **Pagine del negozio** dal pannello o dalla scheda **Informative essenziali**
della dashboard. La lista indica quali pagine coprono condizioni di vendita,
privacy, cookie, spedizioni e resi e quali lingue richiedono ancora un testo.
Una stessa pagina può coprire più argomenti.

Nel centrale la dashboard e la diagnostica indicano quanti modelli sono disponibili.
Il proprietario può aprire **Modelli delle informative** e pubblicare una nuova
versione in italiano e inglese. I negozi ricevono il modello anche
senza il modulo del catalogo centrale. Ogni negozio mantiene le proprie pagine.
Se il centrale è irraggiungibile restano disponibili i modelli di base.

1. Compila i dati aziendali e verifica i metodi di pagamento. Le bozze usano
   le variabili disponibili, come `{{ragione_sociale}}` e `{{partita_iva}}`.
   Riaprendo una bozza in testo semplice si possono completare le variabili
   rimaste in sospeso. I valori già inseriti restano invariati.
2. Associa una pagina esistente oppure crea una bozza dal modello. Controlla
   il testo, sostituisci le istruzioni tra `[[...]]` e completa le traduzioni
   seguendo i collegamenti alle lingue mancanti. Il modello cookie v2 descrive
   sessione, carrello ospite, preferenze del catalogo, popup e memoria temporanea
   dell’assistente. Verifica le funzioni attive e gli eventuali servizi aggiuntivi.
   La pagina non configura banner o preferenze di consenso.
3. Pubblica la pagina per renderla visibile nel footer. Per sostituirla usa
   **Confronta**, crea una bozza separata, pubblicala e associala. La versione
   attuale resta attiva fino alla nuova associazione. Le modifiche e le sostituzioni
   devono conservare titolo e testo nelle lingue attive già complete.

Se cambiano i dati usati dal modello, la dashboard e la lista mostrano **Da rivedere**.
Apri la pagina, verifica i campi segnalati in tutte le lingue, seleziona la conferma
e salva. Un salvataggio senza conferma lascia l’avviso visibile. Questo controllo
non modifica i testi e non sospende gli ordini. Per le pagine scritte a mano o
basate su vecchi modelli personalizzati si controllano tutte le variabili disponibili.
Per le pagine esistenti il confronto parte dai dati presenti all’aggiornamento.

Le condizioni di vendita ammettono formattazione e tabelle. Le immagini, anche
esterne, sono escluse in tutte le lingue perché il testo accettato deve restare
leggibile indipendentemente dalla libreria. Se una pagina già collegata contiene
immagini, rimuovile dalle condizioni e dalle traduzioni prima di ricevere nuovi ordini.

Nei nuovi negozi il setup crea cinque bozze. Il checkout accetta ordini
in ciascuna lingua quando tutti gli argomenti sono pubblicati in quella lingua.
L’aggiornamento dei negozi esistenti conserva pagine e operatività del checkout.
Quando sono associate condizioni pubblicate, sia gli ospiti sia i clienti
registrati devono accettarle. Il dettaglio dell’ordine conserva testo, lingua,
revisione e data di accettazione anche dopo le modifiche alla pagina.

### Recupero amministrativo da terminale

Se il recupero via email è indisponibile, il gestore del server può generare
un codice dall’ambiente del servizio.

```sh
bin/retepromo admin:reset-token --email amministratore@example.test --output /percorso/privato/codice-admin.txt
```

Il comando crea un nuovo file con permessi `0600`. L’amministratore inserisce
il codice su `/admin/reset` e sceglie la nuova password. Il codice dura
30 minuti, si usa una sola volta e sostituisce ogni codice precedente.
Il cambio password revoca le sessioni dell’account e i link di recupero via
email già emessi.

### Recupero assistito dei clienti

Dopo aver verificato l’identità del cliente, apri **Recupero assistito** nella
sua scheda oppure genera il codice dall’ambiente del servizio.

```sh
bin/retepromo customer:reset-token --email cliente@example.test --output /percorso/privato/codice-cliente.txt
```

Il comando crea un nuovo file con permessi `0600`. Il cliente inserisce il
codice in `/account/reset` nella lingua della vetrina e sceglie la nuova
password. Ogni codice vale 30 minuti e si usa una sola volta.

### Nginx durante gli aggiornamenti

Per abilitare il coordinamento, imposta `RELEASE_PROXY_CONFIG` nel file del
negozio. `APP_URL` deve essere l’origine HTTPS del sito, con il nome DNS usato
nel certificato. Prepara una directory persistente del gate, separata dai dati
privati del negozio, con proprietario uguale all’utente di deploy e permessi
`0755`. Il worker Nginx deve poter attraversare il percorso. Genera un token
con `openssl rand -hex 32` e salvalo in un file separato con permessi `0600`,
leggibile dall’utente di deploy. La configurazione JSON è anch’essa privata.

```json
{
  "gate_directory": "/var/lib/retepromo-edge/negozio",
  "tls_address": "127.0.0.1:443",
  "upstream": "http://127.0.0.1:8000",
  "token_file": "/percorso/chiavi/sonda-proxy"
}
```

`tls_address` è il punto di ascolto locale dello stesso virtual host HTTPS.
`upstream` deve coincidere con l’indirizzo locale usato dal supervisore.
Con `RELEASE_PROXY_CONFIG` le superfici negozio e backoffice accettano le
intestazioni inoltrate dal proxy sulle sole connessioni di loopback.
Con una CA privata aggiungi `ca_file` con il percorso assoluto del certificato
PEM. La sonda verifica il nome DNS e il certificato tramite TLS.

Genera i frammenti da un percorso di amministrazione attendibile. Il comando
crea una directory nuova e salva `http.conf` con permessi `0600`, perché
contiene il token. Usa Nginx con i moduli TLS e RealIP.

```sh
shop-release proxy-config --root /percorso/controllo-negozio \
  --env /percorso/negozio.env --output /etc/nginx/retepromo/negozio
```

```nginx
# Nel blocco http
include /etc/nginx/retepromo/negozio/http.conf;

# Nel server HTTPS del negozio
include /etc/nginx/retepromo/negozio/server.conf;
```

Il frammento definisce `location /` e instrada le richieste al negozio.
In [modalità SaaS](docs/negozi.md) imposta `SHOPS_ENABLED=true` anche nel file
letto da `proxy-config`. Rigenera i frammenti al cambio di modalità. Includi
`http.conf` una sola volta e `server.conf` nei virtual host autorizzati.
Il proxy conserva il dominio pubblico e la porta per ciascun negozio.
Carica il frammento nel virtual host HTTPS corrispondente e verifica con
`nginx -t` prima del reload amministrativo. Per la prima configurazione
mantieni l’accesso al virtual host riservato all’operatore e al loopback.

Con il gate configurato, `first-install` verifica la chiusura prima di
migrare e apre il traffico dopo la verifica dei servizi. Su un impianto già
attivo carica prima una release che supporti le sonde del proxy. Con il
supervisore fermo puoi verificare e aprire il gate con
`shop-release proxy-open --root DIR --env FILE`. Poi avvia il supervisore. La
procedura manuale di attivazione richiede `proxy-close` prima di fermare i
servizi e `proxy-open` dopo la ripartenza e la verifica.

Durante un aggiornamento Nginx serve una pagina 503 con `Retry-After` anche
mentre il processo web è fermo. Il supervisore verifica la chiusura prima di
fermare i servizi. Le sonde private passano solo dal peer TCP di loopback e
verificano su HTTPS l’impronta dell’eseguibile attivo. Il traffico riapre dopo
le sonde e la ripartenza delle unità. La manutenzione manuale salvata nel
negozio continua ad applicarsi dopo il cambio di release.

La pagina 503 controlla `/maintenance/status` ogni 15 secondi e ricarica
l’indirizzo originale quando la vetrina torna disponibile. La sonda pubblica
passa al negozio alla riapertura del gate e riceve ancora 503 finché è attiva
la manutenzione manuale. Per aggiornare un impianto esistente, rigenera i
frammenti in una nuova directory, aggiorna entrambi gli `include` e verifica
la configurazione con `nginx -t` prima di ricaricarla. Il frammento server e
la pagina HTML generata condividono la stessa policy di sicurezza.

### Moduli nativi installabili

Per un negozio gestito dal centrale segui la [procedura di assegnazione](docs/negozi.md#gestione-di-un-negozio-esistente).
Le istruzioni Stripe qui sotto riguardano il negozio singolo o il centrale.

La build base restituisce `compiled_modules: []` in `build-info`. Compila
Stripe separatamente per il sistema operativo e l’architettura del negozio,
poi prepara e verifica il pacchetto. La pagina **Moduli** dell’amministrazione
mostra versione e stato dei moduli installati.

```sh
go build -trimpath -o /percorso/shop-module ./cmd/shop-module
go build -trimpath -ldflags '-X main.version=1.0.0' -o /percorso/stripe ./modules/stripe
shop-module pack --id stripe --version 1.0.0 --executable /percorso/stripe --output stripe.rpmodule
shop-module verify --artifact stripe.rpmodule
```

Il pacchetto contiene manifest e binario. Confronta `manifest_sha256` con
l’impronta approvata dall’amministratore prima dell’installazione. Il controllo
del pacchetto legge i byte. L’installazione verifica anche il descrittore del
binario prima di registrarlo.

Arresta negozio, scheduler, worker e servizio del modulo. Come utente del
negozio, installa il pacchetto in una directory privata e abilitalo con un file
`stripe.env` con permessi `0600`. Usa le chiavi `STRIPE_ACCOUNT_ID`,
`STRIPE_SECRET_KEY` e `STRIPE_WEBHOOK_SECRET` dello stesso conto e ambiente
dei pagamenti già registrati.
Per un collaudo isolato, il modulo accetta anche la chiave temporanea di una
sandbox Stripe creata dalla CLI. La chiave temporanea è abilitata solo in modalità
test. Il segreto webhook deve corrispondere al listener che inoltra gli eventi.

```sh
shop-module install --root /percorso/moduli --artifact stripe.rpmodule --expect IMPRONTA_MANIFEST
shop-module enable --root /percorso/moduli --id stripe --env /percorso/stripe.env
shop-module status --root /percorso/moduli
```

Imposta `SHOP_MODULE_ROOT=/percorso/moduli` nell’ambiente del negozio. Avvia
`shop-module run --root /percorso/moduli --id stripe` come servizio persistente
dello stesso utente e poi avvia il negozio. Il modulo comunica tramite un
socket Unix privato. Ordini, tentativi e rimborsi sono registrati nel negozio.
Il metodo Carta si abilita da **Pagamenti**. L’endpoint Stripe per
i webhook resta `/api/payments/stripe/webhook`.
Il modulo usa la valuta del negozio, scelta in **Fiscalità**, e applica soglie
distinte alle 13 valute supportate. Un modulo installato con la configurazione
precedente continua a offrire EUR.
Per usare Stripe Elements nel negozio, aggiungi `STRIPE_PUBLISHABLE_KEY` dello
stesso conto e ambiente a `stripe.env` a modulo disabilitato, poi riabilitalo.
I nuovi tentativi usano il modulo carta integrato. Senza chiave pubblicabile,
i nuovi tentativi usano la pagina ospitata di Stripe. Ogni tentativo conserva
la modalità scelta alla conferma dell’ordine. Il modulo integrato richiede
JavaScript nel browser.

Nel negozio singolo e nel centrale i moduli di pagamento aggiuntivi usano un identificatore `payment-…` e
dichiarano la capacità `payment-gateway` nel descrittore. Il pacchetto segue
lo stesso flusso di verifica e installazione. Il file privato usa chiavi
`PAYMENT_*`. Il modulo espone il contratto di pagamento sul proprio socket
e può dichiarare `webhook_header` in `--describe-config`. La firma predefinita
usa `X-Payment-Signature` su `/api/payments/{provider}/webhook`.
I negozi gestiti escludono i gateway del centrale. Da **Gestisci moduli**
puoi assegnare [Stripe](docs/negozi.md#stripe-per-negozio) e
[PayPal](docs/paypal.md) con credenziali proprie, anche contemporaneamente.
PayPal usa il modulo `payment-paypal` e verifica le cinque intestazioni
del webhook tramite le API del provider.

Lo scheduler registra un metodo inizialmente disattivato per ogni modulo
verificato. Per registrarlo subito usa `laravel payments:register-methods`.
In **Pagamenti** imposta nome, commissioni, paesi e attivazione.
Il pannello controlla i pagamenti e i rimborsi aperti anche quando si riprova
una disattivazione o rimozione. Il supervisore ripete il controllo prima e dopo
l’arresto dei servizi.

Per cambiare conto o configurazione da terminale, disattiva il metodo al
checkout, completa le operazioni aperte e ferma negozio, scheduler, worker e
servizio del modulo. Esporta nella shell `DB_WRITE_URL` oppure `DATABASE_URL`
del database primario del negozio. Esegui `shop-module disable --root /percorso/moduli --id stripe`
prima di modificare il file privato e ripetere `enable`. Se il controllo del
database fallisce o ci sono pagamenti o rimborsi aperti, il registro resta
invariato. Con il modulo attivo, `enable` accetta solo la stessa associazione.

In un impianto aggiornato dal supervisore, aggiungi il percorso
`--release-root /percorso/controllo-negozio` all’`ExecStart` dell’unità del
modulo. Indica l’unità in `modules` nel JSON del launcher oppure con
`--module retepromo-module-stripe.service` in `shop-release supervise`.
Il supervisore include l’unità nell’arresto coordinato e la avvia prima del
web. La sonda di prontezza controlla la risposta del modulo attivo.

Per aggiornare Stripe a servizi fermi, installa una versione successiva con
la sua impronta. Resta attiva la configurazione già verificata. Per ruotare le
credenziali, aggiorna il file privato ed esegui di nuovo `enable` prima
di riavviare. Per passare da EUR al pacchetto multivaluta, aggiorna prima il
negozio e gli strumenti di gestione. Dopo aver completato i pagamenti e i
rimborsi in corso, esegui `disable`, installa il nuovo pacchetto e ripeti
`enable` con lo stesso file privato. Questa procedura registra le nuove soglie.
`disable` sospende il modulo e conserva la configurazione.
Il profilo `-tags stripe_embedded` conserva la modalità Stripe precedente per
gli impianti che devono ancora passare al modulo indipendente. In quel profilo,
Stripe integrato usa le tre variabili dall’ambiente del negozio quando
`SHOP_MODULE_ROOT` è vuota.

#### Configuratore installabile

Lo shop base vende prodotti e singole varianti anche senza configuratore.
Preventivo neutro, selezione multipla, stampa e gestione delle personalizzazioni
richiedono il pacchetto firmato `product-configurator`. Con SSR e un pacchetto
che offre il rendering HTML, il cliente può usare il configuratore anche
senza JavaScript. La [guida al configuratore](docs/configuratore.md) descrive
compatibilità, impostazioni, uso, distribuzione e ripristino. Le [guide delle
fasi di estrazione](docs/configuratore.md#documentazione-storica) conservano
i risultati dei collaudi e le procedure delle versioni precedenti.

#### Fornitori e Camac sul centrale

Il modulo `suppliers` è riservato al centrale. Installa base e connettore
dalla stessa revisione. Esegui le migrazioni della base fino alla 000164
prima di avviare i nuovi worker. Durante l’aggiornamento sospendi il vecchio
worker e lo scheduler. Le migrazioni separano le proposte dai dati confermati
e registrano le sospensioni dei profili. Se un file annullato aveva già
sovrascritto un valore, occorre riacquisire quel dato.

```sh
go build -trimpath -ldflags '-X main.version=1.2.1' -o /percorso/suppliers ./modules/suppliers
shop-module pack --id suppliers --version 1.2.1 --executable /percorso/suppliers --output suppliers.rpmodule
shop-module verify --artifact suppliers.rpmodule
shop-module install --root /percorso/moduli --artifact suppliers.rpmodule --expect IMPRONTA_MANIFEST
```

Per una prima installazione con modulo gestito, il servizio del modulo avvia
`retepromo-suppliers-queue.service`. Su un centrale già installato verifica
la presenza delle due unità con lo stesso utente e lo stesso ambiente del
centrale. Se mancano, configura come segue.

1. Registra `suppliers` in `managed_modules` del launcher. Nell’unità del
   modulo usa `shop-module check-enabled --root /percorso/moduli --id suppliers`
   come `ExecCondition` e `shop-module run --root /percorso/moduli --id suppliers --release-root /percorso/centrale`
   come `ExecStart`. Imposta `Wants=retepromo-suppliers-queue.service`.
2. Crea `retepromo-suppliers-queue.service` a partire dall’unità della coda del centrale.
   Mantieni utente, directory di lavoro, binario e file di ambiente. Usa gli
   argomenti `queue:work --queue=suppliers --concurrency=2`. In `[Unit]`
   assegna ad `After`, `BindsTo` e `PartOf` il nome dell’unità del modulo.
   Il worker segue il modulo e va escluso dai writer permanenti.
3. Ricarica systemd e la configurazione del launcher, attiva Fornitori da
   **Moduli** e verifica che modulo, worker e scheduler siano attivi. Per
   unità utente usa `systemctl --user status retepromo-suppliers-queue.service`.
   Lo scheduler recupera ogni minuto i lotti in corso. Controlla che il
   primo lotto esca dalla coda nel registro di **Fornitori**.

In **Fornitori → Configurazione** seleziona Camac, Innovative Wear o un nuovo
fornitore con codice univoco. Cataloghi, lotti e profili di Camac e
Innova sono separati. Scegli il fornitore in alto prima di avviare operazioni. Per gli altri fornitori le preferenze
di fonte principale e integrativa descrivono i dati da acquisire quando
sarà installato il relativo importatore. La sola configurazione non crea lotti.

I campi di accesso sono cifrati con la chiave applicativa. Conserva la chiave
anche per il ripristino. I campi vuoti mantengono le credenziali correnti.
Per cambiarle inserisci i nuovi valori o seleziona Elimina. Per cambiare
destinazione sostituisci o elimina tutte le credenziali del canale. Usa
solo URL HTTPS senza credenziali o query. Note, URL e percorsi sono visibili
agli amministratori abilitati. Carica le chiavi SFTP come file testuali
OpenSSH o PEM fino a 32 KiB. La verifica usa la configurazione salvata
e registra solo esito e data. Il salvataggio invalida le verifiche precedenti.
Apri portale apre il sito in una nuova scheda. Le sessioni di verifica del
modulo sono separate dal browser e scadono alla fine della richiesta.

Il modulo verifica le API Camac e i login web Camac e Innovative Wear
su indirizzi prestabiliti. Il token giacenze Camac vuoto usa il token catalogo.
Per verificare le altre API e i trasferimenti aggiungi un file privato
`suppliers.sock.endpoints.json` accanto al socket del modulo con permessi
0600. Esempio con valori fittizi da sostituire.

```json
{
  "esempio": {
    "api": "https://api.example.org/account",
    "stock": "https://api.example.org/account",
    "prices": "https://api.example.org/account",
    "transfer": "sftp://files.example.org:22",
    "host_key": "SHA256:IMPRONTA_CONFERMATA_DAL_FORNITORE"
  }
}
```

Per ogni canale consenti solo l’indirizzo esatto verificato col fornitore.
Per le API scegli una risorsa protetta in lettura che risponde 2xx solo
dopo autenticazione, senza HTML o reindirizzamenti. Il token Bearer ha
priorità sulle credenziali Basic. Per SFTP serve l’impronta SHA256 del
server e la chiave privata ha precedenza sulla password. Per FTPS esplicito
usa `ftps://files.example.org:21`. FTP in chiaro è solo anagrafico
tranne per il connettore Innova descritto di seguito.
Gli altri portali richiedono un adattatore per la procedura di login.

##### Innova (Innovative Wear)

1. In **Innova → Configurazione** registra separatamente le credenziali
   del portale HTTPS e quelle FTP. Il connettore supporta esclusivamente
   il server FTP passivo `ftp.innovaspa.it:21` per i tre file del fornitore.
   **FTP trasmette password e dati in chiaro**. Attivalo soltanto con
   autorizzazione esplicita. La cifratura nel database protegge i dati a riposo.
2. In **Marchi** carica il listino CSV commerciale a sette colonne e indica
   il marchio esatto, ad esempio Gildan. Senza filtro acquisisci tutti i marchi.
   Il lotto registra i marchi del listino e i modelli selezionati nel catalogo
   fornitore. Utilizza solo il prezzo unitario (scaglione 1 o campo vuoto).
   Controlla la data del listino prima di sostituirlo. Il sistema confronta
   gli ordini di acquisizione, non la data commerciale del file.
3. Il modulo scarica `CaratteristicheArticoliVarianti.csv` per le descrizioni
   e `CodiciMarcheColori.csv` per i colori. Se manca una corrispondenza colore
   conserva il codice. Modelli e varianti usano il prefisso `INV-`.
4. Associa il marchio centrale. In **Giacenze** lascia il file vuoto per
   scaricare `InnovaCSV.csv` o fornisci il CSV dello stesso formato.
   Le colonne 1, 2, 28 e 29 identificano articolo, colore, quantità e taglia.
   Le quantità negative valgono zero. Le righe numericamente non valide
   e le quantità discordanti per lo stesso SKU vengono segnalate.
   Lo stesso parser normalizza le taglie del listino e delle giacenze.
5. In **Importazioni** scegli il marchio e prepara l’anteprima. Verifica gli
   SKU assenti e i prezzi prima di confermare. I nuovi prodotti nascono in
   bozza. Per i prezzi successivi usa **Prezzi** con il listino commerciale.
6. **Immagini** recupera le foto mancanti tramite il portale, utilizzando
   il codice articolo e gli identificativi dei colori. Il modulo riutilizza
   la sessione per un massimo di dieci minuti con le stesse credenziali.
   Le immagini restano opzionali nella prima importazione.
7. La pianificazione delle giacenze richiede un profilo Innova dedicato.
   Verifica il primo lotto e il collegamento delle varianti prima di attivarla.

##### Camac

Salva i token Camac, verifica la connessione,
aggiorna e associa i marchi. I nuovi prodotti iniziano in bozza. Per i
prezzi prevale il lotto più recente per SKU tra catalogo acquisito e CSV
completato, in ordine di avvio. Il registro conserva le modifiche già
applicate anche se il lotto termina parzialmente. Solo file completati
diventano il riferimento per le successive importazioni.

Il caricamento salva blocchi da 1 MiB nella transazione di avvio. Il worker
legge i blocchi su richiesta e mantiene in memoria l’indice degli SKU.
I limiti sono 192 MiB per i CSV e 64 MiB per gli archivi ZIP delle giacenze.

Se un modello cambia marchio, aggiorna prima il vecchio catalogo. Da
**Catalogo → Fuori catalogo** apri la scheda, seleziona il marchio di
destinazione associato e attivo e usa **Trasferisci modello**. Servono i
permessi di modifica dei marchi. Cambia anche il marchio del prodotto
centrale collegato. Acquisisci di nuovo il catalogo di destinazione per
rendere disponibile la scheda. Se il vecchio catalogo è vuoto, l’acquisizione
viene rifiutata per evitare disattivazioni massive accidentali.

Il file giacenze ha precedenza per SKU esatto. Per Fruit of the Loom, taglie
3XL, 4XL e 5XL, il sistema cerca anche il codice senza il + finale del colore
se non ci sono conflitti. Riacquisisci il catalogo dei marchi già presenti
per includere nel controllo anche i codici esclusi dal fornitore.

Uno zero esplicito vale anche per le varianti ritirate. Per quelle escluse
da Camac sono consentite solo diminuzioni. Le righe non valide conservano
il valore locale e interrompono il conteggio delle assenze. Oltre il 20%
di quantità non valide il file viene respinto. Nel registro, **Solo anomalie**
elenca anche gli SKU assenti o esclusi.

Con un profilo automatico, alla terza assenza consecutiva il sistema propone
zero se i due lotti precedenti dello stesso profilo sono completati con le
stesse opzioni e nessun dato più recente ha confermato lo SKU. Con file
manuale conserva le quantità mancanti. Serve conferma oltre il 20% di
azzeramenti sulle giacenze positive, di prodotti senza corrispondenze o di
varianti assenti, non valide o escluse. Un lotto senza alcuna corrispondenza
non viene applicato. Gli altri avvisi di copertura lasciano procedere i dati validi.

Una nuova anteprima valida o il completamento sostituisce le anteprime
precedenti del medesimo profilo per giacenze o prezzi. In **Pianificazioni**
correggi e salva i profili sospesi prima di riattivarli. I prezzi dei prodotti
applicati sono confermati anche se un altro prodotto del CSV va in conflitto.
Prevale il dato confermato di acquisizione più recente.

Dopo tre nuovi tentativi a 1, 2 e 4 minuti, un errore temporaneo di
acquisizione permette di riprendere lo stesso lotto entro 24 ore, se non
è già partita un’altra operazione dello stesso tipo. Le pagine scaricate
restano disponibili per la ripresa. Per **Disabilita outlet** verifica
l’elenco prima della conferma. Oltre il 20% dei prodotti Camac pubblicati
del marchio serve una conferma aggiuntiva. Per un marchio completamente
ritirato usa il collegamento al catalogo centrale e verifica i prodotti
manualmente. Il ripristino di un prezzo non annulla le vendite successive.

Lo scheduler elimina i file e le proposte dei lotti conclusi, tranne i
file ancora utili alla ripresa. Dopo 90 giorni rimuove progressivamente
i dettagli di modifica e la possibilità di ripristino. Restano i riepiloghi.

#### Importazione Koala

Compila e installa il connettore Koala dalla stessa versione dei sorgenti del
negozio, con un pacchetto proprio.

```sh
go build -trimpath -ldflags '-X main.version=1.0.0' -o /percorso/koala-import ./modules/koala-import
shop-module pack --id koala-import --version 1.0.0 --executable /percorso/koala-import --output koala-import.rpmodule
shop-module verify --artifact koala-import.rpmodule
shop-module install --root /percorso/moduli --artifact koala-import.rpmodule --expect IMPRONTA_MANIFEST
shop-module enable --root /percorso/moduli --id koala-import
shop-module run --root /percorso/moduli --id koala-import
```

Usa lo stesso utente e lo stesso `SHOP_MODULE_ROOT` del negozio. Installa
`curl` sul server per le immagini FTPS. Le credenziali già salvate in
**Impostazioni → Sorgente Koala** continuano a valere. Il connettore le riceve
sul socket privato durante le letture. I lotti, le ricevute e le immagini
importate rimangono nel database e nella libreria del negozio.

La prima installazione crea `retepromo-koala-queue.service` per eseguire
`retepromo queue:work --queue=koala --concurrency=3`. Il modulo avvia il
worker dedicato e lo arresta alla disattivazione. Evita di abilitarlo anche
all’avvio del sistema o di inserirlo fra i `writers` permanenti. L’importazione
accoda prima le schede e lavora su loghi e immagini in parallelo. I job sono
deduplicati per lotto e slot di elaborazione. Lo scheduler cerca ogni minuto
i lotti interrotti e riprende il lavoro in sospeso. Dal pannello consulta lo
storico e gli esiti prima di accodare un’altra importazione.

Per un impianto manuale registra Koala in `managed_modules` e passa alla sua
`ExecStart` lo stesso `--release-root` usato per il negozio. Dopo una modifica
al registro dei moduli riavvia le unità interessate e il negozio.

#### Operazioni dei moduli dal pannello

I moduli installati possono essere abilitati, disabilitati, riavviati e rimossi
da **Moduli** con la password del proprietario. La rimozione è disponibile
dopo la disabilitazione e conserva i dati del negozio e il binario già
verificato per il recupero. Per riabilitare Stripe dal pannello serve la
configurazione privata già associata con `shop-module enable --env`.

Rendi esplicita la corrispondenza tra identificatori e unità systemd, ad esempio
con `"managed_modules": {"koala-import": "retepromo-module-koala.service"}` nel
JSON del launcher oppure `--managed-module koala-import=retepromo-module-koala.service`
in `shop-release supervise`. Usa questa corrispondenza al posto della voce
`modules` o `--module` per la stessa unità. Prima di avviare il supervisore crea il registro con
`shop-module init --root /percorso/moduli` e registra le unità systemd del modulo.
Il launcher e il supervisore devono supportare questa configurazione.

Aggiungi alla sezione `[Service]` dell’unità la condizione per l’avvio al boot
o su richiesta. Gli argomenti di `ExecStart` rimangono quelli della procedura
del modulo.

```systemd
ExecCondition=/percorso/shop-module check-enabled --root /percorso/moduli --id koala-import
```

Le operazioni richieste dal pannello chiudono il traffico pubblico tramite
il gate configurato, arrestano le unità e verificano il negozio prima della
riapertura. Se il riavvio fallisce, il supervisore prova a ripristinare il
registro precedente. In caso di interruzione durante la modifica o di
ripristino fallito, verifica lo stato del negozio e riavvia il supervisore
con `--reconcile` dopo aver risolto l’eventuale blocco di attivazione.

Se l’ultima operazione è fallita e il negozio è tornato allo stato
precedente, **Riprova** consente al proprietario di confermare un nuovo
tentativo dal pannello. Per un’installazione o un aggiornamento viene
usata la copia già approvata, anche dopo aver caricato una nuova anteprima.
Il supervisore ricontrolla la firma e lo stato dell’installazione prima
di fermare i servizi. Le operazioni in stato di ripristino richiedono
prima la riconciliazione sul server.

#### Disponibilità del negozio e dei moduli

Il proprietario può impostare un modulo come **Necessario** o **Accessorio**
da **Moduli**. Il cambio richiede la sua password e si applica senza
riavviare il negozio. I moduli installati sono necessari per impostazione
predefinita. Il criterio si applica ai moduli abilitati.

Se un modulo necessario smette di rispondere, `/health/ready` restituisce
`503`. Se il modulo è accessorio il negozio può continuare a servire i
clienti. Un modulo Stripe accessorio e irraggiungibile viene escluso dai
metodi disponibili per i nuovi ordini. La pagina **Moduli** mostra il
guasto indipendentemente dal criterio.

Gli aggiornamenti dell’applicazione verificano comunque tutti i moduli
abilitati. Le operazioni su un singolo modulo verificano il modulo
interessato, se viene avviato, e i moduli necessari. L’impostazione di
disponibilità segue la stessa installazione anche dopo l’aggiornamento del
pacchetto. Per conservare le impostazioni, includi `readiness.json` nel
backup della directory privata dei moduli.

#### Caricamento di pacchetti firmati dal pannello

Il pannello accetta un singolo file `.rpmodule` fino a 128 MiB. Per `POST /admin/modules/packages` il proxy deve consentire anche 64 KiB per il modulo multipart (`client_max_body_size 131136k`).

Imposta `SHOP_MODULE_PUBLISHERS_DIR` nel file d’ambiente letto dal supervisore
per consentire il caricamento da **Moduli**. Usa una directory assoluta con le
chiavi pubbliche PEM Ed25519 dei firmatari autorizzati. Directory e file delle
chiavi devono essere scrivibili solo dal proprietario. La configurazione
`managed_modules` indica quali moduli possono essere installati o aggiornati
da questo supervisore.

In **Impostazioni negozio → Moduli**, il proprietario può passare a **Solo da
terminale** confermando la propria password. La scelta si applica subito al
caricamento, alla conferma e al nuovo tentativo di installazione o
aggiornamento. Un cambio di modalità richiede una nuova anteprima dei pacchetti.
La migrazione inizializza la modalità **Dal pannello**, che conserva i
requisiti esistenti del supervisore e delle firme.

Con `SHOP_MODULE_MANAGE_PUBLISHERS=true` il proprietario può autorizzare
chiavi pubbliche PEM e revocarle da **Moduli → Firmatari dei moduli**.
La directory delle chiavi iniziali può essere vuota. Il supervisore salva
le decisioni del pannello nel registro privato `module-publishers.json`
della singola installazione e applica le revoche anche alle chiavi ancora
presenti nella directory. Ogni modifica richiede la password del proprietario.
Il cambio del flag disabilita o riabilita le modifiche dal pannello. Il
supervisore continua ad applicare le autorizzazioni e le revoche già
registrate. Per riprodurre le chiavi attive in un nuovo ambiente, conserva
sia la directory delle chiavi iniziali sia quel registro.


Sul sistema di build, firma il pacchetto con la chiave privata del firmatario.
Il file della chiave rimane sul sistema di firma.

```sh
shop-module pack --id koala-import --version 1.0.0 --executable /percorso/koala-import --key /percorso/firmatario-privata.pem --output koala-import.rpmodule
shop-module verify --artifact koala-import.rpmodule --key /percorso/firmatario-pubblica.pem
```

Nel pannello carica il file e controlla modulo, versione, piattaforma e impronta
del firmatario. L’anteprima scade dopo 20 minuti e la conferma richiede la
password del proprietario nella stessa sessione. Una nuova anteprima sostituisce
quella precedente. Il supervisore ricontrolla la firma e il binario prima
di fermare i servizi. Un modulo appena installato parte disabilitato.
L’aggiornamento mantiene configurazione e stato di abilitazione e, se
la ripartenza fallisce, ripristina la versione precedente.

## About Laravel

Laravel for Go is a full-stack web framework built for ambitious applications. We believe building software should be a productive, rewarding experience from day one. Laravel gives you everything you need out of the box by handling the foundational pieces of modern web development, such as:

- [Simple, fast routing engine](https://laravel.com/go/docs/routing).
- Expressive [request validation](https://laravel.com/go/docs/validation).
- Multiple back-ends for [session](https://laravel.com/go/docs/session) and [cache](https://laravel.com/go/docs/cache) storage.
- Expressive, intuitive [database ORM](https://laravel.com/go/docs/models).
- Database agnostic [schema migrations](https://laravel.com/go/docs/migrations).
- [Robust background job processing](https://laravel.com/go/docs/queues).
- [Concurrent task management](https://laravel.com/go/docs/tasks).
- [Durable, fault-tolerant workflows](https://laravel.com/go/docs/workflows).
- [Real-time event broadcasting](https://laravel.com/go/docs/broadcasting).
- Modern full-stack frontend integration with [Inertia](https://laravel.com/go/docs/inertia).

Laravel is accessible, powerful, and provides tools required for large, robust applications.

## Learning Laravel

Laravel for Go has extensive and thorough [documentation](https://laravel.com/go/docs), making it a breeze to get started with the framework. If you're new to Laravel for Go, start with the [installation guide](https://laravel.com/go/docs/installation).

## Code of Conduct

In order to ensure that the Laravel community is welcoming to all, please review and abide by the [Code of Conduct](https://laravel.com/docs/contributions#code-of-conduct).

## Security Vulnerabilities

If you discover a security vulnerability within Laravel, please send an e-mail to Taylor Otwell via [taylor@laravel.com](mailto:taylor@laravel.com). All security vulnerabilities will be promptly addressed.

## License

Laravel for Go is open-sourced software licensed under the [MIT license](https://opensource.org/licenses/MIT).
