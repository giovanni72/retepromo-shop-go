# Immagini del catalogo condiviso

## Fase 1 — inventario e audit del 15 dicembre 2026

Eseguire con Python 3.11 o successivo su un archivio stabile, una volta per radice fisica.

    python3 scripts/catalog_media_audit.py storage/app/private/catalog-media
    python3 -B -m unittest discover -s scripts -p test_catalog_media_audit.py

La preview Ubuntu monta la stessa directory del Mac. Backup esclusi.
Su 17.953 file (818.071.627 byte logici), 4.044 originali verificati anche
con find, 101 ripetizioni SHA-256 e nessuna directory priva di originale.
I file identici valgono 30.035.239 byte duplicati, di cui 28.235.269 in
gruppi interi con gli stessi nomi relativi e contenuti. Le due misure
si sovrappongono. du -sk rileva 832.508 KiB allocati sul Mac.
Il margine principale è evitare copie future tra negozi. L'inventario
include anche media eventualmente privati e non autorizza la pubblicazione.
Il test distingue profili diversi, directory incomplete e collegamenti simbolici.
Nessuna modifica ai media o ai database.

## Fase 2 — archivio e audit

SharedArchive pubblica per SHA-256 sotto v1, con rename atomico e profili
generati dal decoder applicativo. I media registrati devono restare immutabili.
Sul medesimo filesystem un hard link evita di duplicare i byte verificati.
Altrimenti si scrive una sola copia condivisa per contenuto e profilo.
Tenere entrambe le radici fuori dalla document root. Non esporre v1 come
directory statica. L'handler Go richiede un controllo sul digest per negozio.
Test ripetuto cinque volte e vet su support/media, inclusi otto publisher
concorrenti, deduplicazione, cancellazione sorgente, profili e accesso negato.
