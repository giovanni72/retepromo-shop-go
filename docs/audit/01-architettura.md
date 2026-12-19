# 01 · Architettura e responsabilità

[Indice](README.md) · Revisione statica, compilazione e grafo delle dipendenze

Il commit contiene 647 file Go applicativi (71.209 righe con wc -l), 180 file di test Go e 236 file Vue (39.095 righe). Nel conteggio Go sono esclusi i suffissi `_test.go`. Dimensione e responsabilità servono a scegliere dove approfondire, da sole non giustificano una riscrittura.

| Percorso esaminato | Responsabilità osservata | Evidenza |
|---|---|---|
| [Superfici](../../bootstrap/surfaces.go) | Composizione dei due ambienti di autenticazione e dati Inertia | Provider, percorsi cookie e sessioni separati |
| [Rete](../../internal/shops/network.go) | Stato dei negozi e gestione delle istanze | 827 righe, prove di pressione e ripristino in fase 03 |
| [Carrello](../../support/cart/cart.go) | Aggregazione delle quantità, scelta delle tariffe, controllo di validità | 632 righe, esempi economici in fase 05 |
| [Pagamenti](../../support/checkout/online.go) | Coordinamento dei tentativi online | 567 righe, prove di riconciliazione in fase 08 |

**AUD-06-01.** Il grafo di `go list -deps .` contiene un solo pacchetto sotto `app/modules/`, precisamente `product-configurator/mockups`. Tre import diretti collegano il negozio a una funzione opzionale. La prova di rimozione dei sorgenti nella copia temporanea fallisce. [Diagnosi e accettazione](06-moduli.md).

Il checkout usa il preventivo del carrello e conserva una fotografia commerciale. È utile mantenere questo punto comune quando si interviene sul configuratore. Le build ordinarie e vet superano i controlli. Non è stato eseguito un censimento semantico completo delle duplicazioni o del codice inutilizzato.

**Decisione proposta.** Conservare il monolite modulare e risolvere prima la dipendenza dimostrata. Per i file grandi, misurare il beneficio di eventuali estrazioni con gli stessi test di comportamento.
