# Retepromo Go SaaS su Ubuntu OrbStack

Su Mac apri la [vetrina](http://localhost:8000/), il [catalogo](http://localhost:8000/products)
o l’[amministrazione](http://localhost:8000/admin). Il pannello richiede un account
amministratore del negozio. Per questa installazione già configurata non occorre
eseguire il setup o avviare Docker Compose.

## Configurazione verificata il 15 dicembre 2026

La VM `ubuntu` serve la preview firmata Linux ARM64 **`0.4.0-dev.104`**,
sequenza 104, dal commit `034ff8f` di `feature/saas` con le modifiche locali al catalogo centrale.
Ha sostituito la preview 103. L’impronta SHA-256 del processo web coincide
con quella del pacchetto. Il centrale e [Negozio1](http://negozio1.localhost:8000/)
hanno restituito HTTP 200 in vetrina e `ready` sulla sonda di disponibilità.
All’avvio il server ha aggiornato un negozio senza errori con la migrazione `000113_central_colors`.
La preview 97 aveva applicato la migrazione `000112_central_brands`. **Storico aggiornamenti** conserva gli esiti tra i riavvii.

Il pannello **Negozi** permette di riprendere il setup assistito con
**Mostra credenziali**, consegnare il negozio e controllare **Aggiornamento database**.
Usa **Gestisci moduli** anche prima della consegna e **Storico moduli** per
verificare le variazioni. **Elimina negozio** offre backup completo, solo database
o nessun backup. La scelta è indipendente dall’opzione locale di aggiornamento
senza backup. Il servizio web trova i client PostgreSQL 17 in `pg-client/bin`
tramite il file systemd `rp-shop-web.service.d/postgres-tools.conf`.
PostgreSQL gestisce anche le code (`QUEUE_CONNECTION=database`).
Il rendering lato server è disattivato (`INERTIA_SSR=false`).

Accedi come proprietario e apri [Negozi](http://localhost:8000/admin/shops).
Usa `localhost:8000` per il centrale. Il server distingue i negozi tramite
il nome richiesto dal browser. Per una prova locale inserisci un hostname
come `negozio.localhost` senza porta. Il link di setup aggiunge la porta
8000. Il nome deve risolversi sul Mac verso il loopback. Consulta la
[guida alla creazione dei negozi](negozi.md) per i dettagli.

I percorsi seguenti sono relativi a `~/.local/share/rp-shop/` nella VM.

| Percorso | Contenuto |
| --- | --- |
| `control/current` | Collegamento alla release attiva in `control/releases/` |
| `store.env` | Configurazione privata del negozio, inclusa la connessione PostgreSQL |
| `shops.env` | Configurazione privata del centrale, caricata solo da `rp-shop-web.service` tramite `~/.config/systemd/user/rp-shop-web.service.d/shops.conf` |
| `shops/<id>/media/` | Media privati del singolo negozio |
| `shops/shared-catalog/v1/` | Immagini condivise del catalogo, organizzate per impronta |
| `shops/deleted-backups/` | Archivi creati quando si sceglie un backup durante l’eliminazione |
| `bin/shop-release` | Strumento per verificare e attivare i pacchetti firmati |
| `modules/` | Moduli installati nel negozio |

## Catalogo e moduli

Configura la connessione in [Impostazioni Koala](http://localhost:8000/admin/settings/koala).
Per scegliere i prodotti apri [Importazione Koala](http://localhost:8000/admin/catalog/products/import/koala).
Controlla l’avanzamento nello [storico delle importazioni](http://localhost:8000/admin/catalog/products/import/jobs).
Le pagine disponibili dipendono dai permessi dell’account.

| Modulo | Versione | Servizio nella VM | Stato nel centrale |
| --- | --- | --- | --- |
| Importazione Koala | 1.2.0 | `rp-shop-koala` | Attivo |
| Configuratore prodotti | 4.0.2 | `rp-shop-configurator` | Attivo |
| Catalogo centrale | 1.1.0 | `rp-shop-central-catalog` | Attivo |
| Stripe | 1.0.0 | `rp-shop-stripe` | Installato, inattivo |

Sono attivi anche `rp-shop-web`, `rp-shop-supervisor`, `rp-shop-queue`,
`rp-shop-schedule` e `rp-shop-koala-queue`. Le assegnazioni ai singoli negozi
si controllano in **Gestisci moduli**. [Catalogo centrale](catalogo-condiviso.md)
funziona anche senza configuratore. Per [Stripe per negozio](negozi.md#stripe-per-negozio)
usa credenziali di test dedicate sulla preview HTTP.

## Verifiche dal Mac

```sh
orb list
curl -fsS http://localhost:8000/health/ready
curl -fsS -H 'Host: negozio1.localhost:8000' http://127.0.0.1:8000/health/ready
orb -m ubuntu systemctl --user list-units --all 'rp-shop-*'
orb -m ubuntu bash -lc 'cd ~/.local/share/rp-shop && bin/shop-release deployment-status --root "$PWD/control"'
orb -m ubuntu bash -ec 'pid=$(systemctl --user show -p MainPID --value rp-shop-web.service); readlink /proc/$pid/exe; sha256sum /proc/$pid/exe'
orb -m ubuntu journalctl --user -u rp-shop-web.service -g "Controllo database negozi" -n 1 --no-pager
```

Entrambe le sonde devono restituire `ready`. Verifica che `active.version` indichi
la release attesa e che `fenced` sia `false`. Confronta il percorso del processo
con `active.directory` e la sua impronta con `active.binary_sha256`. Se la VM è spenta, esegui
`orb start ubuntu` e ripeti i controlli. Per diagnosticare problemi del server
o delle importazioni consulta i log dei servizi interessati.

```sh
orb -m ubuntu journalctl --user -u rp-shop-web.service -n 40 --no-pager
orb -m ubuntu journalctl --user -u rp-shop-koala.service -u rp-shop-koala-queue.service -n 40 --no-pager
```

## Aggiornamenti

La VM continua a eseguire la release attiva dopo un cambio di ramo o un push.
Per aggiornarla segui la procedura dei [pacchetti firmati](../README.md#pacchetti-applicativi-firmati)
con canale `preview`, sequenza crescente e chiave pubblica locale `release.pub.pem`.
Per questa preview con dati fittizi usa `bin/shop-release-dev activate --skip-local-backup`
con gli stessi argomenti di attivazione. L’opzione è limitata al canale `preview`
con `APP_URL=http://localhost:8000`. Restano attivi i controlli di firma, schema
e disponibilità. Il comando standard e il supervisore continuano a richiedere
il backup. Prima di usarli, verifica che il ruolo del backup possa leggere
`public.managed_shops`, `public.managed_shop_history`, `public.managed_module_history`
e le sequenze dei due storici.

Annota quali servizi sono attivi.
Ferma i processi che scrivono sul database, il server, il supervisore e i servizi
dei moduli attivi, che mantengono un blocco condiviso su `activation.lock`. Riavvia i servizi precedentemente attivi e ripeti i controlli.
