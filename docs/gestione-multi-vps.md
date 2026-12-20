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
