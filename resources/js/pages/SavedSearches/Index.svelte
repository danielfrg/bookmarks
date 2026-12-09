<script lang="ts">
    import EmptyState from '@/components/EmptyState.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
</script>

<main class="main page">
    <PageHeader title="Saved searches" />
    <EmptyState title="No saved searches yet" description="Save a search to reuse it from the list." />
</main>
