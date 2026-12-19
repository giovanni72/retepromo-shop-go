# F0.4 e F0.7 · Sequenza di lavoro

[Indice](README.md) · [Architettura](architettura-moduli.md) · [Accettazione](accettazione.md)

## F0.4 · Dipendenze

L'ordine F1–F7 esprime una priorità commerciale. La tabella distingue i prerequisiti tecnici dalle integrazioni facoltative.

| Fase | Prerequisito | Collegamento e alternativa |
|---|---|---|
| F1 | Prezzi, carrello, revisioni e autorizzazioni esistenti | Iniziare con prodotto semplice e configurazione attuale. Riservare uno spazio facoltativo per l'anteprima futura |
| F2 | Destinatario e recapiti per negozio | 40 precede 11. Il riferimento a un PDF richiede 09 o 10 solo se richiesto. WhatsApp funziona separatamente |
| F3 | Modulo configuratore attivo e prodotto con posizioni valide | 08 e 12 si possono collaudare separatamente. F3.6 estende il documento F1. F1 non attende F3 |
| F4 | Sessioni, autorizzazioni e registro del negozio | 05 e 06 indipendenti. L'assegnazione di un agente non conferisce accesso come cliente |
| F5 | Contratto pagamenti verificato e account di prova per il collaudo esterno | Riutilizzare tentativi e rimborsi del checkout. Provare la convivenza con Stripe senza richiederne l'attivazione |
| F6 | Contenuti pubblicabili, file e stati ordine | 43 alimenta i dati FAQ di 45. Valutazioni in 45 solo dopo 37 e moderazione. Il resto della SEO può procedere prima |
| F7 | Regole di visibilità, prezzi per gruppo, cliente di prova e specifica formati | Usare il catalogo locale anche senza Catalogo centrale. Nessuna dipendenza dall'API 32 o dal file stock 31 |

## F0.7 · Come eseguire le sette schede

I dettagli operativi sono nelle [schede F1–F7](README.md). Ciascuna comincia con un caso d'uso e termina con un controllo dell'intero flusso. Le decisioni proposte diventano operative all'avvio dello sviluppo della fase interessata.

1. Riprodurre il caso su dati sintetici. Verificare prima cosa soddisfa già Go. Registrare eventuali differenze intenzionali rispetto a Shop 2.
2. Definire interfacce amministrative e pubbliche, autorizzazioni ed effetti della disattivazione. Se manca un dato essenziale, chiudere la decisione indicata nella scheda prima di vincolare i formati.
3. Realizzare una fase numerata alla volta. Eseguire i test pertinenti e verificare la regressione indicata, inclusi i percorsi a modulo spento. Documentare esito e limiti, audit e Git update per fase secondo le regole del progetto.
4. Alla chiusura di ogni macrofase ripetere il flusso completo e aggiornare lo stato delle voci. Registrare eventuali blocchi esterni separatamente dai test locali. La chiusura non abilita la produzione.

### Misurazioni previste durante lo sviluppo

Usare la VM Ubuntu di OrbStack per i carichi ripetibili. Registrare revisione, risorse, dati, concorrenza, riscaldamento, durata e numero di campioni. Confrontare prima e dopo a condizioni identiche, riportare errori, throughput, p50, p95, p99 e picchi CPU e RAM. Per lavori asincroni separare attesa, elaborazione e disponibilità del risultato. Per grafica distinguere tempo del browser e tempo del server.

Per funzioni nuove rilevare prima il costo del percorso esistente senza la funzione, poi quello del nuovo lavoro isolato e infine l'effetto sul percorso esistente sotto carico. Fissare i limiti prima della prova sulla base del campione iniziale e dei dati [dell'audit D](../audit/macrofase-d.md) solo se confrontabili. Errori di importo, doppie operazioni e accessi tra negozi bloccano la chiusura indipendentemente dai tempi. Per integrazioni esterne usare simulazioni locali sotto carico e prove singole nella sandbox autorizzata.
