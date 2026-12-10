<script lang="ts">
    import { tick } from 'svelte';
    import { router } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import BookmarkRow from '@/components/BookmarkRow.svelte';
    import ConfirmDialog from '@/components/ConfirmDialog.svelte';
    import EmptyState from '@/components/EmptyState.svelte';
    import { shortcutFor } from '@/lib/keys';
    import { DEFAULT_FILTERS, listQuery } from '@/lib/list-url';
    import { activeTagsOf, displayTitle, toggleTagInQuery } from '@/lib/query';
    import { ui } from '@/lib/ui.svelte';
    import { showDialog, showList } from '@/lib/visit';
    import type { Bookmark, ListFilters } from '@/types';

    interface Props {
        bookmarks: Bookmark[];
        total: number;
        pageSize: number;
        filters: ListFilters;
        /** Why the search could not be read, when it could not. */
        searchError: string | null;
        /** A dialog is open over the list: shortcuts are off. */
        dialogOpen: boolean;
    }
    let { bookmarks, total, pageSize, filters, searchError, dialogOpen }: Props = $props();

    // Open modals: ui-sdk dialogs and alert dialogs.
    const DIALOG = '[role=dialog], [role=alertdialog]';

    let busyId = $state<number | null>(null);
    let confirming = $state<Bookmark | null>(null);
    let confirmTrigger: HTMLElement | null = null;
    let deleting = $state(false);
    let areaEl: HTMLElement | undefined;

    const activeTags = $derived(activeTagsOf(filters.q));
    const first = $derived((filters.page - 1) * pageSize + 1);
    const last = $derived(Math.min(total, (filters.page - 1) * pageSize + bookmarks.length));
    // "All" with no search and no results: the library itself is empty.
    const libraryEmpty = $derived(total === 0 && filters.q === '' && filters.filter === 'all');

    // Keyboard-highlighted row; it does not survive a change of rows.
    let activeId = $state<number | null>(null);
    $effect(() => {
        if (activeId !== null && !bookmarks.some((b) => b.id === activeId)) activeId = null;
    });
    async function moveActive(step: 1 | -1) {
        if (bookmarks.length === 0) return;
        const i = bookmarks.findIndex((b) => b.id === activeId);
        const n = bookmarks.length;
        const next = i === -1 ? (step === 1 ? 0 : n - 1) : (i + step + n) % n;
        activeId = bookmarks[next].id;
        await tick();
        document.querySelector<HTMLElement>(`[data-bm="${activeId}"]`)?.scrollIntoView({ block: 'nearest' });
    }

    function onShortcut(e: KeyboardEvent) {
        if (e.defaultPrevented) return;
        const sc = shortcutFor(e);
        if (!sc) return;
        // Shortcuts are for the list with nothing modal open.
        if (confirming || dialogOpen || document.querySelector(DIALOG)) return;
        const t = e.target as HTMLElement | null;
        // Enter/arrows on a focused control keep their native meaning.
        if (e.key === 'Enter' && t?.closest('a, button')) return;
        if (t?.closest('[role=combobox], [role=listbox], [role=menu]')) return;
        const row = bookmarks.find((b) => b.id === activeId);
        switch (sc) {
            case 'new':
                showDialog(filters, { create: { url: '', title: '' } });
                break;
            case 'search':
                document.querySelector<HTMLInputElement>('.search-wrap input')?.focus();
                break;
            case 'next':
                void moveActive(1);
                break;
            case 'prev':
                void moveActive(-1);
                break;
            case 'open':
                if (!row) return;
                window.open(row.url, '_blank', 'noopener,noreferrer');
                break;
            case 'view':
                if (!row) return;
                showDialog(filters, { view: row.id });
                break;
            case 'edit':
                if (!row) return;
                showDialog(filters, { edit: row.id });
                break;
            case 'help':
                ui.helpOpen = true;
                break;
        }
        e.preventDefault();
    }

    const onTag = (tag: string) => showList({ ...filters, q: toggleTagInQuery(filters.q, tag), page: 1 });

    function markRead(b: Bookmark) {
        busyId = b.id;
        router.patch(
            `/bookmarks/${b.id}${listQuery(filters)}`,
            { unread: false },
            { preserveScroll: true, preserveState: true, onFinish: () => (busyId = null) },
        );
    }

    function confirmDelete() {
        if (!confirming) return;
        deleting = true;
        router.delete(`/bookmarks/${confirming.id}${listQuery(filters)}`, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => {
                confirming = null;
                confirmTrigger = null;
                queueMicrotask(() => areaEl?.focus());
            },
            onFinish: () => (deleting = false),
        });
    }
    function closeConfirm() {
        confirming = null;
        const t = confirmTrigger;
        confirmTrigger = null;
        if (t?.isConnected) queueMicrotask(() => t.focus());
    }
</script>

<svelte:window onkeydown={onShortcut} />

<section class="list-area" tabindex="-1" bind:this={areaEl}>
    {#if searchError}
        <EmptyState title="Could not search" description={searchError}>
            <Button onclick={() => showList({ ...DEFAULT_FILTERS, filter: filters.filter, sort: filters.sort })}>
                Clear search
            </Button>
        </EmptyState>
    {:else if libraryEmpty}
        <EmptyState title="No bookmarks yet" description="Save your first link to start your library.">
            <Button data-variant="solid" onclick={() => showDialog(filters, { create: { url: '', title: '' } })}>
                Add bookmark
            </Button>
        </EmptyState>
    {:else if total === 0}
        <EmptyState
            title="No bookmarks match"
            description={filters.q ? 'Nothing matches this search.' : `No ${filters.filter} bookmarks.`}
        >
            {#if filters.q}
                <Button onclick={() => showList({ ...DEFAULT_FILTERS, filter: filters.filter, sort: filters.sort })}>
                    Clear search
                </Button>
            {/if}
        </EmptyState>
    {:else}
        <ul class="bm-list">
            {#each bookmarks as b (b.id)}
                <BookmarkRow
                    bookmark={b}
                    {activeTags}
                    busy={busyId === b.id}
                    active={activeId === b.id}
                    ontag={onTag}
                    onview={() => showDialog(filters, { view: b.id })}
                    onedit={() => showDialog(filters, { edit: b.id })}
                    onmarkread={() => markRead(b)}
                    ondelete={(el) => {
                        confirmTrigger = el;
                        confirming = b;
                    }}
                />
            {/each}
        </ul>
        <div class="pager">
            <span class="muted">Showing {first}–{last} of {total}</span>
            <span class="grow"></span>
            <Button disabled={filters.page <= 1} onclick={() => showList({ ...filters, page: filters.page - 1 })}>
                Previous
            </Button>
            <Button disabled={last >= total} onclick={() => showList({ ...filters, page: filters.page + 1 })}>
                Next
            </Button>
        </div>
    {/if}
</section>

{#if confirming}
    <ConfirmDialog
        title="Delete “{displayTitle(confirming)}”?"
        message="The bookmark and its archives are permanently deleted."
        busy={deleting}
        onconfirm={confirmDelete}
        oncancel={closeConfirm}
    />
{/if}
