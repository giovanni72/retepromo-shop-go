<script setup lang="ts">
import { computed, nextTick, useId, watch } from 'vue';
import { useAdminLanguage } from '../../composables/adminLanguage';
import { blankCopy, type Translations, type CopyIssue, type Copy } from '../../types/homepage';
import FormTextarea from '../FormTextarea.vue';
import ModelInput from '../catalog/ModelInput.vue';

const texts = defineModel<Translations>({ required: true });
const props = defineProps<{ locale: string; primary?: string; image?: boolean; faq?: boolean; issue?: CopyIssue }>();
const { t } = useAdminLanguage();
const id = useId();
const current = computed(() => texts.value[props.locale] ?? blankCopy());
const base = computed(() => texts.value[props.primary ?? 'it']);
const incomplete = computed(() => {
    const href = current.value.href;
    if (!href || /^\/(?![/\\])/.test(href)) return false;
    try {
        const url = new URL(href);
        return !['https:', 'http:'].includes(url.protocol) || !url.hostname || !!url.username || !!url.password;
    } catch {
        return true;
    }
});
const needsDestination = computed(
    () =>
        (current.value.button || base.value?.button || texts.value.it?.button) &&
        !(current.value.href || base.value?.href || texts.value.it?.href),
);
watch(
    () => props.issue,
    async (issue) => {
        if (!issue) return;
        await nextTick();
        const input = document.getElementById(id + '-' + issue.field);
        const details = input?.closest('details');
        if (details) details.open = true;
        input?.focus({ preventScroll: true });
        input?.scrollIntoView({ block: 'center' });
    },
    { immediate: true },
);
function change(field: keyof Copy, value: string) {
    texts.value = { ...texts.value, [props.locale]: { ...current.value, [field]: value } };
}
</script>
<template>
    <ModelInput
        :id="id + '-title'"
        :label="faq ? t('Domanda', 'Question') : t('Titolo', 'Title')"
        :model-value="current.title"
        :error="issue?.field === 'title' ? issue.message : undefined"
        :maxlength="150"
        @update:model-value="change('title', $event)"
    />
    <FormTextarea
        :id="id + '-text'"
        :label="faq ? t('Risposta', 'Answer') : t('Testo', 'Text')"
        :model-value="current.text"
        :error="issue?.field === 'text' ? issue.message : undefined"
        rows="2"
        maxlength="4000"
        @update:model-value="change('text', $event)"
    />
    <ModelInput
        v-if="image"
        :id="id + '-alt'"
        :label="t('Testo alternativo', 'Alternative text')"
        :model-value="current.alt"
        :error="issue?.field === 'alt' ? issue.message : undefined"
        :maxlength="250"
        @update:model-value="change('alt', $event)"
    />
    <template v-if="!faq">
        <ModelInput
            :id="id + '-button'"
            :label="t('Testo pulsante', 'Button label')"
            :model-value="current.button"
            :error="issue?.field === 'button' ? issue.message : undefined"
            :maxlength="80"
            @update:model-value="change('button', $event)"
        />
        <ModelInput
            :id="id + '-href'"
            :label="t('Destinazione', 'Destination')"
            :model-value="current.href"
            :error="issue?.field === 'href' ? issue.message : undefined"
            :hint="
                incomplete
                    ? t(
                          'Completa il link per attivarlo. Puoi salvare la bozza.',
                          'Complete the link to enable it. You can save the draft.',
                      )
                    : needsDestination
                      ? t(
                            'Indica la destinazione del pulsante prima di pubblicare.',
                            'Set the button destination before publishing.',
                        )
                      : undefined
            "
            :maxlength="2048"
            :placeholder="base?.href || texts.it?.href || '/products · https://…'"
            @update:model-value="change('href', $event)"
        />
    </template>
</template>
