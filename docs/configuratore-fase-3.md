# Configuratore · Motore esterno e listini

> **Documento storico.** Le istruzioni riguardano il motore 2.0.0 e il
> profilo integrato delle vecchie build. Per il pacchetto corrente consulta
> la [guida al configuratore](configuratore.md).

Il pacchetto `product-configurator` 2.0.0 esegue le [regole economiche](../modules/product-configurator/rules/prices.go) e le [validazioni amministrative](../modules/product-configurator/rules/admin.go) in un processo separato. Lo shop mantiene autenticazione, autorizzazioni, persistenza, prezzi merce per gruppo, fiscalità, file, carrello e ordini. La fase 4 sposterà le schermate. La modalità integrata continua temporaneamente a compilare le stesse regole nella base. La vecchia query di calcolo è conservata soltanto nei test.

## Attivazione in collaudo

1. Aggiornare prima shop, amministrazione, CLI e supervisore con la fase 3. La preview 0.4.0-dev.64 della fase 2 conosce soltanto il pilota. Mantenere il motore precedente durante l’installazione.
2. Seguire la [configurazione di servizio, registro ed editore](configuratore-fase-2.md). Creare un pacchetto con una chiave Ed25519 privata di propria gestione.

   ```bash
   ./scripts/build-configurator.sh 2.0.0 /percorso/privata.pem /percorso/output linux arm64
   ```

3. In **Moduli** verificare l’impronta dell’editore, installare il pacchetto e abilitarlo. Usare chiavi temporanee solo in collaudo. In caso di aggiornamento il registro conserva lo stato di abilitazione.
4. Selezionare `SHOP_CONFIGURATOR=module` nella configurazione di avvio di tutte le superfici e dei processi interessati. Per le installazioni gestite aggiornare anche la configurazione di distribuzione con la procedura del supervisore. Riavviare e verificare **Motore esterno attivo** nel pannello e il preventivo su una variante.
5. Per tornare alla modalità integrata ripristinare `embedded` prima di disabilitare il pacchetto. Per tornare alla sola vendita ordinaria usare `absent` e disabilitare il pacchetto. Nessuna migrazione o copia dei listini.

In modalità `module` l’assenza del socket o un pilota privo del contratto economico impediscono l’uso delle rotte premium. La scheda ordinaria resta utilizzabile quando il traffico raggiunge lo shop. Un servizio obbligatorio indisponibile può rendere negativa la sonda generale. La modalità accessoria è configurabile dal pannello come nella fase 2.

## Dati e chiamate

Il [contratto](../internal/configprotocol/types.go) estende API, UI e schema 1 con `rules=1`. La chiamata `POST /evaluate` usa il socket Unix autenticato con token e impronta del pacchetto. Il client limita durata e dimensioni delle richieste e delle risposte. Il processo riceve i dati necessari all’operazione, senza credenziali del database, identità cliente o file.

Lo [snapshot di prodotto](../support/customization/snapshot.go) legge con una singola istruzione la matrice del codice associato, le revisioni, gli scaglioni, le esclusioni e l’obbligo di allegato. Il modulo seleziona combinazioni complete e applicabili, scaglione, minimo garantito, impianto e maggiorazione A3. I prezzi per SKU arrivano dallo shop già adeguati allo scaglione merce, che comprende i pezzi nel carrello. La stampa usa solo i pezzi della singola tiratura.

| Operazione | Valutazioni del motore |
|---|---:|
| Scheda con tre esempi | 1 |
| Preventivo su due SKU, tutte le opzioni | 1 |
| Ricalcolo delle tirature correnti | 1 per prodotto con stampe da ricalcolare |
| Validazione di un listino o di un’assegnazione | 1 per invio |

I conteggi riguardano le valutazioni economiche. Le sonde di disponibilità e le richieste degli asset sono separate. Gli importi sono in centesimi. Imposte e totale finale restano nello shop.

La revisione include versione delle regole, matrice, impostazione allegati, quantità per variante e revisioni degli SKU. Il frontend la reinvia anche con gli allegati. Per una nuova configurazione esterna è obbligatoria. Il carrello ricontrolla importo, valuta e revisione nella transazione di inserimento. Una differenza annulla l’inserimento. Gli invii idempotenti già registrati conservano il comportamento precedente. La verifica è prudente e può richiedere un nuovo preventivo anche quando varia una voce della matrice non selezionata.

## Prove locali

- [Confronto sul socket](../tests/feature/configurator_module_test.go) con l’[SQL precedente](../tests/feature/configurator_reference_test.go) sullo stesso database. Si confrontano minimo e offerte ordinate, inclusi importi e dettagli, per 18 quantità da 1 a 999999 senza codice, con A2, A1, minimo garantito e dopo quattro modifiche. Nessuna differenza nei 144 confronti. Durante le modifiche a prezzi, esclusioni, scaglioni e obbligo allegato viene mantenuta una richiesta in corso. L’inserimento con la vecchia revisione viene respinto senza righe residue.
- [Scenari commerciali](../tests/feature/product_customizations_test.go) sia integrati sia su socket. Merce neutra 540 €, A2 con stampa 630 €, A1 a tiratura unica 620 €, A1 in due tirature 649 €. Verificati anche gestione listini e blocco delle richieste premium dopo arresto del socket.
- [Prova con eseguibile firmato](../tests/configurator-pilot.sh) su PostgreSQL temporaneo con `PILOT_TEST_DATABASE_URL`, Playwright e Chromium. Gli endpoint del pannello e le funzioni del supervisore aggiornano il pilota al pacchetto 2.0.0. Il processo reale serve un preventivo neutro e la sua aggiunta al carrello. Il browser verifica le schermate pilota. Per Linux ARM64 sono stati verificati firma, installazione, abilitazione e avvio del socket in un contenitore isolato.
- La prova con systemd e proxy resta prevista nella fase 6. La verifica del ciclo commerciale completo con il pacchetto esterno rientra nella fase 5.
