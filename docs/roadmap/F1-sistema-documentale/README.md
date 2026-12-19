# F1 · Sistema documentale PDF

[Indice](../README.md) · [Dipendenze](../piano-sviluppo.md) · [Prove per ID](../accettazione.md)

Completata nel repository · ID 09, 10, 15, 16

**Decisione iniziale** · Definire quali dati fotografare e quali rigenerare. Scegliere il motore dopo una prova comparativa su impaginazione, font, consumo di memoria e compatibilità Ubuntu.

| Fase | Attività e risultato verificabile |
|---|---|
| [F1.1](F1.1.md) ✓ | Confrontare le viste Shop 2 con tre esempi Go sullo stesso articolo. Annotare differenze per spedizione, coupon e revisione. Produrre una tabella campo, sorgente e valore atteso. |
| F1.2 ✓ | Separare raccolta dati e impaginazione. Provare una pagina semplice e un documento lungo con immagini mancanti, accenti e righe su più pagine. Registrare la scelta del motore. |
| F1.3 ✓ | Gestire logo, intestazione, riferimenti aziendali e lingua dal negozio. Verificare due identità grafiche e il comportamento senza logo. |
| F1.4 ✓ | 09 · Generare il preventivo dalla scheda con e senza stampa. Confrontare i totali con la configurazione validata. |
| F1.5 ✓ | 10 · Generare il riepilogo del carrello corrente. Riesaminare quantità e sconti dopo la modifica di una riga. |
| F1.6 ✓ | 15 · Scaricare il PDF da account e pannello per la revisione autorizzata. Verificare la stabilità dopo un cambio del catalogo. |
| F1.7 ✓ | 16 · Gestire allegati per tipo e destinatario, con traccia dell'operatore e rimozione verificabile. |
| [F1.8](F1.8.md) ✓ | Collaudare i tre PDF e gli allegati, controllare resa visiva e accessi, misurare generazioni simultanee e chiudere l'audit. |

**Controllo finale** · Usare il campione monetario di F0.6 e confrontare testo estratto e resa visiva. Misurare pagine, byte, tempo e memoria per documento. Verificare anche carrello e ordini senza configuratore.

### F1.2

Scelto codeberg.org/go-pdf/fpdf v0.12.0 in Go puro con font Go incorporati e input già prezzato. Ubuntu OrbStack arm64, confronto sintetico su 30 generazioni di una riga di testo. Helvetica standard con conversione occidentale ha richiesto 1,17 ms e 0,88 MB allocati per documento, ma Łódź è diventato .ód. Con Go Regular 5,72 ms e 5,08 MB allocati, testo corretto. La misura del font isolato è distinta dalla prova del documento completo. Nessun browser richiesto sul server. Supporto mirato alle lingue IT/EN, nessuna garanzia per scritture extraeuropee.

Verificati con Poppler testo, accenti e impaginazione dei campioni da 1 e 60 righe senza foto (1 e 7 pagine). Controllati in anteprima il foglio singolo e una pagina intermedia. Esecuzione del binario di test Linux nella VM riuscita anche con quattro esecutori paralleli.

### F1.3

Intestazione dal profilo negozio esistente, contatti e logo locale su fondo bianco. Lingua IT o EN impostata dal chiamante. Solo miniature del catalogo, nessun recupero remoto. Test delle due identità, immagine mancante, PNG trasparente e PDF con logo superati. Intestazione corrente anche sulle ristampe.

### F1.4

Preventivo scaricabile dalla scheda semplice e dai riepiloghi Vue del configuratore. Il server valida quantità, disponibilità e prezzi e non salva il carrello. Il configuratore controlla anche revisione e totale. Ripartizione dell'impianto sui lordi delle lavorazioni per SKU, senza modificare il totale. Prima dell'uso occorre distribuire anche il modulo aggiornato. Test HTTP su prodotto semplice, prezzo superato, stampa, IVA e varianti superati, insieme a controllo tipi e lint.

### F1.5

Riepilogo del carrello corrente con coupon già applicato e spese del checkout escluse. Verifica sull'intera quotazione riletta per il proprietario, compresi paese e revisione. Download disabilitato durante modifiche di quantità non salvate. Test HTTP in inglese con coupon, sessione diversa, rimozione coupon, ricalcolo e fusione superati. Controllo tipi superato.

### F1.6

PDF della revisione corrente dal pannello, dall'account e dalla sessione ospite autorizzata. Le revisioni amministrative archiviate usano la loro copia, senza interrogare i prezzi correnti. Audit e correzioni del conflitto con la rotta delle bozze e del codice di risposta per sessione ospite assente. Superati i test HTTP su revisioni 0 e 1, revisione inesistente, ordine di altro cliente, versione cambiata e browser ospite diverso. Tipi e lint delle tre pagine superati.

### F1.7

Allegati PDF fino a 10 MB per file, nel database del negozio (migrazione 132). Tipi fattura, trasporto e altro. Autore, ordine e revisione registrati. Il pannello richiede lettura ordini per consultare e scrittura per aggiungere o eliminare. Condivisione facoltativa solo sulla revisione corrente. Verifiche di estensione, intestazione e terminatore PDF, senza scansione antivirus. Test HTTP superati su file non valido, privato, condiviso, altro cliente, revisione superata e rimozione. Verificati tipi e lint.

### F1.8

[Audit, prove monetarie, misure su Ubuntu, limiti e prerequisiti per la distribuzione](F1.8.md).
