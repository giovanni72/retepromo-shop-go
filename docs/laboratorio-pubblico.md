# Laboratorio VPS pubblica su OrbStack

## 1. Macchine isolate

Dalla radice del progetto caricare `source scripts/public-lab/orb.sh` in Bash. Per ciascuno dei nomi `$router`, `$backup` e `$node` eseguire `create_lab_vm "$nome"` una sola volta e `check_lab_vm "$nome"` per verificare Ubuntu Noble, systemd, assenza della condivisione Mac e disponibilità del driver WireGuard. La funzione di creazione accetta solo nomi di laboratorio e non sostituisce VM esistenti. Riservare `$standby` al ripristino.

Collaudo del 24 dicembre 2026 superato su vps-internet, vps-backup e vps-node-4-public. Il nodo dismesso nel collaudo precedente rimane separato. Tutte le VM dipendono dallo stesso computer fisico.
