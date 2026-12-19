# Rapporto finale · Macrofase A

[Esiti successivi della macrofase B](consolidamento.md)

[Indice](README.md) · 19 dicembre 2026 · main · 3d0306d

**Consiglio di proseguire lo sviluppo e tenere in sospeso il via libera alla distribuzione indipendente e al rientro storico.** La vendita ordinaria, i calcoli economici e i controlli tra negozi hanno superato le prove descritte. Nessun P0 osservato nel campione. Restano due P1 circoscritti alla distribuzione, tre P2 e un P3. [Registro e criteri di chiusura](registro-anomalie.md).

## Le due decisioni principali

**1. Conservare i mockup nel Configuratore prodotto.** Il flusso di revisione degli ordini passa e il negozio completo gestisce il modulo disattivato. La compilazione della base senza i sorgenti del configuratore fallisce perché rotte e pannello ordini importano direttamente mockups. La distribuzione della sola base richiede di separare questa dipendenza. [Fase 06](06-moduli.md).

**2. Provare esplicitamente la compatibilità di ritorno prima del rilascio.** Lo script storico passa da 114 a 135 migrazioni registrate senza applicare le 21 nuove. Dopo averle eseguite nel laboratorio, la versione corrente supera la procedura guidata IT/EN. Il ritorno al binario 819d043 sul database più recente si ferma a 503. Il clone mantiene tre ordini per 1.780 €, ma il vecchio binario non raggiunge lo stato pronto. Questo limita la procedura storica. Il ripristino separato del backup sintetico PostgreSQL e media è riuscito. [Fasi 04](04-database.md) e [12](12-produzione.md).

## Risultati rilevanti

| Area | Risultato verificato |
|---|---|
| Prezzi | Con promozione del 20% su 108 € di merce e 25,30 € di lavorazioni, il carrello passa da 133,30 € a 111,70 €. Ricarichi, gruppi e coupon verificati su casi campione |
| SaaS | Rete, sandbox Linux, limiti di connessione e test di separazione superati |
| Catalogo condiviso | Tre negozi di prova, 3.000 letture, zero errori e P99 massimo tra i tre campioni pari a 1,323 ms nel gestore locale |
| Qualità | Suite Go ordinaria, race detector e vet superati. Copertura delle istruzioni 63,2%. Node 34/34, Python 9/9. Build SSR e configuratore riuscite |
| Interfaccia | Dashboard e popup superati su due larghezze. Test menu fermo sulla voce Listini. Frase italiana nel ramo coupon a sconto nullo |
| Preview | Release 0.4.0-dev.203 pronta, processo coerente con il manifesto, SSR raggiungibile. Identità con il commit esaminato non attestata |

## Limiti e seguito

I dati raccolti non giustificano una stima di negozi per VPS o un punteggio complessivo di produzione. Prima del via libera commerciale servono anche transazioni nel sandbox del provider, carico concorrente rappresentativo, verifica dei tempi di ripristino e controlli completi per ruolo. [Prove residue per area](stato-avanzamento.md).

La macrofase B può partire dalle condizioni di compilazione indipendente e dalla sequenza migrazione/rientro. Seguiranno i controlli browser e la localizzazione. In C portare i test stabilizzati nella CI. Nessun intervento di queste due macrofasi è stato eseguito.
