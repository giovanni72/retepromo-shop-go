# F0.6 · Piano di accettazione

[Indice](README.md) · [Regole comuni](architettura-moduli.md)

Scenari futuri. Preparare negozi A e B con domini e loghi diversi, due clienti di A con gruppi differenti, un cliente di B, ospite e operatori con e senza permesso. Usare prodotti sintetici semplici e stampabili. Ripetere le verifiche di accesso anche con ID locali coincidenti tra negozi.

| ID | Prova di riuscita | Caso negativo o limite |
|---|---|---|
| 09 | Generare un preventivo con due varianti e stampa. Confrontare quantità, scaglione, merce, impianto, stampa e IVA con il calcolo confermato | Quantità fuori multiplo o tecnica esclusa bloccano il PDF mantenendo l'input |
| 10 | Modificare la quantità oltre una fascia e applicare un coupon. Righe e totale coincidono al centesimo con il carrello aggiornato | Carrello vuoto o sessione scaduta non restituiscono documenti precedenti |
| 15 | Scaricare la revisione autorizzata dopo una modifica dei prezzi. Restano gli importi storici | Cliente diverso o revisione inesistente non ricevono il file |
| 16 | Allegare due tipi di documento, verificare nome, ordine e destinatario | File invalido, accesso diretto senza permesso e file rimosso sono respinti |
| 11 | Aprire la richiesta dal prodotto con riferimento alla configurazione scelta | Canale indisponibile o riferimento scaduto lasciano disponibile il calcolatore e spiegano il limite |
| 39 | Aprire WhatsApp con numero corretto per negozio e testo leggibile anche con accenti | Numero assente nasconde il link. Nessun invio automatico o dato privato nel collegamento |
| 40 | Inviare una richiesta valida a una casella di prova di A e verificare l'esito mostrato | Indirizzo invalido, tentativi eccessivi o destinatario assente non producono invii ad altri negozi |
| 08 | Salvare, rinominare e riusare il gruppo su un articolo compatibile | Bloccare cancellazione con quantità o righe collegate e riuso da altro cliente |
| 12 | Posizionare un logo su due lati, cambiare colore e riaprire. Verificare coordinate rispetto all'area alla stessa scala | Annullare la modifica conserva la versione precedente. Posizione indisponibile richiede correzione |
| 05 | Assegnare e sostituire un agente e ritrovare il cliente tramite filtro | Agente inattivo o di B non assegnabile. Modulo spento conserva il cliente |
| 06 | Avviare e terminare l'assistenza, verificare identità ripristinata e registro dell'operatore | Permesso assente, sessione scaduta e tentativo di accesso annidato sono respinti |
| 17 | Verificare nel negozio di prova un pagamento e il relativo rimborso con importo e valuta corretti | Ripetere ritorno ed evento in ordine inverso. Una sola acquisizione, nessuna conferma su importo errato o annullamento senza cattura |
| 37 | Passare da consegnato a completato, ricevere un solo invito e pubblicare dopo moderazione | Annullamento prima dell'invio revoca la richiesta. Recensione respinta assente anche dal JSON-LD |
| 42 | Ordinare un link interno e uno esterno e verificarli su desktop e mobile | Destinazione non consentita respinta e collegamento disattivato assente |
| 43 | Pubblicare e riordinare due FAQ nella lingua scelta | Bozza o contenuto di B assenti da pagina e dati strutturati |
| 44 | Pubblicare e sostituire un file verificando il contenuto scaricato dal cliente abilitato | Vecchio collegamento revocato e URL diretto di altro negozio non danno accesso |
| 45 | Confrontare prodotto, valuta, disponibilità e URL canonico nei dati strutturati con la pagina. Leggere llms.txt sul dominio corretto | Nessun prezzo riservato, file cliente o recensione non pubblicata negli output |
| 30 | Leggere i tre file con lettori indipendenti e confrontare SKU, varianti, prezzi e valuta normalizzati per due gruppi | Articoli nascosti esclusi. Revoca durante la generazione impedisce il download. Nessun file incompleto esposto |

Per ogni riga conservare dati di ingresso sintetici, risultato atteso, risultato osservato ed evidenza. Per gli importi usare valori attesi calcolati indipendentemente. Esempio F1 con importi netti, sconto merce del 10%, IVA al 22% e nessuna spedizione. Su 100,00 € di merce, 20,00 € di stampa e 10,00 € di impianto si attendono 90,00 € di merce, 120,00 € imponibili, 26,40 € di IVA e 146,40 € totali.
