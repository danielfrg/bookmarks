<script lang="ts">
    import { tick } from 'svelte';
    import { router } from '@inertiajs/svelte';
    import { ArrowDownIcon, ArrowUpIcon, PlusIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import ConfirmDialog from '@/components/ConfirmDialog.svelte';
    import EmptyState from '@/components/EmptyState.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
    import SavedSearchEditor from '@/components/SavedSearchEditor.svelte';
    import { DEFAULT_FILTERS, listUrl } from '@/lib/list-url';
    import { moveItem } from '@/lib/pages';
    import type { SavedSearch } from '@/types';

    interface Props {
        saved_searches: SavedSearch[];
        tag_names: string[];
    }
    let { saved_searches: savedSearches, tag_names: tagNames }: Props = $props();

    let busy = $state(false);
    /** The saved search awaiting delete confirmation. */
    let deleting = $state<SavedSearch | null>(null);
    // undefined: closed; null: new; SavedSearch: editing.
    let editing = $state<SavedSearch | null | undefined>(undefined);
    let trigger: HTMLElement | null = null;

    async function focusSel(sel: string) {
        await tick();
        document.querySelector<HTMLElement>(sel)?.focus();
    }

    function move(index: number, dir: -1 | 1) {
        if (busy) return;
        const ids = savedSearches.map((saved) => saved.id);
        busy = true;
        router.post(
            '/saved-searches/reorder',
            { ids: moveItem(ids, index, dir) },
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: () => {
                    const moved = ids[index];
                    const same = dir === -1 ? 'up' : 'down';
                    const other = dir === -1 ? 'down' : 'up';
                    void focusSel(`.move-${moved}-${same}:not(:disabled), .move-${moved}-${other}:not(:disabled)`);
                },
                onFinish: () => (busy = false),
            },
        );
    }
    function cancelDelete() {
        const saved = deleting;
        deleting = null;
        if (saved) void focusSel(`.delete-${saved.id}`);
    }
    function doDelete(saved: SavedSearch) {
        if (busy) return;
        busy = true;
        router.delete(`/saved-searches/${saved.id}`, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => (deleting = null),
            onFinish: () => (busy = false),
        });
    }
    function open(saved: SavedSearch | null, e: Event) {
        trigger = e.currentTarget as HTMLElement;
        editing = saved;
    }
    async function closeEditor() {
        editing = undefined;
        await tick();
        requestAnimationFrame(() => trigger?.focus());
    }
    function describe(saved: SavedSearch): string {
        const parts: string[] = [];
        if (saved.query) parts.push(saved.query);
        if (saved.any_tags.length) parts.push(`any: ${saved.any_tags.map((t) => '#' + t).join(' ')}`);
        if (saved.all_tags.length) parts.push(`all: ${saved.all_tags.map((t) => '#' + t).join(' ')}`);
        if (saved.excluded_tags.length) parts.push(`not: ${saved.excluded_tags.map((t) => '#' + t).join(' ')}`);
        if (saved.filter_unread !== 'off') parts.push(saved.filter_unread === 'yes' ? 'unread' : 'read');
        return parts.join(' · ');
    }
</script>

<main class="main page">
    <PageHeader title="Saved searches">
        <Button data-variant="solid" onclick={(e) => open(null, e)}
            ><PlusIcon aria-hidden="true" /> New saved search</Button
        >
    </PageHeader>
    {#if savedSearches.length === 0}
        <EmptyState
            title="No saved searches yet"
            description="A saved search saves a search with tag rules so you can reopen it in one click."
        >
            <Button data-variant="solid" onclick={(e) => open(null, e)}>New saved search</Button>
        </EmptyState>
    {:else}
        <ul class="saved-rows">
            {#each savedSearches as saved, i (saved.id)}
                <li class="saved-row">
                    <span class="reorder">
                        <Button
                            class="move-{saved.id}-up"
                            data-variant="ghost"
                            data-size="sm"
                            aria-label="Move {saved.name} up"
                            disabled={busy || i === 0}
                            onclick={() => move(i, -1)}><ArrowUpIcon aria-hidden="true" /></Button
                        >
                        <Button
                            class="move-{saved.id}-down"
                            data-variant="ghost"
                            data-size="sm"
                            aria-label="Move {saved.name} down"
                            disabled={busy || i === savedSearches.length - 1}
                            onclick={() => move(i, 1)}><ArrowDownIcon aria-hidden="true" /></Button
                        >
                    </span>
                    <div class="saved-main">
                        <Button
                            data-variant="link"
                            onclick={() => router.visit(listUrl({ ...DEFAULT_FILTERS, saved: saved.id }))}
                            >{saved.name}</Button
                        >
                        {#if describe(saved)}<span class="small muted mono saved search-desc">{describe(saved)}</span
                            >{/if}
                    </div>
                    <span class="row-actions">
                        <Button data-variant="ghost" class="edit-{saved.id}" onclick={(e) => open(saved, e)}
                            >Edit</Button
                        >
                        <Button
                            data-variant="ghost"
                            class="row-delete delete-{saved.id}"
                            onclick={() => (deleting = saved)}>Delete</Button
                        >
                    </span>
                </li>
            {/each}
        </ul>
    {/if}
</main>

{#if editing !== undefined}
    <SavedSearchEditor savedSearch={editing} suggestions={tagNames} onclose={closeEditor} />
{/if}

{#if deleting}
    <ConfirmDialog
        title="Delete “{deleting.name}”?"
        message="The saved search is removed. Bookmarks are not affected."
        {busy}
        onconfirm={() => deleting && doDelete(deleting)}
        oncancel={cancelDelete}
    />
{/if}
