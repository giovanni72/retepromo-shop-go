# F3 · Evoluzione del configuratore

[Indice](../README.md) · [Dipendenze](../piano-sviluppo.md) · [Prove per ID](../accettazione.md)

Pianificata · ID 08, 12

**Decisione iniziale** · Definire le coordinate rispetto all’area stampabile e stabilire cosa accade quando manca una foto per la variante scelta. Mantenere separata l’approvazione del mockup dopo l’ordine.

| Fase | Attività e risultato verificabile |
|---|---|
| F3.1 | Confrontare due posizioni e due colori in Shop 2 con il modello Go. Mappare dati del gruppo, coordinate, versione delle immagini e file originali. |
| F3.2 | 08 · Salvare gruppi per cliente con nome, stato e controllo dei riferimenti. |
| F3.3 | Riaprire un gruppo, rivalidare tecniche, disponibilità e quantità e mostrare il prezzo corrente. |
| F3.4 | 12 · Posizionare e ridimensionare il logo entro l'area, confermare o annullare senza perdere la versione salvata. |
| F3.5 | Cambiare colore e dimensione dello schermo conservando proporzioni e posizioni compatibili. |
| F3.6 | Portare nel carrello e nel PDF il riferimento alla versione confermata, senza cambiare il prezzo per un puro spostamento grafico. |
| F3.7 | Verificare il passaggio alla bozza dopo l'ordine senza approvazione implicita. Ripetere la [revisione mockup](../../../tests/feature/order_mockups_test.go). |
| F3.8 | Confrontare anteprime su desktop e mobile e verificare recupero dopo errori di caricamento e disattivazione del modulo. |

**Controllo finale** · Misurare il tempo di anteprima a parità di immagine e il peso dei file derivati. Confrontare le coordinate salvate con quelle riaperte e verificare il prodotto neutro.
