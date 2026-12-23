# Report di audit del sistema multilingua

Data: 23 dicembre 2026. Audit avviato sul commit `c9b34ae`. Durante il lavoro il repository è passato a `c8ad453` per modifiche esterne all'audit, non esaminate.

## Stato dopo le correzioni

Aggiornamento del 23 dicembre 2026, con modifiche locali sopra il commit `0c7f077`. Le sezioni da "Esito" in poi descrivono la situazione iniziale.

| Area | Stato |
| --- | --- |
| Traduzioni FR/DE/ES | Riviste migliaia di voci, compresi segnaposto SEO e inglese del pannello. Manca una revisione madrelingua |
| Pagina di errore e avvisi di connessione | Tradotti nelle cinque lingue |
| Stati di ordine, pagamento e bozza visti dai clienti | Tradotti nelle cinque lingue |
| Messaggi del server nel pannello | Convertiti circa 150 messaggi scritti solo in italiano |
| Pagina pubblica dei mockup | Tradotta. Usa la lingua registrata sull’ordine |
| Etichette del pannello | Tradotte nelle schermate e nelle costanti condivise |
| Permessi, tipi di email, diagnostica, avvisi Koala | Tradotti nella lingua di chi legge |
| Controllo automatico | Rifiuta i messaggi diretti nei punti comuni, le chiavi costanti mancanti, le coppie non registrate e le etichette italiane dirette nei componenti |

### Ancora in italiano

- Registro attività della rete dei negozi (solo pannello centrale): azioni e dettagli sono salvati come testo composto in italiano.
- Note salvate nello storico interno degli ordini, per esempio "Deroga spedizione" o "Giacenza non ripristinata", e nomi degli stati ordine nel pannello, che usano il testo italiano configurato dal negozio.
- Pagina dimostrativa dei componenti, prodotti di esempio del setup e messaggi dei comandi da terminale.

### Limiti delle verifiche

FR/DE/ES non sono stati provati nel browser con un negozio reale. La pagina di errore, gli stati ordine e gli aggiornamenti del pannello sono stati resi con il renderer server compilato. Il controllo automatico riconosce solo le etichette italiane già presenti nei dizionari. Manca una revisione madrelingua.

## Esito

L'architettura è buona e IT/EN è quasi a posto. FR/DE/ES non sono ancora da attivare in negozi reali: alcuni testi restano in italiano e molte traduzioni automatiche sono sbagliate, anche nel checkout e nelle email.

## Metodo e limiti

| Verifica | Esito |
| --- | --- |
| `go vet ./...` | Superato |
| `go test ./...` | Superato |
| `npm run types:check` | Superato |
| `npm run translations:check` | Superato |
| `node --test tests/translations.test.mjs` | 9 test superati |
| `python3 scripts/test_translations.py` | 2 test superati |
| Richieste in sola lettura al negozio demo | Risposte corrette per IT/EN |

Questi controlli non rilevano i problemi elencati sotto. I difetti derivano dalla lettura del codice e dei dizionari. Il ritorno all'italiano nelle validazioni client è stato anche riprodotto eseguendo il traduttore.

Il negozio demo ha attive solo IT/EN: FR/DE/ES non sono stati provati nel browser. Le traduzioni sono state esaminate a campione, senza revisione madrelingua. Nessun codice è stato modificato.

## Gravità alta

### 1. Traduzioni FR/DE/ES sbagliate

Ogni lingua ha 4.112 voci e una copertura del 100%, che però misura solo la presenza della voce, non la qualità.

| Testo inglese | Traduzione attuale | Problema |
| --- | --- | --- |
| Sign out | ES «Identificarse» | Significa «Accedi» |
| Order %s shipped (oggetto email) | DE «Bestellung %s Schifffahrt» | Significa «navigazione marittima» |
| Refresh payment | DE «Erfrischende Zahlung» | Significa «pagamento rinfrescante» |
| Refresh payment | ES «Pago de reserva» | Significa «pagamento di prenotazione» |
| Complete payment | FR «Paiement complet» | Descrive un pagamento completo, non l'azione |
| Update price | DE «Aktualisierungspreis» | Sostantivo, non l'azione |
| Delivery notes | DE «Lieferscheine» | Significa «bolle di consegna» |
| Close | ES «Cerca» | Significa «vicino» |
| of | ES «of of» | Non tradotto e ripetuto |
| Show photo :value0 of :value1 | ES «Mostrar foto :value0 of of :value1» | Non tradotto e ripetuto |

**Intervento:** revisione madrelingua di vetrina, checkout ed email, circa 640 voci per lingua (`ui/shop.json`, `storefront.json`, `emails.json`).

### 2. Segnaposto errati nelle email di stato

In tutte le lingue tranne l'italiano, l'aiuto in [StatusEditor.vue](resources/js/pages/Admin/Orders/StatusEditor.vue#L209) suggerisce `{client}`, `{order}` e `{state}`. Il codice sostituisce solo `{cliente}`, `{ordine}` e `{stato}` ([statuses.go](support/checkout/statuses.go#L365)). Chi segue l'istruzione invia ai clienti email con i segnaposto in chiaro.

**Intervento:** mostrare i segnaposto reali in tutte le lingue. Valutare un avviso al salvataggio per quelli sconosciuti.

## Gravità media

### 3. Testi in italiano per i clienti FR/DE/ES

Diversi punti gestiscono solo «inglese, altrimenti italiano».

| Area | File |
| --- | --- |
| Validazioni client di registrazione e indirizzi | [formValidation.ts](resources/js/composables/formValidation.ts) |
| Validazioni server dei campi cliente | [policy.go](support/customerfields/policy.go#L88), [validation.go](support/customerfields/validation.go) |
| Paginazione | [CatalogPager.vue](resources/js/components/catalog/CatalogPager.vue) |
| Caricamento file, anche nel configuratore | [FormFile.vue](resources/js/components/FormFile.vue) |
| Popup | [PopupMessage.vue](resources/js/components/PopupMessage.vue), [StorePopups.vue](resources/js/components/StorePopups.vue) |
| Documenti d'ordine | [OrderDocuments.vue](resources/js/components/orders/OrderDocuments.vue) |
| Errori delle richieste di rete | [requests.ts](resources/js/types/requests.ts) |
| Testo predefinito delle email di stato | [statuses.go](support/checkout/statuses.go#L360) |

Nel pannello lo stesso effetto riguarda i testi dinamici della libreria media ([MediaBrowser.vue](resources/js/components/media/MediaBrowser.vue), [MediaMaintenance.vue](resources/js/components/media/MediaMaintenance.vue), [MediaLibraryForms.vue](resources/js/components/media/MediaLibraryForms.vue)). Delle 116 coppie letterali IT/EN rilevate nel frontend, 24 non corrispondono a `pairs.json`. Alcune sono innocue, come «Home» e «Link».

**Intervento:** passare questi testi ai dizionari condivisi, con parametri al posto delle stringhe composte.

### 4. Messaggi solo in italiano, anche per chi usa l'inglese

- Checkout: pagamento online non disponibile ([online.go](support/checkout/online.go#L80)) e configurazione degli allegati ([artwork.go](support/checkout/artwork.go#L29)).
- Pannello: numerosi messaggi in prodotti, ordini, importazioni, mockup e nella stessa [pagina delle traduzioni](handlers/admin/translations/translations.go#L192).
- Cambio lingua del profilo: la conferma è in italiano anche scegliendo FR/DE/ES ([locales.go](handlers/admin/accountlocales/locales.go#L33)).

`translations:check` non li rileva perché controlla solo le chiamate che già usano il dizionario.

**Intervento:** usare `lang.Get` o `texts.Get`, partendo dal checkout, ed estendere il controllo ai testi letterali passati a `catalog.Invalid`, `web.Invalid` e `inertia.Flash`.

### 5. Lingua sbagliata nell'email di conferma registrazione

Se la lingua principale è FR/DE/ES e il cliente naviga in italiano, si usa la lingua delle notifiche del negozio, che può essere diversa ([notifications.go](support/checkout/notifications.go#L97)). La condizione considera solo l'inglese come lingua principale alternativa. Gli ordini seguono la regola corretta ([order.go](support/checkout/order.go#L378)).

**Intervento:** usare la stessa condizione degli ordini, `Primary != "it"`.

### 6. Inglese scadente nel pannello

| Testo inglese attuale | Italiano di origine |
| --- | --- |
| Mindful and Answers | Mittente e risposte |
| Revoca couldn't. | Revoca non riuscita. |
| Revoca sessions | Revoca sessioni |
| · Original Riga # | · Riga originale # |
| · Predefinite | · Predefinito |
| Check the tiers of variables. | Controlla le parentesi delle variabili. |
| Indicates only slug. | Indica soltanto lo slug. |

FR/DE/ES ereditano parte di questi errori. Il testo inglese è spesso anche la chiave del dizionario: correggendolo occorre aggiornare tutti i riferimenti e conservare le personalizzazioni già salvate.

## Gravità bassa

- **Prestazioni:** quasi ogni richiesta della vetrina, immagini del catalogo comprese, interroga lo storico delle traduzioni ([catalog.go](resources/translations/catalog.go#L163)). Lo storico cresce senza limiti e non c'è cache. Impatto non misurato.
- **Plurali:** non sono modificabili dall'editor, quindi una lingua regionale come `pt-br` usa sempre quelli di riserva.
- **SEO:** `og:locale` non ha un valore per le lingue regionali ([seo.go](support/storefront/seo.go#L88)).

## Cosa funziona bene

- URL per lingua, 404 sulle lingue non attive, canonical e hreflang rispondono correttamente sul demo.
- Le lingue di vetrina e pannello sono indipendenti.
- Bozze, revisioni e modifiche concorrenti sono gestite con controlli di versione.
- L'ordine conserva la lingua del cliente.

## Ordine consigliato

1. Correggere i punti 2, 3, 4 (checkout) e 5, con test in francese sui messaggi mostrati.
2. Far rivedere da madrelingua vetrina, checkout ed email prima di attivare FR/DE/ES.
3. Sistemare inglese e messaggi del pannello, poi estendere `translations:check`.
4. Misurare la lettura delle traduzioni e valutare una cache.
5. Provare nel browser registrazione, carrello, checkout ed email in ciascuna lingua aggiuntiva.
