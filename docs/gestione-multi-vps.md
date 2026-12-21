# Gestione multi-VPS dopo la preview 218

Il laboratorio OrbStack parte con negozio1.localhost su ubuntu (generazione 1)
e collaudo-vps.localhost su rp-node2 (generazione 8). I test di trasferimento
usano database temporanei. Gli aggiornamenti Git precedono l'attivazione
coordinata dei binari. Conservare una copia dei registri prima di migrare.

## 1. Elenco globale

In Negozi, Tutti i negozi della rete riunisce i dati locali e le letture
degli agenti ogni 30 secondi. Il proprietario può cercare per dominio,
cliente, piano, scadenza o modulo e filtrare VPS e stato. Le sezioni locali
rimangono distinte. La migrazione 20 conserva in managed_nodes.inventory
i metadati remoti, compresi email e contratto. Proteggere il registro e
i backup come dati personali. Nessuna password è inclusa nell'elenco.

L'assegnazione centrale prevale sulle copie in transito. Dopo 90 secondi
senza sonda i dati sono indicativi. Un trattino indica una misura assente.
Ultimo backup locale indica l'ultimo evento Backup completo sul nodo,
senza garanzia di disponibilità o verifica dell'archivio.

Audit prima della pubblicazione. Corretto il caso del centrale privo di
negozi locali che apriva automaticamente il modulo di creazione. Verificati
deduplicazione, destinazione assente e sonda scaduta. Superati il test SSH
con due PostgreSQL 17 isolati, test e vet del pacchetto shops, 36 test JS,
controllo tipi, lint e build SSR. Prova sulla preview rinviata alla
distribuzione coordinata.

## 2. Operazioni sul negozio remoto

Dall'elenco globale espandi Gestione remota sul dominio assegnato.
Ogni invio richiede la password del proprietario, verificata dal centrale.
Il coordinatore controlla sonda, release, gateway, assegnazione e trasferimenti
pendenti e acquisisce il blocco del dominio. L'agente confronta generazione
e riferimento prima di eseguire il comando. Un esito incerto richiede di
controllare lo storico prima di ripetere l'operazione.

- Verifica servizi, storico attività e migrazioni, riavvio e stato vetrina.
- Assistenza in una nuova scheda con motivo obbligatorio e revoca. Il
  codice monouso dura cinque minuti. La sessione ha una scadenza separata.
- Modifica contratto e quota, rinnovo, assegnazione o rimozione dei moduli
  condivisibili e già disponibili sulla destinazione. Il centrale può configurare Stripe e PayPal durante l’allestimento assistito. Dopo la consegna il proprietario usa [Pagamenti](pagamenti-proprietario.md) sul negozio. La sonda raccoglie le richieste pendenti tramite l’agente senza esportare i segreti del commerciante.
- Codice di prima configurazione o consegna secondo lo stato del negozio.
  Conservare il codice privatamente. Il backup completo sul nodo comporta
  un fermo. Lo storico mostra i dati restituiti dal registro remoto.

Audit su due cluster temporanei. Verificati via SSH lettura dei servizi,
storico, manutenzione, riapertura, riavvio e backup, rifiuto di nodo errato
e generazione superata. Evitata la scadenza della connessione che mantiene
il blocco durante comandi lunghi. Superati lint, tipi, build SSR e 36 test JS.
Nessuna consegna, modifica contrattuale, modifica dei moduli o apertura
di sessioni di assistenza sui negozi della preview.

## 3. Copie indipendenti e verifica

La migrazione 21 aggiunge managed_backups e il riepilogo delle sonde.
Configurazione facoltativa su ciascun nodo, dopo aver installato Restic
con supporto a restore --verify e inizializzato un deposito separato.

| Variabile | Valore |
| --- | --- |
| SHOPS_BACKUP_NODE | Identificatore univoco del VPS |
| SHOPS_RESTIC_REPOSITORY | Percorso assoluto su volume indipendente o sftp:alias:/percorso |
| SHOPS_RESTIC_PASSWORD_FILE | Percorso assoluto del file privato 0600 fuori dalla radice negozi |

Usare una chiave SSH dedicata, verificare il server SFTP e custodire una
seconda copia della password separatamente dal deposito. Senza deposito
configurato il servizio resta disattivato. La preview non invia dati fuori
dalle VM. Il Mac ha Restic 0.19.1, rp-node2 non ha Restic installato.

Il servizio web controlla ogni minuto. Intervallo minimo di un'ora per
le tabelle managed_* del registro e sei ore per il database di ciascun
negozio disponibile. Avvio dei completi nella finestra 02–03 UTC con
intervallo minimo 23 ore. Pianificare un fermo per la creazione del completo.
Il negozio riparte prima dell'invio. Prevedere spazio per copia e verifica.
I lavori sono seriali. Un negozio non raggiunto nella finestra attende
quella successiva. Controllare le date, compresi gli eventuali errori.

Backup programmati indica avvio, esito, dimensione logica e identificativo
dell'ultimo snapshot verificato. Ogni esecuzione estrae i file in uno spazio
privato temporaneo e confronta l'impronta. Un deposito non raggiungibile
ha una segnalazione dedicata. Verificare regolarmente anche il ripristino
applicativo isolato con chiavi, configurazione, ruoli e moduli separati.
Il dump del registro da solo non ricostruisce il VPS.

Per il recupero usare restic restore ID --target DIRECTORY_NUOVA --verify
su un host isolato. Per i completi verificare la firma del negozio con le
chiavi originali e seguire il flusso di ripristino in una rete di prova.
Politica proposta per un deposito dedicato, da revisionare prima di rimuovere
qualsiasi copia. Usare le variabili standard RESTIC_REPOSITORY e
RESTIC_PASSWORD_FILE per il client e limitare la selezione al proprio host.

```sh
restic forget --host "$SHOPS_BACKUP_NODE" --group-by host,tags --tag registry --keep-hourly 168 --dry-run
restic forget --host "$SHOPS_BACKUP_NODE" --group-by host,tags --tag database --keep-within 7d --dry-run
restic forget --host "$SHOPS_BACKUP_NODE" --group-by host,tags --tag full --keep-daily 14 --keep-weekly 8 --keep-monthly 6 --dry-run
```

Audit. Il primo test non poteva scrivere nella cache utente. Disattivata
la cache Restic anche in verifica. Superati recupero dei file, rifiuto
del file password leggibile da altri, dump e ripristino dei file del
registro PostgreSQL temporaneo con controllo di doppia esecuzione.
scripts/test-network-recovery.sh ha avviato il cluster ricostruito e
verificato ordine e media in un container isolato. Non è stato eseguito
un ripristino completo dei dati della preview o un invio SFTP reale.

## 4. Monitoraggio e continuità

Su ogni nodo installare scripts/monitor_fleet.py in ~/.local/share/rp-shop/bin
e le due unità scripts/rp-monitor.* in ~/.config/systemd/user. Nella radice
rp-shop creare monitor.json privato, ad esempio

```json
{"node":"ubuntu","http":{"gateway":["http://127.0.0.1:8000/health/ready","localhost:8000"]},"vault":false}
```

Eseguire `systemctl --user daemon-reload` e `systemctl --user enable --now rp-monitor.timer`.
Includere gli host pubblici tramite gateway e un accesso diretto per nodo.
Aggiornare i test diretti dopo ogni trasferimento. Per TLS usare URL HTTPS
con hostname reale e CA attendibile. Soglie predefinite ms 1500, tls_days 15,
jobs 100, min_mib 2048. Segnalati anche errori job nelle ultime 24 ore,
campioni mancanti da oltre 180 s, connessioni PostgreSQL dall'85% e
proiezione lineare di esaurimento entro 7 giorni su 1–24 ore di storico.
La coda comprende anche lavori differiti. Con vault attivo verifiche attese
entro 2, 7 e 26 ore per registro, database e completo.

Transizioni su journal, stato e latenze in monitor-state.json. In caso di
errore di invio si ritenta al ciclo successivo con lo stato corrente.
Un solo canale in monitor.env (0600), in ordine di precedenza SMTP_HOST
con SMTP_USER, SMTP_PASSWORD, MAIL_FROM, MAIL_TO via TLS implicito,
WEBHOOK HTTPS JSON con campo text oppure TELEGRAM_TOKEN e TELEGRAM_CHAT.
Senza configurazione resta locale. Verificare anche la freschezza di at
da un sistema indipendente per rilevare la perdita dell'intera VM.

Audit. Test Python con guasti simulati, deduplicazione, retry e rientro,
test Go e vet mirati, scripts/test-transfer.sh con cluster temporanei.
Durante un guasto di instradamento abbiamo chiuso centrale e socket agente
del secondo nodo. Il negozio già assegnato ha risposto 200 direttamente,
poi il trasferimento sospeso è ripreso dopo il riavvio. Questo test non
garantisce la raggiungibilità pubblica se cade il gateway. Nessun arresto
del DB della preview, nessun invio esterno. TLS e saturazione PostgreSQL
sono stati simulati nel test Python.

## 5. Capacità per singolo negozio

In elenco il traffico è l'ultima finestra di 30 secondi, il P95 usa
fino a 2048 osservazioni. Una query per negozio ogni minuto sul pool
di gestione (timeout 2 s) misura dimensione PostgreSQL, connessioni
inclusa la sonda, ordini e lavori falliti nelle 24 ore, coda e import
in corso o accodati. CPU e RAM sono condivise e restano a livello VPS.

La proposta è manuale. A parità di priorità vengono prima i negozi
che riducono di più il divario di carico in valore assoluto. Punteggio
indicativo per negozio, da tarare con dati reali

```text
richieste × (1 + min(2, P95 in ms / 500)) + 5 × rifiuti
+ lavori + 20 × import + ordini / 24 + GiB di database e media
```

Per una proposta basata sul solo carico servono almeno due negozi
sull'origine, almeno 30 punti complessivi, miglioramento del 15% sul
totale e campioni completi (90 s traffico, 180 s SQL). In mancanza
restano le regole di capacità e conteggio. Svuotamento e allarmi
mantengono la precedenza. Il margine in MiB è la stima a regime
dopo la copia. Resta necessario spazio triplo per il trasferimento.

Audit. A parità di numero, pesi 80+30 contro 20+15, il negozio da 30
riduce il divario da 75 a 15. Quello da 80 lo aumenterebbe a 85.
Verificati campioni scaduti o mancanti, dominio in movimento, passaggio
JSON e assenza di suggerimento per il solo carico con un negozio per nodo.
Superati test di piazzamento, 36 test JS, check, types:check e build SSR.
Superati anche go test ./..., go vet ./... e scripts/test-transfer.sh con cluster isolati.

Per il [profilo a una VPS e la continuità su OrbStack](orbstack-continuita.md) consultare la guida del laboratorio.
