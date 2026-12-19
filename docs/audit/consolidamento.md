# Macrofase B · Consolidamento del 19 dicembre 2026

[Indice](README.md) · [Registro iniziale](registro-anomalie.md)

I rapporti della macrofase A descrivono il commit 3d0306d. Le verifiche seguenti riguardano il codice aggiornato e gli script di collaudo. Nessun aggiornamento della preview o dei negozi esistenti.

| Passaggio | Rilievo | Verifica e perimetro |
|---|---|---|
| B1 · 71c47de | AUD-06-01 | Compilazione base senza sorgenti premium, confronto degli asset, ciclo pilota SSR e cache, revisione ordine e sospensione dei mockup superati |
| B2 · 78e22a0 | AUD-04-01 | Piano, 21 migrazioni e confronto di ordini, allegati, prezzi e combinazioni superati prima delle nuove vendite |
| B3 · 70ce722 | AUD-12-01 | Rifiuto preventivo di 819d043 e rientro verificato su 3d0306d, conservando il modulo installato e gli acquisti successivi |
| B4 · 1480a2b | AUD-09-01 | Quattro casi Chromium superati. Test HTTP di lettura, scrittura e indisponibilità dei listini superati |
| B5 · 805233d | AUD-10-01 | Anomalia riprodotta in inglese. Carrello, minicarrello e checkout verificati in entrambe le lingue con quattro pezzi da 7 € e coupon escluso |
| B6 · [workflow SaaS](../../.github/workflows/saas.yml) | AUD-11-01 | Compilazione indipendente, browser e migrazione integrati nel job configurator. Verifica locale distinta dalla prima esecuzione remota |

## Modulo e negozio

Il [configuratore](../configuratore.md) fornisce l’interfaccia amministrativa e le regole dei mockup. Il negozio gestisce accessi, proposte e allegati nel proprio database. TestOrderMockupReview comprende anche un pacchetto v1 simulato che non conosce l’operazione, limiti personalizzati e una risposta incompleta. La prova pilota utilizza una porta SSR assegnata dal sistema. Il servizio ordinario conserva la configurazione precedente.

## Rientro con dati aggiornati

| Passaggio | Ordini | Lordo | Grafiche | Stock |
|---|---:|---:|---:|---:|
| Storico | 1 | 620 € | 1 | 550 |
| Candidato dopo la migrazione e due nuovi acquisti | 3 | 1.780 € | 2 | 450 |
| Rientro compatibile e quarto acquisto | 4 | 2.320 € | 2 | 400 |

Il confronto finale ha conservato le impronte delle righe precedenti, 122 combinazioni e 1.220 prezzi. Il confronto tra schemi tratta la colonna list_id assente come valore nullo e rileva un eventuale valore assegnato. Il vecchio motore integrato resta incompatibile con il nuovo schema. La procedura è valida per la coppia provata e richiede una nuova verifica quando cambia lo schema.

## Ripetibilità e limiti

Il job del configuratore usa lo storico Git completo e Playwright 1.61.1. La sequenza locale parte da un clone pulito con npm ci e Chromium già disponibile. Come controllo negativo, lo script browser precedente fallisce sulla voce Listini usando le stesse pagine di prova. Il job Ubuntu su GitHub e l’installazione delle sue dipendenze di sistema richiedono un’esecuzione remota per essere attestati.

Rimangono i [collaudi estesi](stato-avanzamento.md) relativi alla capacità della VPS, al provider di pagamento esterno, al recupero fuori nodo e alle verifiche complete di accessibilità. Nessuno di questi è sostituito dalle prove di regressione.

## Controlli finali in locale

Sul codice applicativo a 805233d sono passati la suite Go completa con 29
pacchetti di test, go vet, i 34 test Node, i controlli frontend, le build SSR e
configuratore e il race detector mirato a mockup, permessi dei listini e
sconti di gruppo. Le verifiche condizionali della suite Go richiedono i
laboratori dedicati. I risultati di questa pagina non includono una nuova
misurazione della copertura.
