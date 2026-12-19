<template>
    <div class="grid gap-5 border-t border-mare-600/15 pt-4 lg:grid-cols-2">
        <div class="space-y-2">
            <h4 class="font-semibold text-zinc-900">Quando una lavorazione diventa indisponibile</h4>
            <p><slot /></p>
            <p>
                Prima di salvare o applicare i prezzi, l’avviso indica quante lavorazioni perderanno la disponibilità.
                Annulla per completare le fasce mancanti. Se confermi, il cliente potrà scegliere di nuovo quelle
                lavorazioni solo quando avrai compilato tutti gli scaglioni attivi.
            </p>
            <p>
                <strong>Se gli scaglioni sono cambiati</strong> mentre modificavi i prezzi, il sistema blocca il
                salvataggio. Per esempio, una fascia da 10 pezzi potrebbe ora partire da 11. Annota le modifiche,
                ricarica la pagina e ricontrolla le quantità prima di reinserire gli importi.
            </p>
        </div>
        <div class="space-y-2">
            <h4 class="font-semibold text-zinc-900">Come si applica il minimo garantito</h4>
            <p>
                Nel listino o nella lavorazione indipendente, imposta <strong>Sotto i pezzi</strong> a 5. Il minimo vale
                da 1 a 4 pezzi. Da 5 in poi si usa la tariffa dello scaglione.
            </p>
            <p>
                Per 4 pezzi a 2 € l’uno, la stampa costa 8 €. Con 5 € di impianto il totale ordinario è
                <strong>13 €</strong>.
            </p>
            <ul class="list-disc space-y-1 pl-5 marker:text-mare-800">
                <li>Con un minimo di 1 €, il totale resta <strong>13 €</strong>.</li>
                <li>
                    Con un minimo di 12 €, paghi 12 € di stampa e 5 € di impianto, per un totale di
                    <strong>17 €</strong>.
                </li>
            </ul>
            <p>
                Il minimo usa l’impianto della prima fascia attiva. Si applica solo se aumentano sia il costo di stampa
                sia il totale con impianto.
            </p>
        </div>
    </div>
</template>
