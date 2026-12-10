<script lang="ts">
    import { tick } from 'svelte';
    import { router } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import Markdown from '@/components/Markdown.svelte';
    import Modal from '@/components/Modal.svelte';
    import SwitchField from '@/components/SwitchField.svelte';
    import TagButton from '@/components/TagButton.svelte';
    import { formatTimestamp } from '@/lib/format';
    import { listQuery } from '@/lib/list-url';
    import { displayTitle } from '@/lib/query';
    import { showDialog, showList } from '@/lib/visit';
    import type { ListFilters, Opened } from '@/types';

    interface Props {
        viewing: Opened;
        filters: ListFilters;
        onclose: () => void;
    }
    let { viewing, filters, onclose }: Props = $props();

    const bm = $derived(viewing.bookmark);
    let busy = $state(false);
    let confirmingDelete = $state(false);

    // Moves focus to the visible inline-confirm Cancel button.
    async function focusCancel(scope: Element | null) {
        await tick();
        scope?.querySelector<HTMLElement>('.confirm-cancel')?.focus();
    }

    function toggleUnread(unread: boolean) {
        busy = true;
        router.patch(
            `/bookmarks/${viewing.id}${listQuery(filters, { view: viewing.id })}`,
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

<Modal title={bm ? displayTitle(bm) : 'Bookmark not found'} size="lg" {onclose}>
    {#if !bm}
        <p class="detail-empty">This bookmark does not exist or was deleted.</p>
    {:else}
        <div class="details">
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
