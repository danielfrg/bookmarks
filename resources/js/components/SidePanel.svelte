<script lang="ts">
    import { Button } from '@ui-sdk/svelte/button';
    import TagButton from '@/components/TagButton.svelte';
    import { activeTagsOf, groupTags } from '@/lib/query';
    import { showList } from '@/lib/visit';
    import type { ListFilters, SavedSearch, Tag } from '@/types';

    interface Props {
        filters: ListFilters;
        tags: Tag[];
        savedSearches: SavedSearch[];
        open: boolean;
        ontag: (tag: string) => void;
    }
    let { filters, tags, savedSearches, open, ontag }: Props = $props();

    const showSaved = (saved: number | null) => showList({ ...filters, saved, page: 1 });

    const groups = $derived(groupTags(tags));
    const activeTags = $derived(activeTagsOf(filters.q));
</script>

<aside class="side" class:open aria-label="Saved searches and tags">
    <h4>SAVED SEARCHES</h4>
    <ul class="saved-list">
        <li>
            <Button
                class="saved-item"
                data-variant={filters.saved === null ? 'secondary' : 'ghost'}
                onclick={() => showSaved(null)}>All</Button
            >
        </li>
        {#each savedSearches as saved (saved.id)}
            <li>
                <Button
                    class="saved-item"
                    data-variant={filters.saved === saved.id ? 'secondary' : 'ghost'}
                    onclick={() => showSaved(saved.id)}>{saved.name}</Button
                >
            </li>
        {/each}
    </ul>
    <h4>TAGS</h4>
    {#if groups.length === 0}
        <p class="muted small">No tags yet.</p>
    {/if}
    {#each groups as g (g.letter)}
        <div class="group">
            <b>{g.letter}</b>
            {#each g.tags as t (t.id)}
                <TagButton
                    name={t.name}
                    on={activeTags.includes(t.name.toLowerCase())}
                    title="{t.count} bookmark{t.count === 1 ? '' : 's'}"
                    onclick={() => ontag(t.name)}
                />
            {/each}
        </div>
    {/each}
</aside>
