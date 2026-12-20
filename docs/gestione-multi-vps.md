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
  condivisibili e già disponibili sulla destinazione. Restano locali
  l'impostazione di segreti Stripe e le credenziali iniziali.
- Codice di prima configurazione o consegna secondo lo stato del negozio.
  Conservare il codice privatamente. Il backup completo sul nodo comporta
  un fermo. Lo storico mostra i dati restituiti dal registro remoto.

Audit su due cluster temporanei. Verificati via SSH lettura dei servizi,
storico, manutenzione, riapertura, riavvio e backup, rifiuto di nodo errato
e generazione superata. Evitata la scadenza della connessione che mantiene
il blocco durante comandi lunghi. Superati lint, tipi, build SSR e 36 test JS.
Nessuna consegna, modifica contrattuale, modifica dei moduli o apertura
di sessioni di assistenza sui negozi della preview.
