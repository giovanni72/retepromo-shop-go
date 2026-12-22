# Multilingua IT/EN

## Fase 1 — Inventario e compatibilità

Eseguire dalla radice con Python 3 e Git, su sorgenti tracciate.

```sh
python3 scripts/translation_inventory.py > /tmp/translation-inventory.json
go test ./tests/feature -run 'Language|English|AdminAccessForms|CustomerAuth|EmailTemplate|ShopSEO|RegistrationPrecognition|Login|Password|Verif'
```

Sul commit 6dbf119 la scansione rileva 1063 chiavi inglesi, 244 ripetute e 22 con varianti italiane. Per esempio Shipping indica Spedizione, Consegna o Spedizioni. Prima della conversione scegliere una formulazione univoca o mantenere la coppia contestuale. Il rapporto elenca file e riga per coppie, candidati italiani e migrazioni. È una ricerca euristica su righe singole, con possibili omissioni (testi dinamici e multilinea) e falsi positivi. Esaminare anche i template e le condizioni dirette sulla lingua.

| Area | Origine e invarianti |
| --- | --- |
| Vetrina | store_identity e locale_revision, lingua principale senza prefisso, prefissi storici, URL firmati e redirect Inertia in support/storefront/policy.go |
| Amministrazione | admin_locale del profilo con sessione valida, altrimenti cookie retepromo_admin_locale. Indipendente dalla vetrina |
| Vue e SSR | bootstrap/surfaces.go condivide storeLanguages, storeLocale e adminLocale. Verificare anche HTML iniziale, canonical, hreflang, sitemap e cambio lingua |
| Contenuti | Conservare nel DB prodotti, opzioni, gruppi, pagine, banner, popup, metodi di checkout e stati ordine. Consultare schema nel rapporto |
| Ordini e code | support/checkout/receipts.go usa snapshot e payload per destinatario e lingua. Conservare il contesto dei pagamenti, dei reinvii e delle anteprime |
| Moduli | Il configuratore usa la lingua nel contratto, nelle regole e nella UI separata. Controllare anche Koala, catalogo centrale e pagamenti prima di convertire i relativi testi |

TestLanguageIsolationAcrossAdminAndStorefront incrocia le quattro configurazioni della vetrina con le due lingue del login amministrativo. Gli altri test coprono profili, verifica email, carrello, checkout, SEO e anteprime. Nessuna modifica allo schema.

Riferimento locale prima della migrazione sulla preview 312. Cinque GET consecutivi su demo.localhost:8000/ hanno restituito 78 994 byte, mediana 16,2 ms. Con du -sk, public/build occupava 2812 KiB e bootstrap/ssr 15844 KiB. I tempi dipendono dal carico e includono il gateway.

## Fase 2 — Contesto nativo

Le opzioni comuni registrano lang.Files anche per QueueWorkerOptions. APP_LOCALE vale it in assenza di configurazione. Lasciare APP_FALLBACK_LOCALE a en (default Laravel) per usare il testo inglese in assenza di traduzione. Non modificare la configurazione globale durante una richiesta.

La vetrina sceglie la lingua in shoplocale.With dopo la lettura dell’identità. Il pannello la imposta in adminlocale.With dopo la sessione, normalizzando i cookie sconosciuti a it. Entrambi chiamano lang.WithLocale, mantenendo gli helper precedenti. Inertia espone lang.Locale. I job Laravel ricevono il contesto della richiesta al dispatch. Le ricevute applicative conservano la lingua nel payload indipendente. Per i servizi senza contesto Laravel mantenere gli helper esistenti.

Verificati con go vet e test mirati il contratto HTTP IT/EN e due contesti concorrenti derivati dal worker (TestWorkerLanguageContextsAreIndependent). Il test del worker controlla dizionari e isolamento in memoria, senza invii esterni.
