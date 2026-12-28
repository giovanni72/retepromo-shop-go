# Staging locale sulla 9000

La VM OrbStack `rp-staging` simula un primo nodo con centrale e negozio
pilota. La [preview sulla 8000](negozio-orbstack.md) rimane indipendente.
Il push Git non aggiorna nessuno dei due ambienti. La scelta di attivare
una candidata sul canale `stable` del laboratorio è esplicita.

## Entrare e controllare la release

| Servizio | Indirizzo |
| --- | --- |
| Sito centrale | [staging.localhost:9000](http://staging.localhost:9000/) |
| Pannello centrale | [Accesso amministratore](http://admin.staging.localhost:9000/admin/login) |
| Negozio pilota | [Vetrina](http://pilota.staging.localhost:9000/) · [Pannello](http://pilota.staging.localhost:9000/admin/login) |
| Posta di prova | [Mailpit](http://localhost:19025/) |

Apri i domini indicati per tenere separate le sessioni. Dalla radice del
repository sul Mac, esegui il comando relativo al pannello desiderato.
Stampa email e password di prova. Tienile fuori da log e ticket.

```sh
bash scripts/staging/stage.sh access centrale
bash scripts/staging/stage.sh access pilota
```

Le credenziali iniziali sono nei file privati `centrale.login` e
`pilota.login` sotto `/home/retepromo/.local/share/rp-shop` nella VM.
Se modifichi una password dal pannello, il file conserva quella iniziale.

Questi controlli lasciano invariata la release. Per la sessione del 29
dicembre 2026 la sequenza è 4 e l'ultima migrazione attesa è la 174.

```sh
bash scripts/staging/stage.sh check 4
bash scripts/staging/stage.sh data 174
bash scripts/staging/test-guards.sh 4
bash scripts/staging/stage.sh data restore
```

- `check` confronta il pacchetto firmato con il registro di attivazione,
  la directory corrente e il binario del processo web. Controlla supervisore,
  SSR, coda, scheduler, registro moduli, servizi, code dedicate e stato
  delle migrazioni dei negozi.
- `data 174` verifica l'ultima migrazione sul centrale e sul pilota,
  il cliente e l'ordine sintetici, le impronte dei file iniziali e quattro
  pagine HTTP. Il numero identifica la migrazione, non il totale delle righe.
- `test-guards.sh` altera copie temporanee sul Mac e intercetta le chiamate
  a OrbStack. I messaggi `FAILED` e `Signature Verification Failure` sono
  attesi. Il risultato valido termina con `Prove di rifiuto superate`.
- `data restore` richiede almeno due backup del centrale e due dump del
  pilota. Avvia un PostgreSQL 17 temporaneo sulla porta locale 25432 nella
  VM, verifica e ripristina i backup del centrale con `shop-recovery` e
  importa i dump del pilota con `pg_restore`. Verifica il collegamento al
  pilota e i dati dell'ordine, mostra le ultime migrazioni e rimuove il
  cluster dopo l'arresto. Occorre spazio libero per le copie ripristinate.

## Preparare la candidata successiva

Servono OrbStack su Mac ARM64, Git con la storia del progetto, Bash,
Go secondo `go.mod`, Node 24 con npm, Python 3, OpenSSL 3 con Ed25519,
`shasum`, `tar` di macOS e `nc`. Esegui i comandi sul Mac dalla radice
del repository. Controlla il commit con `git log -1` e verifica i test
prima di firmare. Questa è una prova di distribuzione locale, senza tag Git.

Esempio per la sequenza 5. Scegli versione e sequenza entrambe crescenti.
Il profilo `full` include i sette moduli. Il profilo `catalog` serve per
riprodurre le prime due tappe storiche su un laboratorio vuoto.

```sh
bash scripts/staging/build.sh 0.1.4 5 HEAD full
bash scripts/staging/test-guards.sh 5
bash scripts/staging/stage.sh send 5
```

La build parte da un clone pulito del commit specificato. Compila frontend
e SSR, applicazione, recupero, strumenti e moduli. Verifica le firme e la
revisione Git del feed. La matrice [modules.tsv](../scripts/staging/modules.tsv)
indica identificativo, versione, stato richiesto e commit di ogni modulo.
Lo script la legge dal checkout di lavoro. Controllane le modifiche prima
della build. Quando cambia il contenuto di un modulo, aggiorna sia versione
sia commit. Il motore del supervisore ha versione e commit propri in
[build.sh](../scripts/staging/build.sh).

Il Mac conserva le quattro chiavi private del laboratorio in
`~/.local/share/rp-staging/keys`. La VM riceve solo le chiavi pubbliche
di firma. `arm64/<sequenza>` sotto la stessa radice sul Mac contiene il
pacchetto, il feed, i moduli, gli strumenti e la distinta firmata
`SHA256SUMS`. Conserva queste cartelle per le verifiche. La sequenza
è monouso. `send` verifica la distinta e copia la candidata in una nuova
directory della VM, lasciando invariato il feed servito.

### Attivare sul laboratorio

Solo se cambia il motore firmato, esegui prima
`bash scripts/staging/stage.sh engine 5`. Questo passaggio riavvia il
supervisore e ne verifica la disponibilità. Il motore attuale è `1.0.1`.

```sh
bash scripts/staging/stage.sh update 5
bash scripts/staging/stage.sh modules 5
bash scripts/staging/stage.sh check 5
bash scripts/staging/stage.sh data 174
```

Sostituisci 174 con la migrazione prevista dalla candidata. `update`
pubblica il feed interno e attende l'esito della richiesta al supervisore.
Durante l'attivazione sono possibili brevi risposte HTTP 503. `modules`
installa o aggiorna i pacchetti tramite il supervisore e attiva quelli
indicati con `on`. Distanzia le richieste per rispettare il limite di
riavvii di systemd. In caso di moduli in più o stati incompatibili si ferma
senza rimuovere o disattivare moduli automaticamente.

Controlla i due accessi, la vetrina e l'operazione interessata dalla
modifica. Con le credenziali originali e i file di accesso presenti,
`bash scripts/staging/stage.sh fixture` ripete i due login HTTP.
Per migrazioni dello schema ripeti anche `data restore`.

### Simulare due guasti prima dell'aggiornamento

Solo sulla VM di laboratorio, **dopo** `send` e l'eventuale aggiornamento
del motore, **prima** di `update`. Usa una candidata successiva alla release
attiva. Il test `fault` interrompe temporaneamente il servizio.

```sh
bash scripts/staging/stage.sh preflight 5
bash scripts/staging/stage.sh fault 5
```

1. `preflight` rende temporaneamente non scrivibile il registro dei backup.
   L'operazione deve fallire lasciando invariati processo web e release.
2. `fault` crea un file temporaneo illeggibile fra i media. Il backup a
   servizi fermi deve fallire prima delle migrazioni. Il test richiede
   il riavvio del web sulla release precedente e controlla la sua impronta.

Entrambe le prove rimuovono la condizione di guasto all'uscita e lasciano
pubblicata la candidata locale per il tentativo successivo. Controlla
l'esito prima di procedere. Se il registro segnala `fenced`, fermati e
segui le [istruzioni di recupero](../README.md#attivazione-coordinata).
Dopo l'inizio delle migrazioni un ritorno al vecchio binario potrebbe
lasciare lo schema incompatibile. Conserva il blocco e ripristina su una
destinazione nuova.

## Preparare un laboratorio vuoto

Usa questa sequenza soltanto su un Mac senza VM `rp-staging` e senza
le sequenze indicate. La creazione richiede rete per i pacchetti Ubuntu,
PostgreSQL, Node e Mailpit. La VM Ubuntu 24.04 ARM64 ha 4 CPU e 8 GiB
come limiti di prova. Non monta la home del Mac. I database PostgreSQL 17,
i segreti, i media e le code appartengono al laboratorio.

```sh
bash scripts/staging/stage.sh create
bash scripts/staging/build.sh 0.1.0 1 ebd7c309 catalog
bash scripts/staging/stage.sh trust
bash scripts/staging/stage.sh send 1
bash scripts/staging/stage.sh install 1
bash scripts/staging/stage.sh modules 1
bash scripts/staging/stage.sh fixture
bash scripts/staging/stage.sh data seed
bash scripts/staging/stage.sh check 1
bash scripts/staging/stage.sh data 172
```

`trust` inizializza una sola volta le chiavi di verifica. `install`
esegue prima la simulazione e poi la prima installazione. `fixture`
crea il pilota con catalogo dimostrativo e configura i due amministratori
via HTTP. `data seed` richiede un pilota senza ordini e inserisce via SQL
un cliente e un ordine da 12,50 euro. Registra le impronte dei media.
Conserva i dati di prova durante tutti i passaggi successivi.

Per ripetere il percorso, compila una riga alla volta usando la tabella
seguente e la sintassi `build.sh VERSIONE SEQUENZA COMMIT PROFILO`.
Per ogni riga dopo la prima esegui `send`, `update`, `modules`, `check`
e `data` con i numeri corrispondenti. Prova i due guasti prima dell'ultimo
aggiornamento e completa con `data restore`. Una nuova installazione usa
già il motore corretto fin dalla prima tappa.

## Registro del collaudo del 29 dicembre 2026

| Versione locale | Sequenza | Commit base | Profilo | Ultima migrazione | Righe registro |
| --- | --- | --- | --- | --- | --- |
| 0.1.0 | 1 | `ebd7c309` | catalog | 172 | 177 |
| 0.1.1 | 2 | `e748653b` | catalog | 173 | 178 |
| 0.1.2 | 3 | `8f9a0f50` | full | 174 | 179 |
| 0.1.3 | 4 | `5d543dce` | full | 174 | 179 |

Le due migrazioni consecutive hanno raggiunto centrale e pilota. Durante
l'audit il primo motore fermava i servizi prima di accorgersi che il
registro dei backup era inaccessibile. Dopo il passaggio da `1.0.0` a
`1.0.1` il controllo ha respinto l'aggiornamento senza riavviare il web.
Il guasto sul backup dei media ha riavviato la 0.1.2. La ripetizione senza
guasto ha portato alla 0.1.3. Una seconda attivazione della sequenza 4 è
stata respinta.

Sul centrale sono attivi Catalogo centrale 1.1.0, Configuratore 4.8.20,
Koala 1.0.2, Fornitori 1.5.7 e Assistente AI 1.9.1. Stripe 1.1.1 e PayPal
1.0.1 sono installati e disattivati. Dopo il riavvio della VM sono stati
verificati i login, il prodotto, l'ordine, le 18 impronte dei media, la
posta locale e i servizi. Prova di recupero completata su tre backup del
centrale e due dump del pilota. I media del pilota sono stati confrontati
sul posto. Resta da provare un ripristino completo da una copia esterna.

## Confini della prova

L'applicazione gira con `APP_ENV=production` e debug disattivato. Nginx
serve HTTP locale sulla 9000. Il feed usa HTTPS su `127.0.0.1:18449` con
certificato di 180 giorni attendibile nella VM. Prima della scadenza
occorre rinnovarlo. Mailpit riceve su `127.0.0.1:19026`. nftables blocca le
connessioni esterne dell'utente applicativo. Usa solo dati sintetici.

La verifica riguarda Linux ARM64 locale. Restano da validare l'architettura
della VPS scelta, DNS e TLS pubblici, backup esterni e integrazioni reali.
L'ordine sintetico verifica la persistenza dei dati. Il collaudo non ha
eseguito un checkout con pagamento, import esterni o inferenza AI. Le
chiavi e i pacchetti del laboratorio restano separati dalla produzione.
