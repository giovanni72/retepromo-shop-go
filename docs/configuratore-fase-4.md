# Fase 4 · Interfacce installabili del configuratore

> **Documento storico.** Collaudo del pacchetto 3.0.0 e del profilo integrato
> temporaneo. Per compatibilità e HTML senza JavaScript consulta la
> [guida al configuratore](configuratore.md).

13 dicembre 2026 · Collaudo locale · [Piano](piano-implementazione-configuratore.md)

## Cosa contiene il pacchetto

Il pacchetto `product-configurator` 3.0.0 contiene le [regole](../modules/product-configurator/rules) e le [viste Vue](../modules/product-configurator/ui). Il cliente trova esempi, preventivi neutri e personalizzati, matrice varianti, posizioni illustrate, riepilogo, allegati e aggiunta al carrello. Il gestore trova anagrafiche, listini, assegnazioni, esclusioni e preferenza sugli allegati. Le immagini delle posizioni sono incorporate nel JavaScript.

La base mantiene le rotte protette, le pagine Inertia che ospitano le viste, i dati, i permessi e la vendita ordinaria. Il [componente di caricamento](../resources/js/components/ModuleView.vue) monta le viste nel browser dopo l'idratazione, con Vue e Inertia dello shop e CSS isolato in Shadow DOM. L'HTML SSR contiene il punto di montaggio. Le interfacce del pacchetto richiedono JavaScript. Il digest del manifesto identifica la versione di JS e CSS negli URL.

Prima dei salvataggi il browser verifica il digest su `current` senza cache. Se il controllo fallisce chiede di ricaricare. Il server ricontrolla `X-Configurator-Version` anche sul preventivo e risponde con HTTP 409 se il digest manca o diverge a modulo pronto. La revisione economica resta un controllo distinto.

## Compatibilità e attivazione

1. Preparare insieme base, CLI e supervisore della fase 4. Mantenere `SHOP_CONFIGURATOR=absent` durante la prima installazione su uno shop base. Su impianti esistenti pianificare il passaggio con le versioni abbinate. Il pacchetto 2.0.0 ha UI 1 e non abilita i preventivi della nuova base. La base di fase 3 non accetta UI 2.
2. Generare il pacchetto con `./scripts/build-configurator.sh 3.0.0 "$CHIAVE" "$DESTINAZIONE" linux arm64` usando una chiave Ed25519 autorizzata. Registrare la chiave pubblica attendibile, installare dal pannello Moduli e abilitare. Usare le chiavi di prova solo in ambienti isolati.
3. Impostare `SHOP_CONFIGURATOR=module` per negozio e amministrazione, riavviare e verificare motore, listino e preventivo. Il contratto richiede UI 2, regole 1, API 1 e schema 1. Per tornare alla fase 3 ripristinare insieme base, gestore e modulo compatibili.
4. Per il profilo temporaneo integrato compilare prima la UI completa con `npm run build:configurator` senza `PILOT_ONLY`, poi lo shop con `go build -tags configurator_embedded .`. La sola variabile `SHOP_CONFIGURATOR=embedded` sul binario standard restituisce stato incompatibile.

## Verifiche ripetibili

- [Build indipendente](../tests/configurator-base.sh) con `./tests/configurator-base.sh`. In una copia temporanea senza pacchetti né sorgenti del configuratore esegue typecheck, build cliente e SSR, compilazione dello shop e dei tre strumenti di gestione. Verifica dipendenze, stringhe e mappe sorgente. Ripete la build frontend nella stessa cartella con i sorgenti ripristinati e confronta le impronte di tutti i file. Il confronto è passato.
- [Test di integrazione](../tests/configurator-pilot.sh) con `PILOT_TEST_DATABASE_URL` puntato a PostgreSQL usa e getta, Playwright risolvibile da Node e Chromium disponibile. Eseguire `./tests/configurator-pilot.sh`. Il test usa gli endpoint amministrativi e le funzioni del supervisore con processi reali su socket. Copre aggiornamento e ripristino delle anteprime, rifiuto della UI incompatibile, passaggio al 3.0.0 e richieste con digest errato. Controlla che gli asset base restino invariati.
- [Chromium](../tests/configurator-views.mjs) usa le sessioni dei test HTTP. Crea codice e listino, assegna il prodotto e salva la preferenza grafica separatamente. Aggiunge al carrello una fornitura neutra a 1440 px e una personalizzata a 390 px. Verifica tastiera, focus, posizione dopo Ricomincia e larghezza del wizard. Simula HTTP 409 sul controllo preventivo e verifica che nessuna scrittura parta. Il rifiuto lato server viene verificato separatamente con richieste reali.
- Passati anche `go vet ./...`, `go test -count=1 ./...`, `npm run check`, i test Node e la verifica offline prodotto e impostazioni con modulo pronto e assente. Compilato il profilo integrato. Per Linux ARM64 verificati firma, installazione, abilitazione e apertura del socket in un contenitore senza rete.

Il collaudo non ha modificato la release sulla porta 8000 né esercitato systemd. Il ciclo completo di checkout, interruzione e ripristino con carrelli esistenti è previsto nella fase 5.
