type Guide = Record<string, string>;
const loaders = import.meta.glob<Guide>('./guides.*.json', { import: 'default' });
export const guides: Record<string, Guide> = Object.create(null);

export async function prepareGuide(code: string, fallback?: string) {
    const key = loaders[`./guides.${code}.json`] ? code : fallback === 'en' ? 'en' : '';
    if (key && !guides[key]) guides[key] = await loaders[`./guides.${key}.json`]();
}
