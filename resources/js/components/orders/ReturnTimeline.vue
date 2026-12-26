<script setup lang="ts">
import returnTexts from '../../../translations/ui/returns.json';
import { useInterfaceLanguage as returnLanguage } from '@/composables/interfaceLanguage';

import { useForm } from '@inertiajs/vue3';
import { ref } from 'vue';
import { finished, type ReturnCase, type ReturnEvent } from '@/types/returns';
import { useRegionalDate } from '@/composables/regionalDate';
import Button from '../Button.vue';
const rt = returnLanguage(returnTexts);
const props = defineProps<{
    entry: ReturnCase;
    events: ReturnEvent[];
    endpoint: string;
    photos: boolean;
    admin?: boolean;
    write: boolean;
}>();
const date = useRegionalDate();
const form = useForm({ message: '', action: 'message', version: props.entry.version, photo: null as File | null });
const file = ref<HTMLInputElement>();
function submit(withdraw = false) {
    form.version = props.entry.version;
    form.transform((data) => ({ ...data, action: withdraw ? 'withdraw' : data.action })).post(
        props.endpoint + '/' + props.entry.id,
        {
            preserveScroll: true,
            onSuccess: () => {
                form.reset();
                if (file.value) file.value.value = '';
            },
        },
    );
}
</script>
<template>
    <ol class="grid gap-3 text-sm">
        <li
            v-for="e in events"
            :key="e.id"
            class="rounded-lg border-l-4 p-3"
            :class="e.internal ? 'border-amber-400 bg-amber-50' : 'border-mare-400 bg-zinc-50'"
        >
            <div class="flex flex-wrap justify-between gap-2 text-xs text-zinc-600">
                <b
                    >{{ admin ? e.actor : e.actor === 'Cliente' ? rt('Customer') : rt('Store')
                    }}{{ e.internal ? ' · ' + rt('Internal note') : '' }}</b
                ><time>{{ date(e.created_at) }}</time>
            </div>
            <p class="mt-1 whitespace-pre-line wrap-anywhere">{{ e.body }}</p>
            <a
                v-if="e.photo"
                :href="endpoint + '/photos/' + e.id"
                target="_blank"
                rel="noopener noreferrer"
                class="font-semibold text-mare-800 underline"
                >{{ rt('Open attached photo') }}</a
            >
        </li>
    </ol>
    <form v-if="write && !finished(entry.stage)" class="mt-4 grid gap-3 text-sm" @submit.prevent="submit()">
        <label v-if="admin"
            >{{ rt('Visibility')
            }}<select v-model="form.action" class="form-field">
                <option value="message">{{ rt('Reply to customer') }}</option>
                <option v-if="['new', 'waiting'].includes(entry.stage)" value="ask">
                    {{ rt('Request information') }}
                </option>
                <option value="note">{{ rt('Internal note · staff only') }}</option>
            </select></label
        >
        <label
            >{{ form.action === 'note' ? rt('Private note') : rt('Message')
            }}<textarea v-model="form.message" class="form-field" rows="3" maxlength="4000" :required="!form.photo" />
        </label>
        <label v-if="photos"
            >{{ rt('Attach photo · JPG or PNG, up to 3 MB')
            }}<input
                ref="file"
                class="form-field"
                type="file"
                accept="image/jpeg,image/png"
                @change="form.photo = ($event.target as HTMLInputElement).files?.[0] ?? null"
        /></label>
        <p v-for="e in form.errors" :key="e" class="text-red-700" role="alert">{{ e }}</p>
        <div class="flex flex-wrap gap-2">
            <Button type="submit" :disabled="form.processing">{{
                form.action === 'note' ? rt('Save internal note') : rt('Send message')
            }}</Button>
            <Button
                v-if="!admin && ['new', 'waiting'].includes(entry.stage)"
                variant="secondary"
                :disabled="form.processing"
                @click="submit(true)"
                >{{ rt('Withdraw request') }}</Button
            >
        </div>
    </form>
</template>
