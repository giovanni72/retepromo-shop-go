// Portrait and badge coordinates in the approved 1536 × 1024 artwork.
export const assistants = [
    { id: 'remo', name: 'Remo', portrait: '18 34 365 550', badge: '87 721 240 240' },
    { id: 'mia', name: 'Mia', portrait: '388 34 385 550', badge: '451 722 240 240' },
    { id: 'zeta', name: 'Zeta', portrait: '774 34 334 550', badge: '816 722 240 240' },
    { id: 'lumo', name: 'Lumo', portrait: '1110 34 420 550', badge: '1191 722 240 240' },
] as const;

export function assistantIdentity(style?: { assistant_avatar?: string; assistant_name?: string }) {
    const avatar = assistants.find((item) => item.id === style?.assistant_avatar) ?? assistants[0];
    return { ...avatar, name: style?.assistant_name?.trim() || avatar.name };
}
