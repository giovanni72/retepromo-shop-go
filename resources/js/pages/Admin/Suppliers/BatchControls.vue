<script setup lang="ts">
import Alert from '../../../components/Alert.vue';
import Button from '../../../components/Button.vue';
import { useInterfaceLanguage } from '../../../composables/interfaceLanguage';
import labels from '../../../../translations/ui/suppliers.json';
const tr = useInterfaceLanguage(labels);
type Run = {
    state: string;
    operation: string;
    total: number;
    cursor: number;
    retryable: boolean;
    mass_outlet: boolean;
};
defineProps<{ run: Run; active: boolean; processing: boolean; restorable: boolean }>();
const emit = defineEmits<{ action: [action: string]; restore: [] }>();
function approve(run: Run) {
    if (
        run.mass_outlet &&
        !window.confirm(
            tr('supplier.Over 20% of published products in this brand will move to drafts.') +
                ' ' +
                tr('supplier.Confirm') +
                ' ' +
                run.total +
                '?',
        )
    )
        return;
    emit('action', run.mass_outlet ? 'confirm_mass' : 'confirm');
}
</script>
<template>
    <Alert v-if="run.mass_outlet && run.state === 'review'" tone="warning">{{
        tr('supplier.Over 20% of published products in this brand will move to drafts.')
    }}</Alert>
    <Button v-if="run.retryable && run.state === 'failed'" :disabled="processing" @click="emit('action', 'retry')">{{
        tr('supplier.Retry download')
    }}</Button>
    <progress
        v-if="active"
        class="w-full accent-teal-700"
        :value="run.total ? run.cursor : undefined"
        :max="run.total || 1"
    />
    <div class="flex flex-wrap items-center gap-2">
        <span v-if="active">{{ run.cursor }} {{ run.total ? ' / ' + run.total : '' }}</span>
        <Button v-if="run.state === 'review' && run.total" :disabled="processing" @click="approve(run)"
            >{{ tr('supplier.Confirm') }} {{ run.total }} {{ tr('supplier.changes') }}</Button
        >
        <Button v-if="active" variant="secondary" @click="emit('action', 'pause')">{{ tr('Pause') }}</Button>
        <Button v-if="run.state.startsWith('paused')" @click="emit('action', 'resume')">{{ tr('Resume') }}</Button>
        <Button
            v-if="active || run.state.startsWith('paused') || run.state === 'review'"
            variant="danger-text"
            @click="emit('action', 'cancel')"
            >{{ tr('Cancel') }}</Button
        >
        <Button
            v-if="
                ['completed', 'partial', 'failed', 'cancelled'].includes(run.state) &&
                run.operation !== 'reconcile' &&
                restorable
            "
            variant="secondary"
            @click="emit('restore')"
            >{{ tr('supplier.Preview restore') }}</Button
        >
    </div>
</template>
