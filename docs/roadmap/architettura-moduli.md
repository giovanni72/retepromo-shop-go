# F0.3 e F0.5 · Responsabilità e regole comuni

[Indice](README.md) · [Piano](piano-sviluppo.md)

## F0.3 · Proposta di distribuzione

La ripartizione segue chi possiede i dati e chi deve poter disattivare la funzione. Le nuove estensioni sono proposte da verificare con [inventario](../../services/module_inventory.go) e [sistema dei moduli](../../internal/shopmodules) prima di creare nuovi pacchetti.

| Collocazione | ID | Motivazione e comportamento in assenza della funzione |
|---|---|---|
| Nucleo documentale del negozio | 09, 10, 15, 16 | Legge dati di catalogo, carrello e ordine. Il prodotto semplice resta utilizzabile senza configuratore. Gli allegati hanno autorizzazioni proprie |
| Nucleo commerciale | 11, 39, 40 | Contatti e recapiti appartengono al negozio. Nascondere il canale privo di configurazione. Il configuratore può richiamare la pagina comune |
| Nucleo amministrativo | 06 | Il negozio gestisce sessioni e registro. Permesso dedicato disattivato per chi ne è privo |
| Nucleo vetrina | 42, 43, 44, 45 | Menu, contenuti, pubblicazione e indicizzazione condividono dominio e lingua. I file riservati restano fuori dai contenuti pubblici |
| Estensione del [configuratore](../configuratore.md) | 08, 12 | Il modulo governa gruppi e posizioni. Il negozio conserva file e riferimenti degli ordini esistenti anche dopo la disattivazione |
| Modulo opzionale Agenti | 05 | Nascondere campi e filtri quando assente. Conservare i clienti e consentire la normale amministrazione |
| Modulo opzionale PayPal | 17 | Disabilitare nuovi tentativi in assenza del modulo. Prima della rimozione verificare tentativi e rimborsi aperti, mantenendo la riconciliazione finché necessaria |
| Modulo opzionale Recensioni | 37 | Disabilitare raccolta, inviti e valutazioni pubblicate quando il modulo è spento. Nessun effetto sulla consegna |
| Modulo opzionale Esportazione | 30 | Interrompere nuove elaborazioni e accessi ai file disabilitati. Catalogo e importazioni conservano il proprio ciclo |

## F0.5 · Contratti da verificare in sviluppo

1. **Isolamento.** Seguire il [modello dei negozi](../negozi.md). Risolvere negozio, dominio, lingua e identità sul server. Controllare permessi anche per URL diretti, lavori in coda e risorse già generate. Le impostazioni del centrale richiedono una scelta esplicita per ogni negozio.
2. **Prezzi.** Riutilizzare [quantità e fasce](../../support/cart/preview.go), [stampa](../../support/cart/print_plan.go) e [fiscalità](../../support/fiscal). Il documento riceve righe, quantità, valuta, importi in centesimi, sconti e IVA già calcolati. Nessun ricalcolo nel modello grafico. La promozione sulla merce lascia invariati stampa e impianto.
3. **Tempo del documento.** Preventivo e carrello fotografano il calcolo confermato al momento della richiesta. In caso di differenza mostrare il nuovo totale prima della generazione. Per l'ordine leggere [righe della revisione](../../support/checkout/order_lines.go). Verificare in F1.1 quali elementi storici, incluse immagini e intestazione, siano disponibili. Non sostituire silenziosamente dati storici mancanti con quelli correnti.
4. **File.** Distinguere originali caricati, anteprime derivate, PDF e file di esportazione. Valutare [controlli dei media](../../support/media/documents.go) per formato e dimensioni. Esporre solo dopo completamento, controllare proprietario e visibilità a ogni accesso. Stabilire durata e sostituzione per tipo prima del rilascio. Evitare collegamenti pubblici persistenti a materiale riservato.
5. **Sessione assistita.** Mantenere operatore e cliente distinti nel [registro](../../support/operationlog). Proposta iniziale di accesso in lettura con avviso visibile, uscita esplicita e scadenza. Richiedere una decisione separata per acquisti, modifica credenziali o azioni irreversibili.
6. **Pagamenti.** [Gateway](../../support/paymentgateways/gateway.go) distingue creazione, verifica, scadenza, eventi e rimborsi. [Tentativi](../../support/checkout/online.go) e [registrazione metodi](../../support/checkout/providers.go) forniscono la base. Il contratto attuale non espone una cattura esplicita. In F5.1 verificare come rappresentare approvazione e cattura, mantenendo la consultazione priva di effetti. Distinguere conto, negozio, fornitore e tentativo. Conservare i test Stripe.
7. **Operazioni ripetute.** Identificare univocamente inviti, pagamenti, rimborsi e richieste in coda. Al secondo tentativo verificare lo stato già registrato. Mostrare errore o attesa in caso di esito incerto. Escludere recapiti, file e segreti dai log di prova.
8. **Interfacce.** Separare amministrazione e vetrina. Verificare italiano e inglese, tastiera e schermi piccoli. Definire stati vuoto, non disponibile, errore e recupero. Nessun nuovo modulo attivato automaticamente per tutta la rete.
