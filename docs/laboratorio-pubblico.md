# Laboratorio VPS pubblica su OrbStack

## 1. Macchine isolate

Dalla radice del progetto caricare `source scripts/public-lab/orb.sh` in Bash. Per ciascuno dei nomi `$router`, `$backup` e `$node` eseguire `create_lab_vm "$nome"` una sola volta e `check_lab_vm "$nome"` per verificare Ubuntu Noble, systemd, assenza della condivisione Mac e disponibilità del driver WireGuard. La funzione di creazione accetta solo nomi di laboratorio e non sostituisce VM esistenti. Riservare `$standby` al ripristino.

Collaudo del 24 dicembre 2026 superato su vps-internet, vps-backup e vps-node-4-public. Il nodo dismesso nel collaudo precedente rimane separato. Tutte le VM dipendono dallo stesso computer fisico.

## 2. Rete di prova

Installare nftables e dnsmasq-base sul router, nftables e openssh-server sul nodo, dnsutils sul centrale. Lanciare `bash scripts/public-lab/network.sh` dopo la creazione e dopo ogni riavvio del router o del centrale. Il DNS è consultato esplicitamente, senza cambiare il resolver del Mac. La sola rotta 192.0.2.10/32 sul centrale punta al router. Per rimuoverla usare `sudo ip route del 192.0.2.10/32 via IP_ROUTER` su quel centrale. L'indirizzo di documentazione non viene pubblicato su Internet.

Il router traduce le richieste del centrale su 22, 80 e 443 e blocca altri inoltri. Sul nodo il filtro di ingresso persistente accetta il router su tali porte, l'hub tramite rp-node su 22 e 18444 e le risposte a connessioni avviate dal nodo. Il test eseguito due volte ha verificato DNS, banner SSH via NAT e blocco della connessione SSH diretta. Il controllo finale delle regole ha rilevato una sola traduzione di destinazione.
