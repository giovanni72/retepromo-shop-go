# Configurazione di una VPS dal centrale

## 1. Identità e verifica

In Negozi → Tutti i nodi → Configura nuova VPS il proprietario indica IPv4, porta e utente. Usare HTTPS o la preview locale. Il servizio separato `cmd/vps-installer` ascolta solo su `VPS_INSTALLER_SOCKET` in una directory privata e accetta le reti IPv4 di `VPS_TARGETS` separate da virgola. Limitare le reti alle VPS amministrate, preferibilmente /32. Nessun comando libero dal browser.

Prima di inserire la password SSH o la chiave privata senza passphrase confrontare l’impronta Ed25519 con `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub` nella console indipendente del provider. Il controllo successivo ripete la verifica prima dell’autenticazione. Servono Ubuntu 24.04 con systemd e cgroup v2, root o sudo senza richiesta interattiva e una macchina vuota dedicata. L’analisi rifiuta servizi in conflitto e installazioni preesistenti. Non registrare mai i corpi HTTP sul proxy.
