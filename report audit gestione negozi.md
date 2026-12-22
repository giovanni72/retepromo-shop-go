# Report audit: gestione negozi nel centrale

- **Data:** 22 dicembre 2026
- **Codice esaminato:** branch `main`, commit `8e8b9f0`
- **Ambito:** gestione dei negozi dal centrale, compresi nodi (VPS), trasferimenti, creazione, eliminazione, backup e operazioni remote
- **Fuori ambito:** supervisore, pacchetti di rilascio, funzionamento interno dei singoli negozi
- **Modifiche al codice:** nessuna

## Sintesi

L'audit ha trovato 7 problemi. I primi tre vanno risolti prima di usare più VPS con clienti reali: possono lasciare un negozio spento o un dominio bloccato, senza una via d'uscita completa dal pannello.

| # | Problema | Priorità | Come è stato verificato |
| --- | --- | --- | --- |
| 1 | Un trasferimento fallito non si può annullare | Alta | Blocco riprodotto. Effetti sugli altri comandi letti nel codice |
| 2 | Il dominio resta bloccato dopo un errore o un'eliminazione | Alta | Riprodotto |
| 3 | Il negozio resta spento se la ripartenza fallisce | Alta | Riprodotto |
| 4 | Ogni trasferimento lascia copie nascoste dei dati | Media | Letto nel codice |
| 5 | Una richiesta lenta può tenere fermo un negozio | Media | Riprodotto |
| 6 | Alcuni negozi possono non ricevere mai il backup completo | Media | Letto nel codice |
| 7 | Il test browser della console negozi è rotto | Bassa | Riprodotto |

I problemi 1, 2 e 4 riguardano solo la gestione con più VPS. Il problema 3 vale anche con un solo nodo, per i backup. I problemi 5 e 6 valgono anche con un solo nodo; il 6 solo se il deposito Restic è configurato.

## Problemi ad alta priorità

### 1. Un trasferimento fallito non si può annullare

**Codice:** [fleet.go, `ScheduleMove`](internal/shops/fleet.go:63), [`advance`](internal/shops/fleet.go:120), [`NodeUpdate`](internal/shops/fleet.go:445), [remote_admin.go](internal/shops/remote_admin.go:67), [NetworkNodes.vue](resources/js/components/admin/NetworkNodes.vue:400)

**Cosa succede.** Il trasferimento viene registrato prima dei controlli di spazio, versione e moduli. Se un controllo fallisce resta "Sospeso" e l'unica azione disponibile è "Riprendi", verso la stessa destinazione. Non esiste un annullamento, né nel pannello né nel server.

**Conseguenze finché resta aperto:**

- non si può avviare un altro trasferimento per lo stesso dominio, nemmeno verso un altro nodo;
- il centrale rifiuta gli aggiornamenti dei nodi di origine e destinazione;
- se il negozio è su un nodo remoto, il centrale rifiuta tutte le operazioni su quel negozio;
- si ferma il calcolo delle proposte di redistribuzione per tutta la rete.

**Stallo tra versioni.** Il trasferimento richiede la stessa versione sui due nodi. Se le versioni sono diverse il controllo fallisce, e il trasferimento rimasto aperto blocca proprio l'aggiornamento che risolverebbe la differenza.

**Se fallisce la copia.** In quel momento il negozio è già fermo. Se la destinazione non torna utilizzabile, dal pannello non si può riaprire il negozio sull'origine.

**Prova.** Con la destinazione "in svuotamento" il trasferimento si è fermato su `check`, sospeso. Un nuovo trasferimento dello stesso dominio è stato respinto dal vincolo `managed_transfer_pending`.

**Correzione proposta:**

1. aggiungere "Annulla trasferimento", ammesso solo prima dell'esclusione definitiva dell'origine (`seal`);
2. se l'origine è già ferma, riaprirla con `Release` dopo aver verificato che la destinazione non sia attiva;
3. rimuovere l'eventuale copia bloccata sulla destinazione;
4. eseguire i controlli di versione, spazio e moduli prima di registrare il trasferimento.

Dopo `seal` l'annullamento deve restare vietato, per non avere due copie attive.

### 2. Il dominio resta bloccato dopo un errore o un'eliminazione

**Codice:** [fleet.go, `Place`](internal/shops/fleet.go:392), [removal.go](internal/shops/removal.go:96), [directory.go](internal/shops/directory.go)

**Cosa succede.** Nella gestione con più VPS il dominio viene assegnato a un nodo in `managed_placements` prima di creare il negozio. Nessun punto del codice rimuove questa assegnazione.

- **Creazione fallita:** il dominio risulta già assegnato e ogni nuovo tentativo viene rifiutato, anche a guasto risolto.
- **Negozio eliminato:** il dominio non si può riutilizzare. Resta anche l'instradamento sul gateway, che da solo basta a impedire una nuova creazione.
- **Elenco:** in entrambi i casi compare un negozio inesistente, con stato "Da verificare".
- **Creazione interrotta:** la richiesta è sincrona. Se la connessione cade mentre il nodo lavora, il negozio può essere creato ma non instradato, senza un comando per completare il collegamento. Questo caso è stato letto nel codice, non riprodotto.

La documentazione ([rete-operativa.md](docs/rete-operativa.md)) prevede di rimuovere a mano le prenotazioni residue, ma il pannello non offre uno strumento per farlo.

**Prova:**

| Passaggio | Risultato |
| --- | --- |
| Creazione con guasto simulato | Operazione non confermata |
| Nuovo tentativo a guasto risolto | "dominio già assegnato", presente in elenco come non aggiornato |
| Creazione ed eliminazione di un secondo negozio | Riuscite, ma il dominio resta in elenco |
| Ricreazione del secondo negozio | "dominio già assegnato" |

**Correzione proposta:**

1. dopo una creazione fallita, chiedere al nodo se il negozio esiste e togliere l'assegnazione solo se la risposta è certa e negativa;
2. se il negozio esiste, completare l'instradamento;
3. all'eliminazione, rimuovere assegnazione e instradamento sul gateway;
4. aggiungere un'azione per i domini rimasti orfani.

### 3. Il negozio resta spento se la ripartenza fallisce

**Codice:** [manage.go, `resume`](internal/shops/manage.go:85), [local_node.go, `Release`](internal/shops/local_node.go:332), [lifecycle.go](internal/shops/lifecycle.go:203)

**Cosa succede.** L'avvio normale, se fallisce, programma un nuovo tentativo dopo 30 secondi. Due percorsi non lo fanno.

- **Dopo un backup o una modifica non riuscita (`resume`):** l'errore viene scartato, senza riga nei log e senza nuovo tentativo. L'attesa massima è di un minuto, contro i 10 previsti per un avvio normale. Nel pannello il negozio risulta "Non disponibile" e si recupera con "Riavvia negozio".
- **All'attivazione dopo un trasferimento (`Release`):** lo sblocco è già registrato ma il negozio non parte. "Riprendi" fallisce perché trova il negozio sbloccato e spento. Il riavvio dal centrale è rifiutato perché il trasferimento è ancora aperto. Occorre riavviare il servizio sul nodo.

Il caso più esposto è il backup completo notturno, che ferma e riavvia i negozi uno alla volta senza un operatore presente.

**Prova.** Con un guasto simulato in ripartenza, dopo 12 secondi il negozio era spento e senza tentativi programmati. Un riavvio manuale lo ha riportato attivo. Dopo un'attivazione fallita, la ripetizione dell'attivazione è stata respinta.

**Correzione proposta:**

1. programmare gli stessi tentativi automatici dell'avvio normale in entrambi i percorsi;
2. registrare l'errore nei log e nello storico del negozio;
3. usare per `resume` lo stesso limite di tempo dell'avvio;
4. nel passo `activate`, se il negozio è sbloccato ma spento, richiederne il riavvio.

## Problemi a priorità media

### 4. Ogni trasferimento lascia copie nascoste dei dati

**Codice:** [transfer.go, `Export`](internal/shops/transfer.go:32), [agent.go, `receive`](internal/shops/agent.go:280)

**Cosa succede.** L'esportazione crea un archivio completo in `SHOPS_ROOT/deleted-backups` sull'origine. La destinazione ne salva un secondo. Nessuno dei due viene cancellato.

- Contengono database e media, con i dati dei clienti in chiaro. Le directory sono private e le credenziali di pagamento restano cifrate.
- Il pannello "Copie archiviate" non li mostra e non ne conta lo spazio.
- "Elimina copia" rimuove la copia `retained_`, non questi archivi. I dati restano quindi sul disco anche dopo un'eliminazione confermata.
- Sono firmati con una chiave temporanea che non viene conservata, quindi il ripristino dal pannello li rifiuta.
- Ogni nuovo tentativo di copia aggiunge un altro archivio sull'origine.

**Correzione proposta:** cancellare l'archivio dell'origine a trasferimento concluso e quello della destinazione dopo l'importazione. Prima di ogni nuovo tentativo rimuovere quello precedente. Prevedere una pulizia controllata per gli archivi già presenti, senza toccare i backup creati dagli operatori, che stanno nella stessa cartella.

### 5. Una richiesta lenta può tenere fermo un negozio

**Codice:** [manage.go, `stopStore`](internal/shops/manage.go:68), [network.go](network.go:114)

**Cosa succede.** Riavvio, backup, cambio moduli, eliminazione e trasferimento tolgono il negozio dalla rete e poi aspettano la fine delle richieste già aperte. L'attesa non ha limite. Il server limita solo la lettura delle intestazioni, non quella del contenuto o l'invio della risposta.

Un caricamento molto lento, anche intenzionale, può quindi tenere il negozio non disponibile e bloccare le altre operazioni sullo stesso dominio.

**Prova.** Con una richiesta lasciata aperta, dopo 5 secondi il riavvio era ancora in attesa e il negozio fuori dalla rete.

**Attenuazione.** Un proxy che accumula richieste e risposte riduce il rischio. La configurazione del proxy reale non è stata verificata.

**Correzione proposta:** dare un tempo massimo all'attesa, poi interrompere le richieste rimaste. Aggiungere limiti di lettura e scrittura compatibili con i caricamenti grandi.

### 6. Alcuni negozi possono non ricevere mai il backup completo

**Codice:** [vault.go, `monitorVault`](internal/shops/vault.go:203)

**Cosa succede.** I backup completi partono solo tra le 02 e le 03 UTC, uno alla volta e sempre in ordine alfabetico di dominio. Ogni lavoro comprende fermo, copia, invio e verifica.

Se un'ora non basta per tutti, la notte successiva si riparte dagli stessi negozi. Gli ultimi dell'elenco restano sempre esclusi. La documentazione dice che un negozio non raggiunto "attende quella successiva", ma con questo ordine può non arrivare mai il suo turno.

I backup del solo database, previsti ogni 6 ore, non dipendono da questa finestra.

**Correzione proposta:** ordinare i negozi dal backup completo verificato più vecchio, con precedenza a chi non ne ha. Segnalare nel pannello i negozi oltre una soglia, per esempio 48 ore.

## Problemi a priorità bassa

### 7. Il test browser della console negozi è rotto

**Codice:** [shop-console.mjs](tests/shop-console.mjs:200), righe 200, 218 e 235

**Cosa succede.** Il commit `8e8b9f0` ha riservato Koala al centrale e tolto le sue opzioni dai negozi. Il test le cerca ancora e si interrompe. È un problema del test, non del pannello.

**Prova.** Una copia temporanea senza i tre controlli su Koala passa a 375 e 1440 px.

**Correzione proposta:** togliere i tre passaggi, sostituendoli con un controllo che Koala non sia proposto ai negozi.

## Osservazioni aggiuntive

Punti notati leggendo il codice, non riprodotti e non compresi nei 7 problemi.

- **Eliminazione dei negozi remoti:** dal centrale non è disponibile. Si può eliminare solo un negozio del nodo locale.
- **Durata dei trasferimenti:** l'agente interrompe ogni comando dopo 30 minuti, il centrale dopo 60 minuti complessivi. Un negozio con molti media può superare il limite della copia. Va misurato con un catalogo reale.
- **Comandi contemporanei:** ogni agente ne accetta 4 e chiude subito gli altri. Con più operazioni lunghe anche la sonda può fallire e il nodo risultare irraggiungibile.
- **Messaggi di creazione:** con più VPS ogni errore produce lo stesso avviso generico, anche quando la causa è nota, come capacità insufficiente o dominio occupato.

## Aspetti verificati senza problemi

- Le pagine e le azioni di rete sono riservate al proprietario del centrale. Le modifiche alla rete e ai negozi richiedono di nuovo la password.
- Le operazioni remote controllano nodo, versione, generazione, riferimento e assegnazione del dominio.
- Il collegamento SSH accetta solo alias configurati, con verifica dell'identità del server e comando forzato.
- Gli archivi ricevuti sono controllati per percorsi, tipo di file, firma e impronta.
- L'origine viene esclusa in modo definitivo prima di attivare la destinazione. Dopo quel punto non si può riaprire per errore.
- Il trasferimento riprende correttamente dopo un guasto del gateway e il riavvio del centrale, senza perdita o duplicazione di ordini nel test.

## Verifiche eseguite

| Verifica | Esito |
| --- | --- |
| `go test ./...` | Superata |
| `go vet` sui pacchetti interessati | Superata |
| `scripts/test-transfer.sh` (due nodi di prova, registro piani, avvisi, backup Restic) | Superata |
| `npm run types:check` e `npm run check` | Superate |
| `tests/network-nodes.test.mjs` e `tests/shop-network.test.mjs` | 9 test superati |
| `tests/shop-plans.mjs` | Superata a 375 e 1440 px |
| `tests/shop-console.mjs` | **Fallita**, vedi problema 7 |
| Prova dedicata ai problemi 1, 2, 3 e 5 su PostgreSQL 17 temporaneo | Comportamenti confermati |

La prova dedicata ha usato negozi, gateway e secondo nodo simulati. È stata tenuta fuori dal progetto e il database temporaneo è stato rimosso.

## Limiti dell'audit

- Non sono stati provati VPS reali, il gateway Nginx reale e la VM di staging.
- Non sono stati eseguiti pagamenti reali né misurati i tempi di fermo.
- I problemi 4 e 6, lo stallo tra versioni e il blocco degli aggiornamenti (problema 1) derivano dalla lettura del codice.

## Ordine di intervento consigliato

1. Ripartenza automatica (problema 3): intervento contenuto, utile anche con un solo nodo.
2. Pulizia di assegnazioni e instradamenti (problema 2).
3. Annullamento dei trasferimenti (problema 1): il più delicato, richiede prove sui due nodi.
4. Archivi residui dei trasferimenti (problema 4).
5. Limite all'attesa delle richieste (problema 5) e ordine dei backup (problema 6).
6. Aggiornamento del test della console (problema 7), possibile in qualsiasi momento.
