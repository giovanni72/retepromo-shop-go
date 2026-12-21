# Collegare Stripe e PayPal al negozio

## Chi fa cosa

Il centrale installa i pacchetti verificati sul nodo competente. In **Negozi → Gestisci moduli** seleziona uno o entrambi i provider e salva con la password centrale. Può lasciare vuote le chiavi. Solo durante l’allestimento assistito può scegliere **Configura durante l’allestimento**. Alla consegna conviene ruotare le chiavi note a terzi.

Il proprietario accede direttamente al gestionale del negozio e apre **Vendite → Pagamenti** (`/admin/settings/payments`). Collaboratori e assistenza non possono collegare conti o cambiare l’attivazione, anche se possono modificare altri campi del metodo. Un amministratore in assistenza che opera come proprietario resta escluso.

## Primo collegamento

1. Apri **Configura Stripe** o **Configura PayPal**. Copia l’URL del webhook del negozio. Consulta la lista degli eventi nella scheda.
2. Per Stripe inserisci ID del conto, chiave segreta e segreto di firma dell’endpoint. Inserisci la chiave pubblicabile dello stesso ambiente per Elements. Lasciala vuota per il checkout ospitato. Le chiavi determinano Test o Live. Serve il pacchetto con supporto alla verifica del conto, distribuito nella preview come Stripe 1.1.0.
3. Per PayPal scegli Sandbox o Live e inserisci Merchant ID, Client ID, Client Secret e Webhook ID della stessa app. Segui la [guida PayPal](paypal.md) per eventi, URL e prove in locale.
4. Inserisci la tua password e scegli **Verifica connessione**. La verifica Stripe legge il conto. La verifica PayPal controlla l’accesso e la registrazione del webhook. Il beneficiario PayPal è controllato sull’ordine prima della cattura. Nessuna di queste verifiche crea un pagamento.
5. Inserisci nuovamente la password e scegli **Salva credenziali**. Il nodo ripete la verifica. Durante il riavvio del solo negozio la pagina attende l’esito. Se la risposta si interrompe, ricarica e ricontrolla la scheda prima di riprovare.
6. Verifica nome, istruzioni, paesi e ordinamento del metodo. Lo scheduler registra i nuovi metodi disattivati. In **Gestisci** conferma **Attiva al checkout** con la password. Test e Sandbox simulano gli incassi. Per Live occorre HTTPS.
7. Esegui un ordine di prova. Dopo la consegna di un evento riconosciuto e firmato, ricarica la scheda per vedere la data. Il dato vale per il processo corrente e riparte a ogni riavvio. La verifica del conto Stripe da sola non certifica il segreto di firma. Consulta [Stripe Webhooks](https://docs.stripe.com/webhooks) e [PayPal Webhooks](https://developer.paypal.com/api/rest/webhooks/).

## Consultare i valori salvati

In **Gestisci Stripe** o **Gestisci PayPal** premi l’occhio vicino al campo, inserisci la password personale e scegli **Mostra valore**. Il negozio richiede solo il campo scelto. Puoi nasconderlo con un secondo clic o con Esc. Il valore scompare anche dopo 30 secondi, alla chiusura del pannello o quando cambi scheda del browser. Il registro annota la consultazione senza salvare il valore nello storico.

## Sospensione e cambio conto

**Sospendi** esclude il metodo dalle nuove vendite. Il collegamento resta disponibile per riconciliazioni e rimborsi. Chiudi le operazioni in corso del provider interessato, inclusi i rimborsi pendenti o in revisione. Conserva l’accesso al conto originale e i riferimenti alle transazioni.

Seleziona **Aggiorna credenziali o cambia conto**. Per un conto o ambiente diverso spunta la conferma relativa ai rimborsi dopo aver compilato i campi. Verifica il collegamento, salva, controlla il conto mascherato e riattiva il checkout. In caso di errore il metodo sospeso resta sospeso.

- Per lo stesso conto e ambiente restano disponibili i rimborsi dal gestionale alle normali condizioni dell’ordine.
- Per un pagamento di un altro conto o ambiente il gestionale blocca il rimborso e indica il conto originale come destinazione dell’operazione. Cerca il pagamento dal relativo ID nel pannello originale Stripe o PayPal. Controlla se è già rimborsato prima di intervenire. Il cambio di conto non modifica lo stato dello storico. Un rimborso esterno sul vecchio conto può richiedere riconciliazione manuale.
- Revocare il modulo dal centrale arresta anche il gateway. La revoca conserva le chiavi cifrate. Prima di revocare, sospendi il metodo se vuoi evitare che riparta al rinnovo. La riassegnazione può ripristinare lo stato precedente. Se è stato ritirato un webhook temporaneo devi configurarne uno valido prima di tornare a incassare.

## Distribuzione e diagnosi

Aggiorna centrale e nodi alla stessa versione, compresi gli agenti, e installa i pacchetti verificati. Le assegnazioni restano in `managed_shops.modules`, i segreti nelle colonne cifrate esistenti. Questa estensione non richiede una nuova migrazione. I backup completi conservano anche i collegamenti. Le richieste transitorie restano solo in memoria.

- Per un pilota imposta nel servizio web del nodo `SHOPS_OWNER_PAYMENTS_DOMAINS=negozio1.localhost`. Per più domini usa una lista separata da virgole, senza schema o porta. Senza elenco la funzione è disponibile per tutti i negozi idonei. Riavvia il servizio dopo la modifica.
- Per disabilitare la gestione autonoma imposta `SHOPS_DISABLE_OWNER_PAYMENTS=true` e riavvia. I gateway già attivi, le riconciliazioni e i rimborsi rimangono configurati. Questo interruttore non sospende gli incassi. Per ripristinare il pannello rimuovi il parametro e riavvia.
- Il nodo valida la sessione tramite il processo del negozio e invia a quel processo soltanto i dati necessari all’autorizzazione e all’eventuale attivazione. Il registro conserva l’esito nelle attività. Per le richieste locali del proprietario l’attore centrale è zero e il dettaglio riporta l’ID locale.
- Su una VPS secondaria il centrale riceve dalla sonda gli identificativi temporanei e l’impronta del conto. La sonda ordinaria passa ogni 30 secondi. Le proposte non avviate scadono dopo due minuti. In caso di mancato esito verifica disponibilità e versioni dei nodi, stato della consegna e assegnazione del dominio. Ricarica prima di un nuovo invio.

## Copertura delle prove

La rete temporanea usa binari separati dei moduli e sostituisce solo il trasporto HTTP esterno con risposte controllate. Verifica il proprietario diretto, il rifiuto dell’assistenza, il cambio conto, il webhook errato, attivazione, sospensione e ripristino. La prova tra due cluster trasferisce Stripe collegato e PayPal da configurare e verifica il conflitto sul conto. I test di checkout coprono separatamente incassi e rimborsi simulati.

Prima dell’uso live resta da collaudare con ogni esercente il percorso completo sui propri ambienti di prova, con webhook pubblici e riconciliazione effettiva. Per il pilota locale preservare la consegna del negozio finché il titolare non ha scelto la propria password.
