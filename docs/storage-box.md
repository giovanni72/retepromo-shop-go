# Deposito globale RetePromo

## 1. Profilo e laboratorio

L'installer legge da VPS_VAULTS/storage-box.conf una riga con host, porta (23 su Hetzner), ssh-ed25519, chiave pubblica host base64 verificata fuori banda e destinatario age. Per ciascun ID predisporre ID.target con il solo nome subaccount e ID.key privata, in directory privata esterna al repository. Ogni subaccount deve avere directory esclusiva scrivibile, con repository relativo data e ricevute recovery-*.age. Conservare la chiave privata age separatamente. Nessuna credenziale amministrativa del box sulle VPS. Senza file globale resta valido il precedente formato a cinque campi e /repo/data su porta 22.

Collaudo con bash scripts/test-storage-box.sh su Docker OrbStack. Il server temporaneo espone solo loopback, due chroot e autenticazione a chiave. Il test inizializza due repository, verifica le configurazioni e rifiuta chiave SSH e password Restic incrociate. È possibile passare un comando di test come argomento. Container e credenziali vengono rimossi al termine. Non simula quote o snapshot ZFS del provider.
