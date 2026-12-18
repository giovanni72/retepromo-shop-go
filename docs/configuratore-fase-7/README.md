# Fase 7 · Migrazione del configuratore e ritorno alla versione precedente

> **Documento storico.** Prova di migrazione e rientro sulle versioni
> indicate nella matrice. Per la gestione corrente consulta la
> [guida al configuratore](../configuratore.md).

13 dicembre 2026 · [Piano](../piano-implementazione-configuratore.md) · [Distribuzione](../configuratore-fase-6.md)

## Esito della prova locale

Il passaggio dal motore integrato al pacchetto firmato e il ritorno al binario precedente hanno conservato gli ordini, gli allegati e il listino. La differenza sui totali verificati è **0 centesimi**. Il rientro ha conservato anche il requisito di allegare il file grafico, attivato dall'amministratore durante l'esercizio del modulo.

La prova usa dati sintetici, PostgreSQL 17 in memoria e processi locali su macOS ARM64. Ogni versione ha servito il catalogo su una porta temporanea di loopback. La 8000 e i dati dei clienti sono rimasti fuori dalla prova. Il collaudo di systemd Linux e del gate HTTPS è documentato separatamente nella [fase 6](../configuratore-fase-6.md). Su ogni impianto reale resta da ripetere la verifica con la sua configurazione, il proxy, i servizi e una copia dei suoi dati.

| Momento | Ordini cumulativi | Lordo cumulativo | File ordine | Pezzi residui |
|---|---:|---:|---:|---:|
| Prima del passaggio, ordine stampato | 1 | 620,00 € | 1 | 550 |
| Con il modulo, aggiunti neutro e stampato | 3 | 1.780,00 € | 2 | 450 |
| Rientro, aggiunto neutro | 4 | 2.320,00 € | 2 | 400 |

Ogni ordine contiene 30 L da 10 € e 20 M da 12 €. Il neutro vale 540 €. Con codice A1 e una tiratura A4 sul fronte, stampa e impianto aggiungono 80 €. L'ordine stampato comprende 508,19 € di imponibile e 111,81 € di IVA. I due allegati hanno lo stesso nome. Il test confronta il contenuto di ogni download con i byte dell'ordine corrispondente. Controlla le impronte SHA-256 delle righe ordine, degli allegati, delle 122 combinazioni e dei 1.220 prezzi tra le copie e dopo il rientro.

## Matrice di compatibilità

| Versione o stato | Configurazione | Uso |
|---|---|---|
| `819d043` con motore integrato | `SHOP_CONFIGURATOR=embedded`, identificatore `product-configurator` assente dal registro | Partenza e rientro del collaudo. Il vecchio strumento rifiuta il registro anche se il configuratore è presente ma disabilitato |
| Base `7883a35` senza modulo abilitato | `auto` | Vendita ordinaria di prodotti e singole varianti. Ordini storici e relativi allegati restano disponibili |
| Base `7883a35` e pacchetto 3.0.1 | `auto`, servizio abilitato, protocollo 1, UI 2 e regole 1 | Configuratore completo. Il binario e le schermate sono nello stesso pacchetto |
| Pilota UI 1 | Solo anteprima secondo la [guida](../../README.md#configuratore-installabile) | Non idoneo per la migrazione commerciale |
| Base attuale con `embedded` | Incompatibile | Per tornare al motore integrato occorre il vecchio binario con gli asset corrispondenti |

I due commit provati condividono lo schema. La migrazione non converte gli importi e non ricrea le tabelle di stampa. Non estendere il risultato a release con migrazioni successive non verificate.

## Come ripetere il collaudo

Usare un checkout con lo storico di `819d043`, dipendenze Go e npm disponibili, Docker, Python 3, OpenSSL, Playwright risolvibile da Node e Chromium. Se necessario indicare il browser in `CHROMIUM_PATH`. Eseguire dalla radice con il server Vite di sviluppo spento.

```sh
risultati=$(mktemp -d)
./tests/configurator-migration.sh "$risultati"
```

Lo [script](../../tests/configurator-migration.sh) compila le due versioni, crea una chiave effimera e installa i pacchetti di prova in un registro privato. Verifica una copia estratta di configurazione, registro, binari, asset precedenti e file media di esempio. Le grafiche degli ordini sono nel database. Prima di ogni cambio esegue un dump e un ripristino in un nuovo database isolato. Per il ritorno usa **il database aggiornato dopo i nuovi acquisti**. Ogni processo web si arresta prima del cambio. Koala resta registrato e viene riavviato insieme al negozio. Nessuna importazione o pagamento esterno.

Lo [stesso test HTTP](../../tests/feature/configurator_migration_test.go) viene compilato contro entrambe le versioni e usa lo stesso proprietario. La [prova Chromium](../../tests/configurator-migration.mjs) apre il wizard in italiano a 1440 px e in inglese a 390 px sui tre avvii. Controlla il caricamento di JS e CSS esterni solo nella fase modulare. Con la directory di output vengono raccolti anche i campioni e le schermate delle due lingue per scheda, carrello e checkout. Senza argomento viene eseguito il solo ciclo di migrazione. I dati e le chiavi temporanee vengono eliminati all'uscita.

## Tempi e risorse

Confronto con la [fase 0](../configuratore-fase-0/README.md) e con la stessa prova ripetuta sul motore integrato della fase 1 nella sessione attuale. Tempi in millisecondi, mediana e p95. Le query confrontano la fase 0 con il pacchetto.

| Richiesta | Fase 0 | Integrato ripetuto | Modulo 3.0.1 | Query |
|---|---:|---:|---:|---:|
| Scheda prodotto | 6,796 / 7,662 | 5,795 / 7,017 | 8,387 / 9,327 | 24 → 21 |
| Preventivo | 2,966 / 3,502 | 2,586 / 3,223 | 4,924 / 5,206 | 11 → 10 |
| Aggiunta al carrello | 4,573 / 5,191 | 4,440 / 5,049 | 11,005 / 11,550 | 23 → 30 |
| Riepilogo checkout | 6,186 / 7,271 | 5,768 / 7,199 | 10,701 / 12,762 | 25 → 27 |

[Campioni integrato](embedded.json) · [Campioni modulo](samples.json) · [Risorse](assets.json) · [Scheda mobile IT](it-product-mobile.png) · [Carrello mobile EN](en-cart-mobile.png)

Stesso caso A1, tre cicli di riscaldamento e 30 misurati. Il client HTTP di test gira in processo, il modulo firmato in un processo distinto su socket Unix. SSR spento durante la misura, cache e sessioni in memoria, conteggi con pg_stat_statements. Il tempo del checkout riguarda la visualizzazione del riepilogo. La misura esclude rete del browser e rendering. Il confronto include le nuove verifiche commerciali e i cambiamenti allo shop tra le versioni. Non isola il solo costo del socket.

| Asset locali distinti senza compressione | Fase 0 | Con modulo | Aumento |
|---|---:|---:|---:|
| Scheda | 18 · 458.965 B | 22 · 819.504 B | 360.539 B |
| Carrello | 14 · 415.470 B | 15 · 439.314 B | 23.844 B |
| Checkout | 19 · 426.047 B | 20 · 449.672 B | 23.625 B |

La scheda ora include nel conteggio le risorse esterne del modulo. L'aumento dei byte è circa il 79%. Le priorità sono misurare le sette query aggiuntive durante l'inserimento, individuare eventuali letture duplicate preservando i controlli di revisione e separare le risorse amministrative da quelle richieste dalla scheda. I tempi locali non consentono di stimare il rallentamento percepito in produzione.

## Procedura per un impianto esistente

1. **Inventario.** Identificare versioni attive di shop, supervisore, launcher e strumenti, piattaforma, chiavi autorizzate, percorso del registro, modalità del motore e servizi che scrivono. Registrare carrelli coinvolti, ordini e totali per valuta, scorte per SKU, combinazioni, prezzi e allegati. Provare il ciclo su una copia segregata con pagamenti, posta, code verso terzi e import disattivati.
2. **Preparazione.** Conservare il binario precedente con i suoi asset, il file di ambiente e le unità. Verificare che entrambe le versioni supportino lo schema. Preparare strumenti compatibili, servizio del modulo, mappa del supervisore e chiave pubblica come in [fase 6](../configuratore-fase-6.md). Verificare firma, piattaforma e impronta del pacchetto approvato. Lasciare in servizio il vecchio motore fino alla finestra di cambio. Non inserire ancora la voce in un registro letto dal vecchio binario.
3. **Finestra di cambio.** Chiudere il traffico, impedire riavvii automatici e fermare i processi che scrivono. Aggiornare conteggi e backup coerente di PostgreSQL, storage, registro inclusi token e disponibilità, configurazione, chiavi e binari. Proteggere le copie e verificarne l'estrazione e il ripristino su una destinazione separata. In caso di discordanza interrompere il passaggio.
4. **Attivazione.** Con il precedente motore fermo avviare la base compatibile con `SHOP_CONFIGURATOR=auto` su entrambe le superfici. Installare il pacchetto verificato, confermare come proprietario, abilitarlo e riavviare i processi interessati. Mantenere l'accesso pubblico chiuso durante le operazioni del supervisore con una finestra di manutenzione indipendente dal suo gate. Confermare il criterio di disponibilità. Verificare che un solo motore risponda.
5. **Riapertura.** Confrontare impronte, conteggi, totali per valuta e importi campione. Verificare sonde locali e proxy, varianti ordinarie, preventivo neutro e stampato, prezzi con impianto, salvataggio admin, vecchio ordine, autorizzazioni e download. Eseguire ordini completi nell'ambiente isolato. Riattivare i servizi e il traffico solo con esito positivo. Controllare anche la prima richiesta dopo il riavvio.

## Recupero

- **Aggiornamento del solo pacchetto fallito.** Verificare il ripristino automatico della versione precedente, JS, CSS e prezzo noto. In caso di blocco seguire la [riconciliazione del supervisore](../../README.md#operazioni-dei-moduli-dal-pannello).
- **Rientro al motore integrato.** Chiudere il traffico e le scritture, acquisire un nuovo backup e registrare anche le vendite successive al passaggio. Disabilitare e rimuovere il configuratore attraverso il pannello ancora compatibile prima di cambiare binario. Controllare con il vecchio strumento che il registro sia leggibile e le altre installazioni siano invariate. Nella prova offline si ripristina la sola copia verificata del registro dopo aver confrontato tutte le altre voci. Su un impianto attivo usare la rimozione gestita.
- Ripristinare codice, asset e configurazione del motore precedente con i **dati commerciali più recenti**. Il dump iniziale da solo perderebbe i nuovi acquisti. Se lo schema o gli altri moduli sono incompatibili, mantenere la manutenzione fino a riconciliazione. Ripetere i controlli prima della riapertura, inclusi gli ordini successivi al passaggio, stock, file e pagamenti.

## Altre verifiche eseguite

- Superati `go vet ./...`, `go test -count=1 ./...` su PostgreSQL temporaneo, i sei test Node, `npm run types:check`, `npm run check` e `npm run build:ssr`.
- Superato [il ciclo di indipendenza](../../tests/configurator-pilot.sh) con confronto delle impronte, installazione, cambio versione e rimozione. Verificati anche SSR e cache del pilota su prodotto e pannello.
- Il [confronto con il listino](../../tests/feature/configurator_module_test.go) copre per ogni scaglione attivo la soglia e i due valori adiacenti ammessi. La [prova fiscale](../../tests/feature/product_customizations_test.go) applica a merce e stampa con prezzi netti le aliquote di prova 22% e 7,25% cambiando paese. Con 100 € di merce e 20 € di stampa, il preventivo restituisce rispettivamente 122 € più 24,40 € e 107,25 € più 21,45 €.
