# Roadmap funzionale di RetePromo Shop Go

19 dicembre 2026 · **F0 completata** · F1–F7 pianificate · **Macrofase E congelata**

Dopo la [macrofase D](../audit/macrofase-d.md) la priorità è lo sviluppo funzionale. La ripresa delle attività verso la produzione richiede una decisione esplicita. F0 riguarda esclusivamente la progettazione.

## F0.1 · Perimetro consolidato

Delle [46 voci originali](selezione.md), 18 entrano nel piano e 28 restano escluse. Sviluppo avviato in F0 per **0 voci**. La prima selezione ha escluso 01–04, 07, 13–14, 18–29 e 31–32. La seconda ha escluso 33–36, 38, 41 e 46. Gli ID restano stabili.

| Piano | ID | Risultato atteso | Priorità proposta |
|---|---|---|---|
| [F1 · Documenti](F1-sistema-documentale/README.md) | 09, 10, 15, 16 | Preventivo, carrello e ordine in PDF, allegati riservati | Molto alta |
| [F2 · Contatti](F2-contatti-preventivi/README.md) | 11, 39, 40 | Richiesta dal prodotto, modulo contatti e WhatsApp | Molto alta |
| [F3 · Configuratore](F3-configuratore/README.md) | 08, 12 | Riutilizzo gruppi e anteprima del logo | Alta |
| [F4 · Vendita assistita](F4-gestione-commerciale/README.md) | 05, 06 | Associazione agente e accesso assistito tracciato | Alta |
| [F5 · PayPal](F5-paypal/README.md) | 17 | Secondo fornitore di pagamento online | Alta |
| [F6 · Vetrina](F6-vetrina-contenuti-seo/README.md) | 37, 42, 43, 44, 45 | Contenuti, download, SEO e recensioni | Media |
| [F7 · Catalogo B2B](F7-esportazione-catalogo/README.md) | 30 | File prodotti con prezzi e visibilità del destinatario | Media |

## Come consultare F0

| Fase conclusa | Evidenza |
|---|---|
| F0.1 · Selezione | [Registro completo](selezione.md) e tabella di assegnazione qui sopra |
| F0.2 · Studio di Shop 2 | [Confronto generale](confronto.md) e [analisi per funzione](analisi-shop2.md) |
| F0.3 · Nucleo e moduli | [Responsabilità e attivazione](architettura-moduli.md) |
| F0.4 · Dipendenze | [Sequenza e prerequisiti](piano-sviluppo.md) |
| F0.5 · Regole comuni | [Contratti tra componenti](architettura-moduli.md) |
| F0.6 · Accettazione | [Scenari positivi e negativi](accettazione.md) |
| F0.7 · Piano operativo | [Metodo di lavoro](piano-sviluppo.md) e sette schede F1–F7 |
| F0.8 · Audit | [Controlli e limiti](audit-f0.md) |

**Prima attività proposta** · F1.1, preparare tre esempi con gli stessi articoli per preventivo, carrello e ordine. Verificare le differenze di prezzo legittime prima di scegliere il motore PDF. I criteri nelle schede sono prove future. Per chiudere una voce registrare revisione, ambiente, risultato e limiti mantenendo l'ID originale.
