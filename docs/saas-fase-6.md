# Fase 6 · Pannello operatori

Il pannello è un servizio separato. Gli account dei negozi non danno accesso al pannello. Un certificato client emesso dalla CA dedicata permette tutte le operazioni di piattaforma. Riservare il certificato a un singolo operatore e usare una CA privata esclusiva, con certificati di breve durata. Il registro conserva l’impronta SHA-256 del certificato. La gestione dei certificati e la loro revoca restano esterne.

Per abilitare l’interfaccia Vue e le correzioni del [catalogo centrale](saas-catalogo-centrale.md) segui anche le istruzioni per la build e il ruolo editor.

## Installazione

1. Aggiornare il registro con `tenant:init` prima di riavviare gateway e worker. La quarta migrazione introduce abbonamento manuale, abilitazione del configuratore e registro delle azioni. La modalità singola rimane indipendente.
2. Usare `SHOP_MODE=saas`, lo stesso `PLATFORM_PANEL_DOMAIN` (esempio `ops.retepromo.test`) e `PLATFORM_OPERATOR_SOCKET` assoluto per i due processi. Usare una directory privata 0700, un account OS dedicato alla piattaforma e socket 0600. Il gateway dei negozi deve girare con un utente differente. Chi accede al socket ha i privilegi dell'operatore.
3. Per `laravel platform:operator` usare l'ambiente di provisioning della fase 2, `CATALOG_READER_URL`, `SHOP_RECOVERY_BIN` e `PLATFORM_BACKUP_ROOT` assoluta, esistente, privata 0700 e separata dai negozi. Impostare `PLATFORM_MODULE_ROOT` anche su gateway e worker dei negozi se il configuratore è installato. L'importazione centrale Koala mantiene `SHOP_MODULE_ROOT`.
4. Avviare `laravel platform:panel` da un ambiente separato senza file .env operativi, URL dei database o chiave del registro. Configurare i percorsi PEM `PLATFORM_TLS_CERT`, `PLATFORM_TLS_KEY`, `PLATFORM_OPERATOR_CA`. L'indirizzo `PLATFORM_PANEL_LISTEN` predefinito è 127.0.0.1:8443. Pubblicare sulla porta 443 del dominio dedicato tramite inoltro TCP con TLS passante. Il pannello verifica certificato client, SNI, Host e origine dei moduli. Non accetta identità da header del proxy.
5. Il processo locale serializza le richieste. Durante un backup attendere il completamento. Dopo un'interruzione controllare lo stato prima di ritentare. I moduli HTML hanno un identificativo monouso. Le operazioni incomplete restano visibili nel registro. Se il processo si arresta in modo anomalo controllare che sia fermo prima di rimuovere un eventuale socket residuo.

## Flusso

- Preparare il dominio o reinserirlo per riprendere la stessa preparazione. Registrare piano e scadenza. Per i piani manuali la data `paid_until` è informativa e sospensione e riattivazione sono esplicite. Per gli account collegati alla [gestione commerciale](saas-fase-9.md), il gateway blocca vetrina e amministrazione alla scadenza di `access_until`. Il pannello non consente di modificare manualmente il piano in questo caso. Il cambio di piano non riavvia il negozio.
- Attivare il configuratore solo in preparazione o manutenzione con modulo verificato e raggiungibile. I negozi vedono esclusivamente il configuratore autorizzato nel registro dei moduli condiviso. I connettori di pagamento e di importazione centrali rimangono esclusi.
- Pubblicare il TXT indicato e configurare HTTPS. Usare **Verifica dominio e attiva**. Generare l'invito e consegnare subito il codice tramite un canale riservato. L'operatore vede il codice una sola volta e il negoziante lo usa su `/setup` entro un'ora. Per i domini .test in ambiente locale usare HTTP per il solo negozio. Il pannello richiede sempre TLS.
- Controllare le risorse PostgreSQL e la sincronizzazione dei fornitori selezionati dal negoziante. Si può richiedere un'altra pagina di sincronizzazione. Per il backup entrare in manutenzione, attendere il rilascio delle connessioni e selezionare **Crea backup**. Il percorso viene generato sotto la radice privata con ID negozio e ID operazione. Ripristino separato con la procedura della fase 2.

## Audit del 14 dicembre 2026

Verificati dominio e identità separati, rifiuto di origine estranea e richieste duplicate, mancata esposizione di credenziali, nuova emissione dell'invito, isolamento moduli e backup. Corretti il controllo SNI, la separazione fra revisione commerciale e revisione del runtime, il filtro sui moduli caricati e la registrazione di errori nella lettura delle risorse. Verificata la distinzione tra archivio Koala e archivio del configuratore.

La prova PostgreSQL di `scripts/test-platform.sh` copre anche il pannello, il socket locale e una connessione TLS con certificati effimeri, con e senza certificato client. Le azioni HTTP preparano due volte lo stesso dominio senza duplicarlo, verificano il conflitto su piano superato e il rifiuto del modulo assente, attivano un negozio .test, generano un invito e creano un backup. Il test locale non verifica il DNS pubblico né la consegna esterna dell'invito. Nessuna attivazione commerciale.
