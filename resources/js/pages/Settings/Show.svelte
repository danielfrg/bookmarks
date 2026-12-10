<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { Tabs, TabsList, TabsPanel, TabsTab } from '@ui-sdk/svelte/tabs';
    import EmptyState from '@/components/EmptyState.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
    import TokensSection from '@/components/TokensSection.svelte';
    import type { ApiToken, SettingsSection } from '@/types';

    interface Props {
        section: SettingsSection;
        /** Only on the API section. */
        tokens?: ApiToken[];
    }
    let { section, tokens = [] }: Props = $props();

    const categories: { id: SettingsSection; label: string }[] = [
        { id: 'general', label: 'General' },
        { id: 'metadata', label: 'Metadata' },
        { id: 'auto-tagging', label: 'Auto-tagging' },
        { id: 'import-export', label: 'Import & export' },
        { id: 'api', label: 'API' },
    ];
</script>

<main class="main page settings-page">
    <PageHeader title="Settings" />
    <Tabs
        class="settings-layout"
        orientation="vertical"
        bind:value={() => section, (id) => id && id !== section && router.visit(`/settings/${id}`)}
    >
        <TabsList aria-label="Settings sections">
            {#each categories as c (c.id)}
                <TabsTab value={c.id}>{c.label}</TabsTab>
            {/each}
        </TabsList>
        {#each categories as c (c.id)}
            <TabsPanel value={c.id} class="settings-panel">
                {#if c.id === 'api'}
                    <TokensSection {tokens} />
                {:else}
                    <EmptyState
                        title="Nothing to configure yet"
                        description={`The ${c.label} settings are not available yet.`}
                    />
                {/if}
            </TabsPanel>
        {/each}
    </Tabs>
</main>
