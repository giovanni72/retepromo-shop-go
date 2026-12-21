import { onMounted, ref } from 'vue';

export function useShopInvitation(format: RegExp) {
    const invitation = ref('');
    onMounted(() => {
        if (!location.hash.startsWith('#invite=')) return;
        const code = location.hash.slice(8);
        history.replaceState(history.state, '', location.pathname + location.search);
        if (format.test(code)) invitation.value = code;
    });
    return invitation;
}
