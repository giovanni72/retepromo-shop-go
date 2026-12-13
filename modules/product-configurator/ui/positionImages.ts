declare const __positionFiles: Record<string, string>;
export const positionFigures: Record<string, string> = {
    '001': 'Lato cuore',
    '002': 'Lato destro',
    '003': 'Fronte',
    '004': 'Retro',
    '005': 'Manica sinistra',
    '006': 'Manica destra',
    '007': 'Sottocollo',
    '008': 'Gamba destra',
    '010': 'Pandetta calendario',
    '011': 'Etichetta',
};
export function positionImage(value?: string) {
    if (value?.startsWith('https://')) return value;
    if (!value || !Object.hasOwn(__positionFiles, value)) return '';
    return new URL(__positionFiles[value], import.meta.url).href;
}
