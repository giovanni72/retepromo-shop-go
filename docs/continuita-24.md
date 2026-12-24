# Continuità dei nodi dopo l'installazione

## 1. Ripresa della release

Se l'attivazione era già avvenuta prima della perdita della risposta SSH, il nodo consuma il flusso residuo e verifica il digest del solo feed attivo. Un'attivazione in sospeso o un feed diverso richiedono intervento. Test su OpenSSH isolato nella VM di collaudo con 0, 1, 8 e 150 MiB senza EOF. Test di regressione con 8 MiB e rifiuto di un digest presente solo nello storico.
