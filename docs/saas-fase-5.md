# Fase 5 · Prezzi, disponibilità e ordini

## Configurazione per negozio

Eseguire la migrazione 110 anche in modalità singola. In modalità SaaS usare la manutenzione e `tenant:migrate ID` per ogni negozio esistente. L'operazione prepara anche le tabelle locali delle regole. Gli ordini precedenti conservano importi e stato. Per offerte già presenti al primo aggiornamento salvare le regole e completare la sincronizzazione prima della riapertura.

In **Catalogo fornitori → Prezzi di vendita**, chi ha `products.write` sceglie la modalità automatica o con approvazione per il fornitore visualizzato. Il salvataggio sostituisce le regole del negozio con controllo della versione. La prima soglia è 1, le successive crescenti. Usare il codice del fornitore e gli ID locali per gli altri ambiti. Salvare di nuovo per forzare un ricalcolo dopo modifiche locali a classe IVA, categoria o marchio. Il [worker dedicato](saas-fase-4.md) elabora le pagine consecutive. In alternativa usare lo scheduler o più esecuzioni di `tenant:reconcile ID` da 100 articoli per fornitore. Attendere il completamento prima della pubblicazione.

Il prezzo Koala è trattato come costo netto. I listini di vendita netti facoltativi sono mappe di stringhe decimali `list_prices` e `variant_list_prices` nel feed centrale, indicizzate dagli ID originali. Se manca il riferimento, la valuta differisce o il prezzo IVA inclusa richiede una classe ancora assente, la proposta resta in attesa. Nessuna conversione valutaria. La disponibilità è quella dichiarata dal fornitore alla pubblicazione della revisione UTC, senza prenotazione.

Si applica la prima regola corrispondente in ordine di priorità. Variante manuale a prezzo fisso, variante, prodotto, categoria principale, marchio, fornitore, negozio. Si sommano le quantità del prodotto tra varianti. Il prezzo viene arrotondato una volta, poi si applicano le condizioni del gruppo e il motore esistente per IVA, promozioni e stampa. Il controllo sottocosto riguarda il listino del negozio prima di sconti cliente e coupon. Il commerciante deve tenerne conto quando imposta le promozioni.

Una proposta in revisione conserva i precedenti prezzi sicuri. Se il costo aumenta oltre il prezzo applicato anche per una sola soglia, la scheda torna in bozza. Approvare il nuovo prezzo e ripubblicare. I prezzi manuali preesistenti restano invariati. Per gestire direttamente stock e varianti scollegare la scheda.

## Ordini

Anche una sola riga collegata richiede conferma per l'intero ordine. Il negoziante provvede all'acquisto e conferma dal dettaglio con `orders.write`. La conferma registra operatore, ora e revisione. Una nuova revisione commerciale con offerte comuni la richiede nuovamente. Il cliente può tornare alla ricevuta nella stessa sessione ospite o nel proprio account. L'avviso di disponibilità al cliente resta a carico del negoziante. La finestra di pagamento online di due ore parte alla conferma. Nessuna chiamata a gateway reali durante il collaudo.

## Audit del 14 dicembre 2026

- Verificati arrotondamento, scaglioni, precedenza, importi mancanti, IVA inclusa, accesso ai costi, selezione, disponibilità, revisione e incassi. Corretti i percorsi di modifica diretta dei prezzi e delle scorte, il riutilizzo di anteprime obsolete, la sospensione dopo aumento costo e la finestra del pagamento. Controllati anche worker, accesso ospite, bonifici, ricevute, operazioni manuali e annullamenti.
- `bash scripts/test-platform.sh` con PostgreSQL 17 e race detector. Stessa variante a 9, 15 e 17 euro netti in tre database. Il primo negozio approva esplicitamente il sottocosto, il secondo è automatico e il terzo sconta il listino da 20 euro. A 10 pezzi l'anteprima HTTP e il carrello danno 12,30 euro netti per pezzo. Un aumento del costo da 11,50 a 16 euro blocca la precedente offerta del secondo negozio. Prove con sorgente Koala simulata e database reali effimeri.
- Suite Go e vet, prove HTTP sugli incassi manuali e online con gateway simulato, controllo tipi e lint Vue e build SSR. La build verifica la compilazione. Il collaudo del cluster SSR sotto carico rimane nella fase 8.

## Aggiornamenti del fornitore su tre negozi

Se il fornitore annulla un aumento prima che il negoziante accetti la proposta, la revisione si chiude automaticamente quando il prezzo in uso e tutti gli scaglioni coincidono con la nuova proposta sicura. Le eccezioni sottocosto restano legate alla revisione e alla firma approvate. Una scheda già sospesa resta in bozza anche al rientro del costo o del prodotto. Il negoziante decide quando ripubblicarla.

Le esclusioni del negoziante restano associate all'identificativo della variante anche durante un ritiro temporaneo. Una variante esclusa con prezzo rischioso resta bloccata senza sospendere le altre taglie attive.

Per ripetere la prova eseguire `scripts/test-supplier-sync.sh 1000` con Docker. Senza argomento esegue solo i casi funzionali. Usa un feed Koala simulato, PostgreSQL 17 isolato, tre database negozio e il worker di sincronizzazione. La misura da 1.000 prodotti qui sotto precede il worker e usa la riconciliazione in sequenza. Per i risultati successivi vedi il [confronto dei carichi](saas-fase-8/sincronizzazione.md). Sono esclusi rete esterna, immagini, attese dello scheduler e SSR.

Misura locale del 14 dicembre 2026 con limite di 4 CPU e 4 GiB, 1.000 prodotti e 4.000 varianti per negozio. La prova verifica quantità di righe, revisioni e prezzi locali dopo entrambe le operazioni.

| Operazione | Import centrale | Sincronizzazione complessiva dei tre negozi | Crescita cumulativa DB centrale | Crescita cumulativa dei tre DB negozio |
| --- | ---: | ---: | ---: | ---: |
| Primo caricamento | 0,091 s | 9,23 s | 2,6 MiB | 41,3 MiB |
| Aggiornamento di tutti i costi | 0,057 s | 12,03 s | 5,2 MiB | 66,8 MiB |

Picco del container di 448 MiB, comprensivo di processo Go, PostgreSQL e cache. La crescita misurata con `pg_database_size` include lo spazio riutilizzabile da PostgreSQL. Questi valori descrivono una singola esecuzione locale e non stimano il fabbisogno complessivo della VPS.
