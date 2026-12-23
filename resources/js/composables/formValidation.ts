type Translate = (it: string, en: string) => string;
const italian: Translate = (it) => it;
const bytes = new TextEncoder();

export function emailError(value: string, text: Translate = italian) {
    const email = value.trim();
    if (!email) return text('Inserisci l’indirizzo email.', 'Enter your email address.');
    const [local, domain, extra] = email.split('@');
    if (
        !local ||
        !domain ||
        extra !== undefined ||
        /[\s\p{Cc}]/u.test(email) ||
        bytes.encode(local).length > 64 ||
        local.startsWith('.') ||
        local.endsWith('.') ||
        local.includes('..') ||
        /[(),:;<>[\]\\"]/.test(local) ||
        domain
            .split('.')
            .some((part) => !/^[\p{L}\p{N}-]{1,63}$/u.test(part) || part.startsWith('-') || part.endsWith('-')) ||
        bytes.encode(email).length > 254
    ) {
        return text('Inserisci un indirizzo email valido.', 'Enter a valid email address.');
    }
}

export function passwordError(password: string, confirmation: string | undefined, text: Translate = italian) {
    if (!password) return text('Inserisci la password.', 'Enter your password.');
    if (Array.from(password).length < 12) return text('Usa almeno 12 caratteri.', 'Use at least 12 characters.');
    if (bytes.encode(password).length > 72)
        return text('La password non può superare 72 byte.', 'The password cannot exceed 72 bytes.');
    if (confirmation !== undefined && confirmation !== password)
        return text('Le password non coincidono.', 'The passwords do not match.');
}

export function addressLabelError(value: string, text: Translate = italian) {
    const label = value.trim();
    if (!label) return text('Inserisci un nome per l’indirizzo.', 'Enter an address label.');
    if (Array.from(label).length > 80) return text('Usa al massimo 80 caratteri.', 'Use at most 80 characters.');
    if (/\p{Cc}/u.test(label)) return text('Rimuovi i caratteri non validi.', 'Remove invalid characters.');
}

export function couponCodeError(value: string, text: Translate = italian) {
    if (!/^[A-Z0-9][A-Z0-9_-]{0,39}$/.test(value.trim().toUpperCase()))
        return text(
            'Usa fino a 40 lettere, numeri, trattini o underscore, iniziando con una lettera o un numero.',
            'Use up to 40 letters, numbers, hyphens or underscores, starting with a letter or number.',
        );
}

export function discountError(raw: string, kind: string, text: Translate = italian) {
    const value = raw.trim().replace(',', '.');
    if (
        !/^[0-9]{1,10}(\.[0-9]{1,2})?$/.test(value) ||
        Number(value) <= 0 ||
        (kind === 'percent' && Number(value) > 100)
    )
        return text(
            'Inserisci un importo positivo o una percentuale fino al 100%.',
            'Enter a positive amount or a percentage up to 100%.',
        );
}

export function productIdentity(field: 'model' | 'slug', raw: string) {
    const value = raw.trim();
    return field === 'model' ? value.toUpperCase() : value.toLowerCase();
}

export function productIdentityError(field: 'model' | 'slug', raw: string, text: Translate = italian) {
    const value = productIdentity(field, raw);
    if (field === 'model') {
        if (!/^[A-Z0-9][A-Z0-9._/+-]{0,63}$/.test(value))
            return text(
                'Inserisci un codice modello valido, fino a 64 caratteri.',
                'Enter a valid model code of up to 64 characters.',
            );
    } else if (value.length > 160 || !/^[a-z0-9]+(-[a-z0-9]+)*$/.test(value))
        return text('Usa lettere minuscole, numeri e trattini.', 'Use lowercase letters, numbers and hyphens only.');
}
