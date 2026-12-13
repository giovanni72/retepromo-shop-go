<script setup lang="ts">
import { usePage } from '@inertiajs/vue3';
import ModuleView from '../../../components/ModuleView.vue';
defineOptions({ inheritAttrs: false });
const page = usePage();
</script>
<template>
    <ModuleView
        v-if="page.props.configuratorViews"
        :extension="page.props.configuratorViews"
        view="assignment"
        admin
        :data="page.props"
    />
</template>
