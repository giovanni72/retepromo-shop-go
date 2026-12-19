# F0.8 · Verbale di audit documentale

19 dicembre 2026 · [Indice](README.md) · Esito favorevole per la pubblicazione della roadmap

## Risultati

| Controllo | Esito |
|---|---|
| Ambito | 15 documenti Markdown sotto docs/roadmap, inclusi i tre documenti iniziali ancora da versionare. Nessuna modifica applicativa |
| Selezione | ID consecutivi da 01 a 46. Le due liste di esclusione comprendono 21 e 7 voci distinte. Le 18 rimanenti corrispondono al piano |
| Tracciabilità | Stessi 18 ID nell'analisi di Shop 2, nella ripartizione architetturale, nei criteri di accettazione e nell'insieme delle sette schede |
| Sequenza | Otto attività F0 documentate. F1–F7 contengono rispettivamente 8, 6, 8, 6, 7, 7 e 8 passaggi, per un totale di 50. Nessuna assegnazione duplicata tra macrofasi |
| Fonti | Verificata l'esistenza dei 67 riferimenti di percorso nella colonna delle evidenze Shop 2, incluse le ripetizioni. Verificati collegamenti locali e colonne delle tabelle |
| Dipendenze | F1 usa il configuratore esistente. F3 aggiunge l'anteprima in seguito. F2 ammette richieste senza documento. F7 genera file senza introdurre l'API esclusa |
| Consegna | Unico aggiornamento documentale su main, senza versione o tag. La macrofase E rimane congelata |

## Correzioni e limiti

- Allineati gli stati iniziali e sostituito il precedente ordine di valutazione con F1–F7. La prova 10 riguarda il carrello corrente, coerentemente con l'esclusione 07.
- Distinti i download del negozio dai file globali di Shop 2. Separati collegamento WhatsApp e chat interna, richieste commerciali e tracciamento, esportazione catalogo e API.
- Registrate in F1 la verifica dei dati storici e in F5 la verifica della cattura PayPal. Sono decisioni da chiudere durante lo sviluppo.
- Controlli statici sui repository alle revisioni riportate nel confronto. Nessuna esecuzione applicativa, prova di pagamento, migrazione, misurazione di prestazioni o verifica su negozi reali. Le prove previste in F1–F7 restano da eseguire.

Per ripetere l'audit confrontare gli ID della selezione ordinati per stato con quelli delle tabelle e delle intestazioni delle schede, risolvere i collegamenti rispetto al file di origine e verificare i percorsi Shop 2 rispetto alle radici indicate nel registro. Controllare infine i percorsi del diff e gli spazi con Git. Il commit di pubblicazione è identificabile dalla cronologia di questo file.
