# Macrofase D · Preparazione del pilota

[Indice](README.md) · [Misure precedenti](macrofase-c.md) · 19 dicembre 2026

Le prove usano la VM Ubuntu 24.04 ARM64 di OrbStack con 17 CPU logiche, un cluster PostgreSQL 16 separato su loopback, shared_buffers 1 GiB, JIT e parallelismo della singola query disattivati. Binari Go compilati per Linux ARM64. Nessuna attivazione nella preview. Le verifiche sui commit riguardano il codice locale. Il ramo main è pubblicato senza tag e con esclusione della CI su push.

## D1 · Prima pagina del catalogo

La migrazione 000131 aggiunge un indice su stato, ordinamento, nome minuscolo e ID. In [listingPage](../../support/storefront/listing.go) il conteggio e la lettura ordinata possono usare piani distinti sullo stesso snapshot. Il conteggio esatto verifica ancora la visibilità di tutti i prodotti. Il percorso si applica alla prima pagina senza filtri, senza traduzione inglese e con tabella dei colori vuota. Negli altri casi si conserva la selezione materializzata che condivide il lavoro con le faccette. Un solo colore registrato esclude l'ottimizzazione per quel catalogo.

**Audit.** Passati 18 test di vetrina su Ubuntu, inclusa la nuova regressione su ordinamento, parità, bozza esclusa, totale e pagina oltre il limite. Con auto_explain su 10.000 prodotti il ramo ordinato ha letto 21 righe tramite catalog_products_public_order. L'indice aggiunge costi di spazio e scrittura. La migrazione va pianificata con scritture ferme su ogni database. Prima dell'attivazione verificare la compatibilità del binario di rientro con la nuova migrazione secondo la [procedura B](consolidamento.md).
