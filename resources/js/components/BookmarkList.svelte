<script lang="ts">
    import { tick, untrack } from 'svelte';
    import { slide } from 'svelte/transition';
    import { router } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import BookmarkRow from '@/components/BookmarkRow.svelte';
    import BulkBar from '@/components/BulkBar.svelte';
    import CheckField from '@/components/CheckField.svelte';
    import ConfirmDialog from '@/components/ConfirmDialog.svelte';
    import EmptyState from '@/components/EmptyState.svelte';
    import { shortcutFor } from '@/lib/keys';
    import { DEFAULT_FILTERS, listQuery } from '@/lib/list-url';
    import { activeTagsOf, displayTitle, toggleTagInQuery } from '@/lib/query';
    import { ui } from '@/lib/ui.svelte';
    import { showDialog, showList } from '@/lib/visit';
    import type { Bookmark, BulkAction, ListFilters } from '@/types';

    interface Props {
        bookmarks: Bookmark[];
        total: number;
        pageSize: number;
        filters: ListFilters;
        /** Why the search could not be read, when it could not. */
        searchError: string | null;
        /** Every existing tag name, for the bulk tag inputs. */
        suggestions: string[];
        /** A dialog is open over the list: shortcuts are off. */
        dialogOpen: boolean;
    }
    let { bookmarks, total, pageSize, filters, searchError, suggestions, dialogOpen }: Props = $props();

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
    const libraryEmpty = $derived(
        total === 0 && filters.q === '' && filters.filter === 'all' && filters.saved === null,
    );

    // ---- bulk selection ----
    let selected = $state<Set<number>>(new Set());
    let allMatching = $state(false);
    let bulkBusy = $state(false);
    let bulkError = $state('');
    let panelOpen = $state(false);

    function clearSelection() {
        selected = new Set();
        allMatching = false;
        bulkError = '';
    }
    function exitSelect() {
        ui.selecting = false;
        clearSelection();
        panelOpen = false;
    }
    // Leaving select mode (from here or the top bar) drops the selection.
    $effect(() => {
        if (!ui.selecting) untrack(clearSelection);
    });
    // A new search, filter or page drops the selection (select mode stays on).
    const listKey = $derived(JSON.stringify(filters));
    $effect(() => {
        void listKey;
        untrack(clearSelection);
    });
    // Drop selected ids that are no longer in the loaded rows.
    $effect(() => {
        const ids = new Set(bookmarks.map((b) => b.id));
        const current = untrack(() => selected);
        if ([...current].some((id) => !ids.has(id))) selected = new Set([...current].filter((id) => ids.has(id)));
    });

    const pageSelected = $derived(bookmarks.length > 0 && bookmarks.every((b) => selected.has(b.id)));
    const selectedCount = $derived(allMatching ? total : selected.size);
    // Deleting "all matching" needs something that narrows the list.
    const canDelete = $derived(
        !allMatching || filters.q.trim() !== '' || filters.filter === 'unread' || filters.saved !== null,
    );
    // The bulk bar slides in and out, unless reduced motion is preferred.
    const slideMs =
        typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches ? 0 : 160;

    function toggleRow(id: number) {
        const next = new Set(selected);
        if (next.has(id)) next.delete(id);
        else next.add(id);
        selected = next;
        allMatching = false;
    }
    function togglePage() {
        selected = pageSelected ? new Set() : new Set(bookmarks.map((b) => b.id));
        allMatching = false;
    }
    function runBulk(action: BulkAction, tags: string[] | undefined, done: () => void) {
        bulkBusy = true;
        bulkError = '';
        router.post(
            `/bookmarks/bulk${listQuery(filters)}`,
            { ids: allMatching ? [] : [...selected], all_matching: allMatching, action, tags: tags ?? [] },
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: () => {
                    done();
                    exitSelect();
                },
                onError: (errors) => (bulkError = Object.values(errors)[0] ?? 'The action failed.'),
                onFinish: () => (bulkBusy = false),
            },
        );
    }
    function onWindowKeydown(e: KeyboardEvent) {
        onShortcut(e);
        if (e.key !== 'Escape' || !ui.selecting || panelOpen || e.defaultPrevented || bulkBusy) return;
        const t = e.target as HTMLElement | null;
        if (t?.closest(`input, textarea, select, [role=combobox], ${DIALOG}`)) return;
        if (document.querySelector(DIALOG)) return;
        exitSelect();
    }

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

<svelte:window onkeydown={onWindowKeydown} />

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
            description={filters.q || filters.saved !== null
                ? 'Nothing matches this search.'
                : `No ${filters.filter} bookmarks.`}
        >
            {#if filters.q || filters.saved !== null}
                <Button onclick={() => showList({ ...DEFAULT_FILTERS, filter: filters.filter, sort: filters.sort })}>
                    Clear search
                </Button>
            {/if}
        </EmptyState>
    {:else}
        {#if ui.selecting}
            <div class="bulk-top" transition:slide={{ duration: slideMs }}>
                <BulkBar
                    count={selectedCount}
                    busy={bulkBusy}
                    error={bulkError}
                    {canDelete}
                    {suggestions}
                    run={runBulk}
                    onexit={exitSelect}
                    bind:panelOpen
                />
                <div class="select-head">
                    <CheckField checked={pageSelected} onchange={togglePage}>Select all</CheckField>
                    {#if allMatching}
                        <span>All {total} matching selected.</span>
                        <Button data-variant="link" onclick={() => (allMatching = false)}>Clear</Button>
                    {:else if pageSelected && total > bookmarks.length}
                        <Button data-variant="link" onclick={() => (allMatching = true)}>
                            Select all {total} matching
                        </Button>
                    {/if}
                </div>
            </div>
        {/if}
        <ul class="bm-list">
            {#each bookmarks as b (b.id)}
                <BookmarkRow
                    bookmark={b}
                    {activeTags}
                    busy={busyId === b.id}
                    selecting={ui.selecting}
                    selected={selected.has(b.id) || allMatching}
                    ontoggle={() => toggleRow(b.id)}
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
