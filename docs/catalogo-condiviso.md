# Immagini del catalogo condiviso

Il modulo **Catalogo centrale** permette a un negozio di importare e
sincronizzare prodotti dal centrale, condividendo le immagini autorizzate.
Per assegnarlo e importare prodotti segui la
[procedura operativa](#fase-7--modulo-indipendente-catalogo-centrale).
I risultati degli audit descrivono le prove svolte nelle singole fasi.
Per leggere versione e stato del pacchetto sulla preview, consulta
le [verifiche OrbStack](negozio-orbstack.md#verifiche-dal-mac).

## Fase 1 — inventario e audit del 15 dicembre 2026

Eseguire con Python 3.11 o successivo su un archivio stabile, una volta per radice fisica.

    python3 scripts/catalog_media_audit.py storage/app/private/catalog-media
    python3 -B -m unittest discover -s scripts -p test_catalog_media_audit.py

La preview Ubuntu monta la stessa directory del Mac. Backup esclusi.
Su 17.953 file (818.071.627 byte logici), 4.044 originali verificati anche
con find, 101 ripetizioni SHA-256 e nessuna directory priva di originale.
I file identici valgono 30.035.239 byte duplicati, di cui 28.235.269 in
gruppi interi con gli stessi nomi relativi e contenuti. Le due misure
si sovrappongono. du -sk rileva 832.508 KiB allocati sul Mac.
Il margine principale è evitare copie future tra negozi. L'inventario
include anche media eventualmente privati e non autorizza la pubblicazione.
Il test distingue profili diversi, directory incomplete e collegamenti simbolici.
Nessuna modifica ai media o ai database.

## Fase 2 — archivio e audit

SharedArchive pubblica per SHA-256 sotto v1, con rename atomico e profili
generati dal decoder applicativo. I media registrati devono restare immutabili.
Sul medesimo filesystem un hard link evita di duplicare i byte verificati.
Altrimenti si scrive una sola copia condivisa per contenuto e profilo.
Tenere entrambe le radici fuori dalla document root. Non esporre v1 come
directory statica. L'handler Go richiede un controllo sul digest per negozio.
Test ripetuto cinque volte e vet su support/media, inclusi otto publisher
concorrenti, deduplicazione, cancellazione sorgente, profili e accesso negato.

## Fase 3 — importazione sperimentale e audit

Ripetere con `bash scripts/test-shared-catalog.sh` dalla radice su Mac con
OrbStack, Ubuntu, Docker e almeno mille gruppi immagine locali. Il test copia
il campione in una directory temporanea Linux e usa un PostgreSQL 17 effimero.
Il catalogo sorgente contiene articoli sintetici con file reali. I database
rp_shared_lab_shop1_test_1, shop2 e shop3 hanno ricevuto ciascuno 1.000 bozze,
1.000 collegamenti, zero registrazioni media locali. Tempi della sola importazione
in transazione di test 1,23 / 1,31 / 1,29 s, intera prova 52,02 s.
Verificati retry, galleria, opzioni con ID diversi, varianti e rifiuto delle bozze
sorgente. Passati vet e due regressioni su import e libreria. Le classi IVA,
le categorie e i marchi restano scelte locali. Le URL HTTPS esterne rimangono
esterne. Le immagini relative del centrale prive di media registrato vengono
rifiutate per evitare collegamenti errati. Nessun negozio attivo aggiornato.

## Fase 4 — misura e audit del disco

Il test Linux conta i blocchi allocati con du -s -B1 sulla radice comune
(conta una volta sola gli inode condivisi). Controllo con tre copie reali
cp -R --reflink=never. Il campione ha 987 digest su 1.000 prodotti.
Centrale 212.504.576 byte, centrale più archivio 212.504.576 byte, nessun
incremento dopo ciascun negozio. Copie di controllo 637.513.728 byte, esattamente
tre volte la sorgente. Risparmio 75% dei blocchi media rispetto agli 850.018.304
byte delle quattro copie. Esclusi PostgreSQL, metadati non conteggiati da du,
backup e file personalizzati. Il risultato dipende dal filesystem. In particolare
il mount Mac e la radice Linux della preview possono richiedere una copia comune.

## Fase 5 — personalizzazione e audit

La sincronizzazione manuale è transazionale per articolo. Il negozio sceglie
immagini, prezzi e giacenze. Le personalizzazioni si conservano confrontando
la versione importata con i dati locali. Con gallerie personalizzate di
lunghezza diversa si conserva l'intera galleria. Il ripristino esplicito
sostituisce le assegnazioni di foto del prodotto, galleria e varianti.
Nessun file privato viene eliminato. La rimozione della sorgente impedisce
nuovi import, quella locale elimina il collegamento per cascata. Entrambe
lasciano intatti i file condivisi. Non applicare la pulizia del disco locale
all'archivio comune. Le versioni storiche sono conservate.
Test Ubuntu superati per personalizzazione, ripristino, stock, prezzi, SKU,
cambio combinazione, cancellazione e sopravvivenza dei dati locali.
Le opzioni incompatibili bloccano la sincronizzazione. Importazione e aggiornamento
prezzi richiedono la stessa valuta. Il modulo applica il ricarico o lo sconto al
prezzo centrale. Se le modalità IVA differiscono, il negozio converte ciascun
prezzo unitario, comprese le varianti, usando l’aliquota base della classe IVA
e arrotondando al centesimo. Per questa conversione la sincronizzazione richiede
una classe locale attiva con la stessa aliquota. La sincronizzazione senza prezzi
resta indipendente da valuta e modalità IVA.

## Fase 6 — benchmark e audit di isolamento

Ubuntu ARM64, PostgreSQL 17 su OrbStack, 1.000 letture sequenziali del
profilo card per negozio con httptest. Tempi in ms, comprensivi del controllo
indicizzato nel database locale e della lettura file, esclusi browser, rete
HTTP esterna e TLS. Non sono una stima della capacità della VPS.

| Negozio | P50 | P95 | P99 | Max | Errori |
|---|---:|---:|---:|---:|---:|
| 1 | 0,243 | 0,284 | 1,219 | 5,071 | 0 |
| 2 | 0,251 | 0,285 | 0,627 | 6,053 | 0 |
| 3 | 0,240 | 0,279 | 0,517 | 2,782 | 0 |

Il router risolve il dominio prima del controllo del digest. Ogni negozio
riceve 404 prima dell'importazione, 200 dopo, 304 con ETag valido.
Le autorizzazioni riguardano foto già pubbliche nel catalogo centrale e
rimangono sulle revisioni precedenti fino alla rimozione del collegamento.
La cancellazione locale revoca l'accesso sul server in assenza di altri
collegamenti. Le copie già in cache pubblica restano leggibili. Escludere
materiale riservato. Verificati test con race detector per media e shops,
vet, compilazione, rollback dei dati del laboratorio e parità disco.

## Fase 7 — modulo indipendente Catalogo centrale

Il modulo `central-catalog` è distinto da `product-configurator` e Koala.
Il centrale deve usare la nuova build della piattaforma, delle risorse Vue
e degli strumenti di gestione dei moduli. Applicare le migrazioni del centrale
e dei negozi. Preparare il pacchetto per la stessa piattaforma di destinazione
con `go build -o module ./modules/central-catalog` e `shop-module pack --id
central-catalog --version 1.1.0 --executable module --output central.rpmodule`.
Per distribuzione tramite pannello usare la firma del publisher autorizzato
con --key e configurare l'unità del modulo nel supervisore. La prova automatica
usa un registro CLI effimero con verifica del digest. Non installa pacchetti
nel registro della preview.

1. Nel centrale attivare il modulo e avviarne il servizio.
2. In **Negozi** selezionare **Catalogo centrale** alla creazione oppure
   aprire **Gestisci moduli** sul negozio esistente, selezionare **Catalogo centrale**
   e confermare con la password del proprietario del centrale.
3. Nel negozio, con permesso di scrittura prodotti, aprire **Catalogo → Catalogo
   centrale**. Filtrare per marchio (anche **Senza marchio**), cercare per
   nome o modello e scegliere 10, 25, 50, 100, 200 o 500 prodotti per pagina.
   Il browser conserva la scelta per 180 giorni. Il valore iniziale è 100.
   **Seleziona tutti in pagina** include solo i prodotti della pagina corrente.
   La scheda iniziale **Nuova importazione** mostra solo i prodotti ancora
   da importare. **Sincronizzazione** mostra solo quelli già collegati al
   negozio, comprese le bozze. Cambiando scheda si torna alla prima pagina
   e si cancella la selezione, mantenendo marchio, ricerca e prodotti per pagina.
   **Azzera** cancella marchio e ricerca nella scheda corrente.
   Ogni nuova importazione richiede una sola classe fiscale locale attiva
   con lo stesso nome (senza distinzione tra maiuscole e minuscole) e la
   stessa aliquota di base attiva del centrale. Se manca o è ambigua, il
   negozio blocca solo quel prodotto prima di creare il marchio o la bozza.
   In **Impostazioni → Fiscalità** verificare **Aliquote** e **Classi fiscali**,
   poi riprovare. La sincronizzazione preserva la classe fiscale locale.
   Prima di creare la bozza, il negozio riusa il marchio collegato oppure
   cerca una corrispondenza univoca per nome, anche nella traduzione inglese.
   Se manca, serve il permesso di scrittura sui marchi. Il negozio importa
   nome, slug, descrizione, ordine, traduzione inglese e logo (media
   registrato o URL HTTPS). In caso di conflitto o errore sul prodotto
   annulla anche la creazione del marchio. La sincronizzazione lascia
   invariato il marchio dei prodotti già importati. La lista mostra la miniatura e il prezzo centrale, a partire dal minimo
   delle varianti attive per gli articoli con opzioni. In importazione e sincronizzazione
   prezzi il modulo applica uno sconto (0–100%) o un ricarico (0–1000%)
   in percentuale intera al prezzo centrale di ogni variante o prodotto semplice, con arrotondamento al centesimo. Gli articoli entrano
   in bozza. Verificare classe IVA, categoria e prezzo prima di pubblicarli.
   La bozza importa i campioni necessari alle varianti attive. Il colore del
   marchio ha precedenza su quello generico. Il negozio riusa i campioni già
   presenti e ricava le famiglie cromatiche per i filtri della vetrina.
   Le texture condivise sono autorizzate per singolo campione.
4. Per gli articoli collegati aprire **Sincronizzazione**. Confermare i
   campi da sostituire. I singoli articoli sono transazionali e ripetibili.
   Per recuperare solo i colori deselezionare le immagini e attivare soltanto
   **Aggiorna colori e campioni cromatici**. Il negozio aggiunge i campioni
   mancanti e aggiorna quelli del centrale ancora attivi e mai personalizzati.
   I campioni sono condivisi tra i prodotti che li usano nel negozio.
   Se un colore resta senza campione, il riepilogo lo segnala senza bloccare
   l'importazione.
   La pagina invia una richiesta per articolo. Lasciarla aperta fino all'esito.
   La finestra mostra il prodotto in lavorazione e il numero di articoli elaborati.
   Al termine, **Vedi riepilogo** riapre gli esiti e gli eventuali errori finché
   si rimane sulla stessa pagina e non si avvia un'altra operazione.
5. Revocare l'accesso da **Negozi** per bloccare nuove operazioni. Il servizio
   immagini continua a usare le autorizzazioni nel database del negozio.

Includere `SHOPS_ROOT/shared-catalog` nei backup coordinati dei database e dei
media. Ogni registro ammette un solo processo web centrale attivo, che
applica le assegnazioni ai processi dei negozi interessati. Per distribuire
i domini fra centrali con registri autonomi, vedi la
[guida operativa di rete](rete-operativa.md).
Il servizio del modulo riceve soltanto importi e percentuale via socket locale.
Le foto condivise sono servite dal processo Go sul dominio del negozio.
Non vengono trasferiti dati dei clienti, ordini o credenziali del centrale.

Per ripetere l'audit dopo npm run build usare bash scripts/test-central-module.sh
e bash scripts/test-shop-network.sh. Quest'ultimo verifica anche l'aggiornamento
dalle migrazioni precedenti, i backup, l'isolamento dei guasti e il riavvio.
Con `CENTRAL_TEST_FULL_PAGE=1 bash scripts/test-central-module.sh` si verifica
anche l'importazione sequenziale di 500 prodotti semplici in bozza su PostgreSQL
temporaneo, controllando che il prodotto 501 resti da importare.

### Audit finale dell’integrazione

L'istantanea Git isolata ha superato go vet ./..., go test ./..., controllo
TypeScript, build Vite, test di rete e installazione del modulo indipendente.
Controllo Vite Plus superato sui sette file frontend interessati. Il pacchetto
Linux ARM64 1.0.0 di prova è stato verificato e avviato su Ubuntu in un
registro separato. Tutti e quattro i test TestCentralImport sono passati.
La verifica del pannello copre risposte HTTP, proprietà Inertia e permessi.
Non comprende una revisione visiva nel browser né il rilascio del pacchetto
firmato. Nessuna modifica alle installazioni in uso.

## Catalogo su più VPS

Sul centrale abilita SHOPS_CATALOG_FEED=true. Il processo apre
`SHOPS_ROOT/feed.sock` con permessi 0600. Collega ogni supervisore remoto
con un tunnel SSH dedicato verso quel socket, in una directory privata del
nodo. Imposta SHOPS_CATALOG_UPSTREAM sul percorso assoluto del socket locale
inoltrato, separato da control.sock. Usa un'identità limitata al solo feed,
mai la chiave di gestione dei negozi. Le due modalità si escludono.

Il feed è riservato ai supervisori fidati. Espone articoli pubblici, marchi,
miniature e originali associati all'articolo pubblico richiesto. Il filtro
di elenco invia gli ID centrali già importati, con limite di 4 MiB per richiesta.
Il nodo mantiene locali i riferimenti al prodotto del negozio, i ricarichi,
le autorizzazioni e l'archivio. Prima di importare controlla le impronte
degli originali necessari e rigenera i profili mancanti sui nuovi download.
File corrotti bloccano l'operazione. Senza tunnel si interrompono nuove
importazioni e sincronizzazioni. Le foto già importate restano sul VPS e
continuano a richiedere la concessione locale. L'assegnazione del modulo
resta verificata dal supervisore locale. Non esporre il feed su Internet.
