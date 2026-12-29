# Multilingua IT/EN

## Fase 1 — Inventario e compatibilità

Eseguire dalla radice con Python 3 e Git, su sorgenti tracciate.

```sh
python3 scripts/translation_inventory.py > /tmp/translation-inventory.json
go test ./tests/feature -run 'Language|English|AdminAccessForms|CustomerAuth|EmailTemplate|ShopSEO|RegistrationPrecognition|Login|Password|Verif'
```

Sul commit 6dbf119 la scansione rileva 1063 chiavi inglesi, 244 ripetute e 22 con varianti italiane. Per esempio Shipping indica Spedizione, Consegna o Spedizioni. Prima della conversione scegliere una formulazione univoca o mantenere la coppia contestuale. Il rapporto elenca file e riga per coppie, candidati italiani e migrazioni. È una ricerca euristica su righe singole, con possibili omissioni (testi dinamici e multilinea) e falsi positivi. Esaminare anche i template e le condizioni dirette sulla lingua.

| Area | Origine e invarianti |
| --- | --- |
| Vetrina | store_identity e locale_revision, lingua principale senza prefisso, prefissi storici, URL firmati e redirect Inertia in support/storefront/policy.go |
| Amministrazione | admin_locale del profilo con sessione valida, altrimenti cookie retepromo_admin_locale. Indipendente dalla vetrina |
| Vue e SSR | bootstrap/surfaces.go condivide storeLanguages, storeLocale e adminLocale. Verificare anche HTML iniziale, canonical, hreflang, sitemap e cambio lingua |
| Contenuti | Conservare nel DB prodotti, opzioni, gruppi, pagine, banner, popup, metodi di checkout e stati ordine. Consultare schema nel rapporto |
| Ordini e code | support/checkout/receipts.go usa snapshot e payload per destinatario e lingua. Conservare il contesto dei pagamenti, dei reinvii e delle anteprime |
| Moduli | Il configuratore usa la lingua nel contratto, nelle regole e nella UI separata. Controllare anche Koala, catalogo centrale e pagamenti prima di convertire i relativi testi |

TestLanguageIsolationAcrossAdminAndStorefront incrocia le quattro configurazioni della vetrina con le due lingue del login amministrativo. Gli altri test coprono profili, verifica email, carrello, checkout, SEO e anteprime. Nessuna modifica allo schema.

Riferimento locale prima della migrazione sulla preview 312. Cinque GET consecutivi su demo.localhost:8000/ hanno restituito 78 994 byte, mediana 16,2 ms. Con du -sk, public/build occupava 2812 KiB e bootstrap/ssr 15844 KiB. I tempi dipendono dal carico e includono il gateway.

## Fase 2 — Contesto nativo

Le opzioni comuni registrano lang.Files anche per QueueWorkerOptions. APP_LOCALE vale it in assenza di configurazione. Lasciare APP_FALLBACK_LOCALE a en (default Laravel) per usare il testo inglese in assenza di traduzione. Non modificare la configurazione globale durante una richiesta.

La vetrina sceglie la lingua in shoplocale.With dopo la lettura dell’identità. Il pannello la imposta in adminlocale.With dopo la sessione, normalizzando i cookie sconosciuti a it. Entrambi chiamano lang.WithLocale, mantenendo gli helper precedenti. Inertia espone lang.Locale. I job Laravel ricevono il contesto della richiesta al dispatch. Le ricevute applicative conservano la lingua nel payload indipendente. Per i servizi senza contesto Laravel mantenere gli helper esistenti.

Verificati con go vet e test mirati il contratto HTTP IT/EN e due contesti concorrenti derivati dal worker (TestWorkerLanguageContextsAreIndependent). Il test del worker controlla dizionari e isolamento in memoria, senza invii esterni.

## Fase 3 — Validazione e accesso

Il catalogo italiano include i 152 messaggi pubblicati con `go run . lang:publish it` sulla 0.5.0, etichette e testi di accesso. Le chiavi sono le frasi inglesi esatte. Conservare segnaposto come `:attribute`, `:max` e `:seconds`. Le regole Laravel traducono anche le etichette dei campi, mentre i messaggi applicativi usano lang.Get. I nomi JSON e gli status HTTP restano invariati. Per gli errori interni JSON resta la risposta generica Server Error.

L’accesso cliente e amministratore, il recupero assistito, la registrazione, la verifica e il cambio credenziali usano il dizionario. Il reinvio di attivazione ora traduce anche email assente o non valida. Un modulo Inertia scaduto riceve un redirect 303 con messaggio nella lingua della vetrina o del cookie amministrativo, disponibile prima della sessione autenticata. Senza Inertia permane il 403.

Per il collaudo aggiungere al filtro di fase 1 i casi ActivationResend, ExpiredInertia, AdminAccount, Assisted e CustomerChanges. Verificare che Precognition non crei utenti e che gli errori rimangano associati ai campi originali. I testi dei template email e i contenuti del negozio sono indipendenti.

## Fase 4 — Dizionari condivisi

Modificare i JSON in `resources/translations/`. Ogni chiave è il testo inglese, il valore è il testo italiano. Per un plurale usare la chiave inglese plurale e le forme one e other di entrambe le lingue, come in common.json. Il catalogo iniziale comprende 226 voci per lingua. common raccoglie i testi comuni, login i due accessi, account e validation i messaggi del backend. Non inserire dati dei negozi nei file distribuiti.

```sh
npm run translations
npm run check
npm run types:check
python3 -B scripts/test_translations.py
node --test tests/*.test.mjs
npm run build:ssr
go test ./...
```

La generazione usa Python 3 senza dipendenze esterne. Salvare su Git anche lang/it.json e lang/en.json generati, incorporati da Go. Le build client e SSR li aggiornano prima di Vite. Con il solo backend o in sviluppo, rigenerare e riavviare Go quando si modificano i dizionari. Dopo un aggiornamento Laravel eseguire lang:publish it su un checkout pulito e trasferire le nuove chiavi nelle sorgenti di area prima di rigenerare.

Il controllo translations:check verifica allineamento, duplicati anche tra aree, traduzioni vuote, segnaposto, plurali e chiavi letterali o costanti delle chiamate lang.Get nelle cartelle bootstrap, handlers, support e mails. Rifiuta i messaggi diretti in Invalid, Add, toast e avvisi With. Le coppie letterali italiano e inglese dei componenti Vue devono essere registrate in locales/pairs.json, altrimenti le altre lingue mostrano l’italiano. Rifiuta anche le etichette italiane già presenti nei dizionari quando sono scritte direttamente in attributi, proprietà label e nodi dei componenti. Restano da esaminare manualmente chiavi dinamiche, coppie salvate in costanti e frasi italiane non ancora registrate. Le costanti condivise usano interfaceText con un getter, così l’etichetta segue la lingua corrente. Gli avvisi delle importazioni Koala restano salvati in italiano e catalogimport.Problem li traduce in lettura: una nuova frase va aggiunta anche in support/catalogimport/problems.go. Il controllo dei tipi Vue verifica le chiavi del dizionario importato.

Vue importa common e solo le aree richieste dal componente. Le due pagine di login passano loginMessages a useAdminLanguage o useStoreLanguage. Il traduttore legge la lingua reattiva per ogni chiamata, senza stato SSR globale o nuovi dati Inertia. Esempi con il composable vetrina:

```ts
const { text, choice } = useStoreLanguage(loginMessages);
text('Sign in');
text('Welcome, :name!', { name: 'Ada' });
choice(':count products', 2);
text('Consegna', 'Shipping');
```

Usare parametri con nomi identici e nella stessa grafia in entrambi i testi. Per Go usare lang.Get e lang.Choice. Il supporto Vue copre i conteggi interi non negativi IT/EN. Il vecchio formato resta valido anche quando due contesti usano la stessa frase inglese. I moduli autonomi conservano i propri asset.

Dimensioni locali dopo la build SSR con du -sk, 2824 KiB per public/build e 15856 KiB per bootstrap/ssr. I test Vue verificano cambio lingua, compatibilità, interpolazione e rendering concorrente. Ripetere sulla preview le richieste alla home e ai login con verifica della lingua e degli asset caricati.

## Fase 5 — Amministrazione

La lingua del profilo o del cookie guida le etichette del pannello centrale e dei negozi. I messaggi Go sono in administration.json. I componenti usano useInterfaceLanguage e i cataloghi locali in resources/translations/ui, separati per pannello, catalogo, contenuti, clienti, ordini e impostazioni. Il controllo translations:check valida anche i file UI. In caso di omonimia usare una chiave distinta e un oggetto con it ed en espliciti. Le chiavi contestuali non vanno visualizzate.

Il passaggio riguarda testi e validazioni. I valori dei form, le autorizzazioni e le rotte rimangono invariati. I contenuti editoriali, inclusi i capitoli della guida operativa, conservano il testo originale. La prima stesura inglese delle stringhe prima disponibili solo in italiano è stata assistita da un modello locale, con correzioni terminologiche su ordini, piani, imposte e operazioni sui moduli. Resta utile una revisione editoriale dei testi lunghi e dei messaggi dinamici.

Per verificare le autorizzazioni e il cambio lingua usare i test AdminAccessForms, AdminAccount, AdminModule e AdminLanguageValidationFollowsProfile. Quest’ultimo effettua il login prima di cambiare lingua per rileggere il profilo aggiornato a ogni richiesta. Controllare anche tests/translations.test.mjs per le omonimie. Eseguiti suite Go breve, test mirati, controlli Vue, test Node e build SSR.

## Fase 6 — Vetrina

Le pagine pubbliche, l’area cliente, gli errori, il carrello e il checkout usano storefront.json sul server e ui/shop.json e ui/errors.json nei componenti. Il traduttore legge la lingua della richiesta anche in SSR. Gli URL pubblicati, le regole fiscali, le traduzioni dei contenuti inseriti dal negozio e la scelta della lingua dell’ordine seguono i flussi già presenti.

La generazione autonoma dei PDF mantiene shoplocale.Text perché può essere invocata senza un’app Laravel. Anche i messaggi dinamici del configuratore mantengono la coppia di testi del modulo. Per verificare eseguire TestCommercialAmounts, la suite feature e tests/translations.test.mjs. L’audit ha corretto il passaggio del traduttore alla validazione dell’indirizzo e ripristinato la compatibilità dei PDF.

## Fase 7 — Email e notifiche

Il contesto Laravel di ogni messaggio usa la lingua del destinatario memorizzata nel payload. Restano compatibili Locale, il flag English delle email di autenticazione e il valore predefinito italiano per i vecchi job. Le email di prova SMTP continuano a trasportare il risultato già renderizzato. I testi di stato configurati dal negozio rimangono invariati.

Il catalogo emails.json raccoglie oggetti, azioni, riepiloghi e testi del layout. Per la stessa chiave inglese con significati diversi il generatore accetta una voce contestuale con it ed en espliciti. Conservare spazi, ritorni a capo e parametri di formato durante le modifiche.

L’audit ha confrontato prima e dopo le 36 risposte del renderer di anteprima con il medesimo negozio di prova. Oggetto, HTML e testo coincidono. TestMailUsesRecipientLanguageAcrossJobs copre il riuso del contesto, la lingua assente e quella sconosciuta. Eseguiti anche i test mirati degli ordini, delle notifiche, delle credenziali, dei mockup e di SMTP.

## Fase 8 — Moduli

Il configuratore incorpora ui/configurator.json nelle build del pannello e della vetrina. Il wizard e gli input quantità mantengono la lingua esplicita ricevuta dal componente padre. Le altre viste leggono le proprietà Inertia della superficie che ospita il modulo. I mockup usano configurator.json sul server e la lingua di ciascun destinatario per le comunicazioni.

Le interfacce di Koala e del catalogo centrale usano i dizionari amministrativi dell’app. Le pagine di pagamento Stripe e PayPal usano quelli di vetrina e ordini. Identificatori, contratti dei worker, dati importati e risposte dei provider restano invariati. Per aggiornare queste interfacce basta distribuire la base. Per il configuratore occorre anche il pacchetto firmato 4.8.4 sui nodi dove è installato, conservando abilitazione e configurazione.

La suite Go completa include la rete SaaS. Verificati anche go vet, route:list, gli script test-central-module.sh e test-koala-module.sh, i controlli Vue, la build SSR e 56 test Node. Il test di separazione delle lingue dei moduli copre il cambio indipendente tra amministrazione e cliente. L’audit ha corretto la terminologia inglese dei listini, degli scaglioni e degli impianti. Le frasi dinamiche ancora in coppia IT/EN restano supportate.

## Fase 9 — Lingue della vetrina

In Impostazioni → Vetrina selezionare le lingue, ordinarle con Sposta su e scegliere la principale. La prima configurazione mantiene IT/EN. Francese, tedesco e spagnolo sono facoltativi e hanno un dizionario iniziale parziale. Le voci mancanti usano l’italiano. La lingua amministrativa resta indipendente e disponibile in IT/EN.

Il registro è in resources/translations/locales/registry.json. Ogni codice usa due lettere minuscole e deve avere un dizionario. Registrare il dizionario anche nel traduttore Vue, eseguire npm run translations e ricostruire base e configuratore. La migrazione 148 copia le lingue esistenti in language_order, conserva i flag e memorizza i prefissi pubblicati. Nessun aggiornamento elimina testi o traduzioni. La lingua principale ha URL senza prefisso. I prefissi ritirati portano alla pagina equivalente, i prefissi mai pubblicati restituiscono 404.

Le nuove lingue usano le righe per lingua di catalog_products_translations per scheda, risultati, metadati e carrello. Il catalogo centrale copia le traduzioni aggiuntive all’importazione. La sincronizzazione facoltativa confronta i valori con l’ultima base importata e conserva modifiche locali e righe assenti alla fonte. Pagine editoriali, tassonomie, varianti e altri campi ancora bilingui mantengono il fallback esistente. Gli ordini conservano la lingua scelta. I gateway con contratto IT/EN e il configuratore nativo usano il codice compatibile.

Verificati aggiornamento concorrente, URL con query, lingua principale aggiuntiva, prefissi precedenti, isolamento e sincronizzazione tramite test Go e scripts/test-central-module.sh. L’audit ha corretto il tipo del parametro SQL per i prefissi, il selettore pubblico, la conservazione delle lingue nelle impostazioni generali e i tipi dei componenti Vue.

## Fase 10 — Lingue e traduzioni

Aprire Impostazioni → Lingue e traduzioni (`/admin/settings/translations`) nel centrale o nel negozio. Selezionare lingua e area anche prima di abilitare la lingua in vetrina. La copertura conta le chiavi modificabili con un testo esplicito o una personalizzazione. Il fallback italiano non fa avanzare la percentuale delle lingue aggiuntive.

1. Cercare una chiave o filtrare le voci mancanti o personalizzate. La vetrina e i messaggi del negozio sono separati. Il configuratore usa il catalogo comune alle sue viste.
2. Cambiare il testo, mantenendo i parametri come `:value0` e `%s` e i ritorni a capo. Anteprima mostra il risultato testuale, inclusi i fallback. Le modifiche restano nella pagina fino a Pubblica.
3. Per il lavoro offline esportare JSON o CSV in UTF-8. Il CSV usa le colonne locale, area, key, value, la virgola come separatore e le virgolette doppie. I campi a rischio di interpretazione come formula sono protetti con un apostrofo. Reimportare nella stessa lingua e area, al massimo 1 MiB. Le chiavi omesse conservano la bozza. Una voce vuota ripristina lo standard.
4. Per annullare una personalizzazione usare Ripristina originale e pubblicare. Per tornare a un insieme precedente aprire una delle ultime 30 revisioni e ripubblicarla. Il controllo di versione blocca il salvataggio concorrente. Ogni pubblicazione crea una nuova revisione con autore e data.
5. Con accesso ai prodotti, Prodotti da completare elenca a pagine i testi mancanti per nome o descrizione. La scheda prodotto → Traduzioni consente di gestire nome, descrizione anche HTML e metadati SEO. Lo slug resta condiviso.

La migrazione 149 crea translation_revisions nel singolo database. Il centrale e i negozi mantengono personalizzazioni indipendenti. Per trasferirle usare i file di scambio. La lettura richiede settings.read e la pubblicazione settings.write. Solo il titolare gestisce il catalogo email e, negli ambienti non gestiti, le stringhe amministrative. L’editor copre i dizionari indicati in resources/translations/catalog.go. Le chiavi tecniche, le coppie letterali residue, i plurali e i testi delle guide restano nel codice. Il pannello amministrativo usa ancora IT/EN. Le anteprime email complete rimangono in Impostazioni → Email.

Verifiche di regressione in tests/feature/translations_test.go e tests/translations.test.mjs. L’audit ha corretto il nome riservato del campo Inertia, il collegamento ai prodotti, la gestione degli errori della scheda e la selezione delle lingue aggiuntive nelle bozze d’ordine. Le vecchie bozze conservano la lingua salvata. Chrome su dati di test isolati ha verificato la scheda traduzioni prodotto, la ricerca e l’anteprima francese.

## Fase 11 — Copertura riproducibile

Eseguire `python3 -B scripts/translation_inventory.py > /tmp/translation-inventory.json` e `python3 -B -m unittest discover -s scripts -p test_translations.py`. Il rapporto distingue le voci esplicite dalle voci ereditate per ciascuno dei 17 dizionari sorgente e per lingua. Esclude le personalizzazioni dei database. I file generati non concorrono al calcolo. Le stringhe candidate, i riferimenti mancanti, i rami linguistici e lo schema sono indizi da esaminare manualmente. Le chiamate dinamiche possono sfuggire alla scansione.

Riferimento prima del consolidamento: 42 chiavi con varianti italiane fra tutti i cataloghi, 367 righe con condizioni linguistiche, 87 righe nelle migrazioni e 1.137 possibili testi italiani. La scansione ha individuato Password, presente nei tre dizionari aggiuntivi ma assente dalla sorgente del login. Collegata la voce e rigenerati i cinque file. Nessuna voce aggiuntiva orfana dopo la correzione. Verificati anche i test Node delle traduzioni e npm run check.

## Fase 12 — Chiavi e plurali

Le varianti amministrative con lo stesso testo inglese hanno ID distinti per contesto. L’editor cerca anche il testo inglese. Lettura, storico e importazione espandono i vecchi valori condivisi dando precedenza agli ID espliciti. Esportare nuovamente dopo la prima modifica per conservare le differenze. La validazione dei parametri usa il testo originale. Vue e SSR selezionano i plurali tramite Intl.PluralRules e i cataloghi aggiuntivi generano anche le forme Laravel. Le coppie italiane e inglesi rimangono compatibili durante la conversione progressiva delle schermate.

## Fase 13 — Registro e attivazione

Il titolare apre Impostazioni → Lingue e traduzioni → Registro lingue. In centrale e nelle installazioni autonome può aggiungere un codice di due lettere con regione facoltativa (es. pt-br), nome nativo, direzione RTL e riserva it/en. I codici integrati restano immutabili. Bozza è privata, Disponibile consente la preparazione, Attiva con Vetrina abilita la selezione in Lingue attive e ordine. Sospesa blocca nuove attivazioni senza interrompere negozi e URL esistenti. Per spegnere una lingua già pubblicata, cambiare prima la principale e deselezionarla. Prefisso isolato /l/pt-br per le aggiunte secondarie, radice per la principale.

Distribuzione manuale tra ambienti e VPS con Esporta registro e Importa registro dal pannello del titolare. Trasferire solo file di provenienza verificata su canale fidato. Il file non è firmato. Confermare versione e codici, poi attivare separatamente nel negozio. Le bozze non vengono esportate. Il merge conserva le lingue assenti dal file. La revisione locale protegge da modifiche concorrenti, non garantisce la freschezza del file sorgente. Ogni richiesta usa il registro persistito nel database locale anche offline. Amministrazione, provider e contenuti con contratti bilingui restano sulle lingue supportate. Nessuna attivazione automatica.

## Fase 14 — Revisione e pubblicazione

In Impostazioni → Lingue e traduzioni scegliere lingua e area. Il filtro pagina/componente usa i riferimenti letterali rilevati da `npm run translations`. Sono indizi statici, possono includere omonimi o ignorare usi dinamici. «Senza riferimenti» richiede verifica prima di rimuovere una voce. La copertura della pagina conta testi espliciti del catalogo e personalizzazioni pubblicate. L’inventario completo dei testi diretti resta disponibile da riga di comando.

1. Filtrare e selezionare le righe. JSON e CSV esportano la selezione o, in sua assenza, i risultati. Per trasferire correzioni dal centrale scegliere le sole voci interessate e importarle nello stesso ambito e lingua. La protezione predefinita conserva personalizzazioni e modifiche locali. Controllare le differenze prima della pubblicazione.
2. «Salva bozza» conserva il lavoro personale nel database. L’anteprima su pagina reale richiede una lingua attiva, una sessione amministrativa valida con lettura e scrittura e la bozza salvata. È disponibile per vetrina, messaggi e configuratore su home, accesso, prodotti, dettaglio tramite slug e carrello. L’anteprima vale per la richiesta corrente, con cache disabilitata e noindex. Per amministrazione ed email si confrontano i testi in editor.
3. Il filtro Differenze confronta la bozza o una revisione storica con la pubblicazione corrente. Se un altro operatore ha pubblicato, riesaminare anche le voci non selezionate. La pubblicazione selettiva conserva le altre voci pubblicate e lascia in bozza le differenze residue. Senza selezione si pubblica l’intero dizionario. I ripristini di chiave, selezione o dizionario restano modifiche locali fino alla pubblicazione.
4. Per annullare una pubblicazione aprire la revisione desiderata, confrontarla e ripubblicarla come nuova revisione. Per scartare solo il lavoro personale scegliere Elimina bozza.

## Fase 15 — Lingua del pannello

Il selettore di accesso e il profilo personale offrono le cinque lingue integrate. Per le aggiunte regionali abilitare Pannello e lo stato Attiva nel registro. Il profilo autenticato prevale sul cookie di accesso. Sospensione e codici sconosciuti riportano il pannello all’italiano senza cambiare la vetrina. I dizionari amministrativi includono anche i testi di accesso. La copertura francese, tedesca e spagnola è parziale. Le voci mancanti usano la riserva e possono essere completate nell’editor. La migrazione 152 conserva la definizione del trigger di audit degli utenti durante l’ampliamento della colonna.

## Fase 16 — Catalogo e varianti

Da Lingue e traduzioni selezionare una lingua aggiuntiva e aprire Traduzioni catalogo. Filtrare per nome originale o ID. Per le specifiche i due numeri identificano prodotto e attributo. La pubblicazione è immediata per singola voce e richiede i permessi di impostazioni e del catalogo interessato. Se la riga è cambiata ricaricare prima di salvare. I campi vuoti usano il contenuto originale. I moduli italiano e inglese rimangono disponibili nelle schede originarie.

La migrazione 153 conserva i testi aggiuntivi su categorie, marchi, opzioni, valori, gruppi attributi, attributi e specifiche. I nomi tradotti sono usati da navigazione, schede, varianti e carrello. Il salvataggio delle specifiche aggiorna quelle mantenute senza eliminare le loro traduzioni. Identificatori, SKU, quantità, immagini, prezzi e collegamenti restano indipendenti dalle etichette.

## Fase 17 — Contenuti editoriali

Lingue e traduzioni → lingua aggiuntiva → Catalogo e contenuti comprende la home, le pagine informative, i banner e i popup. La home usa i permessi delle impostazioni. Gli altri contenuti richiedono anche quelli delle pagine. La pubblicazione delle traduzioni non modifica stato di pubblicazione, date, destinatari o priorità. I menu seguono il nome tradotto della pagina e lo slug resta condiviso.

La home e le pagine supportano titolo e descrizione SEO. Per le pagine si può inserire testo o HTML, con la stessa pulizia e verifica delle immagini della scheda originale. La libreria mantiene i riferimenti per singola lingua, anche dopo modifiche in italiano o inglese. I banner consentono testo alternativo e URL validato, i popup titolo e corpo. I campi vuoti riprendono il testo base. La migrazione 154 amplia la lingua dei riferimenti media e aggiunge i contenuti per lingua senza riscrivere gli originali.

## Fase 18 — Formati locali

La lingua del pannello o della vetrina seleziona il formato di numeri, importi e date per richiesta. Italiano e inglese mantengono it-IT ed en-GB. Una variante come pt-br viene normalizzata in pt-BR. Se il motore Intl non supporta la lingua, si usa la riserva configurata. Le etichette IVA dei prezzi sono nel dizionario della vetrina.

L’importo in centesimi resta intero anche oltre il limite di precisione JavaScript e per i crediti inferiori a una unità. Le valute ammesse hanno due decimali. Il formato di presentazione non cambia valuta, arrotondamenti commerciali, prezzi, dati di pagamento o formato di invio dei campi. Per le date regionali restano prioritari ordine dei campi e fuso del negozio. In caso di zona non valida il formatter regionale mostra UTC. I test includono il cambio di ora legale e le cifre arabe.

### Fase 19 — Area cliente e acquisto

Il profilo permette di salvare la lingua preferita per l'accesso diretto. I percorsi di ritorno del checkout hanno precedenza. Le etichette dei campi cliente sono nel dizionario shop. In Traduzioni → Voci si gestiscono nomi e istruzioni di consegna e pagamento e nomi degli stati con i permessi delle rispettive sezioni. La migrazione 155 conserva i valori precedenti.

La conferma registra confirmed_locale. Il campo locale conserva la convenzione precedente per le notifiche in italiano principale. Il controllo del preventivo confronta i valori originali dei testi variabili insieme a prezzi e quantità. Il test TestEnglishCheckoutKeepsGuestCartAndPaymentReturn verifica carrello condiviso, ritiro e prodotto francesi, conferma in inglese, isolamento tra browser e ritorno dal pagamento simulato.

### Fase 20 — Email e documenti commerciali

Le impostazioni delle notifiche, le anteprime e le prove SMTP accettano le lingue del registro. La migrazione 156 estende il codice senza riscrivere i messaggi in coda. Verifica e recupero password portano la lingua esplicita e leggono ancora English dai payload precedenti. Le frasi pubblicate in emails hanno precedenza. La grafica resta quella configurata.

Il PDF ordine usa la lingua registrata anche dopo la disattivazione. I PDF di preventivo e carrello usano il contesto della richiesta. Le etichette sono in storefront. Restano separati i documenti fiscali prodotti da servizi esterni e i testi liberi. Audit con anteprime dei modelli nelle cinque lingue integrate, test di coda, notifiche e importi PDF. La disponibilità delle frasi dipende dalla copertura del dizionario.

### Fase 21 — Configuratore

La migrazione 157 aggiunge i testi di tecniche, posizioni, codici e listini. Si modificano in Traduzioni → Voci con accesso prodotti. L’editor delle assegnazioni legge le etichette tradotte. I nomi originali restano nei campi di modifica anagrafica. Preventivi, esempi e carrello applicano le etichette dopo i calcoli.

Il modulo dichiara lingue e dizionario su GET /languages del socket autenticato. Il rendering HTML riceve le frasi configurator solo dopo negoziazione. Se manca il supporto invia il formato precedente con fallback IT/EN. Il test su socket e PostgreSQL confronta la revisione della stessa selezione prima e dopo la traduzione francese. Verificati anche escape nel template, controlli Vue, SSR e regressioni di stampa.

### Fase 22 — Catalogo, Koala e pagamenti

Nel negozio, dall’importazione centrale, scegliere sincronizzazione e traduzioni. La selezione vuota considera tutte le lingue di destinazione disponibili, inglese compreso. La singola lingua consente anche il ripristino esplicito, con conferma e permesso di scrittura prodotti. Le foto hanno un’opzione di ripristino separata. In modalità ordinaria i conflitti sono segnalati e l’ultima versione importata resta il riferimento. Per i testi aggiuntivi di marchi, categorie, opzioni e valori, gruppi, attributi, specifiche e stampa vengono confrontate soltanto voci già associate e corrispondenti. Nessuna nuova associazione viene dedotta dai testi. Le categorie e i marchi richiedono i rispettivi permessi di modifica. Un ripristino può quindi aggiornare anche voci condivise fra più prodotti.

Solo centrale, Importa prodotti Koala → Solo traduzioni. Leggere le lingue, associare ID sorgente e lingua di destinazione diversa dall’italiano, poi importare. Ogni richiesta legge al massimo 20 testi e aggiorna solo prodotti con ricevuta della stessa sorgente. La pagina deve restare aperta. Alla ripetizione i valori uguali, modificati localmente o senza corrispondenza vengono saltati. Nessuna richiesta FTP e nessuna modifica a listini, giacenze o immagini. Il modulo deve offrire /languages e /texts.

La migrazione 158 registra la provenienza dei testi Koala ed estende la lingua dei tentativi di pagamento. Stripe e PayPal dichiarano fr/de/es oltre a it/en, con fallback per i moduli precedenti. Stripe Elements usa la lingua del tentativo. I tentativi esistenti conservano lingua, URL e riferimento. I modelli delle notifiche di stato si completano in Traduzioni → Voci → Stati ordine con oggetto, corpo e segnaposto {ordine}, {stato}, {cliente}.

Audit con MariaDB e FTPS isolati, test di sincronizzazione selettiva e ripristino, simulatori dei pagamenti, rete SaaS, test Go, controllo tipi, lint, test JS e build SSR. Nessuna transazione reale.

### Fase 23 — SEO multilingua

In Marketing → SEO selezionare la lingua del registro. Il modello generale può escludere le schede senza nome tradotto. La lingua principale e il testo italiano originale rimangono raggiungibili. Le pagine informative aggiuntive prive di corpo tradotto non entrano nella sitemap. Le regole sono condivise tra canonical, alternate, x-default e mappe XML.

Per le cinque informative essenziali servono titolo e testo completi in ogni lingua da indicizzare. Quando manca una traduzione, la vetrina indica la lingua del testo disponibile ed esclude l’edizione incompleta dalla sitemap e dai collegamenti alle traduzioni. Nei nuovi negozi il checkout si apre separatamente per ogni lingua, appena tutte e cinque le informative sono pronte. Il pannello impedisce di perdere una traduzione già completa durante una modifica o una sostituzione di pagina.

Per un prodotto specifico si può indicare uno slug tradotto. Il campo vuoto mantiene lo slug condiviso. Gli indirizzi precedenti vengono riservati allo stesso prodotto e reindirizzati con 301 conservando la query. I percorsi operativi di configurazione restano invariati. La migrazione 159 abilita le lingue del registro e protegge le collisioni. Verificati cambio alias, esclusione, metadati social, sitemap, dati strutturati e regressioni linguistiche con test HTTP e build SSR.

### Fase 24 — Guide e sito pubblico

La guida SaaS, i passi iniziali e la guida delle directory di stampa seguono la lingua del pannello. La ricerca usa i testi tradotti e mantiene ancore e comandi di esempio originali. Nel setup si possono attivare IT, EN, FR, DE, ES e scegliere una primaria tra quelle attive. Verificato un negozio con primario francese e tedesco secondario.

Il sito RetePromo accetta ?lang=en, fr, de, es e mantiene italiano su /. Le versioni sono preparate con il listino pubblicato e con la variante di emergenza senza piani. Il simulatore mantiene i codici di calcolo e localizza le etichette. Le descrizioni editoriali personalizzate rimangono nella lingua di inserimento. La manutenzione del negozio affianca alla versione inglese un testo nella lingua integrata richiesta. La pagina tecnica del proxy resta bilingue.

Collaudo con test Go del sito e del setup, guida interattiva in Chrome, controlli Vue e SSR. Le traduzioni delle guide e del sito sono state inizialmente generate in locale e richiedono revisione editoriale madrelingua.

### Fase 25 — Dizionari e terminologia

Le tre lingue aggiuntive includono 4.112 voci ciascuna. Le traduzioni sono bozze automatiche locali con revisione mirata di termini commerciali, comandi e messaggi di validazione. Consultare `resources/translations/locales/glossary.json` per il glossario nelle cinque lingue e `pairs.json` per le coppie statiche. Le coppie sconosciute mantengono il comportamento bilingue. Le varianti del negozio hanno precedenza sui testi integrati anche nei titoli di colonna dei PDF e nel configuratore nativo.

Per aggiungere una voce aggiornare i dizionari, eseguire `python3 -B scripts/translations.py` e verificare con `python3 -B -m unittest discover -s scripts -p test_translations.py`. Il conteggio considera gli ID contestuali e i plurali espliciti. La copertura delle chiavi è completa nei cataloghi censiti. La revisione editoriale dei testi lunghi e dei contenuti liberi rimane distinta da questa misura.

Audit superato per copertura, segnaposto ordinati, isolamento degli override, test Go mirati, 63 test Node, controllo tipi, lint, SSR e build delle due interfacce del configuratore. Individuati e corretti errori nei simboli di percentuale e nelle unità.

### Fase 26 — Collaudo del multilingua

| Caso | Verifica automatizzata |
| --- | --- |
| A–F | `TestMultilingualStoreAndAdminMatrix` usa lo stesso negozio e una sessione amministrativa autenticata. Prova IT/IT, EN/IT, IT+EN/FR, FR+EN/EN, DE+IT/IT e cinque lingue/ES. Controlla login, catalogo, carrello, intestazione HTTP e preferenza dell’amministratore. |
| G | `TestEnglishCheckoutKeepsGuestCartAndPaymentReturn` disattiva EN tra pagamento e invio della ricevuta. Verifica lingua, articolo e metodo registrati prima di cambiare la lingua principale. |
| H | `TestLanguageRegistryRegional` aggiunge, pubblica e sospende una lingua regionale in un negozio esistente. |
| I | I test del catalogo condiviso controllano la conservazione delle personalizzazioni locali e il ripristino delle traduzioni centrali. |

Eseguiti `go vet ./...`, elenco rotte, `go test ./...` (33 pacchetti con test, compresa la rete SaaS), moduli isolati central-catalog e Koala con FTPS, 63 test Node, 3 test Python, controlli Vue/TypeScript e build SSR. Ripetuti i test mirati dopo la correzione dei saluti e il controllo dei plurali in tutte e cinque le lingue. Le prove di pagamento e posta usano servizi di test.

Il configuratore include solo voci comuni, di vetrina, delle coppie statiche e del modulo. Il bundle pubblico è sceso da 994 a 280 kB (89 kB gzip) e quello amministrativo da 1.353 a 639 kB (203 kB gzip). Per confrontare le preview misurare il JSON Inertia incorporato nelle pagine SSR, la memoria dei servizi e il caricamento del modulo. Sulla dev.318 il login IT occupava 2.013 byte, EN 2.016, il login amministrativo 865 e la scheda prodotto di prova 69.974. Sono misure puntuali.

### Audit multilingua 1/6 — Checkout e notifiche

Il modello di stato usa {cliente}, {ordine}, {stato}. Sono accettati anche {client}, {order}, {state}, in un solo passaggio. Per la conferma di registrazione e l'ordine vale la lingua del cliente, mantenendo la preferenza storica del negozio se lingua primaria e lingua corrente sono entrambe italiane. Gli errori di caricamento delle grafiche e di indisponibilità del pagamento online usano il dizionario della vetrina. Verifiche mirate in support/checkout/localization_test.go e nei test delle notifiche, del checkout e degli allegati.

### Audit multilingua 2/6 — Messaggi della vetrina

Le coppie statiche di registrazione, indirizzi, documenti, allegati, paginazione, popup ed errori HTTP sono indicizzate in locales/pairs.json, incluso nel configuratore. Il server risolve le validazioni dei campi cliente nel contesto della richiesta. La simulazione IT/EN nell’editor dei popup resta esplicita. Eseguire i test Node delle traduzioni e le prove Go di registrazione, indirizzi e clienti. I contenuti liberi inseriti dal negozio rimangono a cura del gestore.

### Audit multilingua 3/6 — Lessico commerciale

Esaminate le 464 righe di ui/shop.json, le 116 di storefront.json (incluse 18 nuove) e le 75 di emails.json in FR/DE/ES. Conteggio per file, con alcune chiavi condivise. Corrette anche le azioni di pagamento e uscita, stampa neutra, preventivo, ritiro, tracking, il riferimento IBAN e i codici di formato numerico. Il glossario fissa 19 voci. Verificati parametri, ritorni a capo e spazi terminali delle righe commerciali, test delle email e del checkout. Revisione assistita, senza certificazione madrelingua. Le personalizzazioni pubblicate conservano la precedenza.

### Audit multilingua 4/6 — Pannello amministrativo

Le chiavi storiche restano invariate. Per esempio, Mindful and Answers identifica ora la coppia Mittente e risposte / Sender and replies. Le voci contestuali separano il testo inglese dall’identificatore, così le personalizzazioni locali continuano ad avere precedenza. Rivisti anche stati ordine, revoche, SEO, catalogo, promozioni, errori del registro e pubblicazione. Le stringhe dinamiche della libreria media usano parametri. La conferma della lingua usa il nuovo profilo. La revisione amministrativa è mirata ai flussi segnalati, senza certificazione linguistica di ogni messaggio interno.

### Audit multilingua 5/6 — Controlli automatici

Il comando `npm run translations:check` controlla anche le chiavi UI, i parametri posizionali, i ritorni a capo dei dizionari aggiuntivi e le chiamate letterali a `web.Invalid`, `catalog.Invalid` e `inertia.Flash` per toast.

TestMultilingualCheckoutMessagesAndShipment verifica con richieste HTTP nelle cinque lingue registrazione, stesso carrello, checkout ospite, errore sui campi obbligatori e oggetto della mail di spedizione. Usa servizi locali, senza pagamenti o invii reali. Eseguire anche python3 -B scripts/test_translations.py, node --test tests/translations.test.mjs e npm run check.

### Audit multilingua 6/6 — Plurali, SEO e lettura delle revisioni

In Lingue e traduzioni → Vetrina cercare `:count products`. Le sei chiavi con suffisso [zero], [one], [two], [few], [many], [other] seguono Intl.PluralRules. Conservare il parametro :count. Per pt-br si possono pubblicare ad esempio «:count produto» e «:count produtos» nelle forme one e other. Il catalogo applica le forme pubblicate e conserva le personalizzazioni precedenti product/products in assenza delle nuove forme. Per i metadati social pt-br diventa pt_BR. Un codice senza territorio privo di mappatura non genera un territorio arbitrario.

La lettura per richiesta usa un limite di una revisione per area richiesta tramite LATERAL e la chiave primaria esistente. Nessuna cache condivisa tra negozi. L’editor mantiene l’accesso allo storico. Prova locale EXPLAIN (ANALYZE, BUFFERS) su PostgreSQL 17 isolato, 5 aree con 2.000 revisioni francesi ciascuna e valore JSON di 200 caratteri. Per le tre aree di vetrina il vecchio DISTINCT ON con filtro successivo ha impiegato 5,864 ms con 343 accessi ai buffer locali. La nuova lettura ha impiegato 0,058 ms con 9 accessi. Singola misura sintetica della query, esclusi rete e rendering.

Durante il collaudo sono stati rivisti anche i colori, i controlli dell’editor e la lingua delle email dei mockup. Verifiche con TestLanguageRegistryRegional, TestMockupMailUsesOrderLanguage e tests/translations.test.mjs. La suite Go completa, i controlli frontend, la build SSR e i test Python e Node completano l’audit.

### Messaggi di validazione e notifiche del pannello

Le 165 occorrenze censite in precedenza usano ora il catalogo della lingua attiva. Dei 155 testi distinti, 151 hanno una nuova chiave e 4 riutilizzano chiavi esistenti. In aggiunta, anche il dettaglio sul conflitto di codice modello, URL o SKU durante l’import viene tradotto. Le traduzioni coprono italiano, inglese, francese, tedesco e spagnolo.

Per aggiungere un messaggio usare `lang.Get` con il contesto della richiesta o del job. Per i messaggi dinamici tradurre il formato completo prima di chiamare `fmt.Sprintf`, mantenendo ordine e formato dei parametri, inclusi gli zeri iniziali di `%02d`. Rigenerare con `npm run translations`. Il controllo non ammette più eccezioni per le stringhe dirette, comprese quelle tra backtick. Non interpreta i messaggi composti in variabili e non valuta la qualità linguistica.

Il test `go test ./tests/feature -run TestAdminPermissionAndImportMessagesFollowProfile` cambia la lingua del profilo e verifica in tutte e cinque le lingue gli errori per un permesso sconosciuto e per un prodotto senza identificativo sorgente.
