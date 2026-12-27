type Topic = {
    id: string;
    title: string;
    steps: string[];
    example?: string;
    note?: string;
};
type Chapter = { id: string; title: string; intro: string; topics: Topic[] };

export const chapters: Chapter[] = [
    {
        id: 'orientamento',
        title: 'Panoramica e rete',
        intro: 'Parti dal centrale e individua il negozio su cui intervenire.',
        topics: [
            {
                id: 'panoramica',
                title: 'Come leggere la Panoramica',
                steps: [
                    'Il centrale coordina la rete. Ogni nodo è un server con un registro di negozi, database e file propri. Il gateway indirizza ogni dominio al nodo che lo serve.',
                    'Apri Panoramica. Seleziona Negozi, Richiedono attenzione, Con errori o Contratti in scadenza per filtrare i negozi nella colonna di sinistra. Apri una segnalazione per raggiungere il dettaglio.',
                    'Se il database centrale richiede interventi, controlla lo storico in Attività prima di creare negozi. Per una creazione in corso segui il dominio fino all’esito finale.',
                ],
            },
            {
                id: 'elenco',
                title: 'Cercare un dominio, un cliente o un modulo',
                steps: [
                    'Nella barra in alto cerca per nome, dominio, piano, modulo o problema e premi Invio per aprire il primo risultato. La colonna di sinistra raggruppa i negozi per nodo e li filtra per stato. Per ritrovare un negozio azzera ricerca e filtro.',
                    'Apri il negozio e controlla dominio, stato e nodo. Ogni riga mostra il valore attuale e, accanto, il comando per modificarlo. L’esito compare in Output. Le azioni disponibili dipendono dallo stato del negozio e dalla sua posizione.',
                    'Se il dominio sembra duplicato, confronta l’assegnazione centrale con Domini sul nodo e i trasferimenti. Le copie inattive occupano spazio ma non rappresentano altri abbonamenti.',
                ],
            },
            {
                id: 'integrita',
                title: 'Verificare l’integrità della rete',
                steps: [
                    'Seleziona Verifica integrità rete e leggi i risultati in Panoramica. Annota il dominio, il riferimento e la risorsa segnalata.',
                    'Confronta registro, database e cartelle con le creazioni, eliminazioni e copie ancora in corso. Controlla separatamente i nodi remoti in Tutti i nodi.',
                    'Prima di intervenire salva una copia coordinata. Correggi la causa e ripeti la verifica. Evita di cancellare manualmente una risorsa apparentemente orfana.',
                ],
            },
        ],
    },
    {
        id: 'avvio',
        title: 'Creazione e consegna',
        intro: 'Dal dominio libero al primo accesso del proprietario.',
        topics: [
            {
                id: 'creazione',
                title: 'Creare un nuovo negozio',
                steps: [
                    'Prepara un dominio libero, DNS e certificato HTTPS. In una rete distribuita verifica la raggiungibilità di tutti gli agenti, anche se hai già scelto la destinazione.',
                    'Premi Nuovo negozio. Se compare Server di destinazione scegli un nodo operativo o Automatico. Il centrale valuta compatibilità, moduli e capacità e privilegia il rapporto più basso fra negozi previsti e limite.',
                    'Inserisci nome, dominio senza protocollo né percorso ed email del proprietario. Seleziona i moduli aggiuntivi. La vendita ordinaria funziona anche senza moduli. Puoi assegnare subito Stripe e PayPal e configurare le credenziali dopo la creazione.',
                    'Scegli chi configura il negozio e conferma con la tua password centrale. Segui l’avanzamento in Panoramica → Creazioni recenti. Sul singolo nodo la preparazione prosegue in background.',
                    'Controlla stato, vetrina e pannello sul dominio assegnato. In caso di interruzione verifica registro e gateway prima di ripetere la creazione.',
                ],
            },
            {
                id: 'setup',
                title: 'Lasciare la configurazione al cliente',
                steps: [
                    'Scegli Il cliente e verifica l’email del proprietario. Il centrale invia il link monouso di 24 ore appena il negozio è pronto. Deseleziona la spunta per ricevere un codice manuale valido un’ora.',
                    'Nella riga Proprietario apri Storico inviti e reinvia se necessario. Ogni nuovo invito o codice annulla il precedente, anche se SMTP fallisce. In caso di errore verifica il trasporto email del centrale.',
                    'Al primo accesso il proprietario può aprire Impostazioni negozio → Generale o esplorare il pannello. Da Primi passi apri ogni attività con le istruzioni. Dopo aver salvato, scegli Prosegui per passare alla prima attività incompleta. La guida controlla l’invio di prova ogni 5 secondi per 2 minuti. Se il Catalogo centrale è attivo, scegli un prodotto e premi «Importa in bozza». Puoi anche crearlo da zero. Riprendi la bozza più recente, controlla prezzo, classe fiscale e categoria, poi scegli Organizzazione → Stato → Pubblicato e salva. Il proprietario può nascondere la lista e riaprirla da Impostazioni negozio.',
                    'Aggiorna l’elenco e verifica il passaggio a Configurato. Controlla con il cliente che possa entrare dal proprio pannello.',
                ],
            },
            {
                id: 'consegna',
                title: 'Allestire il negozio e consegnare le credenziali',
                steps: [
                    'Scegli Noi per il cliente. Inserisci il nome del proprietario, la lingua principale, l’eventuale seconda lingua e, se serve, il catalogo dimostrativo.',
                    'Apri il pannello con email e password iniziale. La password si nasconde dopo un minuto. Le nuove credenziali iniziali durano al massimo 24 ore.',
                    'Per un negozio locale Da consegnare usa Mostra credenziali e conferma la tua identità. Se occorre sostituire la password, la vecchia smette di funzionare. Il codice di consegna resta valido.',
                    'Alla creazione il cliente non riceve email. A negozio pronto scegli Consegna al cliente. Conferma l’invio del link di 24 ore o deselezionalo per comunicare in privato il codice di 30 minuti. Ogni nuovo invito o codice sostituisce il precedente.',
                    'Usa Primi passi durante la configurazione. Il cliente riceve il benvenuto dopo la consegna e riprende dalla prima attività incompleta. I prodotti demo non contano come primo prodotto.',
                    'Quando il cliente sceglie la password, l’accesso iniziale termina. Verifica lo stato Configurato. Per interventi successivi usa l’assistenza.',
                ],
            },
        ],
    },
    {
        id: 'gestione',
        title: 'Gestione del negozio',
        intro: 'Contratti, accessi, servizi e funzioni disponibili per ogni cliente.',
        topics: [
            {
                id: 'remo-foto',
                title: 'Remo e le istruzioni visive',
                steps: [
                    'Apri Remo → Impostazioni → Istruzioni di Remo con la sessione del titolare. Ogni catalogo conserva regole e osservazioni proprie.',
                    'Scegli categorie o codici stampa. Indica il tipo di articolo, il dettaglio da cercare nelle foto e una destinazione del catalogo.',
                    'Verifica le istruzioni e provale sul campione. Salva la regola, avvia l’abbinamento e controlla le motivazioni prima di confermare le proposte.',
                ],
                example:
                    'Per le polo con taschino sul petto visibile in foto usa il codice A03. Sostituisci A03 con un codice del negozio.',
                note: 'Dalla memoria indica un dettaglio già verificato per quel prodotto. In caso di foto mancanti o incerte, controlla la scheda a mano.',
            },
            {
                id: 'contratto',
                title: 'Impostare un piano e gestire i rinnovi',
                steps: [
                    'Apri Contratto → Cliente e piano. Registra ragione sociale, codice cliente, email commerciale, piano, moduli inclusi, attivazione, scadenza e quota media. Per una prova indica la scadenza.',
                    'Conferma con la password centrale. Le date sono inclusive e calcolate in UTC. Il filtro dei rinnovi comprende gli scaduti e le scadenze entro 30 giorni.',
                    'Per rinnovare seleziona il rinnovo e prolunga la scadenza lasciando invariata l’attivazione. Controlla la nuova data nella scheda.',
                ],
                note: 'La scadenza non sospende la vendita e non invia fatture o email. Attiva separatamente i moduli previsti dal piano.',
            },
            {
                id: 'rendering-ssr',
                title: 'Configurare il rendering SSR e verificare la SEO',
                steps: [
                    'Nel dettaglio del negozio apri Rendering SSR → Configura SSR. Eredita segue le impostazioni del dominio sul nodo assegnato. Attivo e Disattivato mantengono la scelta anche dopo un trasferimento.',
                    'Conferma con la password centrale. Se cambia il rendering effettivo, il negozio si riavvia. Visita la vetrina e aggiorna la scheda per leggere stato, tempo medio e numero di fallback dall’ultimo avvio.',
                    'Se leggi Degradato, verifica il servizio Node sul nodo assegnato. Durante il fallback il browser genera il contenuto della pagina e il server continua a fornire i metadati.',
                    'Nel pannello del negozio apri Marketing → SEO e premi Verifica HTML e sitemap. Controlla separatamente Consenti l’indicizzazione nelle impostazioni della vetrina.',
                ],
            },
            {
                id: 'vetrina',
                title: 'Sospendere la vetrina o attivare la manutenzione',
                steps: [
                    'Nella riga Vetrina premi Cambia stato. Scegli Sospesa per bloccare il pubblico oppure In manutenzione per invitare a riprovare dopo 10 minuti. Conferma con la password centrale.',
                    'Verifica da una finestra privata la risposta HTTP 503. Le richieste già accolte possono terminare. Amministrazione, webhook Stripe e PayPal, scheduler e worker restano attivi.',
                    'Per riaprire scegli Aperta e verifica navigazione e carrello. Se un salvataggio segnala una modifica concorrente, ricarica prima di riprovare.',
                ],
            },
            {
                id: 'assistenza',
                title: 'Entrare in assistenza e revocare la sessione',
                steps: [
                    'Salva le modifiche aperte nel pannello del cliente. Su un negozio Configurato o Da consegnare seleziona Entra in assistenza, indica il motivo senza dati riservati e conferma la password centrale.',
                    'La nuova scheda usa i permessi del primo proprietario attivo e sostituisce la sessione del negozio nello stesso browser. Verifica la fascia Assistenza attiva e il dominio. Le modifiche sono reali.',
                    'In assistenza vedi Primi passi anche se il cliente ha nascosto la guida. Le attività completate restano condivise con il cliente.',
                    'Il codice monouso dura 5 minuti. La sessione dura al massimo 45 minuti dall’emissione. Usa Termina assistenza per uscire. Chiudere la scheda lascia la sessione aperta.',
                    'Dal centrale usa Revoca assistenza per bloccare codice e sessione alla richiesta successiva. Anche un nuovo accesso sostituisce il precedente.',
                ],
            },
            {
                id: 'moduli',
                title: 'Attivare o rimuovere moduli e configurare Stripe e PayPal',
                steps: [
                    'Nella riga Moduli premi Gestisci moduli. Confronta assegnazioni e disponibilità del pacchetto sul nodo. Se manca un modulo, verifica prima l’installazione nel centrale che ospita il negozio.',
                    'Seleziona o deseleziona le funzioni. Rileggi Da attivare e Da disattivare, conferma e verifica lo storico delle variazioni. Usa Precedenti per le modifiche più vecchie.',
                    'Assegna Stripe e PayPal anche senza chiavi. Prima della consegna puoi scegliere Configura durante l’allestimento. Dopo la consegna solo il proprietario locale può collegare i conti con la sua password.',
                    'Nel negozio apri Vendite → Pagamenti. Per ogni provider copia il webhook e consulta gli eventi richiesti, verifica il conto, salva le chiavi e attiva separatamente il metodo. Gli ambienti di prova simulano gli incassi.',
                    'Per cambiare conto sospendi il metodo, chiudi le operazioni aperte e conferma il cambio. I rimborsi degli ordini del conto precedente vanno gestiti sul conto originale.',
                    'Controlla lo stato operativo e prova il pagamento e la ricezione del webhook in ambiente di test. Non inserire segreti nei motivi di assistenza o nelle segnalazioni.',
                ],
            },
            {
                id: 'remoto',
                title: 'Gestire un negozio remoto',
                steps: [
                    'Apri il dominio dalla colonna di sinistra, sotto il suo nodo. Controlla nodo assegnato e data della sonda. Conferma ogni comando remoto con la password del proprietario centrale.',
                    'Verifica i servizi e consulta attività e migrazioni. Secondo lo stato puoi cambiare vetrina, contratto e quota, gestire moduli disponibili, assistenza, codici di setup o consegna, riavvio e backup completo.',
                    'Le chiavi inserite dal proprietario restano sul nodo di destinazione. Se la risposta si interrompe, controlla lo storico remoto prima di ripetere il comando.',
                ],
            },
            {
                id: 'riavvio',
                title: 'Diagnosticare un negozio non disponibile e riavviarlo',
                steps: [
                    'Premi Verifica servizi e controlla lo stato. Nella riga Database verifica la versione rispetto al traguardo e apri Storico aggiornamenti. Controlla credenziali, accesso a PostgreSQL, media e spazio libero.',
                    'Correggi la causa. Avvisa il cliente e premi Riavvia negozio in alto. Controlla il dominio e conferma la password. Il fermo riguarda il singolo negozio.',
                    'Ricontrolla servizi, accesso amministrativo e vetrina. Se il problema persiste, confronta Attività con il journal del nodo senza avviare altri riavvii.',
                ],
            },
        ],
    },
    {
        id: 'vps',
        title: 'Nuovi VPS e nodi',
        intro: 'Procedura per il sistemista. Esegui le configurazioni sul server indicato e usa percorsi e domini reali al posto degli esempi.',
        topics: [
            {
                id: 'server',
                title: 'Preparare il primo VPS o un server aggiuntivo',
                steps: [
                    'Assegna al VPS un nome univoco, IP privato e spazio persistente per PostgreSQL, media e copie temporanee. Prepara un utente di servizio, accesso amministrativo riservato e backup su un altro sistema.',
                    'Installa PostgreSQL con strumenti client compatibili, Nginx, OpenSSH e Bubblewrap con supporto per --disable-userns. Verifica namespace utente, systemd utente, XDG_RUNTIME_DIR e delega cgroup v2 per CPU, memoria e PID.',
                    'Installa la release Linux firmata per l’architettura del VPS con binari statici, asset, moduli necessari e supervisore. Usa la stessa release del coordinatore. Configura l’ambiente privato, il database centrale, le migrazioni e il proprietario del nodo.',
                    'Verifica l’isolamento con lo stesso utente sul server di prova, dalla radice dei sorgenti. Avvia il servizio dalla release con public disponibile e prevedi il riavvio in caso di errore.',
                ],
                example: 'TEST_LINUX_ISOLATION=1 CGO_ENABLED=0 go test -count=1 ./internal/tenantbox',
                note: 'Per partire con un solo VPS completa la configurazione del registro e del dominio. Aggiungi agente e gateway quando vuoi coordinare più nodi.',
            },
            {
                id: 'registro',
                title: 'Configurare PostgreSQL e il registro SaaS su ogni VPS',
                steps: [
                    'Usa un cluster dedicato. Separa il ruolo web dal ruolo di creazione con LOGIN CREATEDB CREATEROLE NOSUPERUSER. Concedi a quest’ultimo accesso al database centrale e USAGE, CREATE sullo schema public. Limita i privilegi pubblici.',
                    'Imposta APP_URL sull’origine HTTPS e SHOPS_ROOT su una cartella privata 0700 fuori da public. Imposta SHOPS_PROVISION_URL con il ruolo dedicato, stesso host, porta e database della connessione di scrittura.',
                    'Genera una sola volta SHOPS_KEY con openssl rand -hex 32. Custodisci una copia separata per ogni nodo. Il registro controlla l’impronta all’avvio. Sostituire il valore direttamente impedisce di avviare i negozi.',
                    'Abilita il servizio, controlla il journal e /health/ready. Verifica che il proprietario veda Negozi prima di aggiungere domini.',
                ],
                example:
                    'APP_URL=https://centrale.example.org\nSHOPS_ENABLED=true\nSHOPS_ROOT=/srv/retepromo/shops\nSHOPS_ISOLATION=linux\nSHOPS_DB_BUDGET=auto',
            },
            {
                id: 'agente',
                title: 'Aggiungere un nodo remoto tramite SSH',
                steps: [
                    'Sul nuovo VPS imposta SHOPS_NODE_AGENT=true e installa shop-node dalla stessa versione dei sorgenti. Verifica che il servizio crei control.sock nella directory privata SHOPS_ROOT.',
                    'Crea una chiave dedicata sul coordinatore. Sul VPS anteponi alla chiave pubblica in authorized_keys la restrizione di comando dell’esempio. Adatta i due percorsi. Limita l’accesso al pannello tecnico remoto.',
                    'Sul coordinatore verifica l’impronta host per un canale indipendente. Configura l’alias SSH vps-02 per l’utente del servizio con IdentityFile dedicato, IdentitiesOnly yes e multiplexing disabilitato.',
                    'Aggiungi il profilo a SHOPS_GATEWAY_ADDRESSES e riavvia il coordinatore. In Tutti i nodi scegli Aggiungi nodo, seleziona il profilo, inserisci nome e canone in centesimi e conferma con la password del proprietario. SHOPS_NODE_ALIASES registra automaticamente i nodi esistenti. Per rimuovere un nodo, trasferisci i negozi, attendi la pulizia delle copie e seleziona Rimuovi nodo prima di spegnere la VPS.',
                ],
                example:
                    'go build -o /srv/retepromo/bin/shop-node ./cmd/shop-node\n\n# Prefisso della chiave pubblica sul VPS\nrestrict,command="/srv/retepromo/bin/shop-node /srv/retepromo/shops/control.sock"',
                note: 'La chiave consente di gestire tutti i negozi del nodo. Mantieni la chiave privata sul coordinatore.',
            },
            {
                id: 'gateway',
                title: 'Collegare DNS, gateway Nginx e certificati TLS',
                steps: [
                    'Prepara il piano JSON con central, address, shops, central_cost, budget e runtime per ogni nodo. Includi tutti i domini una sola volta. Genera il frammento con network-plan e conservalo nel percorso di SHOPS_GATEWAY_MAP.',
                    'Sul gateway includi il frammento nel blocco stream con ssl_preread sulla porta 443. Sui VPS configura un listener TLS privato con proxy_protocol accessibile soltanto dal gateway. Limita set_real_ip_from al suo IP e rifiuta Host diversi dal nome TLS.',
                    'Installa sui nodi certificati validi per i domini assegnati e organizza il rinnovo. Configura sul solo coordinatore la mappa degli indirizzi e un eseguibile senza argomenti che esegua nginx -t e ricarichi solo se il controllo riesce. Deve segnalare eventuali errori.',
                    'Prima del cambio DNS prova ogni dominio attraverso il gateway con il nome TLS reale. Verifica IP client, rifiuto dei nomi sconosciuti e risposta diretta sul nodo. Punta il DNS pubblico al gateway e ricontrolla HTTPS e pannello.',
                ],
                example:
                    'go run ./cmd/network-plan nodi.json > nodi.candidato.conf\n\nSHOPS_GATEWAY_MAP=/srv/retepromo/gateway/nodi.conf\nSHOPS_GATEWAY_ADDRESSES=\'{"local":"10.10.0.11:8443","vps-02":"10.10.0.12:8443"}\'\nSHOPS_GATEWAY_RELOAD=/srv/retepromo/bin/reload-gateway',
                note: 'Cambiare la mappa sposta il traffico. Per trasferire anche database e media usa Trasferisci.',
            },
            {
                id: 'collaudo',
                title: 'Collaudare il nuovo nodo prima di assegnare clienti',
                steps: [
                    'In Tutti i nodi premi Aggiorna. Verifica stato, ultima sonda, release, domini, spazio, limiti e presenza dei moduli. Il coordinatore interroga i nodi ogni 30 secondi. Dopo 90 secondi i dati sono indicativi.',
                    'Se il nodo è irraggiungibile controlla alias SSH con l’utente del servizio, impronta host, restrizione della chiave, socket e journal. Per errori del gateway verifica indirizzo privato, SNI, certificato e ricaricamento.',
                    'Crea un negozio di prova scegliendo esplicitamente il VPS. Verifica setup, accesso, media, vetrina e backup. Verifica il ripristino in ambiente isolato e attiva le sonde prima di aprire ai clienti.',
                ],
            },
        ],
    },
    {
        id: 'infrastruttura',
        title: 'Infrastruttura e trasferimenti',
        intro: 'Controlla la capacità, distribuisci i negozi e aggiorna un nodo alla volta.',
        topics: [
            {
                id: 'capacita',
                title: 'Leggere le risorse e impostare limiti e canoni',
                steps: [
                    'In Tutti i nodi confronta CPU, RAM, spazio disco, storico e avvisi. Cambia intervallo per distinguere un picco da una crescita continua. Un trattino indica una misura assente.',
                    'In Impostazioni inserisci il canone mensile in centesimi. Per 25 euro inserisci 2500. Il totale somma i canoni registrati. In svuotamento esclude nuove assegnazioni e lascia attivi i negozi presenti.',
                    'Sul VPS dimensiona SHOPS_MAX_STORES, SHOPS_MEMORY_BUDGET_MIB e SHOPS_CPU_BUDGET. Usa limiti positivi confrontabili per la selezione automatica. Zero negozi come limite equivale a nessun tetto numerico.',
                    'Con SHOPS_DB_BUDGET=auto i pool possono impegnare il 75% delle connessioni PostgreSQL non riservate. Verifica i massimi in SHOPS_RUNTIME e il riepilogo SaaS database pools nel journal. Lascia margine ai servizi esterni.',
                ],
            },
            {
                id: 'trasferimento',
                title: 'Trasferire un negozio su un altro VPS',
                steps: [
                    'Apri il negozio e premi Trasferisci nella riga Nodo, oppure Prepara trasferimento dalla redistribuzione suggerita. La proposta considera svuotamento, avvisi e bilanciamento. Controlla la destinazione prima di confermare.',
                    'Concorda un fermo, salva una copia indipendente e controlla pagamenti, importazioni e code. Centrale, origine e destinazione devono avere la stessa release. Verifica moduli, TLS e spazio su tutti e tre. La stima esclude archivio condiviso e file temporanei.',
                    'Scegli il VPS di arrivo e conferma con la password del proprietario. Segui fase, durata e dimensioni. Il trasferimento continua anche se chiudi il browser. Evita aggiornamenti durante la copia.',
                    'Il gateway cambia prima dell’apertura della destinazione. Controlla assegnazione, generazione, ordini, immagini, pannello e vetrina. Aggiorna le sonde dirette. L’origine resta disattivata.',
                ],
            },
            {
                id: 'annullamento',
                title: 'Annullare un trasferimento con destinazione irraggiungibile',
                steps: [
                    'In Infrastruttura apri Nodi e trasferimenti. Se la copia si è fermata, premi Aggiorna e individua il dominio con stato Sospeso.',
                    'Per tornare a vendere sul nodo di origine scegli Annulla trasferimento e conferma con la password del proprietario. Se la copia è iniziata, il centrale blocca il passaggio definitivo e riapre l’origine anche quando la destinazione è offline.',
                    'Controlla la vetrina e l’accesso al pannello. Se leggi Pulizia della destinazione in attesa, il negozio è già stato riattivato. Ripristina il collegamento al nodo e cerca Copia provvisoria rimossa nello storico. Il centrale riprova automaticamente anche dopo un riavvio.',
                    'Se l’annullamento resta sospeso, verifica origine e gateway e scegli Riprendi annullamento. Se l’origine è già esclusa definitivamente, usa Riprendi per completare il passaggio.',
                ],
                note: 'Lascia la copia provvisoria inattiva. Attivarla manualmente può dividere i nuovi ordini tra due database.',
            },
            {
                id: 'assegnazione-dominio',
                title: 'Liberare un dominio rimasto occupato o ripristinare la rotta',
                steps: [
                    'Dopo un errore di creazione o eliminazione, apri Infrastruttura e scegli Verifica assegnazione. Inserisci il dominio senza protocollo o porta e conferma con la password del proprietario.',
                    'Se il negozio è attivo sul nodo assegnato, il centrale ripristina la rotta. Se tutti i nodi confermano che il negozio è assente, libera la prenotazione e la rotta corrispondente.',
                    'Per i vecchi negozi senza prenotazione il centrale può rimuovere soltanto la rotta residua verso il nodo locale. Se un nodo è irraggiungibile o un trasferimento è ancora aperto, risolvi prima il problema e ripeti la verifica.',
                ],
            },
            {
                id: 'ripresa',
                title: 'Riprendere un trasferimento o rientrare sul vecchio nodo',
                steps: [
                    'In Tutti i nodi premi Aggiorna. Leggi ultima fase ed errore. Dopo il riavvio del coordinatore le operazioni incomplete restano sospese.',
                    'Controlla entrambi i registri, spazio, agenti, certificati e mappa del gateway. Correggi la causa e scegli Riprendi sulla stessa operazione. Evita di attivare manualmente due copie.',
                    'Se devi tornare indietro dopo il completamento, trasferisci dal nodo ora attivo verso il precedente. Così porti con te anche gli ordini successivi al passaggio.',
                ],
            },
            {
                id: 'aggiornamenti',
                title: 'Approvare una nuova release e svuotare un nodo',
                steps: [
                    'Configura sul nodo il feed firmato, il supervisore e SHOPS_NODE_UPDATES=true. Prima di procedere controlla backup, compatibilità e assenza di trasferimenti pendenti.',
                    'Apri Aggiornamenti, verifica versione e impronta della proposta e conferma con la password. L’approvazione inoltra la richiesta al supervisore.',
                    'Attendi che la sonda mostri la nuova versione attiva. Verifica servizi, migrazioni e vetrine prima di procedere sul nodo successivo.',
                    'Per dismettere un VPS seleziona In svuotamento, trasferisci i domini e verifica le assegnazioni. Conserva le copie necessarie prima di rimuovere riferimenti dal gateway, alias e accessi SSH.',
                ],
            },
        ],
    },
    {
        id: 'spazio',
        title: 'Spazio media e backup',
        intro: 'Tieni sotto controllo le quote e distingui le copie recuperabili da quelle archiviate dopo un trasferimento.',
        topics: [
            {
                id: 'quota',
                title: 'Calcolare i consumi e modificare la quota media',
                steps: [
                    'In Spazio media premi Aggiorna consumi. Cerca il negozio e filtra Dal 90% in su, Non disponibili o Senza limite. Il riepilogo riguarda i negozi locali. Per i remoti consulta il nodo di competenza.',
                    'Nella riga Piano apri Contratto e quota e usa Calcola spazio media. Sono inclusi file privati, copie, formati generati e cestino. Le immagini condivise del catalogo centrale sono escluse.',
                    'Inserisci la quota in MiB e conferma. Per 1 GiB indica 1024, per nessun limite indica 0. La quota vale dal salvataggio. Se è esaurita libera spazio o aumentala, poi aggiorna i consumi.',
                ],
            },
            {
                id: 'backup-manuale',
                title: 'Creare un backup completo e ripristinare un negozio',
                steps: [
                    'Concorda una breve indisponibilità. In Backup → Backup e ripristino manuale scegli Backup completo, seleziona il negozio locale e conferma con la password centrale. Puoi partire anche da Crea backup nel negozio, unica via per i remoti.',
                    'Verifica la ripartenza e annota il nome della copia nello storico. Custodisci l’archivio e le chiavi separatamente. Una voce nello storico da sola non garantisce che la copia sia recuperabile.',
                    'Per recuperare un negozio eliminato verifica che il dominio originale sia libero. Confronta la data della copia con ordini, incassi e code. Seleziona Ripristino e indica dominio e nome completo dell’archivio in deleted-backups.',
                    'Conferma Ripristina negozio. Verifica subito la modalità della vetrina salvata, accessi, contratto, media, moduli e pagamenti. Riconcilia le operazioni successive alla copia prima di ripetere invii o addebiti.',
                ],
            },
            {
                id: 'restic',
                title: 'Configurare e controllare i backup programmati con Restic',
                steps: [
                    'Su ogni VPS installa Restic con supporto per restore --verify. Inizializza un deposito indipendente su volume separato o SFTP. Prepara un file password privato 0600 fuori da SHOPS_ROOT e custodisci una seconda copia della password separatamente.',
                    'Configura le tre variabili dell’esempio con un identificatore unico per nodo. Dopo il riavvio controlla Backup programmati. Senza deposito configurato il servizio resta disattivato.',
                    'Controlla avvio, esito, dimensioni e verifica delle copie. Gli intervalli minimi sono un’ora per il registro e sei ore per il database del negozio. I completi partono tra le 02 e le 03 UTC con almeno 23 ore di distanza e un breve fermo.',
                    'I lavori sono seriali. Se manca un rapporto controlla spazio, permessi, connessione e durata della finestra. Prova il recupero su un host isolato con restic restore --verify e verifica la firma delle copie complete con le chiavi originali.',
                ],
                example:
                    'SHOPS_BACKUP_NODE=vps-02\nSHOPS_RESTIC_REPOSITORY=sftp:archivio:/backup/vps-02\nSHOPS_RESTIC_PASSWORD_FILE=/srv/segreti/restic-password',
            },
            {
                id: 'eliminazione',
                title: 'Eliminare un negozio e completare una rimozione interrotta',
                steps: [
                    'In fondo al negozio, alla riga Eliminazione, scegli Elimina negozio. Verifica cliente, dominio e disponibilità di una copia indipendente. Completo comprende database, configurazione, media privati e immagini condivise associate.',
                    'Solo database esclude i file. Nessun backup elimina definitivamente anche le copie precedenti del negozio, inclusi i backup di migrazione e le copie di trasferimento su tutti i nodi. Digita il dominio esatto, inserisci la password del proprietario e controlla la dicitura del pulsante prima di confermare.',
                    'Conserva il nome dell’archivio. Se la rimozione resta in sospeso apri il negozio, scegli Completa eliminazione e verifica quale copia è stata già prodotta.',
                ],
                note: 'La rimozione cancella database e file privati. Le immagini condivise restano nel catalogo.',
            },
            {
                id: 'archivi-trasferimento',
                title: 'Controllare la pulizia degli archivi temporanei di trasferimento',
                steps: [
                    'Il nodo elimina gli archivi di trasporto dopo l’uso. Per le vecchie copie in deleted-backups controlla il log del servizio web all’avvio e ogni 24 ore.',
                    'La soglia predefinita è di 30 giorni dalla fine dell’operazione. Per cambiarla imposta SHOPS_TRANSFER_RETENTION_DAYS sul singolo nodo e riavvia il servizio. Scegli da 7 a 3650 giorni oppure 0 per disattivare la pulizia automatica delle vecchie copie.',
                    'Per vedere i candidati esegui il primo comando sul nodo con il suo ambiente privato. Adatta i giorni alla soglia scelta. Usa il secondo comando soltanto per eliminare definitivamente un archivio verificato.',
                ],
                example:
                    'shop-retention --transfers --days 30\nshop-retention --transfers --days 30 --purge NOME_ESATTO',
                note: 'La pulizia esclude i backup volontari e le copie sigillate del negozio di origine. Queste ultime si gestiscono da Copie archiviate.',
            },
            {
                id: 'archivi',
                title: 'Liberare spazio dalle copie archiviate dopo uno spostamento',
                steps: [
                    'Apri Copie archiviate sul nodo di origine. Controlla dominio, generazione, spazio e conservazione. Dopo 30 giorni la copia diventa eliminabile e continua a occupare spazio fino alla rimozione.',
                    'Verifica il negozio attivo sulla nuova destinazione e il backup indipendente. Seleziona Elimina copia, ripeti il dominio e conferma con la password del proprietario.',
                    'Ricontrolla spazio e inventario. La cancellazione definitiva riguarda database, ruolo e file della generazione archiviata.',
                ],
            },
        ],
    },
    {
        id: 'attivita',
        title: 'Attività e monitoraggio',
        intro: 'Ricostruisci gli eventi e verifica il ritorno alla normale operatività.',
        topics: [
            {
                id: 'storico',
                title: 'Consultare attività e aggiornamenti del database',
                steps: [
                    'In Attività inserisci il dominio esatto o lascia il campo vuoto per il registro locale. Premi Aggiorna storico e usa Operazioni precedenti per risalire al primo evento anomalo.',
                    'Apri Storico aggiornamenti database. Filtra per dominio ed esito. Confronta versione, migrazioni applicate, prossima migrazione ed eventuale errore. Espandi il dettaglio per vedere il backup verificato quando presente.',
                    'Per un negozio remoto consulta anche lo storico sul suo nodo. Prima di ritentare verifica l’ultimo esito, soprattutto dopo una risposta interrotta. Se manca un rapporto controlla il journal del servizio.',
                ],
            },
            {
                id: 'monitor',
                title: 'Attivare le notifiche e verificare un allarme',
                steps: [
                    'Su ogni VPS installa scripts/monitor_fleet.py in ~/.local/share/rp-shop/bin e le unità scripts/rp-monitor.* in ~/.config/systemd/user. Prepara monitor.json privato nella radice rp-shop con identificatore del nodo, sonde pubbliche e dirette.',
                    'Configura il canale in monitor.env con permessi 0600. Per SMTP usa SMTP_HOST, SMTP_USER, SMTP_PASSWORD, MAIL_FROM e MAIL_TO con TLS implicito. Abilita il timer e controlla il journal.',
                    'Confronta monitor-state.json con Tutti i nodi. Verifica latenza, certificati, code, errori dei lavori, spazio, connessioni e copie. Con vault attivo controlla verifiche recenti entro 2, 7 e 26 ore per registro, database e completo.',
                    'Dopo la correzione verifica la notifica di rientro e la risposta di ogni dominio interessato. Se il gateway risponde ma il nodo diretto fallisce, controlla anche che la sonda punti alla destinazione attuale.',
                ],
                example:
                    'systemctl --user daemon-reload\nsystemctl --user enable --now rp-monitor.timer\njournalctl --user -u rp-monitor.service -n 20',
            },
        ],
    },
];
