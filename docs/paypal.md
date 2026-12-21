# PayPal per RetePromo Shop Go

Il modulo `payment-paypal` 1.0.0 accetta pagamenti su PayPal con ritorno all’ordine e rimborso totale dal gestionale. Ogni negozio usa un conto Business e un’app REST dedicati. Stripe può restare attivo.

## Configurazione del negoziante

1. Nel [portale PayPal Developer](https://developer.paypal.com/dashboard/applications/sandbox) scegli Sandbox, quindi l’app REST del conto venditore. Procurati Merchant ID del beneficiario, Client ID e Client Secret. Per i test usa un acquirente diverso dal venditore.
2. Chiedi al centrale di assegnare il pacchetto al negozio. Accedi direttamente come proprietario del negozio e apri **Vendite → Pagamenti → Configura PayPal**. Copia l’URL indicato, per esempio `https://negozio.example/api/payments/payment-paypal/webhook`. Per i test reali serve un indirizzo HTTPS pubblico che inoltri corpo e intestazioni al negozio. PayPal non raggiunge localhost.
3. Registra l’URL nell’app dello stesso ambiente. Seleziona tutti gli eventi oppure almeno quelli elencati sotto. Copia il **Webhook ID** nel modulo.
4. Inserisci i dati e la tua password di proprietario del negozio. Ripeti la conferma al salvataggio. **Verifica connessione** controlla accesso OAuth, ID, URL ed eventi del webhook. Il salvataggio ripete la verifica delle nuove credenziali prima del riavvio del negozio. Il beneficiario è verificato sull’ordine PayPal prima di richiedere l’incasso.
5. Nel backend del negozio apri **Pagamenti**. Lo scheduler registra PayPal disattivato. Configura nome, istruzioni, paesi e posizione, poi apri **Gestisci PayPal → Attiva al checkout** e conferma con la password. Il cliente non paga supplementi per questo metodo.
6. Verifica sia un ordine ospite sia un ordine registrato. Confronta importo, valuta, ID ordine e ID cattura con PayPal. Verifica la ricezione del webhook e prova un rimborso totale su un ordine di test ancora da spedire.

Per passare in produzione termina le operazioni Sandbox e disattiva il metodo al checkout. Usa **Aggiorna credenziali o cambia conto**, scegli Live, conferma il cambio e ripeti la configurazione con dati live e URL HTTPS. Conserva separatamente le credenziali di ogni ambiente. Durante il salvataggio il centrale controlla l’unicità del conto nello stesso ambiente sui nodi configurati. Un nodo irraggiungibile impedisce di completare il controllo. Verifica con PayPal le condizioni commerciali per l’utilizzo SaaS prima dell’attivazione live.

### Collaudo locale con tunnel temporaneo

Per una preview su `http://localhost:8000`, imposta nel servizio web del centrale
`SHOPS_PAYPAL_SANDBOX_TUNNEL=negozio1.localhost=nome-assegnato.trycloudflare.com`
sostituendo entrambi i nomi con quelli del test. Riavvia il servizio. Il controllo
del webhook usa l'host HTTPS indicato solo in Sandbox e per il negozio specificato.
Il checkout e il ritorno del cliente continuano a usare l'indirizzo locale.

Nella scheda del negozio seleziona Sandbox e copia l’indirizzo visualizzato, ad esempio
`https://nome-assegnato.trycloudflare.com/api/payments/payment-paypal/webhook`.
Usa un filtro su loopback che accetti solo POST a quel percorso esatto, senza
query, con destinazione fissa sul negozio di prova. Preserva corpo e intestazioni
di firma PayPal. Evita di collegare il tunnel direttamente alla porta 8000.

Prima di chiudere verifica incassi, rimborsi e consegne. Disattiva il metodo
nel checkout, scollega il webhook temporaneo, ferma il tunnel e rimuovi il
parametro dal servizio. Per ripetere la prova verifica sempre l'URL e il Webhook ID.

### Eventi richiesti

- `CHECKOUT.ORDER.APPROVED` e `CHECKOUT.PAYMENT-APPROVAL.REVERSED`
- `PAYMENT.CAPTURE.COMPLETED`, `PAYMENT.CAPTURE.PENDING` e `PAYMENT.CAPTURE.DECLINED`
- `PAYMENT.CAPTURE.REFUNDED` e `PAYMENT.CAPTURE.REVERSED`
- `PAYMENT.REFUND.PENDING` e `PAYMENT.REFUND.FAILED`

La [verifica PayPal](https://developer.paypal.com/api/rest/webhooks/rest/) richiede un evento dell’app reale o Sandbox. Il simulatore generico non prova la verifica remota delle firme. Le notifiche verificate vengono deduplicate. Se manca ancora l’identificativo locale, il server restituisce 503 per consentire la riconsegna. Lo scheduler controlla anche gli ordini senza notifiche.

## Incassi, annullamenti e rimborsi

La conferma salva l’ordine e apre PayPal. Per una spedizione il cliente usa l’indirizzo confermato nel checkout. Se torna senza pagare può riprendere il pagamento dalla ricevuta entro la scadenza. La ricevuta ospite richiede lo stesso browser. Un cliente registrato accede dal proprio account.

L’approvazione abilita la richiesta di incasso. La conferma richiede una singola cattura completata e coerente. Un esito in sospeso mantiene l’ordine in attesa. Se il cliente chiude il browser, la verifica prosegue sul server. Dopo due ore il negozio chiude i tentativi aperti senza cattura avviata. In caso di dubbio controlla la transazione sul conto prima di intervenire.

Dal dettaglio ordine usa la verifica del pagamento. Se la creazione è rimasta senza risposta, recupera il PayPal Order ID attraverso il riferimento e usa la funzione di recupero sessione. Prima della spedizione puoi chiedere un rimborso totale con motivazione. I rimborsi esterni vengono verificati tramite l’ID ricevuto dal webhook. Se manca l’ID e la cattura indica un rimborso, la pratica passa in revisione. Anche rimborsi parziali, storni e dati discordanti richiedono un controllo. Evita un secondo rimborso durante la verifica. Per recuperare una notifica mancante usa la riconsegna dall’app PayPal.

Se hai cambiato conto o ambiente, gestisci i rimborsi degli ordini precedenti dal conto PayPal originario. Verifica prima lo stato della transazione e conserva la ricevuta. Il gestionale protegge lo storico e non presume che un rimborso esterno sia avvenuto. Vedi [cambio conto e sospensione](pagamenti-proprietario.md).

Le valute ammesse sono AUD, CAD, CHF, CZK, DKK, EUR, GBP, NOK, NZD, PLN, SEK e USD. Il modulo applica il limite locale da 0,01 a 999.999,99 nella valuta del negozio. Restano applicabili i limiti del conto PayPal. Con RON il metodo è escluso.

## Installazione tecnica

Aggiorna prima la base e i relativi strumenti su ogni nodo. Il registro SaaS aggiunge la migrazione 22 e il database negozio la 133. Una base precedente può rifiutare i nuovi registri. Verifica il backup prima di aggiornare un ambiente operativo.

Compila per il sistema e l’architettura di destinazione. Per distribuire dal pannello usa un pacchetto firmato da un firmatario autorizzato.

```sh
go build -trimpath -ldflags '-X main.version=1.0.0' -o /tmp/payment-paypal ./modules/payment-paypal
shop-module pack --id payment-paypal --version 1.0.0 --executable /tmp/payment-paypal --key /percorso/privata.pem --output payment-paypal.rpmodule
shop-module verify --artifact payment-paypal.rpmodule --key /percorso/pubblica.pem
```

Sui nodi SaaS installa il pacchetto verificato. Puoi lasciarlo disabilitato nel centrale. Ogni assegnazione avvia un processo dedicato. Il registro conserva le credenziali cifrate e i nuovi backup completi le includono. Per una rotazione nello stesso ambiente conserva il Merchant ID. Prima di disattivare il modulo o aggiornare le chiavi completa i pagamenti e i rimborsi aperti, inclusi quelli in revisione.

Per un negozio singolo prepara un file privato con permessi `0600`. Sostituisci i segnaposto senza inserire segreti nei comandi o nel repository.

```dotenv
PAYMENT_MODE=sandbox
PAYMENT_MERCHANT_ID=ID_ESERCENTE
PAYMENT_CLIENT_ID=ID_APP
PAYMENT_CLIENT_SECRET=SEGRETO_APP
PAYMENT_WEBHOOK_ID=ID_WEBHOOK
```

Dopo l’installazione abilita il servizio con il file privato. Per la produzione usa `PAYMENT_MODE=live` e HTTPS.

```sh
shop-module enable --root /percorso/moduli --id payment-paypal --env /percorso/paypal.env
shop-module check-enabled --root /percorso/moduli --id payment-paypal
shop-module run --root /percorso/moduli --id payment-paypal
```

Gestisci il comando `run` come servizio persistente. Per un supervisore già configurato aggiungi `--module retepromo-module-payment-paypal.service` secondo la [guida di installazione](../README.md). Riavvia i servizi applicativi interessati e verifica scheduler e worker. In un negozio singolo il comando `laravel payments:register-methods` anticipa la registrazione. Il controllo locale del pacchetto non certifica la validità dei dati remoti.
