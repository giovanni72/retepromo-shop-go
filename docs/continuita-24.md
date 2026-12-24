# Continuità dei nodi dopo l'installazione

## 1. Ripresa della release

Se l'attivazione era già avvenuta prima della perdita della risposta SSH, il nodo consuma il flusso residuo e verifica il digest del solo feed attivo. Un'attivazione in sospeso o un feed diverso richiedono intervento. Test su OpenSSH isolato nella VM di collaudo con 0, 1, 8 e 150 MiB senza EOF. Test di regressione con 8 MiB e rifiuto di un digest presente solo nello storico.

## 2. Certificato del gateway

Per ogni installazione completata il servizio verifica ora il certificato servito dietro PROXY e mostra la sua scadenza separatamente da HTTPS pubblico. Entro 30 giorni dalla scadenza rinnova via una seconda chiave SSH limitata al comando bin/renew e all'IP del centrale. Il nodo genera la CSR, verifica la corrispondenza della chiave, sostituisce atomicamente il certificato ed esegue il reload con ripristino in caso di errore. Sotto 15 giorni la scadenza è evidenziata. La verifica automatica richiede un certificato ancora valido. In caso di scadenza usare, nella directory di lavoro e con l'ambiente del servizio, `vps-installer --renew ID`. Sui nodi precedenti installare renew.sh come bin/renew e autorizzare la sola chiave dedicata .renew.pub con from, restrict e comando fisso.

Collaudo del rinnovo forzato sul nodo pubblico con vetrina attiva, verifica del nuovo seriale TLS in rete e HTTP 200. La prova Linux usa flock reale. Il test locale del flusso simula solo il lock in assenza del comando su macOS.
