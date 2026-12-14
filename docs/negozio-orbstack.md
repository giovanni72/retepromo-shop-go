# Negozio singolo su Ubuntu OrbStack

Su Mac apri la [vetrina](http://localhost:8000/), il [catalogo](http://localhost:8000/products)
o l’[amministrazione](http://localhost:8000/admin). Il pannello richiede un account
amministratore del negozio. Per questa installazione già configurata non occorre
eseguire il setup o avviare Docker Compose.

## Configurazione verificata il 15 dicembre 2026

La VM `ubuntu` esegue la preview Linux ARM64 `0.4.0-dev.84` compilata dal
commit `f0258d1`. Catalogo, clienti, ordini e impostazioni appartengono
allo stesso negozio. PostgreSQL gestisce anche le code (`QUEUE_CONNECTION=database`).
Il rendering lato server è disattivato (`INERTIA_SSR=false`).

I percorsi seguenti sono relativi a `~/.local/share/rp-shop/` nella VM.

| Percorso | Contenuto |
| --- | --- |
| `control/current` | Collegamento alla release attiva in `control/releases/` |
| `store.env` | Configurazione privata del negozio, inclusa la connessione PostgreSQL |
| `bin/shop-release` | Strumento per verificare e attivare i pacchetti firmati |
| `modules/` | Moduli installati nel negozio |

## Catalogo e moduli

Configura la connessione in [Impostazioni Koala](http://localhost:8000/admin/settings/koala).
Per scegliere i prodotti apri [Importazione Koala](http://localhost:8000/admin/catalog/products/import/koala).
Controlla l’avanzamento nello [storico delle importazioni](http://localhost:8000/admin/catalog/products/import/jobs).
Le pagine disponibili dipendono dai permessi dell’account.

Koala e il configuratore prodotti sono attivi come servizi separati. La coda
Koala elabora le importazioni. Il servizio Stripe risultava inattivo alla verifica.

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
Prima dell’attivazione verifica il backup e annota quali servizi sono attivi.
Ferma i processi che scrivono sul database, il server e il supervisore durante
il cambio di release. Riavvia i servizi precedentemente attivi e ripeti i controlli.
