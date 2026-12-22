// Standalone configurator and direct translator consumers have no Inertia resolver.
import fr from '../../translations/locales/fr.json' with { type: 'json' };
import de from '../../translations/locales/de.json' with { type: 'json' };
import es from '../../translations/locales/es.json' with { type: 'json' };
const extra: Partial<Record<string, Record<string, string>>> = { fr, de, es };

export function phrase(code: string, key: string) {
    return extra[code]?.[key];
}
