# Fase 6 · Distribuzione e ripristino del configuratore

> **Documento storico.** Procedura e risultati del collaudo con i pacchetti
> della fase 6. Per distribuire o aggiornare una versione corrente consulta
> la [guida al configuratore](configuratore.md#distribuzione-sul-server).

13 dicembre 2026 · [Piano](piano-implementazione-configuratore.md) · [Stati di avvio](../README.md#configuratore-installabile)

Lo shop si compila senza la directory `modules/product-configurator`. Il pacchetto contiene il motore e le risorse delle schermate cliente e amministrative. Il negozio conserva i dati, gli ordini e gli allegati. Senza pacchetto rimangono gli acquisti ordinari di prodotti e singole varianti.

## Preparare la distribuzione

Sulla macchina di compilazione con dipendenze Go e npm disponibili, usare una chiave privata Ed25519 custodita fuori dal repository. Usare una versione nuova per ogni distribuzione. Il parametro `all` genera macOS ARM64 e Linux ARM64. Per una sola piattaforma passare ad esempio `linux arm64` al posto di `all`.

```sh
./scripts/build-configurator.sh 3.0.1 /privato/moduli.pem /privato/uscita all
openssl pkey -in /privato/moduli.pem -pubout -out /privato/uscita/firmatario.pub.pem
```

Lo [script](../scripts/build-configurator.sh) compila la UI con la stessa versione del binario, firma il pacchetto e verifica entrambe le destinazioni prima della copia. Non sovrascrive i pacchetti già presenti. Confrontare l'impronta del firmatario con quella concordata tramite un canale indipendente.

I file locali in `packages/configuratore-fase-6/` sono di collaudo, con chiave dedicata temporanea e impronta firmatario `ed61ffbf16c31a796854a513d758e98aae783377c8257c104914764b7010ad59`. Per controllare le copie eseguire `shasum -a 256 -c SHA256SUMS` nella directory. Per l'impianto reale rifirmare con la propria chiave di distribuzione e usare un nuovo numero di versione.

## Configurare una volta il server Linux

1. Aggiornare gli strumenti di gestione e il supervisore. Come utente del negozio inizializzare un registro nuovo con `shop-module init --root /srv/shop/modules`. Per un registro esistente conservare la directory e includerla nel backup. Impostare `SHOP_MODULE_ROOT=/srv/shop/modules` e `SHOP_CONFIGURATOR=auto` su tutte le superfici. Sostituire eventuali valori espliciti `absent` o `embedded` al momento della commutazione.
2. Creare `~/.config/systemd/user/retepromo-module-configurator.service` adattando i percorsi. Usare la stessa directory di controllo dello shop supervisionato.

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

3. Eseguire `systemctl --user daemon-reload` e `systemctl --user enable retepromo-module-configurator.service`. Aggiungere la coppia `"product-configurator": "retepromo-module-configurator.service"` alla mappa `managed_modules` del launcher mantenendo Stripe e Koala. Con avvio diretto usare `--managed-module product-configurator=retepromo-module-configurator.service`. Evitare registrazioni duplicate in `modules`.
4. Impostare `SHOP_MODULE_PUBLISHERS_DIR` nel file del supervisore con il percorso assoluto delle chiavi pubbliche PEM autorizzate. Solo il proprietario deve poter scrivere directory e file. Per la gestione dal pannello vedere [Firmatari](../README.md#caricamento-di-pacchetti-firmati-dal-pannello). Riavviare il supervisore con la configurazione aggiornata.
5. Con la modalità **Dal pannello**, il proprietario carica in **Moduli** il file per il server, confronta identificatore, versione e firmatario, approva con password e abilita dopo l'installazione. Attendere il completamento di ogni operazione. Controllare disponibilità e preventivo.
6. Si consiglia **Rendi accessorio** per mantenere la vendita ordinaria in caso di guasto. Il proprietario conferma la scelta con password. Ogni nuova installazione parte come **Necessario**, anche dopo la rimozione. Gli aggiornamenti conservano la scelta. Le configurazioni attive richiedono comunque il motore per essere confermate.

## Aggiornamento e recupero

Caricare la nuova versione dallo stesso pannello. Il supervisore chiude il traffico quando è configurato il gate, riavvia le unità e controlla la salute del negozio. Per il configuratore in attivazione verifica contratto, impronte di JS e CSS e una selezione sintetica su socket con UI 2. Le sonde ordinarie restano leggere. Le pagine obsolete devono essere ricaricate.

Se l'avvio fallisce, controllare il risultato del ripristino automatico, la versione attiva, `/health/ready`, il catalogo e un prezzo noto prima di riprovare. Se il ripristino resta incompleto mantenere il traffico sospeso, correggere la causa ed eseguire la [riconciliazione](../README.md#operazioni-dei-moduli-dal-pannello). Il ritorno volontario B → A nel test usa la funzione interna di ripristino. Il pannello non propone un downgrade arbitrario. Per ritirare il modulo controllare prima i carrelli coinvolti, disabilitare e poi rimuovere.

## Prove locali ripetibili

- Con Playwright e Chromium disponibili, build locale di produzione e `PILOT_TEST_DATABASE_URL` su PostgreSQL usa e getta, eseguire [tests/configurator-pilot.sh](../tests/configurator-pilot.sh). Compila la base senza sorgenti premium e confronta le impronte SHA-256 dei binari e dei file pubblici e SSR prima e dopo il ciclo. Verifica anche che reintrodurre i sorgenti lasci identici gli asset della base.
- Il [test del pannello](../cmd/shop-release/configurator_test.go) invia le richieste HTTP del proprietario. Chromium controlla wizard, carrello e pulsante. Due pezzi da 12 € con stampa costano 27 € con A e 28 € con B. Il pulsante passa da “Calcola preventivo” a “Preventivo di prova B”. Tornando ad A si ritrovano 27 € e il pulsante originario. Dopo la rimozione i due ordini conservano la stampa da 3 € e 4 €. La reinstallazione ritrova il listino. Le modifiche di B e il guasto di C esistono solo nelle copie temporanee.
- Per la [prova systemd](../tests/configurator-systemd.sh) creare il kit in una directory privata temporanea. Eseguire dalla radice con gli asset pubblici già compilati.

```sh
kit=$(mktemp -d)
./tests/configurator-fixtures.sh "$kit" linux arm64
(
  export CGO_ENABLED=0 GOOS=linux GOARCH=arm64
  go build -trimpath -o "$kit/" . ./cmd/shop-module ./modules/koala-import ./modules/stripe
  go test -c -trimpath -o "$kit/supervisor.test" ./cmd/shop-release
)
```

Su Linux ARM64 con systemd utente, passare i percorsi assoluti del kit e dello shop visibili da Linux. Il terzo argomento facoltativo aggiunge il collaudo del pacchetto 3.0.1. Usare un database isolato denominato `phase6vm` con URL `postgres://…/phase6vm?sslmode=disable`. Lo script esegue le migrazioni e rimuove le sole unità temporanee. Eliminare poi kit e database di prova. Il kit contiene una chiave privata di test.

```sh
printf '%s\n' "$TEST_DATABASE_URL" | bash tests/configurator-systemd.sh "$kit" "$PWD" "$PWD/packages/configuratore-fase-6"
```

Su Ubuntu ARM64 il [supervisore](../cmd/shop-release/configurator_systemd_test.go) ha ripristinato B dopo il mancato avvio di C, con pulsante e stampa da 4 € verificati. Dopo rimozione, reinstallazione e aggiornamento al pacchetto Linux 3.0.1 la stampa valeva 3 €. Catalogo HTTP e sonde locali hanno risposto con Stripe e Koala attivi. Nessun pagamento o importazione esterna. Il gate HTTPS è stato verificato separatamente con [server TLS di prova](../internal/releaseproxy/gate_test.go). La prova sul proxy dell'impianto, la migrazione e il rientro con dati reali restano in fase 7.
