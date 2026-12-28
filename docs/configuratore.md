# Configuratore prodotti

`product-configurator` è un pacchetto firmato indipendente. Aggiunge selezione
multipla di varianti, preventivi neutri e con stampa, gestione dei file
grafici e amministrazione dei listini. La vendita ordinaria di prodotti e
singole varianti è disponibile nel negozio base.

## Uso nel negozio

- Apri **Personalizzazioni** nel pannello per gestire tecniche, posizioni,
  codici, scaglioni e listini. Dal codice di stampa puoi gestire posizioni e
  tecniche associate. In **Catalogo → Prodotti → Prezzo e disponibilità**
  assegna il codice e scegli gli incroci posizione–tecnica da escludere per
  il singolo prodotto.
- In **Impostazioni negozio → Vetrina** imposta la disposizione delle
  quantità e la preferenza sugli allegati. Per modificare anche altre
  impostazioni, salva prima quelle generali e poi le opzioni del
  configuratore, perché il suo salvataggio ricarica la pagina.
- In **Vendite → Bozze ordini → Articoli**, con il modulo 4.8.0 o successivo e
  JavaScript attivo, scegli **Configura** accanto a una variante. Puoi distribuire
  le quantità su più colori e taglie, calcolare il preventivo e scaricarlo in PDF.
  Se scegli la stampa, allega le grafiche richieste. **Aggiungi e salva bozza**
  salva anche le altre modifiche aperte. I file passano all’ordine solo alla
  conferma. Per cambiare lavorazioni o file rimuovi le righe della configurazione
  e ricreala. **Aggiungi** continua a inserire la sola variante.
- In vetrina scegli i colori e le taglie, inserisci le quantità e calcola il
  preventivo. Il configuratore mostra foto, nomi dei colori e giacenze
  disponibili per variante. Per una fornitura stampata scegli posizioni,
  tecniche e formati proposti dal listino e carica gli allegati richiesti
  prima dell’aggiunta al carrello.
- Per ottenere il preventivo senza aggiungere articoli al carrello, scegli
  **Preventivo PDF** nel riepilogo. Per una fornitura personalizzata puoi
  scaricarlo dopo aver scelto la stampa, prima di caricare la grafica.
  Se la quotazione cambia, ricalcola e verifica il nuovo totale.
  Il pulsante richiede il pacchetto aggiornato del configuratore, verificato
  con la versione 4.7.0. I [documenti dell’ordine](guida-negozio.md#documenti-pdf-e-allegati)
  sono disponibili anche nei negozi senza il modulo.
- Con Inertia SSR attivo e un pacchetto che supporta il rendering HTML,
  preventivo neutro, scelta della stampa, caricamento degli allegati e
  aggiunta al carrello funzionano anche senza JavaScript. Verifica la funzione
  sulla scheda del prodotto con il pacchetto effettivamente installato.

Le promozioni e le fasce di gruppo si applicano alla merce. La tiratura per
stampa e impianto è quella della configurazione. Gli importi di merce e
stampa seguono la modalità di visualizzazione IVA del negozio quando modulo
e base la supportano. Vedi le [regole del negozio](guida-negozio.md#prezzi-gruppi-e-promozioni).

## Mockup degli ordini

Il configuratore fornisce la schermata amministrativa e le regole del flusso
tramite l’operazione `mockup` sul socket. Il negozio gestisce sessioni, permessi,
file, persistenza e invii in `handlers/configurator/mockups`. La richiesta
delle regole non trasmette dati dei clienti. Per i pacchetti v1 che rispondono
esplicitamente con operazione sconosciuta valgono i limiti storici. Una
risposta mancante o non valida interrompe l’operazione che richiede le regole.

In **Impostazioni negozio → Vetrina → Personalizzazioni** trovi lo switch
**Gestione mockup degli ordini**, attivo di default per ciascun negozio.
Disattivandolo nascondi stati, filtri e allegati delle proposte e sospendi
i link inviati. Le stampe e i file caricati nel configuratore restano disponibili.
Alla riattivazione ritrovi lo storico e i link ancora validi, con la scadenza
originale. Gli ordini ricevuti durante la pausa restano fuori dal flusso.

In **Ruoli → Ordini** puoi assegnare separatamente due permessi. Entrambi
includono la lettura degli ordini.

- **Gestione mockup** consente di caricare e rimuovere allegati, inviare la
  proposta al cliente e riaprire una proposta confermata.
- **Approvazione manuale mockup** consente di registrare una conferma ricevuta
  fuori dal sito, se il negozio ha abilitato questa funzione. Occorre indicare
  il canale, inserire una nota e confermare l’operazione.

Il ruolo **Grafico** comprende la lettura degli ordini e la gestione mockup.
Può vedere i dettagli degli ordini, ma non può modificare gli ordini, gestire
i pagamenti o registrare conferme manuali. Durante l’aggiornamento i ruoli
con `orders.write` ricevono entrambi i permessi per conservare le facoltà
precedenti. Per i nuovi ruoli puoi scegliere ciascun permesso in autonomia.

In **Ordini → Altri filtri → Stato mockup** puoi cercare le proposte da
preparare, in attesa di conferma, da rivedere o confermate. Basta una riga
con stampa per richiedere il mockup. Per gli ordini neutri compare **Non necessario**.

1. Nel dettaglio ordine allega uno o più file PDF, JPG, PNG o WebP fino a
   10 MB ciascuno. La descrizione di ogni allegato è visibile al cliente.
2. Con **Invia proposta al cliente** il negozio invia all’indirizzo
   dell’ordine un link valido sette giorni. Chi lo riceve può scaricare
   i file e rispondere una volta, anche senza account.
3. Il cliente può confermare o descrivere le modifiche richieste. La risposta
   compare nella cronologia del mockup e viene notificata ai destinatari
   configurati per le email interne degli ordini.
4. Per una revisione rimuovi i file superati, allega quelli aggiornati e
   invia la nuova proposta. Ogni modifica dei file o nuovo invio invalida
   il link precedente. Una proposta confermata si può riaprire esplicitamente.

L’annullamento blocca il link. Una revisione commerciale dell’ordine avvia una
nuova proposta senza allegati. Per attivare il pannello occorrono la base con
la migrazione degli ordini e il pacchetto aggiornato su entrambe le superfici.

## Compatibilità e avvio

La base riconosce UI 2 e UI 3 con regole v1 per le funzioni complete. UI 3
prevede risorse distinte per vetrina e amministrazione. Aggiorna base,
supervisore e strumenti prima di passare a un contratto di interfaccia che
la release in uso non riconosce. Per i negozi SaaS, installa il pacchetto sul
centrale e [assegnalo al negozio](negozi.md#gestione-di-un-negozio-esistente).

Sul negozio singolo o sul centrale, usa la stessa configurazione del
modulo sulle superfici e nei processi del negozio. Ogni processo legge
la scelta e il registro all’avvio.

| `SHOP_CONFIGURATOR` | Comportamento |
|---|---|
| `auto`, vuoto o variabile assente | Usa il pacchetto abilitato. In sua assenza è disponibile la vendita ordinaria e le rotte premium rispondono 404. |
| `absent`, `disabled` | Esclude il motore e conserva i dati. Un vecchio pacchetto pilota UI 1 può offrire la sola anteprima. |
| `module` | Richiede il modulo. Se manca o è incompatibile, le rotte premium rispondono 503. |
| `unreachable`, `incompatible`, `embedded` o valore sconosciuto | Motore indisponibile. Le rotte premium rispondono 503. |

Il profilo `configurator_embedded` appartiene alle build storiche. Prima di
aggiornare un impianto che lo usa, predisponi il passaggio al pacchetto e
conserva il vecchio binario con gli asset compatibili. Il [collaudo della
migrazione](configuratore-fase-7/README.md) riporta i passaggi verificati sulle
versioni di partenza.

## Distribuzione sul server

Dalla radice del progetto, con le dipendenze Go e npm disponibili, compila un
pacchetto con un numero di versione nuovo e la chiave Ed25519 del firmatario.
L’esempio presuppone che `CONFIGURATOR_VERSION` contenga la versione di
distribuzione. Usa `linux arm64` per il server dell’esempio oppure `all` per
generare i pacchetti macOS ARM64 e Linux ARM64.

```sh
./scripts/build-configurator.sh "${CONFIGURATOR_VERSION:?Impostare la versione del modulo}" /privato/moduli.pem /privato/uscita linux arm64
```

Lo [script](../scripts/build-configurator.sh) compila il binario e le risorse
con la stessa versione, firma e verifica il pacchetto. I passaggi seguenti
predispongono un nuovo impianto con supervisore systemd.

1. Come utente del negozio inizializza il registro con
   `shop-module init --root /srv/shop/modules` se è nuovo. Includi il
   registro esistente nel backup. Imposta `SHOP_MODULE_ROOT=/srv/shop/modules`
   e `SHOP_CONFIGURATOR=auto` nell’ambiente del negozio.
2. Crea l’unità utente `retepromo-module-configurator.service` in
   `~/.config/systemd/user/`. Adatta il percorso del binario, del registro
   e della directory di controllo ai servizi dell’impianto.

   ```systemd
   [Unit]
   Description=Configuratore prodotti RetePromo

   [Service]
   Type=exec
   ExecCondition=/srv/shop/bin/shop-module check-enabled --root /srv/shop/modules --id product-configurator
   ExecStart=/srv/shop/bin/shop-module run --root /srv/shop/modules --id product-configurator --release-root /srv/shop/control
   Restart=on-failure
   UMask=0077

   [Install]
   WantedBy=default.target
   ```

3. Esegui `systemctl --user daemon-reload` e
   `systemctl --user enable retepromo-module-configurator.service`. Aggiungi
   `"product-configurator": "retepromo-module-configurator.service"` alla
   mappa `managed_modules` del launcher. Con il supervisore avviato
   direttamente usa `--managed-module product-configurator=retepromo-module-configurator.service`.
4. Imposta `SHOP_MODULE_PUBLISHERS_DIR` nell’ambiente del supervisore con la
   directory delle chiavi pubbliche PEM autorizzate e riavvialo con la
   configurazione aggiornata. Segui la [procedura di firma e approvazione
   dei pacchetti](../README.md#caricamento-di-pacchetti-firmati-dal-pannello).
   In modalità **Dal pannello**, il proprietario carica il pacchetto in
   **Moduli**, confronta identificatore, versione e firmatario, approva con
   password e lo abilita dopo l’installazione.

## Aggiornamento, disponibilità e ripristino

Per un aggiornamento carica dal pannello il pacchetto firmato per la
piattaforma del server. Il supervisore coordina riavvio e sonde. Per il
configuratore verifica contratto, impronte delle risorse e un calcolo
sintetico via socket. A operazione conclusa controlla la versione riportata
in **Moduli**, `/health/ready`, una scheda con preventivo neutro e una con
stampa. Dopo il cambio di pacchetto ricarica le pagine già aperte.

Una nuova installazione parte come **Necessario**. Con **Rendi accessorio**
il proprietario mantiene la vendita ordinaria disponibile in caso di guasto
del modulo. Le configurazioni attive richiedono comunque il motore per
essere modificate o confermate. Il cliente può rimuoverle per intero. Gli
ordini già acquisiti e gli allegati conservano l’accesso secondo i permessi.

Prima di disabilitare o rimuovere il pacchetto consulta i carrelli coinvolti
mostrati in **Moduli**. Se un aggiornamento fallisce, verifica esito del
ripristino automatico, versione attiva, disponibilità e un prezzo noto. In
caso di ripristino incompleto mantieni il traffico sospeso e segui le
[operazioni di riconciliazione](../README.md#operazioni-dei-moduli-dal-pannello).

## Documentazione storica

Le guide delle singole fasi riportano configurazioni, pacchetti e risultati
dei collaudi del dicembre 2026.

| Fase | Contenuto |
|---|---|
| [Fattibilità](fattibilita-pacchetto-configuratore.md) e [piano](piano-implementazione-configuratore.md) | Decisione di estrazione, perimetro e sequenza delle fasi. |
| [Fase 0](configuratore-fase-0/README.md) | Riferimento iniziale, dati e misure. |
| [Fase 2](configuratore-fase-2.md) | Pilota installabile con UI 1. |
| [Fase 3](configuratore-fase-3.md) | Motore esterno e listini durante la transizione. |
| [Fase 4](configuratore-fase-4.md) | Estrazione delle interfacce con UI 2. |
| [Fase 5](configuratore-fase-5.md) | Collaudi di carrello, checkout e ordini. |
| [Fase 6](configuratore-fase-6.md) | Collaudi di distribuzione e ripristino. |
| [Fase 7](configuratore-fase-7/README.md) | Migrazione dal motore integrato e rientro. |
| [Fase 8](configuratore-fase-8/README.md) | Misure del carrello e introduzione di UI 3. |

## Collaudo di aggiornamento e rientro

Eseguire `bash tests/configurator-migration.sh` in un checkout di prova con storico
Git completo, dipendenze installate, Docker, PostgreSQL 17 in container, OpenSSL,
Python 3, Playwright risolvibile da Node e Chromium. Lo script usa database
temporanei e sovrascrive gli asset di build del checkout. Con
`--forward-only` si ferma dopo la verifica delle vendite sulla versione nuova.

| Binario | Schema di prova | Risultato richiesto |
|---|---|---|
| 819d043 con motore integrato | 114 migrazioni | Acquisto iniziale con stampa |
| Candidato con modulo firmato | 179 migrazioni, ultima `000174_remo_vision` | Impronte conservate e due acquisti ulteriori |
| 819d043 | Schema aggiornato | Rifiuto del piano prima dell’apertura al traffico |
| 21372bdb con il modulo installato | Schema aggiornato | Rientro con i tre ordini recenti e quarto acquisto |

Il riferimento compatibile è fissato nel test. Lo script segnala esplicitamente le modifiche a `database/migrations/migrations.go` rispetto a quella revisione. A ogni nuova migrazione rivalutare
la compatibilità del binario di ritorno. Il controllo `deployment-check plan`
deve precedere la riapertura, con verifica successiva di readiness e acquisti.
Per il rientro si mantiene il modulo installato e si ripristinano eseguibile e
asset della release compatibile. Lo scambio di registri nel laboratorio serve
solo a verificare la versione storica su dati isolati. Non eseguirlo su un nodo
attivo. Le procedure del [collaudo storico](configuratore-fase-7/README.md)
restano riferite alla coppia di versioni indicata in quel rapporto.
