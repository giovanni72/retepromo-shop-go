<script setup lang="ts">
import { Head, setLayoutProps } from '@inertiajs/vue3';
import ProductList from '../../../components/catalog/ProductList.vue';
import type { ProductListProps } from '../../../components/catalog/productList';
const props = defineProps<ProductListProps>();
setLayoutProps({ title: 'Prodotti' });
</script>
<template><Head title="Prodotti" /><ProductList v-bind="props" /></template>
