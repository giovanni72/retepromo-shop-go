<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import messagesIT from '../../../translations/ui/adminPanel.json';

import { Form, Head } from '@inertiajs/vue3';
import PageHeader from '../../components/PageHeader.vue';

import Badge from '../../components/Badge.vue';
import Button from '../../components/Button.vue';
import Card from '../../components/Card.vue';
import { useRegionalDate } from '../../composables/regionalDate';

const tr = useInterfaceLanguage(messagesIT);
const statuses = {
    disabled: {
        label: tr('Feed disabled'),
        detail: 'Il controllo richiede l’indirizzo HTTPS del feed e la chiave pubblica.',
        variant: 'sabbia',
    },
    unconfigured: {
        label: tr('Incomplete configuration'),
        detail: 'Verifica l’indirizzo, il canale e la chiave pubblica del feed.',
        variant: 'sabbia',
    },
    unchecked: {
        label: tr('Waiting for verification'),
        detail: 'Avvia il controllo per leggere il catalogo firmato.',
        variant: 'sabbia',
    },
    invalid: {
        label: tr('Required verification'),
        detail: 'Il catalogo salvato non supera la verifica. Ripeti il controllo.',
        variant: 'sabbia',
    },
    unsupported: {
        label: tr('Excluding platform'),
        detail: 'Il catalogo verificato non contiene un pacchetto per questa piattaforma.',
        variant: 'sabbia',
    },
    current: {
        label: tr('Updated release'),
        detail: 'La release attiva corrisponde al pacchetto verificato.',
        variant: 'cielo',
    },
    older: {
        label: tr('Unenforceable version'),
        detail: 'Il catalogo usa una versione precedente o con la stessa numerazione della release attiva.',
        variant: 'sabbia',
    },
    available: {
        label: tr('Release nominated'),
        detail: 'Il catalogo firmato contiene un pacchetto per questa piattaforma.',
        variant: 'cielo',
    },
} as const;

const phases = {
    queued: 'Installazione richiesta',
    preparing: 'Verifica del pacchetto in corso',
    stopping: 'Arresto dei servizi in corso',
    activating: 'Attivazione in corso',
    starting: 'Verifica della ripartenza in corso',
    succeeded: 'Installazione completata',
    failed: 'Installazione non riuscita',
    recovery: 'Recupero richiesto',
} as const;

type Proposal = { version: string; sequence: number; digest: string };

defineProps<{
    update: {
        state: keyof typeof statuses;
        channel: string;
        platform: string;
        installed_version?: string;
        catalog_version?: string;
        sequence?: number;
        checked_at?: string;
        approval?: Proposal;
        job?: { proposal: Proposal; phase: keyof typeof phases };
    };
}>();

const regionalDate = useRegionalDate();
</script>

<template>
    <Head :title="tr('Updates')" />
    <PageHeader :title="tr('Updates')" :description="tr('Installed version of the store and available updates.')" />
    <Card :title="tr('Application release')" icon="settings">
        <template #actions>
            <Form
                v-if="update.state !== 'disabled' && update.state !== 'unconfigured'"
                action="/admin/updates/checks"
                method="post"
                v-slot="{ processing }"
            >
                <Button type="submit" size="sm" variant="secondary" :disabled="processing">
                    {{ processing ? tr('Check in progress…') : tr('Check updates') }}
                </Button>
            </Form>
        </template>

        <div class="grid justify-items-start gap-2">
            <Badge :variant="statuses[update.state].variant" dot>{{ statuses[update.state].label }}</Badge>
            <p class="text-sm text-zinc-600">{{ statuses[update.state].detail }}</p>
        </div>

        <dl class="grid gap-3 border-t border-zinc-100 pt-4 text-sm sm:grid-cols-2 lg:grid-cols-3">
            <div class="grid gap-1">
                <dt class="text-zinc-600">{{ tr('Active release') }}</dt>
                <dd class="font-semibold">
                    {{ update.installed_version ?? 'Manifest della release assente o non verificato' }}
                </dd>
            </div>
            <div class="grid gap-1">
                <dt class="text-zinc-600">{{ tr('Channel and platform') }}</dt>
                <dd class="font-semibold">{{ update.channel }} · {{ update.platform }}</dd>
            </div>
            <div v-if="update.catalog_version" class="grid gap-1">
                <dt class="text-zinc-600">{{ tr('Version in the catalogue') }}</dt>
                <dd class="font-semibold">{{ update.catalog_version }}</dd>
            </div>
            <div v-if="update.checked_at" class="grid gap-1">
                <dt class="text-zinc-600">{{ tr('Last successful verification') }}</dt>
                <dd class="font-semibold">
                    <time :datetime="update.checked_at">{{ regionalDate(update.checked_at) }}</time>
                </dd>
            </div>
        </dl>
    </Card>

    <Card v-if="update.approval || update.job" :title="tr('Installation')" icon="settings">
        <p v-if="update.job" aria-live="polite" class="text-sm font-semibold text-zinc-900">
            {{ phases[update.job.phase] }} · {{ update.job.proposal.version }}
        </p>
        <Form
            v-if="update.approval"
            action="/admin/updates/requests"
            method="post"
            v-slot="{ processing }"
            class="grid justify-items-start gap-3"
        >
            <input type="hidden" name="version" :value="update.approval.version" />
            <input type="hidden" name="sequence" :value="update.approval.sequence" />
            <input type="hidden" name="digest" :value="update.approval.digest" />
            <p class="text-sm text-zinc-600">
                {{ tr('The supervisor will stop the services during backup and upgrade.') }}
            </p>
            <Button type="submit" :disabled="processing">
                {{ processing ? tr('Sending the request…') : `Installa ${update.approval.version}` }}
            </Button>
        </Form>
    </Card>
</template>
