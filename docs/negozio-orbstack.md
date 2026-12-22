# Retepromo Go SaaS su Ubuntu OrbStack

## Ingressi RetePromo sul centrale

La preview Go usa due VM OrbStack. La VM `ubuntu` ospita il progetto Rust.
I riferimenti a `ubuntu` e `rp-node2` nelle cronache precedenti sono storici.

| VM | Ingresso locale | Processo Go su loopback | Ruolo |
| --- | --- | --- | --- |
| `vps-node-1-centrale` | HTTP 8000 e TLS 18443 | 18081 | Centrale, negozi locali e gateway |
| `vps-node-2` | HTTP 8002 per le verifiche locali | 18082 | Nodo secondario e agente |

Le due VM usano la stessa release firmata e registri PostgreSQL distinti.
Le URL dei negozi conservano la porta 8000 anche quando cambia il nodo.
Il secondo nodo non eredita automaticamente i moduli del centrale. Verifica
la compatibilità prima di spostare negozi che richiedono moduli opzionali.

Con `SHOPS_ENABLED=true` e `APP_URL=http://localhost:8000`, [localhost](http://localhost:8000/) e [RetePromo](http://retepromo.localhost:8000/) mostrano la landing commerciale.
Il [pannello](http://admin.retepromo.localhost:8000/admin) usa un host dedicato. Il vecchio /admin reindirizza al nuovo indirizzo e può richiedere un nuovo login.
Il catalogo su catalogo.retepromo.localhost:8000 è riservato. Le sonde /health/live e /health/ready restano disponibili.
I negozi mantengono domini e sessioni proprie. Gli host sconosciuti ricevono 421.

Con APP_URL=https://retepromo.com il dominio base deriva dalla configurazione. Riservare anche www, admin, catalogo, demo, api, cdn, media, support, docs e status. Prima dell’attivazione configurare DNS, TLS e proxy per gli host utilizzati e verificare che nessun negozio occupi un nome riservato. In caso di conflitto il server rifiuta l’avvio.

### Landing commerciale

La pagina pubblica descrive catalogo, prezzi, personalizzazione, ordini e moduli. Il [simulatore](http://retepromo.localhost:8000/#configuratore) calcola un esempio locale in euro, IVA esclusa. Con i valori iniziali, per 100 borse e un colore il totale è 265 €, con 250 e due colori è 690 €. Sono valori dimostrativi indipendenti dai listini dei negozi. Le FAQ si aprono anche senza JavaScript.

**Guarda la demo** apre il negozio in una nuova scheda su `demo.<dominio principale>`, in locale [demo.localhost:8000](http://demo.localhost:8000/). Per il dominio pubblico configurare il sottodominio riservato sul proxy verso il negozio dimostrativo.

Le schede e il confronto leggono le revisioni pubblicate, visibili e non archiviate dal centrale, in ordine di posizione. Il selettore annuale mostra il risparmio rispetto a dodici canoni mensili quando entrambi sono fissi. Le condizioni dei singoli negozi restano private. La richiesta di prova indica piano e periodicità e non crea un negozio automaticamente.

Il link email apre il programma di posta con oggetto precompilato. Il sito non registra richieste e non invia messaggi. Prima della pubblicazione confermare il recapito provvisorio `info@retepromo.com` e la sua operatività.

#### Gestione dal centrale

Il proprietario del centrale apre [Sito RetePromo](http://admin.retepromo.localhost:8000/admin/landing) dal menu. La voce non compare nei negozi né per gli altri ruoli. La pagina gestisce la versione italiana.

1. In **Apertura** modifica titolo, CTA e foto. Scegli un JPEG, PNG o WebP fino a 10 MB. Il browser lo ridimensiona e lo converte in JPEG. Aggiorna anche il testo alternativo.
2. In **Menu e sezioni** cambia etichette, ordine e visibilità. Apertura e contatti sono fissi. Nascondere il configuratore rimuove anche il collegamento iniziale.
3. In **Piattaforma**, **Configuratore** e **Piani e moduli** modifica i testi. Gli importi del simulatore sono in euro e non cambiano i prezzi dei negozi. Le tirature di esempio sono 50, 100 e 250.
4. In **FAQ** aggiungi, riordina o rimuovi fino a 30 domande. In **Contatti** imposta email e pulsante. In **SEO e social** gestisci titolo, descrizione e metadati di condivisione.
5. **Anteprima** mostra le modifiche locali su desktop o mobile senza salvarle. **Salva bozza** mantiene il sito invariato. **Pubblica** richiede conferma e sostituisce sia la bozza sia la versione pubblica. **Visita il sito** apre la pagina effettiva in un’altra scheda.
6. **Riprendi versione pubblicata** e **Carica contenuti iniziali** agiscono solo sull’editor. Salva o pubblica per applicare la scelta. Non è previsto uno storico delle revisioni. Se un’altra scheda ha salvato nel frattempo, copia le modifiche locali prima di ricaricare.

Il registro PostgreSQL del centrale conserva bozza, pubblicazione, revisione e date in `public.managed_landing`. Il processo carica la versione pubblicata all’avvio e la sostituisce in memoria alla pubblicazione. Il modello grafico e i valori iniziali in `internal/shops/landing/` sono inclusi nel binario. Per le modifiche editoriali non serve una release. La migrazione è progressiva e i binari precedenti rifiutano un registro più recente. La landing non avvia sessioni, non usa risorse esterne e non interroga il catalogo privato. Verificare che /products risponda 404 sull’host pubblico e che il catalogo richieda ancora l’accesso.

### Verifica della versione

Per identificare ciò che la porta 8000 sta servendo, leggi la release dei
processi e le versioni dei moduli con le [verifiche dal Mac](#verifiche-dal-mac).
Lo stato può cambiare dopo ogni attivazione. Confronta il binario in
esecuzione con il manifesto della release.

## Correzioni SEO e SSR sulla preview 302

Il 22 dicembre 2026 la preview firmata `0.4.0-dev.302` ha sostituito la 301 su entrambi i nodi. Il processo web e il renderer usano la directory `0.4.0-dev.302-linux-arm64-626ef16ce8e2820e`. Su centrale, secondario e quattro negozi risultano 152 migrazioni con il trigger `operation_event` attivo su `store_seo`. La migrazione 147 conserva i modelli esistenti e genera la chiave tipo/lingua/destinazione per il registro.

Il collaudo ha usato due negozi temporanei con 45 prodotti ciascuno, uno per nodo. Prima e dopo l’attivazione sono passati 25 controlli HTTP per nodo attraverso la 8000, incluse pagine 2 e 3, metadati IT/EN, redirect senza cache, filtri, dati strutturati, robots e sitemap. Il controllo SSR cerca `data-server-rendered="true"`, un solo H1 e un solo canonical, indipendentemente dall’ordine degli attributi. Dopo il ripristino di Nginx e la rimozione dei database temporanei i due domini di prova rispondevano 421. Le 13 pagine verificate sui quattro negozi esistenti risultavano renderizzate con indicizzazione disabilitata.

Il test di rete simula un conflitto fra registro e memoria per SSR e vetrina. La richiesta basata su uno stato superato viene respinta, il processo rilegge il registro e accetta una nuova modifica basata sullo stato aggiornato.

## SEO e rendering dei negozi sulla preview 301

Il 22 dicembre 2026 la preview firmata `0.4.0-dev.301` è stata attivata su entrambe le VM dopo la 300. Il digest SHA-256 dei due eseguibili attivi corrispondeva al manifest. Entrambi i nodi rispondevano `ready` con `fenced=false`. Sul centrale, sul secondario e nei quattro database dei negozi risultavano 151 migrazioni, fino a `2026_12_22_000146_store_seo`.

Il profilo `*` di `SHOPS_RUNTIME` in `shops.env` attiva SSR sui due nodi. Il valore `INERTIA_SSR=false` di `store.env` riguarda il centrale. Su ogni VM l’unità utente `rp-shop-ssr.service` usa Node 22.24.0 in `bin/node-22.24.0`, directory `control/current`, due worker e porta 13714 su loopback. Il supervisore del centrale include `--ssr rp-shop-ssr.service`. Durante le attivazioni manuali ferma anche il renderer e avvialo dalla nuova release prima del web. Verifica `curl -fsS http://127.0.0.1:13714/health` dentro ciascuna VM e confronta la directory di lavoro del processo con `realpath control/current`.

Al collaudo tutti i negozi permanenti erano sul centrale, in modalità Eredita con indicizzazione disabilitata. Sulla 8000 home, catalogo e marchi in inglese hanno restituito HTML SSR, un unico H1 e canonical. Le sitemap rispondevano 404 come previsto. Su tre prodotti del negozio demo erano presenti Product, Offer e BreadcrumbList.

Per provare anche il nodo senza negozi assegnati sono state avviate due istanze autonome della stessa release con PostgreSQL isolato e indicizzazione attiva. Due domini temporanei sulla 8000 sono passati dal gateway TLS, controllando `X-RetePromo-Node`. Su ogni nodo sono state verificate 13 risposte, comprese le lingue IT/EN, le pagine di categoria e marchio, un prodotto da 12,00 EUR disponibile, il redirect 301, il filtro escluso, robots e sitemap XML con immagini. Le configurazioni Nginx originali sono state ripristinate e i database temporanei rimossi. I domini di prova sono tornati a HTTP 421.

## Collegamento permanente e gateway TLS

Il 22 dicembre 2026 la preview `0.4.0-dev.298` è stata collegata in modo
permanente. Su entrambe le VM il servizio utente `rp-shop-edge.service`
esegue Nginx con configurazione privata in `~/.local/share/rp-shop/edge`.
Il servizio web legge sul centrale anche `edge/gateway.env` tramite
`rp-shop-web.service.d/gateway.conf`. Mantieni questo file durante gli aggiornamenti.

- Il centrale usa l’alias SSH `vps-node-2`. La chiave dedicata consente solo il
  comando `shop-node` sul socket locale del secondo nodo. Il servizio di sistema
  `rp-shop-sshd.service` sul nodo 2 accetta la chiave dal solo IP del centrale
  sulla porta privata 22297. Non serve una shell remota.
- Il pannello locale resta su `http://admin.retepromo.localhost:8000/admin/shops`.
  La porta 8000 verifica il dominio e inoltra la richiesta via TLS al gateway
  stream su 18443. I listener privati dei nodi su 18444 accettano il protocollo
  PROXY dal centrale e confrontano Host e SNI. L’header di risposta
  `X-RetePromo-Node` identifica il server che ha risposto.
- `edge/nodes.conf` è la mappa controllata dall’applicazione. Lo script
  `edge/reload` genera `allowed.conf`, verifica la sintassi Nginx e chiede
  il reload. Il suffisso SNI interno `.gw.localhost` permette di verificare i
  certificati per i sottodomini di laboratorio. Il gateway lo elimina prima
  della ricerca nella mappa. I domini sconosciuti sulla 8000 ricevono 421.
- Gli indirizzi privati osservati sono `192.168.139.238` sul centrale e
  `192.168.139.231` sul secondario. Se cambiano, riallinea listener, ACL,
  alias SSH, host verificato, mappa, script di reload e indirizzi in
  `gateway.env` prima di riattivare le operazioni.
- La CA è privata della preview. I certificati dei nodi scadono il
  22 dicembre 2027. Rinnovali su entrambe le VM prima della scadenza.
  La fiducia è configurata per i servizi locali, senza installare la CA sul Mac.
  Per domini diversi da quelli di laboratorio occorrono certificati, DNS
  e regole di ingresso appropriati. Non pubblicare chiavi o file di ambiente.

Per verificare TLS e il collegamento dal Mac usa i comandi seguenti.

```sh
orb -m vps-node-1-centrale bash -ec 'cd ~/.local/share/rp-shop/edge && nginx -t -p "$PWD/" -c nginx.conf'
orb -m vps-node-1-centrale curl --cacert /home/giovanni/.local/share/rp-shop/edge/tls/ca.pem --resolve admin.retepromo.localhost:18443:127.0.0.1 https://admin.retepromo.localhost:18443/health/ready
orb -m vps-node-2 systemctl is-active rp-shop-sshd
curl -fsS -D - -o /dev/null http://localhost:8000/health/ready
```

Durante la verifica del gateway il dominio di prova senza negozio è passato
dal centrale al secondario e poi di nuovo al centrale. La risposta 421 era
attesa e l’header ha confermato il nodo selezionato. A fine verifica è stata
rimossa la rotta di prova. Questo controllo riguarda il solo instradamento.

## Collaudo dal pannello della 8000

Con la preview firmata `0.4.0-dev.299` su entrambe le VPS, dal pannello
**Negozi → Infrastruttura** è stato trasferito un negozio temporaneo.
Per riprodurre la perdita della conferma è stato interrotto il solo canale
SSH di gestione della VPS 2 dopo la ricezione della copia. La VM e Nginx
sono rimasti accesi per controllare anche la destinazione.

| Operazione | Vetrina e readiness sulla 8000 | Sonda diretta sulla VPS 2 |
| --- | --- | --- |
| Copia sospesa | 503 sul centrale | 503 |
| Annulla trasferimento con SSH ancora fermo | 200 sul centrale | 503 |
| Pulizia automatica dopo il ripristino di SSH | 200 sul centrale | 421 |
| Nuovo trasferimento completato | 200 sulla VPS 2 | 200 |
| Rientro completato | 200 sul centrale | 421 |

Dopo la pulizia attendere anche il rinnovo dell’inventario dei nodi.
Il dominio può ancora comparire per qualche secondo nella lista della VPS 2.
Verificare il nodo tramite `X-RetePromo-Node` e la sonda HTTPS sulla 18443
con la CA locale. Al termine è stato eliminato il solo negozio temporaneo
e il suo dominio ha restituito 421 sulla 8000.

## Collaudo isolato precedente al collegamento permanente

Con le preview `0.4.0-dev.297` e `0.4.0-dev.298` sono stati avviati i binari firmati sulle due
VM con registri e database PostgreSQL temporanei. Il coordinatore di prova
ha eseguito il flusso di trasferimento dell’applicazione tramite socket locale
e SSH tra le VM. La mappa dei nodi era in memoria. Le verifiche HTTP hanno
interrogato direttamente i servizi con lo stesso dominio di prova. Il test
non ha modificato il gateway della 8000 né verificato Nginx e TLS pubblici.
Sulla 298 la vetrina e la sonda `/health/ready` hanno dato gli stessi esiti
dopo l’annullamento, la pulizia e ciascun passaggio. Per isolare il guasto
è stato chiuso il listener SSH di prova dopo la ricezione della copia e prima
della risposta. Il nodo è rimasto acceso per verificare la copia inattiva.

| Fase | Nodo 1 | Nodo 2 |
| --- | --- | --- |
| Copia ricevuta, canale SSH interrotto prima della conferma | 503 | Copia inattiva |
| Annullamento con SSH ancora interrotto | 200 | 503 |
| Pulizia automatica dopo la riconnessione | 200 | 421 |
| Trasferimento completato verso il secondo nodo | 421 | 200 |
| Trasferimento di rientro e controllo del file multimediale | 200 | 421 |

Il codice 421 indica che quel nodo non gestisce più il dominio. Il codice 503
indica che la copia è presente ma indisponibile. La rimozione della copia
provvisoria è stata confermata dopo circa 90 secondi. Il tempo osservato
dipende dal ciclo di controllo e dalla raggiungibilità del nodo.
Nella guida SaaS del centrale cerca **Riprendi annullamento** per la procedura
operativa e **Verifica assegnazione** per i domini rimasti occupati.

## Preview 221 e partenza da una VPS

La 221 (b9a1090) è stata attivata sui due nodi il 20 dicembre.
Le copie cifrate sono sul Mac, le notifiche locali sono consultabili
in [Mailpit](http://localhost:18025). La 8000 resta l'ingresso ordinario.
La 18080 è un test separato di continuità, facoltativo con due nodi.
Consultare [profili, servizi e prove](orbstack-continuita.md).

## Preview 220 sui due nodi OrbStack

Il 20 dicembre 2026 la 219 ha portato il registro SaaS alla migrazione 21.
La 220 (6f3dde9) aggiorna le etichette delle metriche. Il centrale sulla
8000 mostra negozio1.localhost su ubuntu e collaudo-vps.localhost su
rp-node2. Controllare i processi prima di assumere che la stessa versione
sia ancora attiva. Su ciascuna VM verificare anche

```sh
systemctl --user status rp-monitor.timer
journalctl --user -u rp-monitor.service -n 20
cat ~/.local/share/rp-shop/monitor-state.json
```

Per soglie, attivazione dei canali esterni e backup consultare la
[guida di gestione](gestione-multi-vps.md) e il
[registro dei collaudi](collaudi-multi-vps.md#preview-219-e-220-su-orbstack-20-dicembre-2026).

## Collaudo multi-VPS sulla preview 218

Il 20 dicembre 2026 la 218 (1881acf) ha sostituito la 217 su ubuntu
e rp-node2. Il registro SaaS resta alla migrazione 19. Il
[registro della 218](collaudi-multi-vps.md#preview-218--20-dicembre-2026--orari-italiani)
riporta la prova isolata e il collaudo reale sulla 8000. Il singolare
«1 negozio» e l'aggiornamento delle copie già aperte sono stati verificati
durante il passaggio di collaudo-vps.localhost a rp-node2 (generazione 8).

## Collaudo multi-VPS sulla preview 217

Il 20 dicembre 2026 la 217 è stata attivata su ubuntu e rp-node2.
Entrambi i registri SaaS hanno raggiunto la migrazione 19. Per i risultati,
la posizione dei backup e le prove ancora aperte consulta il
[registro dei collaudi multi-VPS](collaudi-multi-vps.md#preview-217--20-dicembre-2026--orari-italiani).

## Collaudo dei documenti sulla preview 204

Il 19 dicembre 2026 la preview `0.4.0-dev.204` sulla porta 8000, con
configuratore `4.7.0`, aveva 137 migrazioni applicate sul centrale e su
`negozio1.localhost`. Il collaudo con Chromium sul centrale ha verificato
i [documenti del negozio](guida-negozio.md#documenti-pdf-e-allegati).

| Prova | Risultato osservato |
|---|---|
| Scheda standard e configuratore neutro | 100 pezzi, 148,00 € in entrambi i PDF |
| Configurazione con stampa | 61,50 € di merce e 14,00 € di stampa, totale 75,50 € |
| Carrello | 200 pezzi, 296,00 €. Con coupon del 10%, 266,40 €. La scheda con il totale precedente ha ricevuto HTTP 409 |
| Ordine sintetico | I testi dei PDF di cliente, amministratore e storico coincidevano per ciascuna revisione, rispettivamente 24,40 € e 36,60 € |
| Allegati | Verificati file interno, fattura condivisa, revoca al cambio di revisione, rimozione del documento di trasporto e rifiuto di un PDF invalido |

Il secondo cliente non ha potuto scaricare i documenti del primo.
Le revisioni erano predisposte nel database. La prova non ha esercitato
l’editor completo, un acquisto reale o il download da una sessione ospite
autorizzata. I dati sintetici sono stati rimossi al termine del collaudo.

## Storico della preview 121

Il 15 dicembre 2026 la VM `ubuntu` serviva la preview Linux ARM64
**`0.4.0-dev.121`** sulla porta 8000. La sequenza 121 derivava dal commit
`4e2ecd4` e aveva sostituito la 120 con backup standard del centrale e
verifica del database e dei media. Il pannello riportava 118/118 migrazioni
per entrambi i negozi, senza errori. Le versioni dei moduli installati
separatamente erano rimaste invariate.

La configurazione osservata durante quel collaudo è riportata qui sotto.
La preview 116 ha portato il registro alla versione 4. Il centrale gestisce
il routing. Dalla 118 ogni negozio ha un processo isolato per vetrina,
pannello, worker e scheduler. Erano registrati `negozio1.localhost` e
`test-ssr.localhost`. Con i profili del collaudo ciascuna sandbox disponeva di
256 MiB, una quota di due CPU, zero swap e un massimo di 256 task.
Il centrale usava Inertia SSR con `INERTIA_SSR=true` in `store.env`.
Il servizio utente persistente `rp-shop-ssr.service` eseguiva Node dalla release
`control/current` su `127.0.0.1:13714`. Il bundle usava `cluster: true`
(12 worker osservati). Il supervisore gestiva il servizio con
`--ssr rp-shop-ssr.service`. I due negozi usavano lo stesso renderer.
La configurazione del web in `shops.env` conteneva questi valori.

```dotenv
SHOPS_RUNTIME='{"*":{"pool":6,"background_pool":2,"ssr":true,"concurrency":24},"negozio1.localhost":{"pool":8,"background_pool":2,"ssr":true,"concurrency":24}}'
SHOPS_CENTRAL_CONCURRENCY=24
SHOPS_DB_BUDGET=75
SHOPS_ADMIN_POOL=3
SHOPS_DB_IDLE_SECONDS=45
```

I file `saas-resources.conf` sotto `~/.config/systemd/user/rp-shop-*.service.d/`
impostavano per SSR `CPUAffinity=0-11` e
`NODE_OPTIONS=--max-old-space-size=512 --max-semi-space-size=8`. I limiti
riguardano aree dell'heap V8 per worker. La memoria complessiva si misura con
`systemctl --user show rp-shop-ssr -p MemoryCurrent -p MemoryPeak`.

Dalla preview 119 il servizio include nel journal anche il pool admin di ciascun negozio.
Le colonne indicano le connessioni massime configurate.

| Dominio | Web | Admin | Worker | Gestione | Totale |
| --- | ---: | ---: | ---: | ---: | ---: |
| `localhost` | 10 | 3 | — | — | 13 |
| `negozio1.localhost` | 8 | 2 | 2 | 1 | 13 |
| `test-ssr.localhost` | 6 | 2 | 2 | 1 | 11 |

Con i pool e i due secondari del collaudo, la riga `SaaS database pools`
riportava `budget=75 configured=37` e `headroom=38`. Il valore `open` varia
con il traffico.
Il [budget](negozi.md#limiti-del-processo-web-saas) include le prenotazioni
durante la creazione. Con cinque secondari il massimo sale a 70. Il sesto
richiederebbe 81 connessioni e viene rifiutato.
Fuori da questo conteggio considera fino a cinque connessioni per il registro
e i lock, oltre ai servizi esterni queue, schedule e koala-queue con
`DB_MAX_CONNECTIONS` rispettivamente a 2, 2 e 3. Verifica anche gli altri
client e le connessioni riservate del cluster PostgreSQL condiviso.
Dalla preview 115 ogni dominio eredita i campi omessi dal profilo `*`.
Per disattivare SSR su un solo dominio imposta `"ssr":false`.
Per leggere le metriche degli ultimi 5 minuti

```sh
orb -m vps-node-1-centrale journalctl --user -u rp-shop-web -g 'SaaS (traffic|database pools)' --since '5 min ago' --no-pager
```

### Verifica SaaS isolata del 15 dicembre 2026

Il binario di prova usa la porta 18235 su Ubuntu, il renderer della preview 114,
sei domini dimostrativi e PostgreSQL 17 separato. I test coprono home, catalogo,
scheda prodotto e ricerca, senza traffico sul negozio centrale. Ogni scenario
viene ripetuto due volte in ordine inverso. La tabella riporta la seconda sessione,
senza altri test in parallelo. P99 misura la risposta HTTP in millisecondi.
Le richieste al secondo sono aggregate su entrambi i passaggi.

| Domini | Richieste simultanee | Senza SSR req/s | Senza SSR P99 | SSR cluster req/s | SSR cluster P99 |
| ---: | ---: | ---: | ---: | ---: | ---: |
| 1 | 24 | 819 | 46,9 | 581 | 60,6 |
| 2 | 24 | 978 | 39,0 | 692 | 51,9 |
| 3 | 24 | 1095 | 40,5 | 847 | 40,9 |
| 6 | 24 | 1333 | 28,3 | 858 | 43,0 |
| 6 | 48 | 1603 | 42,4 | 1071 | 69,2 |
| 6 | 96 | 1702 | 87,8 | 1230 | 117,1 |
| 1 | 96 | 873 | 129,7 | 604 | 186,1 |

In ciascuna sessione 24.576 richieste misurate, escluse quelle di riscaldamento,
senza errori HTTP, identità errate o fallback inattesi. Picco campionato ogni
250 ms di 50 connessioni ai soli database secondari. Con sei domini e 96
richieste simultanee il riferimento SSR precedente era 1204 req/s e P99 120,3 ms.
La prima sessione durante altre verifiche ha dato 1162 req/s e P99 131,1 ms.
La variazione tra sessioni supera il guadagno osservato rispetto al riferimento.
Questi dati non misurano il rendering sul dispositivo, il checkout o il carico
degli import. Ripetere il dimensionamento sulla VPS con dati rappresentativi.

### Storico della preview 104

La precedente preview firmata Linux ARM64 **`0.4.0-dev.104`**,
sequenza 104, derivava dal commit `034ff8f` di `feature/saas` con le modifiche locali al catalogo centrale.
Ha sostituito la preview 103. L’impronta SHA-256 del processo web coincide
con quella del pacchetto. Il centrale e [Negozio1](http://negozio1.localhost:8000/)
hanno restituito HTTP 200 in vetrina e `ready` sulla sonda di disponibilità.
All’avvio il server ha aggiornato un negozio senza errori con la migrazione `000113_central_colors`.
La preview 97 aveva applicato la migrazione `000112_central_brands`. **Storico aggiornamenti** conserva gli esiti tra i riavvii.

Il pannello **Negozi** permette di riprendere il setup assistito con
**Mostra credenziali**, consegnare il negozio e controllare **Aggiornamento database**.
Usa **Gestisci moduli** anche prima della consegna e **Storico moduli** per
verificare le variazioni. **Elimina negozio** offre backup completo, solo database
o nessun backup. La scelta è indipendente dall’opzione locale di aggiornamento
senza backup. Il servizio web trova i client PostgreSQL 17 in `pg-client/bin`
tramite il file systemd `rp-shop-web.service.d/postgres-tools.conf`.
PostgreSQL gestisce anche le code (`QUEUE_CONNECTION=database`).

### Accesso e percorsi

Accedi come proprietario e apri [Negozi](http://localhost:8000/admin/shops).
Usa `localhost:8000` per il centrale. Il server distingue i negozi tramite
il nome richiesto dal browser. Per una prova locale inserisci un hostname
come `negozio.localhost` senza porta. Il link di setup aggiunge la porta
8000. Il nome deve risolversi sul Mac verso il loopback. Consulta la
[guida alla creazione dei negozi](negozi.md) per i dettagli.

I percorsi seguenti sono relativi a `~/.local/share/rp-shop/` nella VM.

| Percorso | Contenuto |
| --- | --- |
| `control/current` | Collegamento alla release attiva in `control/releases/` |
| `store.env` | Configurazione privata del negozio, inclusa la connessione PostgreSQL |
| `shops.env` | Configurazione privata del centrale, caricata solo da `rp-shop-web.service` tramite `~/.config/systemd/user/rp-shop-web.service.d/shops.conf` |
| `shops/<id>/media/` | Media privati del singolo negozio |
| `shops/shared-catalog/v1/` | Immagini condivise del catalogo, organizzate per impronta |
| `shops/deleted-backups/` | Archivi creati quando si sceglie un backup durante l’eliminazione |
| `bin/shop-release` | Strumento per verificare e attivare i pacchetti firmati |
| `modules/` | Moduli installati nel negozio |

## Catalogo e moduli

Configura la connessione in [Impostazioni Koala](http://localhost:8000/admin/settings/koala).
Per scegliere i prodotti apri [Importazione Koala](http://localhost:8000/admin/catalog/products/import/koala).
Controlla l’avanzamento nello [storico delle importazioni](http://localhost:8000/admin/catalog/products/import/jobs).
Le pagine disponibili dipendono dai permessi dell’account.

La tabella conserva le versioni e gli stati annotati nella fotografia
storica della preview 121. Per il dato corrente apri **Moduli** nel centrale
e **Gestisci moduli** in **Negozi** per verificare le assegnazioni.

| Modulo | Versione al collaudo | Servizio nella VM | Stato al collaudo |
| --- | --- | --- | --- |
| Importazione Koala | 1.2.0 | `rp-shop-koala` | Attivo |
| Configuratore prodotti | 4.0.2 | `rp-shop-configurator` | Attivo |
| Catalogo centrale | 1.1.0 | `rp-shop-central-catalog` | Attivo |
| Stripe | 1.0.0 | `rp-shop-stripe` | Installato, inattivo |

Controlla anche `rp-shop-web`, `rp-shop-supervisor`, `rp-shop-queue`,
`rp-shop-schedule` e, se accodi importazioni Koala, `rp-shop-koala-queue`.
Le guide del [Catalogo centrale](catalogo-condiviso.md), del
[Configuratore](configuratore.md) e di [Stripe per negozio](negozi.md#stripe-per-negozio)
descrivono la configurazione dei singoli moduli.

## Verifiche dal Mac

```sh
orb list
curl -fsS http://localhost:8000/health/ready
orb -m vps-node-2 curl -fsS -H 'Host: localhost:8002' http://127.0.0.1:8002/health/ready
for vm in vps-node-1-centrale vps-node-2; do
  orb -m "$vm" systemctl --user is-active rp-shop-web rp-shop-queue rp-shop-schedule rp-shop-edge
  orb -m "$vm" bash -ec 'cd ~/.local/share/rp-shop && bin/shop-release deployment-status --root "$PWD/control"'
  orb -m "$vm" bash -ec 'pid=$(systemctl --user show -p MainPID --value rp-shop-web.service); readlink /proc/$pid/exe; sha256sum /proc/$pid/exe'
  orb -m "$vm" journalctl --user -u rp-shop-web.service -g "Controllo database negozi" -n 1 --no-pager
done
```

Ripeti le sonde per il centrale e per i domini effettivamente registrati.
Il risultato atteso è `ready`. Verifica che `active.version` indichi
la release attesa e che `fenced` sia `false`. Confronta il percorso del processo
con `active.directory` e la sua impronta con `active.binary_sha256`. Leggi versioni
e stato effettivo dei moduli dal pannello **Moduli**. Se la VM è spenta, esegui
`orb start vps-node-1-centrale` o `orb start vps-node-2` e ripeti i controlli. Per diagnosticare problemi del
server o delle importazioni consulta i log dei servizi interessati.

```sh
orb -m vps-node-1-centrale journalctl --user -u rp-shop-web.service -n 40 --no-pager
orb -m vps-node-1-centrale journalctl --user -u retepromo-module-koala-import.service -u retepromo-koala-queue.service -n 40 --no-pager
```

## Aggiornamenti

Per mantenere l'[isolamento Linux](negozi.md#isolamento-dei-processi-linux)
verifica Bubblewrap, systemd utente e le quote prima di fermare i servizi.
Compila i binari Linux con `CGO_ENABLED=0`.

La VM continua a eseguire la release attiva dopo un cambio di ramo o un push.
Per aggiornarla segui la procedura dei [pacchetti firmati](../README.md#pacchetti-applicativi-firmati)
con canale `preview`, sequenza crescente e chiave pubblica locale `release.pub.pem`.
Per le preview usa `bin/shop-release activate` con `pg-client/bin`
nel `PATH` per salvare e verificare il backup del centrale. Solo per dati
di prova sacrificabili puoi usare `bin/shop-release-dev activate --skip-local-backup`
con gli stessi argomenti di attivazione. L’opzione è limitata al canale `preview`
con `APP_URL=http://localhost:8000`. Restano attivi i controlli di firma, schema
e disponibilità. Il comando standard e il supervisore continuano a richiedere
il backup. Prima di ogni fermo manuale, dalla directory
`~/.local/share/rp-shop` verifica il nodo con i servizi ancora attivi.

```sh
export PATH="$PWD/pg-client/bin:/usr/lib/postgresql/17/bin:$PATH"
bin/shop-release check-backup --env "$PWD/store.env" || exit 1
```

Anche il supervisore deve trovare gli stessi client PostgreSQL nel PATH.
Il registro assegna SELECT al ruolo di lettura sulle tabelle e sequenze
`public.managed_*` del ruolo di provisioning a ogni avvio, dopo le migrazioni.
Per aggiornare da una versione precedente, concedi prima SELECT sugli oggetti
mancanti segnalati dal controllo e ripetilo.

Per i negozi gestiti la nuova versione richiede il backup prima delle migrazioni
anche su localhost. L’eventuale eccezione locale `SHOPS_SKIP_LOCAL_BACKUP=true`
è separata da `--skip-local-backup`. Vedi la [guida SaaS](negozi.md) per
la migrazione del registro, la rotazione della chiave e i processi separati.

Annota quali servizi sono attivi.
Ferma i processi che scrivono sul database, il server, il supervisore e i servizi
dei moduli attivi, che mantengono un blocco condiviso su `activation.lock`. Riavvia i servizi precedentemente attivi e ripeti i controlli.

## Rotazione automatica della preview locale

La configurazione storica del 17 dicembre prevedeva il servizio utente
[`rp-preview-retention.service`](../scripts/rp-preview-retention.service)
all’avvio di `rp-shop-web.service`. Verifica che sia installato prima di usare
i comandi di rotazione. Questa procedura riguarda solo la 8000 e va distinta
dalla [pulizia degli archivi di trasferimento](rete-operativa.md#archivi-temporanei-dei-trasferimenti). Il [comando di rotazione](../scripts/orbstack_retention.py)
controlla la release attiva, il processo web, il centrale e tutti i negozi registrati
che non sono in rimozione. Il [lettore dei domini](../scripts/orbstack_domains.go)
usa la connessione del centrale in `store.env` per leggere solo i domini da
`public.managed_shops`. Le sonde raggiungono sempre la porta 8000 su loopback.
Se il registro non è leggibile, una sonda fallisce o i domini cambiano durante
la verifica dei backup, il servizio interrompe la rotazione prima delle eliminazioni.
Se la release è già stata gestita, termina senza modifiche.
Un errore di verifica interrompe la pulizia e systemd riprova dopo 20 secondi,
con un massimo di 12 avvii in dieci minuti.

Il comando opera solo in `~/.local/share/rp-shop/control` sulla preview ARM64.
Mantiene la release attiva e le due sequenze precedenti e lascia intatte
eventuali versioni successive già preparate. Nel centrale conserva i tre
backup più recenti e l’ultimo di ogni giorno negli ultimi sette giorni
di calendario (oggi incluso, fuso Europe/Rome). Prima della rimozione verifica
la firma della release e il contenuto di ogni backup da conservare.
Il blocco condiviso impedisce un cambio di versione durante la rotazione.
Restano fuori i backup separati dei negozi, i log, i moduli e i dati attivi.

Per installare o aggiornare il servizio dalla radice del progetto sul Mac:

```sh
(
set -eu
work=$(mktemp -d .retention.XXXXXX)
trap 'rm -f "$work/orbstack-domains" && rmdir "$work"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o "$work/orbstack-domains" ./scripts/orbstack_domains.go
orb -m vps-node-1-centrale bash -ec '
  install -m 700 "$1/orbstack-domains" ~/.local/share/rp-shop/bin/
  install -m 700 scripts/orbstack_retention.py ~/.local/share/rp-shop/bin/orbstack-retention
  install -m 644 scripts/rp-preview-retention.service ~/.config/systemd/user/
  systemctl --user daemon-reload
  systemctl --user enable rp-preview-retention.service
' bash "$work"
)
```

Per simulare la rotazione, controllare il servizio e leggere gli esiti:

```sh
orb -m vps-node-1-centrale bash -ec '~/.local/share/rp-shop/bin/orbstack-retention'
orb -m vps-node-1-centrale systemctl --user is-enabled rp-preview-retention.service
orb -m vps-node-1-centrale journalctl --user -u rp-preview-retention.service -n 15 --no-pager
python3 -B scripts/test_orbstack_retention.py
```

La prima pulizia della 161 ha mantenuto anche una copia per le giornate
precedenti alla finestra settimanale con `--initial`. La rotazione ordinaria
applica la finestra settimanale dalla release successiva. Dopo aver verificato
la nuova release sulla 8000, rimuovi dal Mac i soli artefatti temporanei
creati per quella build. Non usare wildcard sulle directory di altri lavori.

## Accesso al catalogo interno

Dopo il login sul pannello, **Visualizza catalogo** apre una nuova scheda. Serve il permesso di lettura prodotti (`products.read`) sul centrale, con sessioni su database. L’[ingresso diretto](http://catalogo.retepromo.localhost:8000/) passa dal pannello se manca una sessione valida. Dopo il primo login usare il collegamento nel pannello.

Il passaggio usa un codice monouso valido 30 secondi, conservato in memoria dal processo web. Il cookie di anteprima rimane limitato all’host, senza trasferire il cookie di login. Ogni richiesta verifica sessione e ruolo. Dopo il logout ricaricare la scheda per verificare il blocco. Per più processi web sul centrale occorrerà condividere i codici o garantire affinità tra i due host. Evitare di registrare la query di /access nei log del proxy.

Sono disponibili navigazione, ricerca, schede, prezzi e configurazione prodotto secondo i moduli attivi. Registrazione, checkout, carrello, pagamenti e sitemap restano esclusi. Servire le risorse private tramite l’applicazione, senza cache o alias statici sul proxy.
Dal pannello centrale anche **Vai al sito** e la scheda **Vetrina** aprono il sito pubblico in una nuova scheda. Il catalogo mostra i prodotti pubblicati.

### Barra operatore del catalogo centrale

La barra compare soltanto nella vetrina privata dopo la verifica della sessione amministrativa. **Pannello** e **Gestisci prodotti** aprono il centrale in una nuova scheda. Sul dettaglio, **Modifica prodotto** porta alla scheda esatta per chi dispone di `products.write`. Con il solo permesso `products.read` compare **Apri scheda**. Il pannello verifica nuovamente i permessi.

**Verifica dati** mostra codice, numero di immagini distinte, varianti e presenza della descrizione nella lingua visualizzata. Conta gli indirizzi delle immagini disponibili nella scheda, senza verificarne il download. I comandi cliente di account e carrello, il pulsante di acquisto standard e i popup sono nascosti nel catalogo interno.

Anche il proprietario vede soltanto i prodotti abilitati che soddisfano i criteri di pubblicazione del negozio. Se tutti i prodotti sono disabilitati la lista è vuota. Per lavorare sulle bozze usare **Gestisci prodotti**. Dopo una modifica nel pannello ricaricare la vetrina.
