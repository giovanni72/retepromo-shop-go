# F5 · Modulo PayPal

[Indice](../README.md) · [Dipendenze](../piano-sviluppo.md) · [Prove per ID](../accettazione.md)

Pianificata · ID 17

**Decisione iniziale** · Verificare in ambiente di prova il confine tra approvazione e acquisizione. Documentare la mappatura delle operazioni sul contratto Go prima di modificarlo.

| Fase | Attività e risultato verificabile |
|---|---|
| F5.1 | Confrontare il flusso di Shop 2 con Gateway. Mappare creazione, approvazione, cattura, scadenza, evento e rimborso, evidenziando operazioni mancanti. |
| F5.2 | Separare configurazione per negozio e ambiente. Mostrare lo stato di disponibilità senza esporre credenziali. |
| F5.3 | Integrare la scelta nel checkout e gestire ritorno, annullamento e sessione scaduta. |
| F5.4 | Verificare identità, importo e valuta. Simulare risposta persa, evento anticipato e ritorno duplicato. Riconciliare prima di riprovare. |
| F5.5 | Provare annullamento prima della cattura e rimborso successivo. Verificare recupero di un rimborso incerto. |
| F5.6 | Eseguire prove singole solo in sandbox PayPal autorizzata con dati sintetici. Distinguere gli esiti esterni dalle simulazioni. |
| F5.7 | Ripetere le [prove tra fornitori](../../../tests/feature/shop_payment_providers_test.go), controllare Stripe e misurare eventi concorrenti con simulatore locale. |

**Controllo finale** · Confrontare movimento, ordine, storico e rimborsi. Registrare quanti eventi producono una sola transizione. In assenza della sandbox lasciare aperto il collaudo esterno.
