# Retepromo Go SaaS su Ubuntu OrbStack

Su Mac apri la [vetrina](http://localhost:8000/), il [catalogo](http://localhost:8000/products)
o l’[amministrazione](http://localhost:8000/admin). Il pannello richiede un account
amministratore del negozio. Per questa installazione già configurata non occorre
eseguire il setup o avviare Docker Compose.

## Configurazione verificata il 15 dicembre 2026

La VM `ubuntu` esegue la preview Linux ARM64 `0.4.0-dev.95` compilata da
`feature/saas` con le modifiche locali successive a `5dfa265`. Il negozio
esistente è il centrale. La pagina Negozi include il setup assistito,
la consegna al cliente e il riepilogo **Aggiornamento database**.
Per i negozi da consegnare **Mostra credenziali** permette di riprendere il setup.
La preview 95 include **Gestisci moduli**, **Storico moduli** ed **Elimina negozio**. I backup
espliciti di eliminazione sono indipendenti dall’opzione locale di aggiornamento
senza backup. Il servizio web trova i client PostgreSQL 17 in `pg-client/bin`
tramite il file systemd `rp-shop-web.service.d/postgres-tools.conf`.
Dalla preview 88 **Storico aggiornamenti** conserva gli esiti anche dopo
i riavvii. Il primo controllo ha registrato un negozio già in linea con
114 migrazioni su 114 e nessun errore. Per controllare gli avvii successivi usa
`journalctl --user -u rp-shop-web.service -g "Controllo database negozi"` nella VM.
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
| `shops/` | Directory privata per i media dei negozi creati dal centrale |
| `bin/shop-release` | Strumento per verificare e attivare i pacchetti firmati |
| `modules/` | Moduli installati nel negozio |

## Catalogo e moduli

Configura la connessione in [Impostazioni Koala](http://localhost:8000/admin/settings/koala).
Per scegliere i prodotti apri [Importazione Koala](http://localhost:8000/admin/catalog/products/import/koala).
Controlla l’avanzamento nello [storico delle importazioni](http://localhost:8000/admin/catalog/products/import/jobs).
Le pagine disponibili dipendono dai permessi dell’account.

Koala, il configuratore prodotti e Catalogo centrale 1.0.0 sono attivi come servizi separati.
Il supervisore gestisce anche `rp-shop-central-catalog.service`. La coda
Koala elabora le importazioni. Il pacchetto firmato Stripe 1.0.0 è installato e
inattivo nel centrale. Per una prova del singolo negozio usa **Gestisci moduli**
con credenziali di test dedicate. Consulta la [guida ai moduli](negozi.md).

## Verifiche dal Mac

```sh
orb list
curl -fsS http://localhost:8000/health/ready
orb -m ubuntu systemctl --user list-units --all 'rp-shop-*'
orb -m ubuntu bash -lc 'cd ~/.local/share/rp-shop && bin/shop-release deployment-status --root "$PWD/control"'
```

Il controllo HTTP deve restituire `ready`. Verifica che `active.version` indichi
la release attesa e che `fenced` sia `false`. Se la VM è spenta, esegui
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
`public.managed_shops` e `public.managed_shop_history`, create dal ruolo di provisioning.

Annota quali servizi sono attivi.
Ferma i processi che scrivono sul database, il server e il supervisore durante
il cambio di release. Riavvia i servizi precedentemente attivi e ripeti i controlli.
