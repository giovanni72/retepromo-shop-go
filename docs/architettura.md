# Architettura e sviluppo delle funzioni

L’applicazione è un monolite modulare con Laravel per Go 0.4.0, Inertia 3
e Vue 3. Versioni e requisiti sono in [go.mod](../go.mod) e
[package.json](../package.json).
Il binario principale gestisce il negozio singolo oppure il centrale SaaS.
Ogni negozio gestito esegue lo stesso codice in un processo dedicato.
I pacchetti opzionali hanno eseguibili separati. La vendita ordinaria deve
funzionare anche con l’elenco dei moduli vuoto.

## Dove intervenire

| Funzione | Punti di ingresso | Verifica principale |
| --- | --- | --- |
| Vetrina o pannello | `bootstrap/surfaces.go`, `routes/`, `handlers/`, `resources/js/pages/` | Utente, permesso, risposta HTTP e dati Inertia della superficie corretta |
| Regola commerciale comune | Dominio esistente in `support/`, modelli e migrazioni | Stesso risultato da tutti i percorsi che applicano la regola |
| Operazione asincrona | `jobs/`, `commands/schedule.go`, registrazione in `bootstrap/app.go` | Ripresa dopo interruzione e assenza di effetti duplicati |
| Funzione opzionale | `modules/`, contratti in `internal/`, collegamento in `services/` | Negozio senza modulo, con modulo attivo e con servizio indisponibile |
| Gestione dei negozi | `handlers/admin/shops/`, `internal/shops/`, `network.go` | Operazione riservata al centrale, isolamento degli altri domini |

Vetrina e pannello condividono il database del negozio. Usano provider di
autenticazione e cookie distinti. Le autorizzazioni delle azioni amministrative
si verificano sul server anche quando la voce di menu è nascosta.
Per ordini e carrello, riutilizzare le operazioni in `support/checkout` e
`support/cart`. Conservare le verifiche di revisione e le transazioni quando
più utenti possono modificare gli stessi dati.

## Validazione dei moduli

Per consultare le guide di Laravel corrispondenti a `go.mod`, dalla radice
eseguire `bash .agents/skills/writing-laravel-go-apps/scripts/docs-path.sh`.
Le guide `validation.md` e `inertia.md` descrivono Precognition e i form HTML.

Il form prodotto verifica nel browser formato e campi obbligatori e usa
Precognition per i controlli server su modello e slug. Le rotte di verifica
coprono anche registrazione, clienti, coupon e indirizzi, secondo i rispettivi
campi e permessi. Vedi le [rotte del pannello](../routes/admin_catalog.go)
e le [rotte della vetrina](../routes/shop.go).

La [superficie amministrativa](../bootstrap/surfaces.go) inoltra le richieste
Precognition al pannello. I controlli parziali riusano le regole del form
senza eseguire il salvataggio. L’invio finale valida l’intero modulo nel
server. Per la copertura di un form verificare i campi parziali, l’invio
completo e il percorso HTML con SSR dove previsto.

## Dati e processi

Le migrazioni in `database/migrations` riguardano il centrale e i singoli negozi.
Il registro della rete segue una sequenza separata in `internal/shops/registry.go`.
Per una modifica allo schema verificare sia un database nuovo sia l’aggiornamento
di uno esistente. Il percorso di aggiornamento dei negozi passa da
`network_upgrade.go` e `support/operations/upgrades.go`. Il dump prima della
migrazione copre il database. Per i media e l’archivio condiviso serve una
[copia coordinata](../README.md#backup-e-ripristino).

Il centrale mantiene l’esclusiva sul registro PostgreSQL. Il modello attuale
prevede un solo centrale attivo. Un secondo processo web SaaS sullo stesso
registro viene rifiutato. Prima di aumentare il numero di negozi verificare il
[budget delle connessioni](negozi.md#prestazioni-per-dominio). Con i valori
predefiniti ogni negozio aggiunge un massimo configurato di 13 connessioni
(4 vetrina, 4 pannello, 4 worker e 1 gestione), oltre ai costi comuni della rete.

Nel processo figlio, `shop_runtime.go` avvia il worker su `default` e aggiunge
`koala` se abilitato. Una coda dedicata richiede un consumatore anche nei negozi
gestiti. Per lo scheduler dei negozi usare il contesto dell’applicazione,
come per `media:prune` in `commands/schedule.go`. Un sottoprocesso CLI che
eredita l’ambiente del centrale può operare sul database sbagliato.

## Documenti commerciali

La base genera i PDF in Go. [support/documents](../support/documents) prepara
righe e intestazione, [internal/shopdoc](../internal/shopdoc) cura l’impaginazione
in italiano o inglese. Il configuratore aggiunge i dati delle lavorazioni.
Per preventivo e carrello il server verifica la quotazione al momento della
richiesta. Per gli ordini usa i dati salvati nella revisione richiesta.
Logo, recapiti e miniature locali disponibili possono cambiare tra ristampe.

[handlers/orderdocuments](../handlers/orderdocuments) distingue pannello,
account e sessione ospite. Il cliente può accedere solo agli allegati condivisi
della revisione corrente del proprio ordine. La [migrazione 132](../database/migrations/2026_12_19_000132_order_documents.go)
crea `shop_order_documents` in ogni database del negozio. I PDF caricati
occupano spazio in PostgreSQL e nei relativi backup. I controlli su nome,
dimensione, estensione e delimitatori del PDF non includono una scansione antivirus.

## Estendere i moduli

Il registro in `internal/shopmodules/bundle.go` alimenta l’inventario iniziale,
le etichette delle pagine Moduli e Negozi e la validazione delle selezioni.
Una nuova voce estende il limite delle variazioni ammesse in un salvataggio.
Non sono ammesse selezioni duplicate, sconosciute o contraddittorie.

1. Registrare identificatore, nome, capacità e possibilità di condivisione.
   Definire il contratto e collegare il client in `services/services.go`.
   Verificare il comportamento con modulo assente, disabilitato o irraggiungibile.
2. Creazione, modifica e attivazione del Catalogo centrale usano `CanShare`.
   La disponibilità viene ricontrollata al salvataggio. Stripe e PayPal sono assegnabili senza chiavi. Il nodo avvia ciascun gateway solo con le credenziali del negozio. Vedi [gestione dei conti](pagamenti-proprietario.md).
   I gateway generici `payment-*` del centrale restano esclusi dai negozi gestiti.
3. Per descrizioni, icone e azioni specifiche estendere
   `resources/js/components/admin/moduleInfo.ts`. Un nuovo modulo senza
   scheda dedicata usa il nome del registro e una descrizione generica.
4. Verificare i file e i socket esposti in `shop_process.go`. Se il modulo
   lascia operazioni in corso, definire quando la disattivazione è sicura
   in `internal/shops/manage.go` e verificare anche la rimozione globale.

## Interfaccia e gestione operativa

I composable in `resources/js/composables` separano la ricerca nelle bozze
ordine, gli errori dei moduli ordine, la navigazione fra schede prodotto,
le cartelle media e il controllo della creazione dei negozi.
[`catalogFilters.ts`](../resources/js/composables/catalogFilters.ts) gestisce
ricerca e filtri della vetrina. [`storeMoney.ts`](../resources/js/composables/storeMoney.ts)
usa la preferenza di visualizzazione prezzi del negozio. Il configuratore
gestisce la navigazione nel [pacchetto Vue](../modules/product-configurator/ui/useConfiguratorSteps.ts)
e il rendering senza JavaScript nelle [regole HTML](../modules/product-configurator/rules/native.go).

La [galleria dei componenti](../resources/js/pages/Admin/Components.vue) è
disponibile da **Utility → Componenti** con il permesso di lettura operazioni.
Per estendere una pagina amministrativa riusa i componenti condivisi.
La [guida del negozio](guida-negozio.md) documenta i percorsi disponibili agli
utenti del pannello e della vetrina.

Per distribuire i domini su più centrali indipendenti e per il ripristino
fisico di un nodo vedere la [guida operativa](rete-operativa.md).

## Collaudo

Per la suite ordinaria seguire il [collaudo isolato](negozi.md#collaudo-isolato).
Il workflow [SaaS](../.github/workflows/saas.yml) esegue controllo TypeScript,
test JavaScript, build client e SSR, analisi Go e test Go. Esegue anche le prove isolate
del Catalogo centrale, del routing TLS e del ripristino di un nodo.
Le prove dell’[isolamento Linux](negozi.md#isolamento-dei-processi-linux) e della
[migrazione del configuratore](configuratore-fase-7/README.md) hanno procedure
separate. Per modifiche a questi ambiti eseguire anche la prova pertinente.
