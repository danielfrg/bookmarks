<script lang="ts">
    import { tick } from 'svelte';
    import { router } from '@inertiajs/svelte';
    import { SearchIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { Input, InputGroup } from '@ui-sdk/svelte/input';
    import ConfirmDialog from '@/components/ConfirmDialog.svelte';
    import EmptyState from '@/components/EmptyState.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
    import TagButton from '@/components/TagButton.svelte';
    import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/design-system/custom/table';
    import { DEFAULT_FILTERS, listUrl } from '@/lib/list-url';
    import { filterTags, normalizeTagName, wouldMerge } from '@/lib/pages';
    import type { Tag } from '@/types';

    let { tags }: { tags: Tag[] } = $props();

    let filter = $state('');
    let actionError = $state('');
    let busy = $state(false);
    let renaming = $state<{ id: number; text: string; confirmed: boolean } | null>(null);
    /** The tag awaiting delete confirmation. */
    let deleting = $state<Tag | null>(null);

    const shown = $derived(filterTags(tags, filter));
    const merge = $derived(renaming ? wouldMerge(tags, renaming.id, renaming.text) : null);

    async function focusSel(sel: string) {
        await tick();
        document.querySelector<HTMLElement>(sel)?.focus();
    }
    function startRename(t: Tag) {
        deleting = null;
        actionError = '';
        renaming = { id: t.id, text: t.name, confirmed: false };
        void focusSel('.rename-row input');
    }
    function cancelRename() {
        const id = renaming?.id;
        renaming = null;
        actionError = '';
        if (id !== undefined) void focusSel(`.rename-${id}`);
    }
    function commitRename(t: Tag) {
        if (!renaming || busy) return;
        const name = normalizeTagName(renaming.text);
        if (!name) return;
        if (name === t.name) return cancelRename();
        if (merge && !renaming.confirmed) {
            renaming.confirmed = true;
            return;
        }
        busy = true;
        actionError = '';
        router.patch(
            `/tags/${t.id}`,
            { name },
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: () => {
                    renaming = null;
                    // After a merge the renamed row is gone; fall back to the filter input.
                    void tick().then(() =>
                        (
                            document.querySelector<HTMLElement>(`.rename-${t.id}`) ??
                            document.querySelector<HTMLElement>('.page-tools input')
                        )?.focus(),
                    );
                },
                onError: (errors) => (actionError = errors.name ?? 'Could not rename the tag.'),
                onFinish: () => (busy = false),
            },
        );
    }
    function onRenameKey(e: KeyboardEvent, t: Tag) {
        if (e.isComposing) return;
        if (e.key === 'Enter') {
            e.preventDefault();
            commitRename(t);
        } else if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            cancelRename();
        }
    }
    // An unused tag is deleted right away; one on bookmarks asks first.
    function startDelete(t: Tag) {
        renaming = null;
        actionError = '';
        if (t.count === 0) doDelete(t);
        else deleting = t;
    }
    function cancelDelete() {
        const t = deleting;
        deleting = null;
        if (t) void focusSel(`.delete-${t.id}`);
    }
    function doDelete(t: Tag) {
        if (busy) return;
        busy = true;
        router.delete(`/tags/${t.id}`, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => (deleting = null),
            onFinish: () => (busy = false),
        });
    }
</script>

<main class="main page">
    <PageHeader title="Tags" />
    {#if tags.length === 0}
        <EmptyState title="No tags yet" description="Tags you add to bookmarks show up here." />
    {:else}
        <div class="page-tools">
            <InputGroup>
                <SearchIcon aria-hidden="true" />
                <Input type="search" aria-label="Filter tags" placeholder="Filter tags" bind:value={filter} />
            </InputGroup>
        </div>
        {#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}
        {#if shown.length === 0}
            <p class="muted">No tags match “{filter}”.</p>
        {:else}
            <Table class="tags-table" aria-label="Tags">
                <colgroup>
                    <col />
                    <col class="col-num" />
                    <col class="col-actions" />
                </colgroup>
                <TableHeader>
                    <TableRow>
                        <TableHead>Name</TableHead>
                        <TableHead align="end">Bookmarks</TableHead>
                        <TableHead align="end"><span class="sr-only">Actions</span></TableHead>
                    </TableRow>
                </TableHeader>
                <TableBody>
                    {#each shown as t (t.id)}
                        <TableRow>
                            <TableCell>
                                {#if renaming?.id === t.id}
                                    <div class="rename-row">
                                        <Input
                                            aria-label="New name for {t.name}"
                                            value={renaming.text}
                                            disabled={busy}
                                            onValueChange={(v) => {
                                                if (renaming) renaming = { ...renaming, text: v, confirmed: false };
                                            }}
                                            onkeydown={(e) => onRenameKey(e, t)}
                                        />
                                        {#if merge}
                                            <span class="small merge-note" role="status">
                                                Will merge into #{merge.name}{renaming.confirmed
                                                    ? ' — press Enter again to confirm'
                                                    : ''}
                                            </span>
                                        {/if}
                                    </div>
                                {:else}
                                    <TagButton
                                        name={t.name}
                                        onclick={() => router.visit(listUrl({ ...DEFAULT_FILTERS, q: `#${t.name}` }))}
                                    />
                                {/if}
                            </TableCell>
                            <TableCell align="end">{t.count}</TableCell>
                            <TableCell align="end">
                                <span class="row-actions">
                                    {#if renaming?.id === t.id}
                                        <Button data-variant="solid" disabled={busy} onclick={() => commitRename(t)}>
                                            {merge ? 'Merge' : 'Save'}
                                        </Button>
                                        <Button disabled={busy} onclick={cancelRename}>Cancel</Button>
                                    {:else}
                                        <Button
                                            data-variant="ghost"
                                            class="rename-{t.id}"
                                            onclick={() => startRename(t)}>Rename</Button
                                        >
                                        <Button
                                            data-variant="ghost"
                                            class="row-delete delete-{t.id}"
                                            disabled={busy}
                                            onclick={() => startDelete(t)}>Delete</Button
                                        >
                                    {/if}
                                </span>
                            </TableCell>
                        </TableRow>
                    {/each}
                </TableBody>
            </Table>
        {/if}
    {/if}
</main>

{#if deleting}
    <ConfirmDialog
        title="Delete #{deleting.name}?"
        message="It will be removed from {deleting.count} {deleting.count === 1
            ? 'bookmark'
            : 'bookmarks'}. The bookmarks themselves are kept."
        {busy}
        onconfirm={() => deleting && doDelete(deleting)}
        oncancel={cancelDelete}
    />
{/if}
