# RetePromo Shop Go · Guida alla piattaforma SaaS

Aggiornata il 14 dicembre 2026 sul codice `b00ca12`. La demo locale permette di provare il percorso dal catalogo centrale all'ordine. Per il primo pilota sono previsti attivazione assistita e gestione manuale degli abbonamenti. La vendita automatizzata richiede ancora verifiche esterne.

**Il gestore pubblica una base comune. Ogni commerciante decide cosa vendere, a quale prezzo e con quale presentazione.** Un aggiornamento del fornitore arriva ai negozi in momenti diversi. Per sapere se un articolo è acquistabile occorre controllare sia la revisione del negozio sia lo stato della scheda locale.

| Obiettivo | Dove iniziare |
| --- | --- |
| Visitare i tre negozi di prova | [Accesso alla demo Ubuntu OrbStack](saas-orbstack.md) |
| Attivare un commerciante | [Pannello operatori](saas-fase-6.md) e [gestione e ripristino](saas-fase-2.md) |
| Caricare o correggere prodotti | [Catalogo centrale](saas-catalogo-centrale.md) e [profilo Koala](saas-fase-3.md) |
| Vendere nel proprio dominio | [Assortimento](saas-fase-4.md) e [prezzi e ordini](saas-fase-5.md) |
| Valutare il lancio | [Matrice Shop 2](saas-fase-7.md), [capacità](saas-fase-8/README.md) e [rinnovi di prova](saas-fase-9.md) |

## Dal pannello centrale al primo ordine

### 1. Il gestore prepara il negozio

1. Nel pannello **Negozi** inserisci il dominio. Se la preparazione si interrompe, riprendi con lo stesso dominio. Il registro conserva l'identità del negozio e il collegamento al database dedicato.
2. Assegna il piano e la scadenza. Se previsto, abilita il configuratore in preparazione o manutenzione e verifica il modulo firmato. Senza configuratore resta disponibile l'acquisto ordinario delle varianti.
3. Configura l'instradamento, HTTPS e il record TXT indicato. Seleziona **Verifica dominio e attiva**. I domini locali di prova seguono la [procedura della demo](saas-orbstack.md).
4. Genera l'invito e consegna il codice monouso tramite un canale riservato. Il titolare apre `/setup` sul proprio dominio entro un'ora, crea il proprietario e accede da `/admin/login`. L'account operatore e quello del negozio hanno permessi distinti.

### 2. Il gestore pubblica il catalogo comune

Il primo caricamento può precedere la creazione dei negozi. Configura il profilo riservato del fornitore e controlla il numero atteso di prodotti. In **Importazioni Koala** acquisisci categorie, marchi e colori. Leggi poi i prodotti, scegli marchi o singole schede e immagini e conferma la selezione. Il processo dedicato esegue `catalog:process-imports`. Controlla l'esito e poi la revisione in **Storico revisioni**. Un invio in coda conferma solo la ricezione della richiesta.

In **Catalogo centrale → Prodotti** controlla modello, SKU, taglie, costi netti, eventuali listini, immagini e disponibilità. Puoi creare o duplicare una scheda in un catalogo già inizializzato. Verifica le modifiche prima di pubblicarle. In un riallineamento completo, se la sorgente omette articoli per errore, al termine della sincronizzazione i negozi possono considerarli ritirati. In caso di conteggio inatteso verifica il feed prima di riprovare.

### 3. Il commerciante compone l'assortimento

In **Catalogo → Catalogo centrale** puoi importare l’albero delle categorie, scegliere il marchio, importarne i colori disponibili e selezionare prodotti, varianti e immagini. Scegli la selezione manuale per decidere articolo per articolo oppure quella automatica per ricevere anche le novità. Escludi prodotti o varianti indesiderate. Controlla l'anteprima e conferma. La selezione multipla riguarda la pagina visibile.

In **Prezzi di vendita** imposta ricarico sul costo netto, sconto sul listino di vendita o prezzo fisso. Scegli separatamente per il fornitore se applicare automaticamente i prezzi sicuri oppure richiedere la revisione. Cambiare l'assortimento automatico non concede l'approvazione automatica dei prezzi. Il salvataggio delle regole riguarda il negozio intero.

Apri la bozza, assegna la classe IVA, verifica le categorie e personalizza i campi desiderati. Dopo variazioni a IVA, marchio o categoria salva nuovamente le regole per ricalcolare. Attendi la sincronizzazione, controlla tutte le varianti attive e gli scaglioni, approva se necessario e pubblica. Configura destinazione, spedizione e pagamento prima di provare il checkout.

### 4. Il commerciante riceve l'ordine

La giacenza del fornitore è indicativa e non viene prenotata. Anche una sola riga collegata richiede la conferma dell'intero ordine. Il negoziante verifica la disponibilità, acquista autonomamente dal fornitore e conferma dal dettaglio dell'ordine. Per il pagamento online la finestra di due ore parte dalla conferma. Una nuova revisione commerciale con offerte comuni richiede un'altra conferma. Gli aggiornamenti del catalogo conservano gli importi storici.

## Architettura e responsabilità dei dati

In modalità `SHOP_MODE=saas` il gateway identifica il negozio dal dominio prima dell'autenticazione. Vetrina e amministrazione usano lo stesso ingresso e il contesto del negozio selezionato. Il rendering Inertia SSR può usare un cluster Node condiviso. Il pannello centrale comunica con l'operatore tramite un canale separato. Le credenziali PostgreSQL operative restano fuori dal processo HTTP del pannello.

```mermaid
flowchart TD
    P[Pannello centrale] --> O[Operatore]
    O --> R[(Registro piattaforma)]
    O --> C[(Catalogo centrale)]
    K[Koala] --> I[Importatore dedicato]
    I --> C
    G[Gateway per dominio] --> R
    G --> A[Vetrina e admin A]
    G --> B[Vetrina e admin B]
    A --> DA[(Database A)]
    B --> DB[(Database B)]
    C -->|Revisione e contenuti comuni| A
    C -->|Revisione e contenuti comuni| B
```

| Archivio | Dati e relazioni | Implementazione |
| --- | --- | --- |
| Registro condiviso | `platform_stores` identifica dominio, nodo, stato, piano e connessione protetta. `platform_actions` registra le operazioni. `platform_backups` e `platform_backup_revisions` collegano le copie alle revisioni necessarie. | [Registro](../internal/platform/registry.go), [gateway](../internal/platform/runtime.go), [operatore](../internal/platform/operator.go) |
| Catalogo condiviso | `catalog_terms` raccoglie categorie, marchi e colori. `catalog_import_preview` contiene le anteprime private. `catalog_import_requests` raccoglie le richieste. `catalog_events` registra le revisioni. `catalog_entries` associa revisione e ID originale a un oggetto. `catalog_objects`, `catalog_attachments` e `catalog_files` permettono il riuso per impronta del contenuto. | [Schema centrale](../internal/sharedcatalog/catalog.go) e [gestione delle revisioni](saas-fase-3.md) |
| Database di ciascun negozio | `shop_suppliers` memorizza preferenze e avanzamento. `shop_offers` collega fornitore e ID originale al prodotto locale. `shop_offer_variants` associa gli ID delle varianti. `shop_pricing_rules` e `shop_selling_prices` conservano regole, proposte e prezzi applicati. Clienti, amministratori, carrelli e ordini appartengono al negozio. | [Offerte](../support/catalogimport/offers.go), [regole](../support/offerpricing/pricing.go) e [approvazioni](../support/offerpricing/manage.go) |

Il collegamento tra database è applicativo. Per confrontare due negozi usa fornitore, ID originale e revisione. Gli ID locali possono coincidere per articoli diversi. Per tre negozi sullo stesso registro e catalogo servono cinque database logici. I file privati richiedono anche spazio dedicato per negozio.

### Quali modifiche sopravvivono a un aggiornamento

| Dato | Comportamento |
| --- | --- |
| Contenuti centrali | Le correzioni editoriali prevalgono sul feed successivo per gli articoli ancora presenti. Costi e listini seguono Koala salvo blocco esplicito. La giacenza torna al dato importato. |
| Scheda collegata | Nome, categoria e marchio sono disponibili localmente per filtri e ricerca. Le personalizzazioni locali prevalgono. Il ripristino di un campo riabilita il dato ereditato o il valore predefinito. Descrizioni e immagini comuni dipendono dalla revisione centrale. |
| Prodotto proprio o scollegato | Il prodotto proprio è privato. Lo scollegamento copia le immagini ereditate nella libreria privata e conserva le personalizzazioni in una bozza indipendente. L'esclusione evita che l'import automatico ricrei l'offerta. |
| Ritiro e rientro | Il ritiro del prodotto porta la scheda in bozza. Al rientro va ripubblicata. Una variante assente viene disattivata e, quando ricompare con lo stesso ID, conserva l'eventuale esclusione del negoziante. |

## Come diagnosticare una mancata propagazione

1. **Coda.** Controlla la cronologia delle importazioni. Se la richiesta è in attesa, verifica il processo dedicato. Se è fallita, verifica il profilo, il conteggio e i log prima di reinviarla.
2. **Centro.** Controlla la revisione pubblicata del fornitore e lo stato della scheda. Il numero in **Negozi** include le bozze collegate e abilitate. Non misura quante vetrine vendono il prodotto.
3. **Negozio.** Apri **Risorse e sincronizzazione**. Il [worker dedicato](saas-fase-4.md) esegue `tenant:sync` e prosegue senza attendere il timer tra le pagine. Senza worker dedicato, `tenant:schedule ID` elabora una pagina per ciclo. **Sincronizza una pagina** o `tenant:reconcile ID` avanza di un massimo di 100 riferimenti per fornitore. Finché `synced` non coincide con la revisione attesa, controlla il cursore. Una pagina piena può richiedere un ulteriore passaggio finale per registrare i ritiri.
4. **Offerta.** Controlla selezione, varianti escluse, personalizzazioni, valuta, classe IVA e listino richiesto. Se cambia la struttura delle opzioni, verifica gli abbinamenti locali. Evita di scollegare il prodotto per risolvere un ritardo di sincronizzazione.
5. **Vetrina.** Verifica pubblicazione e prezzo delle varianti attive nel dominio corretto. Controlla almeno una quantità per scaglione e confronta il carrello con il listino atteso.

**Esempio con importi netti.** Con costo di 10 € e ricarichi del 50% da un pezzo e del 40% da dieci, i prezzi sono 15 € e 14 €. Se il costo sale a 11 € in modalità manuale, resta in vendita il listino sicuro precedente. Se torna a 10 € prima dell'approvazione, la proposta coincide con tutti gli scaglioni applicati e la revisione si chiude. A 14,50 € il secondo scaglione attivo è sottocosto e la scheda passa in bozza. Una variante esclusa resta bloccata senza sospendere le altre. La protezione precede coupon e sconti cliente. Controlla separatamente il margine dopo le promozioni.

## Stato del progetto e prossime verifiche

| Area | Stato verificato | Prossimo criterio di accettazione proposto |
| --- | --- | --- |
| Gestione assistita | Creazione, dominio, invito, configuratore opzionale, manutenzione e ripristino per negozio provati localmente. | Ripetere su un dominio esterno con HTTPS, consegna email e ripristino di database, media privati e revisioni comuni. |
| Catalogo e offerte | Coda Koala, editor centrale, distribuzione, protezioni e personalizzazioni provati su tre negozi. | Confrontare un feed completo autorizzato con le schede pubbliche, incluse immagini, varianti, novità e ritiri. |
| Parità con Shop 2 | Catalogo, carrello e ordini disponibili. Download riservati e navigazione avanzata parziali. Agenti e carrelli multipli salvati restano aperti nella matrice. | Concordare le funzioni indispensabili al pilota e confrontare preventivi, prezzi e ordini campione con Shop 2. |
| Capacità | Misure locali separate per SSR e [importazione su tre negozi fino a 50.000 prodotti](saas-fase-8/sincronizzazione.md). | Misurare la sincronizzazione con traffico simultaneo, code attive e immagini su VPS. Registrare P95, P99, errori, connessioni, memoria e crescita disco. |
| Abbonamenti | Piani manuali per il pilota. Registrazione, rinnovi e distribuzione su nodi logici collaudati in ambiente di prova. | Verificare rinnovo, insoluto, recupero e fatturazione fiscale prima dell'apertura automatica. |

### Dimensionamento iniziale

Il [benchmark HTTP](saas-fase-8/README.md) suggerisce 4 CPU e 8 GiB come punto di partenza per un pilota a basso traffico. Con 100 negozi configurati e cinque client il P99 era 66,9 ms su 4 CPU e 8 GiB e 56,8 ms su 8 CPU e 16 GiB. La prova durava otto secondi per scenario. Il limite di sei negozi residenti può produrre risposte 503 quando più domini sono occupati contemporaneamente.

La [prova di sincronizzazione](saas-fase-5.md) ha distribuito 1.000 prodotti con 4.000 varianti a tre negozi in 9,23 s e propagato il nuovo costo in 12,03 s. Il picco di 448 MiB comprende Go, PostgreSQL e cache del container isolato. SSR, trasferimento immagini e attese del timer erano esclusi. Le due prove misurano carichi diversi. Per stimare il disco includere anche revisioni, media, backup e spazio di manutenzione. La capacità della VPS da 16 CPU, 32 GiB e 320 GB resta da verificare sul campo.
