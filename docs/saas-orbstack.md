# Demo SaaS su Ubuntu OrbStack

Ambiente locale attivato il 14 dicembre 2026 sulla VM `ubuntu`, con gestione prodotti unificata. Vetrine e processi programmati usano `shop`, pannello e operatore usano `control`. Le modifiche apportate dal browser rimangono salvate. Questa guida descrive l’installazione già predisposta. Il collegamento, il profilo Chrome, i certificati, le credenziali e i dati dimostrativi sono locali e non vengono distribuiti con il repository. Riaprire il collegamento conserva i database.

## Accesso dal Mac

Per aprire solo il pannello nel browser abituale usa **[Pannello centrale locale](https://127.0.0.1:18445/)**. Questo indirizzo funziona sul Mac della demo con Ubuntu OrbStack attivo. Il nome `ops.retepromo.test` richiede invece il profilo Chrome dedicato. Entrambi chiedono le stesse credenziali.

1. Apri **RetePromo SaaS.command** sulla Scrivania. Usa le schede del profilo Chrome dedicato. Il collegamento risolve i quattro nomi solo nel profilo della demo, senza modificare il file hosts.
2. In Finder premi ⌘⇧G e inserisci `~/.local/share/retepromo-saas/accessi.txt`. Il file privato contiene le quattro password. Conserva il file fuori da Git. Se cambi una password dal pannello aggiorna anche la tua copia.
3. Per la richiesta di autenticazione di `https://ops.retepromo.test/` usa l'utente `ops`. Per amministrare un negozio apri la sua scheda e sostituisci `/products` con `/admin/login` nella barra degli indirizzi. Usa l'email e la password di quel negozio.

| Vetrina | Piano | Cosa provare | T-shirt blu, 1 pezzo IVA inclusa |
| --- | --- | --- | ---: |
| `http://shop1.retepromo.test/products` · Promo Uno | Base | 2 articoli scelti manualmente, acquisto ordinario, ricarico 50% | 10,98 € |
| `http://shop2.retepromo.test/products` · Promo Print | Pro | 6 articoli automatici, configuratore, ricarico 75% | 12,81 € |
| `http://shop3.retepromo.test/products` · Promo Studio | Pro | 6 articoli comuni, catalogo proprio, configuratore, sconto 20% sul listino | 15,62 € |

I prezzi indicati valgono per la configurazione iniziale. Il listino in vetrina può mostrare il prezzo per quantità. Prova a passare da 1 a 10 pezzi nella scheda della T-shirt. I dati del fornitore `promo-demo` sono dimostrativi, con immagini del progetto. Il catalogo proprio del terzo negozio include anche esempi fuori stock, in bozza o con categorie inattive. Il numero di schede visibili può differire dal totale amministrativo.

### Catalogo centrale

Apri [Prodotti del catalogo centrale](https://127.0.0.1:18445/catalog). Seleziona il numero accanto alla T-shirt blu per vedere i tre negozi associati. Per provare l’editor senza cambiare la demo modifica un campo, scegli **Verifica modifiche**, controlla il riepilogo e scegli **Annulla**. La pubblicazione interessa tutti i negozi collegati. Vedi la [guida del catalogo centrale](saas-catalogo-centrale.md).

### Controllo del campione Koala

Oltre a `promo-demo`, la VM dispone del profilo locale `test-fruit-loom`. Cerca il fornitore nel catalogo centrale e verifica le associazioni dell'articolo originale `63751`. Nel profilo Chrome dedicato apri la stessa scheda in [Promo Uno](http://shop1.retepromo.test/products/k-ab502d808ba030bc-63751-0), [shop2](http://shop2.retepromo.test/products/k-ab502d808ba030bc-63751-0) e [shop3](http://shop3.retepromo.test/products/k-ab502d808ba030bc-63751-0). Cambia quantità per confrontare gli scaglioni. Per questo controllo non occorre importare né pubblicare modifiche.

Il 14 dicembre 2026 le tre pagine hanno restituito HTTP 200. La verifica HTTP conferma la raggiungibilità. Per riprodurre aumenti di costo, ritiri e rientri senza alterare la demo usa il [test isolato](saas-fase-5.md).

### Prova di autonomia

1. In Promo Uno apri `/admin/catalog/suppliers`, scegli `promo-demo` e seleziona un articolo in più, ad esempio la T-shirt rossa. Controlla **Anteprima modifiche** e premi **Conferma e salva**.
2. Apri la bozza nel catalogo locale, assegna la classe **IVA 22% · IT** e salva senza pubblicare.
3. Se la prima sincronizzazione è avvenuta prima dell’assegnazione dell’IVA, il prezzo può restare a zero. Riapri la pagina del fornitore e riconferma la selezione invariata per avviare un nuovo calcolo. Attendi il ciclo successivo del timer oppure usa **Sincronizza una pagina** per Promo Uno dal pannello centrale.
4. Controlla il prezzo delle varianti attive prima di pubblicare. Per la T-shirt rossa della demo il prezzo iniziale atteso è 10,98 € per un pezzo. Se il prezzo resta a zero, lascia il prodotto in bozza e verifica [regole e proposte](saas-fase-5.md). Dopo la pubblicazione controlla che gli altri due assortimenti siano rimasti invariati.

### Altre prove

- Dal pannello centrale seleziona **Risorse e fornitori**, spunta la conferma e invia. I tre proprietari sono già configurati. Un eventuale nuovo dominio richiede anche il relativo instradamento locale.
- Per completare un ordine imposta destinazione, spedizione e metodo di pagamento di prova nel singolo negozio. Le disponibilità comuni sono indicative. Nessun acquisto presso i fornitori, incasso reale o invio SMTP è stato configurato.

## Servizi e manutenzione

Directory Ubuntu `/home/giovanni/rp-saas-demo`, separata dal negozio su 8000. I servizi systemd sono abilitati all'avvio della VM. PostgreSQL 16 usa binari locali e ascolta su loopback alla porta 55439. I database `retepromo_platform_demo` e `retepromo_catalog_demo` sono separati dai tre database negozio. Il gateway su 18180 condivide il cluster Inertia su 13714. Il timer esegue scheduler e worker ogni minuto. Il configuratore firmato 4.0.0 è abilitato sui due negozi Pro.

Il proxy Nginx dedicato sulla VM riceve le vetrine su 18181 e il pannello su 18444 (profilo dedicato) e 18445 (accesso diretto dal Mac) tramite loopback. Il proxy presenta il certificato client al pannello mTLS su 18443 dopo l'autenticazione locale. Il certificato client iniziale scade il 14 dicembre 2027. Prima della scadenza occorre rinnovarlo e ricaricare il proxy. Tutti i processi della demo usano lo stesso utente Linux. Questa configurazione è riservata allo sviluppo locale. Per la produzione separare utenti e chiavi come indicato nella [fase 6](saas-fase-6.md).

Controlli dal Mac per stato e log del timer

```sh
orb -m ubuntu sudo systemctl list-units 'rp-saas-*'
orb -m ubuntu sudo journalctl -u rp-saas-jobs.service -n 25 --no-pager
```

Per aggiornare l'applicazione occorre pubblicare nuovi binari e asset nella directory della demo. Il Git update da solo lascia attiva la revisione precedente. Registrazione pubblica, Stripe e importazione da Koala esterno rimangono disattivati.

## Sincronizzazione dedicata nella demo

Il 14 dicembre 2026, dopo il backup e la migrazione dei tre negozi, è stato attivato `rp-saas-sync.timer`. Avvia `shop tenant:sync` con tre esecutori e attende 15 secondi dal termine del servizio prima di ripartire. Il timer ordinario continua a eseguire scheduler e code ogni minuto con `TENANT_SYNC_DEDICATED=true`. Nessun cambio del processo dedicato alle richieste Koala. I [benchmark](saas-fase-8/sincronizzazione.md) usano database effimeri separati dalla demo.

Dal Mac controlla l'ultimo esito e la prossima esecuzione.

```sh
orb -m ubuntu systemctl show rp-saas-sync.service -p Result -p ExecMainStatus
orb -m ubuntu systemctl list-timers rp-saas-sync.timer
orb -m ubuntu sudo journalctl -u rp-saas-sync.service -n 20 --no-pager
```

Per ripristinare il comportamento precedente disattiva il timer dedicato, rimuovi il solo override `rp-saas-jobs.service.d/sync.conf` e ricarica systemd. Il processo di recupero della demo usa i comandi locali in `recovery-tools` tramite `recovery-path.env` sul servizio operatore. Questi caricano la libreria PostgreSQL 16 della VM per i soli comandi pg_dump e pg_restore. I percorsi, le unità systemd e le copie di sicurezza sono locali alla VM.
