# Fase 9 · Vendita assistita e rinnovi in ambiente di prova

Il primo rilascio resta assistito. I negozi con un abbonamento manuale continuano a usare la fase 6. Per quelli iscritti al nuovo percorso la piattaforma controlla la scadenza a ogni accesso. La configurazione proposta usa 14 giorni senza carta, abbonamenti Stripe di prova e revisione contabile manuale. Nessuna tariffa preimpostata. Nessuna chiave commerciale accettata.

## Separazione dei servizi

Eseguire `laravel tenant:init` una volta sul registro centrale con il proprietario prima di aggiornare gateway e operatori. La quinta migrazione aggiunge nodo, scadenza e tabelle commerciali. Tutti i processi seguenti usano `SHOP_MODE=saas`. Si può sostituire `laravel` con `go run .`.

- Impostare `PLATFORM_NODE` con la stessa etichetta su gateway, gestore, comandi e worker di una VPS. I negozi esistenti sono sul nodo `local`. Per una seconda VPS usare ad esempio `east`, con archiviazione privata, SSR, moduli e pannello propri. Scegliere il nodo prima di creare il negozio e indirizzare il dominio a quella VPS. L'unicità del dominio vale per tutto il registro. Il gateway degli altri nodi restituisce 404. La registrazione è unica per il sistema.
- I nodi sono fidati, usano lo stesso registro, cluster PostgreSQL, chiave di piattaforma e catalogo. Il filtro del nodo decide dove servire un dominio. I privilegi di lettura del registro restano condivisi fra i gateway. Non sono previste la migrazione automatica di file privati tra VPS o la ridondanza del database.
- Eseguire `laravel platform:signup` su un dominio dedicato con ambiente separato privo di credenziali operative e file .env del gestore. Usare `PLATFORM_SIGNUP_HOST`, `PLATFORM_SIGNUP_CERT`, `PLATFORM_SIGNUP_KEY` (file TLS PEM) e `PLATFORM_SIGNUP_URL` (connessione PostgreSQL dedicata). Inoltro TCP da 443 a `PLATFORM_SIGNUP_LISTEN` (predefinito 127.0.0.1:9443). Servono SNI, Host e Origin coerenti. Il limite complessivo è 120 invii al minuto per processo. Prima dell'apertura pubblica aggiungere limiti per sorgente, monitoraggio e una politica di conservazione dei dati.
- Il ruolo dedicato alla registrazione è un servizio fidato. Può leggere la vista dei membri e le richieste di assistenza con i collegamenti di pagamento temporanei. Non assegnarlo a negozianti o gateway. Applicare i privilegi seguenti a un ruolo nuovo privo di privilegi amministrativi e senza appartenenze ad altri ruoli, sostituendo il nome del database se necessario.

```sql
GRANT CONNECT ON DATABASE retepromo_platform TO signup;
GRANT USAGE ON SCHEMA public TO signup;
GRANT INSERT(id,domain,email) ON platform_requests TO signup;
GRANT SELECT ON platform_members,platform_messages TO signup;
GRANT INSERT(id,request_id,kind,body) ON platform_messages TO signup;
```

## Attivazione e assistenza

1. Il richiedente lascia dominio ed email. `laravel sales:list` elenca in JSON per riga richieste, ID del negozio, stato e messaggi aperti. Le richieste libere sono visibili agli operatori di tutti i nodi. La richiesta non riserva il dominio e non dà accesso.
2. Verificare identità, email e titolarità con il commerciante. Preparare sul nodo scelto un nuovo negozio senza assegnare un piano manuale. Seguire la [verifica DNS e TLS](saas-fase-6.md). Appena attivo, prima della consegna, eseguire `laravel sales:trial ID_RICHIESTA ID_NEGOZIO`. La prova parte da questo comando. In caso di errore sospendere il negozio fino alla verifica. Impostare eventualmente `PLATFORM_TRIAL_DAYS` da 1 a 90. È ammessa una sola prova per negozio attivo verificato, con dominio coincidente.
3. Consegnare il codice dell'area negozi al referente verificato in modo riservato. L'invito amministrativo del negozio resta separato. Il registro conserva l'impronta SHA-256 del codice casuale. `laravel sales:rotate ID_NEGOZIO` sostituisce il codice. Non registrare output o corpi delle richieste. Eventuali collegamenti Stripe già consegnati seguono la propria scadenza.
4. Nell'area negozi inserire il codice per leggere le ultime 20 richieste, contattare l'assistenza, chiedere un pagamento o gestire il piano. Una richiesta aperta per tipo. Per rispondere usare `laravel sales:reply ID_MESSAGGIO` con la risposta su ingresso standard, massimo 4.000 byte. Il commerciante rilegge la risposta nell'area negozi. Nessuna email automatica.

## Pagamenti e fatture della piattaforma

Configurare sul servizio di registrazione e sul processo di riconciliazione lo stesso `PLATFORM_SIGNUP_HOST` e la stessa mappa `PLATFORM_PRICES`, ad esempio `{"Base":"price_base","Plus":"price_plus"}` sostituendo gli identificatori con prezzi ricorrenti di test. Non riutilizzare i prezzi per piani diversi. Solo per il processo di riconciliazione impostare la chiave di test `PLATFORM_STRIPE_KEY`, il registro operativo del nodo, `PLATFORM_MODULE_ROOT` e `PLATFORM_CONFIGURATOR_PLANS` (nomi separati da virgola, ad esempio Plus). Il configuratore è un'opzione inclusa nel piano. Configurare il [portale Stripe](https://docs.stripe.com/api/customer_portal/sessions/create) di prova con i medesimi piani, cambi e annullamenti. L'integrazione gestisce una voce con quantità uno.

Pianificare `laravel sales:sync` su ciascun nodo a intervalli regolari, per esempio ogni minuto senza sovrapposizioni. Monitorare uscita e negozi segnalati. Il comando usa [Checkout](https://docs.stripe.com/api/checkout/sessions/create) e chiavi di [idempotenza](https://docs.stripe.com/api/idempotent_requests) per richiesta. Per aprire il link, aggiornare le richieste dopo il ciclo. Il pagamento sottoscrive subito il piano scelto. La prova non ritarda l'addebito simulato. Il ritorno del browser non concede accesso. La riconciliazione periodica verifica sessione, cliente, abbonamento, prezzo e fattura tramite API. Non dipende da webhook commerciali.

La versione API fissata è `2025-03-31.basil`. Il [periodo di fatturazione](https://docs.stripe.com/changelog/basil/2025-03-31/deprecate-subscription-current-period-start-and-end) è quello della voce. Solo abbonamento attivo con ultima fattura pagata aggiorna piano e termine, preservando la prova. Un insoluto o un annullamento lascia valido il termine già concesso. Alla scadenza il gateway rifiuta l'accesso anche all'amministrazione. L'area negozi resta disponibile. Il rinnovo non rimuove sospensioni o manutenzioni. Dopo annullamento definitivo è possibile riabbonarsi con lo stesso cliente. Un'interruzione prolungata della riconciliazione può bloccare un negozio pagante alla scadenza. Ripristinare il servizio e ripetere il ciclo.

Quando `module_change` è vero, mettere il negozio in manutenzione, attendere il rilascio delle connessioni e ripetere la sincronizzazione. L'abilitazione del configuratore richiede il pacchetto firmato verificato e il servizio raggiungibile. Verificare la convergenza prima della riattivazione.

`laravel sales:invoices` esporta le [fatture Stripe](https://docs.stripe.com/api/invoices/list) del nodo in JSON per riga, con ID negozio, cliente, valuta, importi nelle unità minime, stato e data Unix. Usare un file privato, scartare risultati parziali se il comando fallisce e deduplicare per ID fattura. L'esportazione serve alla verifica amministrativa. Emissione fiscale, invio a un gestionale, rimborsi e incassi reali restano fuori da questa configurazione di prova.

## Audit del 14 dicembre 2026

Verificati migrazione ripetibile, ruoli PostgreSQL, registrazione HTTP con controllo dell'origine, prova unica, scadenza con negozio già in memoria, separazione di due nodi logici, assistenza, fattura aperta, cliente errato, cambio di piano, sospensione e rinnovo. Corretto il riabbonamento dopo cancellazione preservando il cliente. Separato il salvataggio del rinnovo dalla disponibilità del portale, con ripetizione della stessa chiave in caso di errore. Verificato il cambio modulo in manutenzione con e senza configuratore firmato.

Le prove usano PostgreSQL temporaneo su Docker e trasporto HTTP Stripe simulato. Non sono stati contattati un account Stripe, VPS esterne o clienti. Prima della vendita servono collaudo con sandbox del fornitore, scelta dei prezzi, verifica contabile e fiscale e autorizzazione separata al rilascio.
