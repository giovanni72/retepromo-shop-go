import type { Directory } from './customizations';

type Guide = {
    title: string;
    introduction: string;
    steps: { title: string; text: string }[];
    example: string;
};

export const printGuides: Record<Exclude<Directory, 'codes'>, Guide> = {
    types: {
        title: 'Come configurare le tecniche di stampa',
        introduction:
            'La tecnica indica come si personalizza un prodotto, per esempio con la serigrafia o il ricamo. Una stessa posizione può offrire più tecniche.',
        steps: [
            {
                title: 'Crea la tecnica',
                text: 'Premi Aggiungi e inserisci il Nome che vedrà il cliente. Usa Ordine per stabilire la sequenza nel configuratore. I numeri più bassi compaiono prima.',
            },
            {
                title: 'Scegli i formati',
                text: 'Attiva Consenti scelta A4/A3 se la tecnica prevede entrambi i formati. Per mostrare la scelta al cliente, imposta anche la maggiorazione A3 sulla posizione, indicando 0 se i due formati costano uguale.',
            },
            {
                title: 'Abbina la tecnica',
                text: 'Lascia la tecnica attiva e premi Salva. In Codici stampa modifica il codice interessato, apri la posizione e spunta la tecnica. Salva e completa i prezzi nella Matrice.',
            },
        ],
        example:
            'Se la serigrafia a uno e a due colori ha prezzi diversi, crea due tecniche distinte. Abbinale entrambe al fronte della maglietta e assegna a ciascuna il proprio listino.',
    },
    positions: {
        title: 'Come configurare le posizioni di stampa',
        introduction:
            'La posizione indica dove si applica la personalizzazione. Puoi riutilizzare la stessa posizione in più codici stampa e scegliere tecniche diverse per ciascuno.',
        steps: [
            {
                title: 'Identifica la posizione',
                text: 'Premi Aggiungi. Inserisci un Codice univoco, per esempio FR01, e un Nome riconoscibile come “Fronte”. In Ordine inserisci un numero basso per mostrare la posizione tra le prime.',
            },
            {
                title: 'Scegli immagine e file',
                text: 'In Immagine della posizione puoi scegliere una figura, indicare un indirizzo HTTPS con Immagine da URL o lasciare Nessuna immagine. Attiva Consenti file grafico se il cliente può caricare il proprio logo per questa posizione.',
            },
            {
                title: 'Imposta il formato A3',
                text: 'Lascia vuota la Maggiorazione A3 (%) per escludere il formato. Inserisci 0 per offrirlo allo stesso prezzo oppure una percentuale fino a 100. La scelta A4/A3 deve essere attiva anche sulla tecnica.',
            },
        ],
        example:
            'Per stampare sulla manica sinistra, crea e salva la posizione attiva. In Codici stampa apri il codice della polo, espandi “Manica sinistra”, seleziona le tecniche disponibili e salva. Completa poi i prezzi nella Matrice.',
    },
    tiers: {
        title: 'Come funzionano gli scaglioni di quantità',
        introduction:
            'Ogni scaglione stabilisce da quanti pezzi si applica una tariffa di stampa. La fascia termina un pezzo prima della soglia attiva successiva. L’ultima fascia vale anche per tutte le quantità superiori.',
        steps: [
            {
                title: 'Definisci la soglia',
                text: 'Premi Aggiungi e inserisci in Quantità iniziale il primo numero di pezzi della nuova fascia. Scegli una quantità intera non ancora usata. Lo scaglione da 1 pezzo deve restare attivo e non può essere spostato.',
            },
            {
                title: 'Prepara i prezzi',
                text: 'Per evitare interruzioni, togli la spunta da Attivo prima di salvare il nuovo scaglione. Compila la sua riga nei Listini di stampa condivisi e nella Matrice per le lavorazioni con prezzi indipendenti.',
            },
            {
                title: 'Attiva e controlla',
                text: 'Torna in Scaglioni, premi Modifica, seleziona Attivo e salva. Controlla la Matrice. Se manca il prezzo anche di un solo scaglione attivo, la lavorazione resta indisponibile nel configuratore finché non lo completi.',
            },
        ],
        example:
            'Con soglie attive a 1, 50 e 100 pezzi, una tiratura di 80 pezzi usa il prezzo della fascia 50–99 per tutti gli 80 pezzi. A 100 pezzi si applica la tariffa successiva.',
    },
};
