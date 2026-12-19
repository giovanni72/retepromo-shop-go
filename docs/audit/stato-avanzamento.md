# Avanzamento al 19 dicembre 2026

[Esiti successivi della macrofase B](consolidamento.md)

[Indice](README.md) · 12 diagnosi concluse, 6 rilievi aperti, 0 interventi applicati.

| Fase | Peso proposto | Evidenza principale |
|---|---:|---|
| [01 · Architettura](01-architettura.md) | 10% | Import diretto dei mockup nella base · AUD-06-01 |
| [02 · Sicurezza applicativa](02-sicurezza.md) | 15% | Matrice ruoli e sessioni superata nel campione |
| [03 · Isolamento SaaS](03-saas.md) | 15% | Rete, dominio, sandbox e media condivisi superati |
| [04 · Database](04-database.md) | 10% | Script storico omette 21 migrazioni · AUD-04-01 |
| [05 · Logica commerciale](05-logica-commerciale.md) | 15% | Importi campione e coerenza ordine superati |
| [06 · Moduli](06-moduli.md) | 5% | Build indipendente fallita due volte · AUD-06-01 |
| [07 · Prestazioni](07-prestazioni.md) | 8% | Routing e 3.000 letture media misurati, capacità VPS aperta |
| [08 · Affidabilità](08-affidabilita.md) | 8% | Ripresa di import, email e pagamenti simulati superata |
| [09 · Amministrazione](09-amministrazione.md) | 3% | Menu Listini assente dalle attese del test · AUD-09-01 |
| [10 · Vetrina e SEO](10-vetrina.md) | 3% | Messaggio coupon fisso in italiano · AUD-10-01 |
| [11 · Test e CI](11-testing.md) | 4% | Copertura Go 63,2%, tre prove fuori dal workflow · AUD-11-01 |
| [12 · Produzione](12-produzione.md) | 4% | Backup sintetico superato, rientro storico 503 · AUD-12-01 |

Il rilievo 06-01 compare in due fasi e viene contato una sola volta. I pesi indicano attenzione relativa. Non si calcola una media di idoneità in assenza di soglie, test di capacità e prove esterne comparabili.

## Prove non coperte integralmente

| Ambito | Cosa resta da dimostrare |
|---|---|
| SaaS e prestazioni | Carico misto su processi reali, 1–50 negozi, fino a 100.000 prodotti, utilizzo risorse e costo per negozio |
| Commercio e sicurezza | Pagamenti e rimborsi nel sandbox esterno, inventario degli avvisi di dipendenza aggiornato, revisione integrale di log e autorizzazioni |
| Database e continuità | Piani delle query a scala reale, ripristino fuori nodo cronometrato, riavvio e indisponibilità disco |
| Esperienza | Ispezione visuale di tutte le pagine autenticate, lettore di schermo e metriche su traffico reale |
| Distribuzione | Pilota della build separata e ritorno con dati recenti su una coppia di versioni supportata |

Gli esiti positivi valgono per i casi descritti. La chiusura della diagnosi non implica l’esecuzione di ogni scenario ipotizzato.
