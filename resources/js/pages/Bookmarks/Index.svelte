<script lang="ts">
    import { tick } from 'svelte';
    import BookmarkList from '@/components/BookmarkList.svelte';
    import DetailsModal from '@/components/DetailsModal.svelte';
    import EditModal from '@/components/EditModal.svelte';
    import ReaderPage from '@/components/ReaderPage.svelte';
    import SidePanel from '@/components/SidePanel.svelte';
    import { page } from '@inertiajs/svelte';
    import { toggleTagInQuery } from '@/lib/query';
    import { ui } from '@/lib/ui.svelte';
    import { showDialog, showList } from '@/lib/visit';
    import type { Bookmark, Draft, ListFilters, Opened, Reading, SavedSearch, Tag } from '@/types';

    interface Props {
        filters: ListFilters;
        bookmarks: Bookmark[];
        total: number;
        page_size: number;
        search_error: string | null;
        tags: Tag[];
        saved_searches: SavedSearch[];
        viewing: Opened | null;
        editing: Opened | null;
        draft: Draft | null;
        reading: Reading | null;
    }
    let {
        filters,
        bookmarks,
        total,
        page_size,
        search_error,
        tags,
        saved_searches,
        viewing,
        editing,
        draft,
        reading,
    }: Props = $props();

    // What the last action did ("Updated 3 bookmarks"), flashed by the server for one page.
    const notice = $derived(typeof page.flash.notice === 'string' ? page.flash.notice : '');

    const tagNames = $derived(tags.map((t) => t.name));
    const dialogOpen = $derived(viewing !== null || editing !== null || draft !== null || reading !== null);

    // After a dialog closes, focus the control that opened it: the row's Details or
    // Edit button, or the Add button; when the row is gone, the list.
    async function restoreFocus(selector: string) {
        await tick();
        requestAnimationFrame(() => {
            if (document.querySelector('[role=dialog]')) return;
            (
                document.querySelector<HTMLElement>(selector) ?? document.querySelector<HTMLElement>('.list-area')
            )?.focus();
        });
    }
    let wasOpen = '';
    $effect(() => {
        const now = viewing
            ? `[data-view-trigger="${viewing.id}"]`
            : editing
              ? `[data-edit-trigger="${editing.id}"]`
              : draft
                ? '.add-trigger'
                : '';
        if (wasOpen && !now) void restoreFocus(wasOpen);
        wasOpen = now;
    });

    const close = () => showDialog(filters);
    const onTag = (tag: string) => showList({ ...filters, q: toggleTagInQuery(filters.q, tag), page: 1 });
</script>

{#if reading}
    {#key reading.id}
        <ReaderPage {reading} {filters} />
    {/key}
{:else}
    <div class="layout">
        <main class="main" tabindex="-1">
            {#if notice}<p class="notice" role="status">{notice}</p>{/if}
            <BookmarkList
                {bookmarks}
                {total}
                pageSize={page_size}
                {filters}
                searchError={search_error}
                suggestions={tagNames}
                {dialogOpen}
            />
        </main>
        <SidePanel {filters} {tags} savedSearches={saved_searches} open={ui.panelOpen} ontag={onTag} />
    </div>
{/if}

{#if viewing}
    {#key viewing.id}
        <DetailsModal {viewing} {filters} onclose={close} />
    {/key}
{:else if editing}
    {#key editing.id}
        <EditModal {editing} {filters} suggestions={tagNames} onclose={close} />
    {/key}
{:else if draft}
    <EditModal {draft} {filters} suggestions={tagNames} onclose={close} />
{/if}
