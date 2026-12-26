// Full portraits in the approved 1536 × 1024 artwork.
export const assistants = [
    { id: 'remo', name: 'Remo', portrait: '14 50 379 524' },
    { id: 'mia', name: 'Mia', portrait: '390 52 391 530' },
    { id: 'zeta', name: 'Zeta', portrait: '764 97 352 476' },
    { id: 'lumo', name: 'Lumo', portrait: '1109 116 423 380' },
] as const;

export function assistantIdentity(style?: { assistant_avatar?: string; assistant_name?: string }) {
    const avatar = assistants.find((item) => item.id === style?.assistant_avatar) ?? assistants[0];
    return { ...avatar, name: style?.assistant_name?.trim() || avatar.name };
}
