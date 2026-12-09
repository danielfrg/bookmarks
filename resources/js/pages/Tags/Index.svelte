<script lang="ts">
    import EmptyState from '@/components/EmptyState.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
</script>

<main class="main page">
    <PageHeader title="Tags" />
    <EmptyState title="No tags yet" description="Tags appear here once bookmarks have them." />
</main>
