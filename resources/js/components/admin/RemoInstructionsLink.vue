<script setup lang="ts">
import { Link, usePage } from '@inertiajs/vue3';
import { useInterfaceLanguage } from '../../composables/interfaceLanguage';
import Icon from '../Icon.vue';
const page = usePage();
const tr = useInterfaceLanguage({});
</script>
<template>
    <Link
        v-if="page.props.admin?.owner && !page.props.supportShop"
        href="/admin/remo/instructions"
        class="inline-flex w-fit items-center gap-2 rounded-lg border border-mare-700/20 bg-white px-3 py-2 text-sm font-semibold text-mare-800 hover:bg-mare-500/10"
    >
        <Icon name="sparkles" size="md" />{{ tr('Istruzioni di Remo', 'Remo instructions')
        }}<Icon name="arrow-right" size="md" />
    </Link>
</template>
