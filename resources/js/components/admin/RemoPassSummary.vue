<script setup lang="ts">
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import type { AssistedSession } from '../../types/adminRemo';
defineProps<{ session: AssistedSession }>();
const tr = useInterfaceLanguage({});
</script>
<template>
    <div
        v-if="session.passes.length"
        class="w-full space-y-1 rounded-xl bg-zinc-50 p-2 text-xs tabular-nums text-zinc-700"
    >
        <p v-for="(pass, index) in session.passes" :key="index">
            <strong
                >{{ tr('Passaggio :n', 'Pass :n', { n: index + 1 }) }} ·
                {{ pass.rules + pass.examples + pass.ai + pass.manual }}</strong
            >
            —
            {{
                tr(
                    'Regole :rules · Esempi :examples · AI :ai · Manuali :manual',
                    'Rules :rules · Examples :examples · AI :ai · Manual :manual',
                    pass,
                )
            }}
        </p>
        <p class="font-semibold text-mare-800">
            {{ tr('Totale confermati', 'Total confirmed') }} ·
            {{ session.passes.reduce((total, pass) => total + pass.rules + pass.examples + pass.ai + pass.manual, 0) }}
        </p>
    </div>
</template>
