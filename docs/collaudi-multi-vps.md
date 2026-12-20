# Registro dei collaudi multi-VPS

Le prove del 20 dicembre 2026 riguardano il laboratorio OrbStack e i test
automatici. Per le istruzioni di esercizio consulta la [guida operativa](rete-operativa.md).
Nessun VPS Aruba è stato acquistato. I risultati locali non dimensionano
un VPS commerciale.

## Preview 215 e 216 sulla porta 8000

- Centrale ubuntu e agente rp-node2, PostgreSQL 17 separati. Risolto un
  conflitto temporaneo sulla porta 5432 spostando il secondo cluster su
  15437 e selezionando i client 17. Nginx restituiva 502 con il certificato
  generico per localhost. Aggiunti i nomi espliciti ai certificati locali.
- Sulla 215 il pannello richiedeva Aggiorna per vedere il completamento.
  Sulla 216 (686f568) backup locali prima del cambio, registri aggiornati
  da 15 a 17, 137 migrazioni applicative. La vecchia scheda del pannello
  non rispondeva al primo tentativo. Prova completata in una scheda dedicata.
- Solo collaudo-vps.localhost, senza moduli, prodotti e ordini. La prima
  conferma di andata non risultava nei log. Verificata l'assenza di
  operazioni nuove prima dell'invio dal modulo compilato.
  Tempi delle operazioni da PostgreSQL, non misure di indisponibilità.

| Versione | Andata | Ritorno | Archivio andata | Archivio ritorno |
| --- | ---: | ---: | ---: | ---: |
| 215 | 1,77 s | 1,65 s | non misurato | non misurato |
| 216 | 1,92 s | 1,80 s | 993280 byte | 988160 byte |

Il pannello della 216 ha raggiunto 8/8 senza aggiornamento manuale.
Intervalli osservati di 2,02 e 2,01 secondi. Operazioni troppo rapide
per osservare ogni fase intermedia. Confermati HTTP 200 sulla destinazione
e 421 sulla vecchia istanza, negozio1 invariato. Le impronte SQL confrontate
coincidono dopo normalizzazione UTC, tranne le sessioni invalidate.
Generazione 5 attiva, quattro copie sigillate con login disabilitato,
due per nodo. Nessuna scaduta a 7 o 30 giorni. Nessuna eliminazione.
Le VM condividono risorse fisiche. Non sommare lo spazio mostrato.

## Prove automatiche precedenti

Con due PostgreSQL 17 effimeri il test di trasferimento ha verificato
100 prodotti, un PNG privato, una foto condivisa, 10 clienti e 10 ordini
sintetici, giacenza modificata sul secondo nodo, configuratore e catalogo
centrale. Verificati anche la ripresa dopo errore del gateway simulato,
il riavvio del coordinatore e la pulizia di una copia invecchiata di 31 giorni.
Il percorso privato della copia è stato vincolato alla ripresa della pulizia.
Il feed è stato provato separatamente nella suite della rete.

## Fase 1 · Gestione delle copie (8a27766)

Inventario su richiesta dal centrale, scadenza a 30 giorni, verifica della
copia attiva e conferma del proprietario. L'audit ha aggiunto un blocco
per dominio condiviso con l'avvio dei trasferimenti. Superati i test SSH,
lettura HTTP, rifiuto password errata, nodo sbagliato, copia recente,
operazione concorrente ed eliminazione isolata su database temporaneo.
Superati controllo TypeScript, lint dei componenti e build SSR.

## Fase 2 · Guasti sulle due VM (097d646)

La prima esecuzione ha rilevato una libpq incompatibile con psql 17.
Lo script ora usa la libpq corrispondente in directory temporanee.
Verificato il blocco dopo disconnessione SSH durante la copia e dopo
errore simulato di instradamento. Nessuna istanza attiva nelle due pause,
una sola dopo ciascun completamento. Aggiunte attesa della sonda iniziale
e verifica delle due istanze. Prova finale con ritorno alla generazione 3.

## Fase 3 · Catalogo voluminoso

Due esecuzioni fra VM con 5000 prodotti e 5000 PNG (189130000 byte).
Controlli aggiunti nell'audit su host, porta, database e dominio del test.
Ripetute sia la modalità guasti sia la modalità large con esito positivo.

| Prova | Andata | Ritorno | Byte archivio andata | Byte archivio ritorno |
| --- | ---: | ---: | ---: | ---: |
| Iniziale | 1,924 s | 1,697 s | 193113088 | 193114112 |
| Dopo audit | 1,849 s | 1,711 s | 193112576 | 193113600 |

Impronta SHA-256 combinata uguale nei tre punti di ciascuna prova
(`0a34aea260b836e52d775714017d50c93fd457bbf8d0713b99d51efd6413600e`).
I tempi includono il trasferimento SSH fra VM sullo stesso Mac e un gateway
simulato. Non rappresentano rete geografica, moduli commerciali, traffico
concorrente o tempi di generazione e verifica del catalogo.

## Fase 4 · Storico CPU, RAM e disco

L'audit ha sostituito gli intervalli iniziali di 24 e 168 minuti con
quarti d'ora e ore. Verificati su PostgreSQL il numero dei periodi,
la presenza della lettura disco recente, le lacune e il rifiuto di
un periodo non supportato. Test negozi, trasferimento SSH, lint mirato,
TypeScript e build SSR superati. Non esiste uno storico retroattivo per
le ore precedenti all'attivazione.

## Fase 5 · Avvisi nel centrale

Scelte soglie configurabili 85% per CPU, memoria e disco e 90% per negozi.
L'audit ha corretto il testo per distinguere la soglia dal valore corrente
durante il rientro e ha reso esplicite le transizioni fra avvisi.
Il test PostgreSQL, in transazione annullata, ha rilevato due eventi
per quattro letture del disco (90%, 90%, 84%, 75%). Verificati anche dati
assenti, soglie esatte, limite disabilitato, disco pieno e nodo offline.
Superati test di trasferimento, controllo tipi, lint mirato e build SSR.

## Fase 6 · Suggerimento di rientro e audit finale

Dopo lo storico (77174a7) e gli avvisi (df7cd68), aggiunta la proposta
riservata al proprietario. In due prove isolate su OrbStack nessuna proposta
durante le pause copy e route. Dopo l'andata, impostando second in svuotamento,
il centrale ha indicato fault.test da second a local, 14 MiB stimati.
In archivio operazioni c'era ancora un solo trasferimento. Il test ha poi
richiesto esplicitamente il ritorno. Ultima prova 1,195 s e 0,671 s.

L'audit ha unificato i controlli di compatibilità con l'avvio effettivo,
limitato le ispezioni e introdotto la rotazione dei domini per evitare
di provare sempre i primi cinque. Corretto il caso di test che si aspettava
la scelta di un nodo che sarebbe passato da due a tre negozi su tre.
Verificati limite assente, percentuali, nodo offline, avvisi, capacità,
release e pacchetti incompatibili. Le richieste superate vengono annullate.

Superati go test ./..., go vet ./..., scripts/test-transfer.sh, 34 test
JavaScript, npm run check, types:check e build:ssr. Nel test Docker il log
al riavvio controllato riporta totale=2 errori=2. Il contatore comprende
tutti i negozi inattivi, incluse le origini sigillate. Il test verifica
il blocco della riattivazione prima della ripresa e il rientro successivo.

Nessuna nuova attivazione sulla preview 216. Restano da verificare a video
gli archivi, i grafici, gli avvisi e la precompilazione dopo l'aggiornamento
coordinato dei due nodi e dei registri SaaS fino alla migrazione 19.
