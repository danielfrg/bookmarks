<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import EmptyState from '@/components/EmptyState.svelte';
    import type { ListFilters } from '@/types';

    interface Props {
        filters: ListFilters;
        bookmarks: unknown[];
        total: number;
    }
    let { filters }: Props = $props();

    const libraryEmpty = $derived(filters.q === '' && filters.filter === 'all');
</script>

<div class="layout">
    <main class="main" tabindex="-1">
        {#if libraryEmpty}
            <EmptyState title="No bookmarks yet" description="Save your first link to start your library." />
        {:else}
            <EmptyState
                title="No bookmarks match"
                description={filters.q ? 'Nothing matches this search.' : `No ${filters.filter} bookmarks.`}
            >
                {#if filters.q}
                    <Button onclick={() => router.visit('/')}>Clear search</Button>
                {/if}
            </EmptyState>
        {/if}
    </main>
</div>
