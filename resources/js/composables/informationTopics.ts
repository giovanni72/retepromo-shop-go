import { computed } from 'vue';
import messages from '../../translations/ui/adminContent.json';
import { useAdminLanguage } from './adminLanguage';

export function useInformationTopics() {
    const { t: tr } = useAdminLanguage(messages);
    return computed<Record<string, string>>(() => ({
        terms: tr('Terms of sale'),
        privacy: tr('Privacy policy'),
        cookies: tr('Cookie policy'),
        shipping: tr('Shipping and delivery'),
        returns: tr('Returns, refunds and withdrawal'),
    }));
}
