<script lang="ts">
    import { Button } from '@ui-sdk/svelte/button';
    import TagButton from '@/components/TagButton.svelte';
    import { activeTagsOf, groupTags } from '@/lib/query';
    import type { ListFilters, Tag } from '@/types';

    interface Props {
        filters: ListFilters;
        tags: Tag[];
        open: boolean;
        ontag: (tag: string) => void;
    }
    let { filters, tags, open, ontag }: Props = $props();

    const groups = $derived(groupTags(tags));
    const activeTags = $derived(activeTagsOf(filters.q));
</script>

<aside class="side" class:open aria-label="Saved searches and tags">
    <h4>SAVED SEARCHES</h4>
    <ul class="saved-list">
        <li>
            <Button class="saved-item" data-variant="secondary">All</Button>
        </li>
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
