# Configuratore · Pilota installabile

> **Documento storico.** Le istruzioni si riferiscono al pilota UI 1.
> Per installare il pacchetto corrente consulta la [guida al configuratore](configuratore.md).

Il [pilota della fase 2](piano-implementazione-configuratore.md) aggiunge un’anteprima alla scheda di un prodotto con varianti e alla pagina **Moduli**. Il numero di versione è visibile in entrambe le schermate. **Dettagli → Aggiorna** ricarica i dati. Il negozio continua a vendere singole varianti con il carrello ordinario. Per i preventivi, i codici di stampa e i prezzi personalizzati serve ancora il motore integrato.

## Preparare il pacchetto

Compilare prima una base che includa il nuovo identificatore in shop, amministrazione, supervisore e CLI. In seguito si possono aggiornare le due interfacce del pilota senza ricompilare la base. Il comando usa le dipendenze npm del progetto e una chiave Ed25519 esterna alla repository.

```bash
PILOT_ONLY=true ./scripts/build-configurator.sh 1.0.0 /percorso/privata.pem /percorso/output linux arm64
PILOT_ONLY=true ./scripts/build-configurator.sh 1.1.0 /percorso/privata.pem /percorso/output linux arm64
```

Omettendo sistema e architettura si ottiene il pacchetto per la macchina di compilazione. Eseguire le build in sequenza nello stesso albero di lavoro. Vite genera JS e CSS in `modules/product-configurator/assets`. Go li incorpora nel binario prima della firma. Distribuire il file `.rpmodule` e verificare separatamente l’impronta della chiave pubblica. Custodire la privata fuori dal server.

## Installare in collaudo

Usare `SHOP_CONFIGURATOR=absent` su entrambe le superfici. Se è attivo `embedded`, la scheda prodotto mantiene il configuratore integrato. Seguire le [istruzioni del pannello](../README.md#operazioni-dei-moduli-dal-pannello) per registro privato, firmatari e abilitazione del caricamento. Configurare il servizio con lo stesso utente, registro e percorso delle release del negozio.

```systemd
ExecCondition=/percorso/shop-module check-enabled --root /percorso/moduli --id product-configurator
ExecStart=/percorso/shop-module run --root /percorso/moduli --id product-configurator --release-root /percorso/release
```

Registrare la corrispondenza `--managed-module product-configurator=retepromo-module-configurator.service` nel supervisore oppure aggiungere la stessa coppia a `managed_modules` nel launcher. Conservare le altre unità.

1. In **Moduli** caricare la 1.0.0, controllare firmatario e versione, confermare con la password del proprietario. Abilitare il modulo installato.
2. Verificare versione e dettagli nel pannello e su un prodotto con varianti. Caricare la 1.1.0 e aggiornare le pagine. Il supervisore può riavviare i servizi.
3. Per togliere il pilota, disabilitarlo e poi rimuoverlo. Il registro conserva il binario verificato per il recupero.

Il pilota abilitato segue la politica di disponibilità dei moduli. Per impostazione iniziale un guasto può rendere negativa la sonda generale del negozio. Se si vuole mantenere il traffico durante un guasto, impostarlo come facoltativo dal pannello. Quando la richiesta arriva allo shop con socket indisponibile, la scheda continua a offrire la vendita ordinaria.

## Contratto e fiducia

Il tipo `product-extension` usa il protocollo esistente. Il controllo prima dell’attivazione verifica API, interfaccia e schema in versione 1. Il socket Unix richiede token e impronta del pacchetto. La sonda ricontrolla identità, versione e contratto. Lo shop accetta solo `pilot.js` e `pilot.css`, verifica le impronte SHA-256 e limita ciascuna risposta a 2 MiB. Gli URL includono l’impronta del pacchetto e consentono cache privata immutabile. Il percorso amministrativo richiede il permesso di lettura delle operazioni.

Il [componente di montaggio](../resources/js/components/ModuleMount.vue) passa superficie, versione, lingua, tema, modello e numero di varianti. Accetta l’azione `refresh`. La funzione restituita da `mount` smonta l’app Vue. In caso di errore di caricamento viene mostrato un avviso. Il server rende un contenitore vuoto per il pilota. Senza JavaScript il modulo di acquisto ordinario resta visibile con SSR attivo.

**Usare esclusivamente firmatari fidati.** Lo Shadow DOM isola gli stili. Il JavaScript opera con i privilegi della pagina, inclusi quelli amministrativi. Una chiave di test va usata solo in ambienti isolati.

## Ripetere le verifiche

Con PostgreSQL usa e getta, Go, Node, OpenSSL, Playwright e Chromium disponibili, impostare `PILOT_TEST_DATABASE_URL` sul database dedicato. Il test inizializza il database e ricompila gli asset locali dello shop. Lasciare libera la porta SSR 13714. Si può indicare il binario Chromium con `CHROMIUM_PATH`.

```bash
./tests/configurator-pilot.sh
```

- Il [test HTTP](../cmd/shop-release/configurator_test.go) invia pacchetti firmati e conferme agli endpoint del pannello, usa il supervisore con registro temporaneo e avvia i processi via CLI. Verifica 1.0.0 → 1.1.0, rifiuto della 1.2.0 con interfaccia 2, permanenza della 1.1.0, ripristino della 1.0.0, disabilitazione e rimozione. Con socket spento verifica lo stato indisponibile e aggiunge una variante al carrello.
- [Chromium](../tests/configurator-pilot.mjs) usa le risposte salvate dal test con il renderer SSR compilato. Verifica cache, sostituzione delle due interfacce, aggiornamento parziale Inertia, catalogo e ritorno indietro, isolamento CSS e scheda senza JavaScript. Le impronte degli asset della base vengono confrontate alla fine.
- Il test esegue direttamente le operazioni di attivazione e ripristino del supervisore. La sequenza automatica con systemd, proxy e traffico reale resta da collaudare. La prova completa con prezzi diversi e ordini storici richiede le fasi successive.
