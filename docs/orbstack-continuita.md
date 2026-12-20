# Continuità del laboratorio OrbStack

## Profilo iniziale con una VPS

Una sola macchina può eseguire centrale, negozi locali, PostgreSQL, gateway,
timer e client Restic. Il numero di negozi può crescere sullo stesso nodo.
Non registrare un secondo nodo fittizio. Lasciare assenti i peer, le regole
di emergenza remote e le loro sonde. Un guasto totale dell'unica macchina
richiede un ripristino. La continuità fra macchine è un'estensione opzionale.

## 1. Copie indipendenti dalla VM

Sul Mac il deposito dedicato è ~/.local/share/rp-orbstack-vault/NODO.
Ogni VM usa il proprio file vault/password 0600. Prima di dismettere una VM
conservare separatamente password, chiavi applicative, configurazioni e
pacchetti. Senza queste informazioni il deposito da solo è insufficiente.
Il montaggio Mac è condiviso e scrivibile. Non protegge da perdita del Mac
o cancellazione del deposito. In produzione basta uno storage separato,
anche con un solo server applicativo.

Eseguire come utente del servizio su ciascuna VM Ubuntu con Restic installato

```sh
bash scripts/orbstack-vault.sh ubuntu /Users/giovanni/.local/share/rp-orbstack-vault
```

Sostituire ubuntu con l'identificativo locale. Caricare il file
~/.local/share/rp-shop/vault/settings tramite EnvironmentFile nell'unità
web SaaS. SHOPS_BACKUP_INITIAL_FULL=true abilita il primo completo fuori
orario per i domini senza tentativi precedenti. Usarlo durante la messa
in servizio con fermo autorizzato, poi rimuoverlo. Il completo ferma
brevemente il singolo negozio. Di norma resta nella finestra delle 02 UTC.
I fallimenti con esito registrato ritentano dopo 15 minuti nella finestra
consentita. Le copie riuscite rispettano gli intervalli ordinari.

Installare scripts/check-vault.sh in bin della radice rp-shop e le unità
rp-vault-check.* tra quelle utente. Abilitare rp-vault-check.timer.
La domenica dalle 06:15 UTC vengono letti i dati dell'intero archivio,
estratta in directory temporanea l'ultima copia per gruppo di tag e
decodificato ogni dump con pg_restore. Serve spazio temporaneo sufficiente.
Per una prova applicativa su dati sintetici eseguire scripts/test-network-recovery.sh.

Audit della fase 1. Restic 0.16.4 Ubuntu verificato su entrambi i nodi.
Superati test e vet mirati, test con due cluster temporanei, controllo
del primo completo, recupero isolato dell'ordine e dei media e rifiuto
di destinazione occupata o impronta errata. Nessun dato inviato fuori dal Mac.

### Attivazione del 20 dicembre

Preview 221 firmata b9a1090 su entrambi i nodi, senza nuove migrazioni.
Primo ciclo con registro, DB e completo verificati per ciascuna VM.
Dimensioni logiche dei completi 63.223.783 e 985.555 byte. Attivati
rp-vault-check.timer e controllo delle scadenze in monitor.json. Il
controllo settimanale ha intercettato pg_restore 16 sul secondo nodo
per un dump 17. Corretto PATH, ripetuta l'estrazione con successo per
tutti e tre i gruppi per nodo. Disabilitata l'opzione di primo completo
nel file di ambiente dopo la prima copia. Non applicata alcuna cancellazione
automatica degli snapshot.
