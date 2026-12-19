# 05 · Prezzi, carrello, ordini e pagamenti

[Indice](README.md) · Test HTTP e ricalcolo indipendente dei risultati campione

Il [carrello](../../support/cart/cart.go) somma quantità per variante per verificare la disponibilità e per prodotto per determinare la fascia cliente. Controlla minimo effettivo, confezione e massimo. La tariffa fiscale calcola la riga. I coupon vengono ripartiti sugli importi ammessi. [Ordine](../../support/checkout/order.go) e movimenti di stock sono verificati in transazione.

| Caso | Calcolo di controllo in euro | Esito |
|---|---|---|
| Due varianti da due pezzi a 10 €, fascia 10% | 4 × 10 × 0,90 = 36 | 3.600 centesimi |
| Coupon da 1 € sul caso precedente | 36 − 1 = 35, con 0,50 per variante | 3.500 centesimi |
| Ricarico 10% con coupon | 4 × 10 × 1,10 − 1 = 43 | 4.300 centesimi |
| Ospite con gruppo predefinito e ricarico | 10 × 1,10 a 4 pezzi e 10 × 1,20 a 6 | 11 e 12 per pezzo |
| Merce neutra e lavorazioni A3 | 108 + 15,18 + 10,12 = 133,30 | 13.330 centesimi, inclusi 2.404 di IVA |
| Promozione merce 20% | 108 × 0,80 + 25,30 = 111,70 | 11.170 centesimi, lavorazioni invariate |

Fonti eseguite · [gruppi e ricarichi](../../tests/feature/customer_groups_test.go) righe 61–224, [personalizzazioni](../../tests/feature/product_customizations_test.go) righe 138–357. Lo stesso test sul configuratore verifica 16.210 centesimi tra checkout e ordine dopo ulteriori operazioni. Sono stati controllati anche scaglioni estremi, esclusioni per prodotto e codice, ricalcolo per paese e segnalazione del prezzo cambiato.

[price-display.test.mjs](../../tests/price-display.test.mjs) distingue visualizzazione netto, lordo ed entrambe le cifre. Il test impostazioni salva inserimento escluso e visualizzazione doppia. Queste opzioni sono distinte dal criterio di inserimento fiscale.

**Controlli finali.** Passano TestCheckoutOrderRechecksTotalAndCommitsOnlyOnce, TestOnlineCheckoutReconcilesVerifiedPaymentsAndReleasesExpiredStock, TestStripeRefundUsesKnownIntentAmountAndIdempotencyKey e TestStripeRejectsPaidCheckoutWithoutMatchingCapture. Verifiche locali con provider simulati. Resta da attestare una transazione nel sandbox del provider con evento duplicato e rimborso, oltre alla parità di tutti i documenti emessi.

**AUD-10-01.** Il messaggio per sconto nullo segue un percorso diverso dal coupon indisponibile. [Tracciamento](10-vetrina.md). Nessuna discrepanza monetaria nei campioni esaminati.
