<script lang="ts">
    import EmptyState from '@/components/EmptyState.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
    import type { SettingsSection } from '@/types';

    let { section }: { section: SettingsSection } = $props();
</script>

<main class="main page settings-page">
    <PageHeader title="Settings" />
    <EmptyState title="Nothing to configure yet" description={`The ${section} settings are not available yet.`} />
</main>
