# F7 · Esportazione catalogo B2B

[Indice](../README.md) · [Dipendenze](../piano-sviluppo.md) · [Prove per ID](../accettazione.md)

Pianificata · ID 30

**Decisione iniziale** · Concordare con un destinatario un campione per ciascun formato. Stabilire unità monetarie, separatori, campi facoltativi e rappresentazione delle varianti.

| Fase | Attività e risultato verificabile |
|---|---|
| F7.1 | Studiare ProductExportService e preparare un dizionario dei campi indipendente dall'API v1. |
| F7.2 | Definire chi richiede e chi scarica il file. Verificare catalogo e prezzi del destinatario, inclusi gruppo e valuta. |
| F7.3 | Produrre CSV di prova con separatori, accenti, virgolette e codici con zeri iniziali. |
| F7.4 | Produrre JSON con tipi e gerarchia di prodotto e varianti documentati. |
| F7.5 | Produrre XML con codifica, elementi ripetuti e caratteri speciali verificati. |
| F7.6 | Generare per lotti in coda, pubblicare soltanto a completamento e gestire riavvio, scadenza e pulizia dei file temporanei. |
| F7.7 | Confrontare i tre formati con la vetrina del cliente. Se i permessi cambiano durante il lavoro, bloccare il download e rigenerare. |
| F7.8 | Collaudare cataloghi crescenti, interruzione e ripresa. Controllare duplicati e impatto sulle richieste della vetrina. |

**Controllo finale** · Registrare prodotti e varianti distinti, righe al secondo, memoria massima e tempo al download. Su due clienti con prezzi diversi confrontare i file normalizzati e i permessi.
