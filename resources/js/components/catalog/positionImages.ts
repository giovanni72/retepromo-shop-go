const files = import.meta.glob<string>('../../assets/print-positions/*', { eager: true, import: 'default' });
const images = Object.fromEntries(
    Object.entries(files).map(([path, url]) => [path.split('/').pop()!.split('.')[0], url]),
);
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
    return value?.startsWith('https://') ? value : images[value ?? ''] || '';
}
