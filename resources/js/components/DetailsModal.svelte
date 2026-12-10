<script lang="ts">
    import { tick } from 'svelte';
    import { router } from '@inertiajs/svelte';
    import { FileIcon, FileTextIcon, FileTypeIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { FileInput, FileInputTrigger } from '@ui-sdk/svelte/file-input';
    import Markdown from '@/components/Markdown.svelte';
    import Modal from '@/components/Modal.svelte';
    import Spinner from '@/components/Spinner.svelte';
    import SwitchField from '@/components/SwitchField.svelte';
    import TagButton from '@/components/TagButton.svelte';
    import { formatRelativeTime, formatTimestamp } from '@/lib/format';
    import { listQuery } from '@/lib/list-url';
    import { displayTitle, formatBytes } from '@/lib/query';
    import { DIALOG_PROPS, showDialog, showList } from '@/lib/visit';
    import type { Archive, ListFilters, Opened } from '@/types';

    interface Props {
        viewing: Opened;
        filters: ListFilters;
        onclose: () => void;
    }
    let { viewing, filters, onclose }: Props = $props();

    const bm = $derived(viewing.bookmark);
    let busy = $state(false);
    let confirmingDelete = $state(false);
    let uploading = $state(false);
    let confirmArchiveId = $state<number | null>(null);
    let actionError = $state('');

    const SOURCE_LABEL: Record<Archive['source'], string> = {
        extension: 'Full page snapshot',
        server: 'Basic capture',
        upload: 'Uploaded file',
        import: 'Imported snapshot',
    };
    // Changes made from this dialog come back to it.
    const here = $derived(listQuery(filters, { view: viewing.id }));
    const firstError = (errors: Record<string, string>) => Object.values(errors)[0] ?? 'The action failed.';

    function onFiles(files: File[]) {
        const file = files[0];
        if (!file) return;
        uploading = true;
        actionError = '';
        router.post(
            `/bookmarks/${viewing.id}/archives${here}`,
            { file },
            {
                preserveScroll: true,
                preserveState: true,
                forceFormData: true,
                onError: (errors) => (actionError = firstError(errors)),
                onFinish: () => (uploading = false),
            },
        );
    }
    // Capture and extraction happen in the background: ask, then say it was queued.
    let queued = $state('');
    function request(work: 'capture' | 'reader/extract', message: string) {
        busy = true;
        actionError = '';
        router.post(
            `/bookmarks/${viewing.id}/${work}${here}`,
            {},
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: () => (queued = message),
                onError: (errors) => (actionError = firstError(errors)),
                onFinish: () => (busy = false),
            },
        );
    }
    let refreshing = $state(false);
    function refresh() {
        refreshing = true;
        router.reload({
            only: DIALOG_PROPS,
            onSuccess: () => (queued = ''),
            onFinish: () => (refreshing = false),
        });
    }

    function deleteArchive(archive: Archive) {
        busy = true;
        actionError = '';
        router.delete(`/archives/${archive.id}${here}`, {
            preserveScroll: true,
            preserveState: true,
            onError: (errors) => (actionError = firstError(errors)),
            onFinish: () => {
                busy = false;
                confirmArchiveId = null;
            },
        });
    }

    // Moves focus to the visible inline-confirm Cancel button.
    async function focusCancel(scope: Element | null) {
        await tick();
        scope?.querySelector<HTMLElement>('.confirm-cancel')?.focus();
    }

    function toggleUnread(unread: boolean) {
        busy = true;
        router.patch(
            `/bookmarks/${viewing.id}${here}`,
            { unread },
            { preserveScroll: true, preserveState: true, onFinish: () => (busy = false) },
        );
    }

    function deleteBookmark() {
        busy = true;
        router.delete(`/bookmarks/${viewing.id}${listQuery(filters)}`, {
            preserveScroll: true,
            preserveState: true,
            onFinish: () => {
                busy = false;
                confirmingDelete = false;
            },
        });
    }
</script>

{#snippet archiveIcon(type: string)}
    {#if type.includes('html')}
        <FileTextIcon aria-hidden="true" />
    {:else if type.includes('pdf')}
        <FileTypeIcon aria-hidden="true" />
    {:else}
        <FileIcon aria-hidden="true" />
    {/if}
{/snippet}

<Modal title={bm ? displayTitle(bm) : 'Bookmark not found'} size="lg" {onclose}>
    {#if !bm}
        <p class="detail-empty">This bookmark does not exist or was deleted.</p>
    {:else}
        <div class="details">
            {#if actionError}<p class="notice error" role="alert">{actionError}</p>{/if}

            <div class="d-url">
                <a class="mono" href={bm.url} target="_blank" rel="noopener noreferrer">{bm.url}</a>
            </div>

            {#if bm.tags.length > 0}
                <section>
                    <h3 class="d-label">Tags</h3>
                    <div class="d-tags">
                        {#each bm.tags as tag (tag)}
                            <TagButton name={tag} onclick={() => showList({ ...filters, q: `#${tag}`, page: 1 })} />
                        {/each}
                    </div>
                </section>
            {/if}

            {#if bm.description}
                <section>
                    <h3 class="d-label">Description</h3>
                    <p class="d-text">{bm.description}</p>
                </section>
            {/if}

            <section>
                <h3 class="d-label">Archive</h3>
                {#if viewing.archives.length === 0}
                    <p class="detail-empty">No archive yet</p>
                {:else}
                    <ul class="d-box">
                        {#each viewing.archives as a (a.id)}
                            <li class="asset">
                                <span class="asset-icon">{@render archiveIcon(a.content_type)}</span>
                                <div class="asset-name">
                                    {SOURCE_LABEL[a.source] ?? a.display_name}
                                    <span class="muted small"
                                        >· {formatTimestamp(a.created_at)} · {formatBytes(a.file_size)}</span
                                    >
                                </div>
                                {#if confirmArchiveId === a.id}
                                    <span class="small">Delete?</span>
                                    <Button
                                        data-variant="destructive"
                                        data-size="sm"
                                        disabled={busy}
                                        onclick={() => deleteArchive(a)}>Yes, delete</Button
                                    >
                                    <Button
                                        class="confirm-cancel"
                                        data-size="sm"
                                        onclick={() => (confirmArchiveId = null)}>Cancel</Button
                                    >
                                {:else}
                                    <Button data-variant="ghost" data-size="sm">
                                        {#snippet render({ props })}<a
                                                {...props}
                                                href={a.view_url}
                                                target="_blank"
                                                rel="noopener noreferrer"
                                                >Open<span class="sr-only">
                                                    {SOURCE_LABEL[a.source] ?? a.display_name}</span
                                                ></a
                                            >{/snippet}
                                    </Button>
                                    <Button data-variant="ghost" data-size="sm">
                                        {#snippet render({ props })}<a {...props} href={a.download_url} download
                                                >Download<span class="sr-only">
                                                    {SOURCE_LABEL[a.source] ?? a.display_name}</span
                                                ></a
                                            >{/snippet}
                                    </Button>
                                    <Button
                                        data-variant="destructive"
                                        data-size="sm"
                                        disabled={busy}
                                        onclick={(e) => {
                                            const row = (e.currentTarget as HTMLElement).closest('li');
                                            confirmArchiveId = a.id;
                                            void focusCancel(row);
                                        }}
                                        >Delete<span class="sr-only"> {SOURCE_LABEL[a.source] ?? a.display_name}</span
                                        ></Button
                                    >
                                {/if}
                            </li>
                        {/each}
                    </ul>
                {/if}
                <div class="d-actions">
                    <Button data-size="sm" disabled={busy} onclick={() => request('capture', 'Capture queued')}
                        >Capture again on server</Button
                    >
                    <FileInput value={[]} onValueChange={onFiles} disabled={busy || uploading}>
                        <FileInputTrigger data-size="sm"
                            >{#if uploading}<Spinner size={12} label="Uploading" />{/if}Upload file</FileInputTrigger
                        >
                    </FileInput>
                    {#if bm.web_archive_url}
                        <Button data-variant="ghost" data-size="sm">
                            {#snippet render({ props })}<a
                                    {...props}
                                    href={bm!.web_archive_url}
                                    target="_blank"
                                    rel="noopener noreferrer">Wayback Machine ↗</a
                                >{/snippet}
                        </Button>
                    {/if}
                    {#if queued === 'Capture queued'}<span class="small muted" role="status">{queued}</span>{/if}
                </div>
            </section>

            <section>
                <h3 class="d-label">Reader text</h3>
                <div class="d-box reader-box">
                    <div class="reader-line">
                        {#if viewing.reader?.status === 'ok'}
                            <span
                                >{viewing.reader.word_count.toLocaleString()} words · extracted
                                {formatRelativeTime(viewing.reader.extracted_at)}</span
                            >
                        {:else if viewing.reader?.status === 'failed'}
                            <span class="reader-fail">{viewing.reader.error || 'Extraction failed'}</span>
                        {:else}
                            <span class="muted">Not extracted yet</span>
                        {/if}
                    </div>
                    {#if viewing.reader?.status === 'ok'}
                        <Button data-size="sm" onclick={() => showDialog(filters, { read: viewing.id })}>Read</Button>
                    {/if}
                    <Button
                        data-size="sm"
                        disabled={busy || viewing.archives.length === 0}
                        title={viewing.archives.length === 0 ? 'Needs an archive first' : undefined}
                        onclick={() => request('reader/extract', 'Re-extract queued')}>Re-extract</Button
                    >
                    <Button data-size="sm" disabled={refreshing} onclick={refresh}>Refresh</Button>
                </div>
                {#if queued === 'Re-extract queued'}<p class="small muted" role="status">{queued}</p>{/if}
            </section>

            <section>
                <h3 class="d-label">Notes</h3>
                {#if bm.notes.trim()}
                    <div class="d-box notes"><Markdown source={bm.notes} /></div>
                {:else}
                    <p class="detail-empty">No notes</p>
                {/if}
            </section>

            <div class="d-meta">
                <SwitchField label="Unread" checked={bm.unread} disabled={busy} onchange={toggleUnread} />
                <span class="muted small"
                    >Added {formatTimestamp(bm.date_added)} · modified {formatTimestamp(bm.date_modified)}</span
                >
            </div>
        </div>
    {/if}

    {#snippet footer()}
        {#if bm}
            {#if confirmingDelete}
                <span class="small footer-note">Delete this bookmark and its archives?</span>
                <Button class="confirm-cancel" onclick={() => (confirmingDelete = false)}>Cancel</Button>
                <Button data-variant="destructive" disabled={busy} onclick={deleteBookmark}>Delete</Button>
            {:else}
                <Button onclick={() => showDialog(filters, { edit: viewing.id })}>Edit</Button>
                <span class="grow"></span>
                <Button
                    data-variant="destructive"
                    disabled={busy}
                    onclick={(e) => {
                        const footer = (e.currentTarget as HTMLElement | null)?.closest('.modal-footer') ?? null;
                        confirmingDelete = true;
                        void focusCancel(footer);
                    }}
                >
                    Delete
                </Button>
            {/if}
        {:else}
            <Button onclick={onclose}>Close</Button>
        {/if}
    {/snippet}
</Modal>
