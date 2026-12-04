import { usePage } from '@inertiajs/vue3';
import { computed } from 'vue';

export function useAdminLanguage() {
    const page = usePage();
    const locale = computed(() => page.props.adminLocale ?? 'it');
    const t = (italian: string, english: string) => (locale.value === 'en' ? english : italian);
    return { locale, t };
}
