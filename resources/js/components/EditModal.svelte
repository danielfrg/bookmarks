<script lang="ts">
    import { tick, untrack } from 'svelte';
    import { router, useForm } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { Field, FieldError, FieldLabel } from '@ui-sdk/svelte/field';
    import { Input } from '@ui-sdk/svelte/input';
    import { Textarea } from '@ui-sdk/svelte/textarea';
    import CheckField from '@/components/CheckField.svelte';
    import Modal from '@/components/Modal.svelte';
    import Spinner from '@/components/Spinner.svelte';
    import TagInput from '@/components/TagInput.svelte';
    import { formatTimestamp } from '@/lib/format';
    import { listQuery, listUrl } from '@/lib/list-url';
    import { commitTagText } from '@/lib/query';
    import { DIALOG_PROPS } from '@/lib/visit';
    import type { Bookmark, Draft, ListFilters, Opened } from '@/types';

    interface Props {
        /** Edit mode: the bookmark to edit. */
        editing?: Opened | null;
        /** Create mode: the URL being added and the bookmark already saved under it, if any. */
        draft?: Draft | null;
        filters: ListFilters;
        /** Every existing tag name, for autocomplete. */
        suggestions: string[];
        onclose: () => void;
    }
    let { editing = null, draft = null, filters, suggestions, onclose }: Props = $props();

    const uid = $props.id();
    const CHECK_DELAY_MS = 500;
    type FieldKey = 'url' | 'title' | 'description' | 'notes' | 'tags' | 'unread';

    // The dialog is created for one mode and one bookmark; these seed the form and never change.
    const mode: 'create' | 'edit' = untrack(() => (editing ? 'edit' : 'create'));
    const orig: Bookmark | null = untrack(() => editing?.bookmark ?? null);
    const initialUrl = untrack(() => draft?.url ?? '');
    const initialTitle = untrack(() => draft?.title ?? '');

    const form = useForm({
        url: orig?.url ?? initialUrl,
        title: orig?.title ?? initialTitle,
        description: orig?.description ?? '',
        notes: orig?.notes ?? '',
        tags: [...(orig?.tags ?? [])],
        unread: orig?.unread ?? untrack(() => draft?.default_unread ?? false),
    });
    let tagText = $state('');

    // Fields the user edited by hand; a URL check never overwrites these.
    const touched = new Set<FieldKey>(initialTitle ? ['title'] : []);
    let touchedCount = $state(initialTitle ? 1 : 0);
    function touch(f: FieldKey) {
        touched.add(f);
        touchedCount = touched.size;
    }

    let confirmingDiscard = $state(false);

    const isHttpUrl = (s: string) => {
        try {
            const u = new URL(s);
            return u.protocol === 'http:' || u.protocol === 'https:';
        } catch {
            return false;
        }
    };

    // ---- URL check (create): a partial reload of `draft` for the typed URL ----
    let timer: ReturnType<typeof setTimeout> | undefined;
    let checking = $state(false);
    const existing = $derived(mode === 'create' && draft && draft.url === form.url.trim() ? draft.existing : null);

    // An existing bookmark fills the fields the user has not touched.
    let appliedFor: number | null = null;
    $effect(() => {
        const src = existing;
        if (!src || appliedFor === src.id) return;
        appliedFor = src.id;
        untrack(() => {
            if (!touched.has('title')) form.title = src.title;
            if (!touched.has('description')) form.description = src.description;
            if (!touched.has('tags')) form.tags = [...src.tags];
            if (!touched.has('notes')) form.notes = src.notes;
            if (!touched.has('unread')) form.unread = src.unread;
        });
    });

    // A new page fills the title and description the user has not touched with what it says about
    // itself, and the tags with those of the auto-tagging rules.
    let prefilledFor = '';
    $effect(() => {
        if (mode !== 'create' || !draft || existing || draft.url !== form.url.trim() || prefilledFor === draft.url) return;
        const found = draft.metadata;
        prefilledFor = draft.url;
        untrack(() => {
            if (!touched.has('title') && found.title) form.title = found.title;
            if (!touched.has('description') && found.description) form.description = found.description;
            if (!touched.has('tags')) form.tags = [...draft.auto_tags];
        });
    });

    function runCheck(): Promise<void> {
        clearTimeout(timer);
        const url = form.url.trim();
        if (mode !== 'create' || !isHttpUrl(url) || url === draft?.url) return Promise.resolve();
        checking = true;
        return new Promise((resolve) => {
            router.get(
                listUrl(filters, { create: { url, title: initialTitle } }),
                {},
                {
                    preserveState: true,
                    preserveScroll: true,
                    replace: true,
                    only: DIALOG_PROPS,
                    onFinish: () => {
                        checking = false;
                        resolve();
                    },
                },
            );
        });
    }

    function onUrlInput(value: string) {
        form.url = value;
        touch('url');
        if (mode !== 'create') return;
        clearTimeout(timer);
        timer = setTimeout(() => void runCheck(), CHECK_DELAY_MS);
    }
    $effect(() => () => clearTimeout(timer));

    // ---- dirty / save ----
    function patchOf(): Partial<Record<FieldKey, unknown>> {
        if (!orig) return {};
        const nextTags = commitTagText(form.tags, tagText);
        const patch: Partial<Record<FieldKey, unknown>> = {};
        if (form.url.trim() !== orig.url) patch.url = form.url.trim();
        if (form.title !== orig.title) patch.title = form.title;
        if (form.description !== orig.description) patch.description = form.description;
        if (form.notes !== orig.notes) patch.notes = form.notes;
        if (form.unread !== orig.unread) patch.unread = form.unread;
        if (nextTags.join('\n') !== orig.tags.join('\n')) patch.tags = nextTags;
        return patch;
    }
    const dirty = $derived(
        mode === 'edit'
            ? Object.keys(patchOf()).length > 0
            : touchedCount > 0 || tagText.trim() !== '' || form.url.trim() !== initialUrl.trim(),
    );
    const saveLabel = $derived(mode === 'edit' || existing ? 'Update' : 'Save');
    const canSave = $derived(!form.processing && form.url.trim() !== '' && (mode === 'create' || dirty));

    async function focusUrl() {
        await tick();
        document.querySelector<HTMLElement>('.edit-form [name=url]')?.focus();
    }

    async function save() {
        if (!canSave) return;
        if (mode === 'create') {
            // Flush a pending check; if it reveals an existing bookmark, show the
            // notice first instead of silently updating it.
            const hadExisting = existing !== null;
            await runCheck();
            if (existing && !hadExisting) return;
            form.transform((data) => ({ ...data, url: data.url.trim(), tags: commitTagText(data.tags, tagText) })).post(
                `/bookmarks${listQuery(filters)}`,
                { preserveScroll: true, onError: focusUrl },
            );
        } else if (editing) {
            form.transform(() => patchOf()).patch(
                `/bookmarks/${editing.id}${listQuery(filters, { view: editing.id })}`,
                { preserveScroll: true, onError: focusUrl },
            );
        }
    }

    // ---- closing ----
    async function focusKeepEditing() {
        await tick();
        document.querySelector<HTMLElement>('.modal-footer .confirm-cancel')?.focus();
    }
    function requestClose() {
        if (form.processing) return;
        if (confirmingDiscard) {
            confirmingDiscard = false;
            return;
        }
        if (dirty) {
            confirmingDiscard = true;
            void focusKeepEditing();
        } else onclose();
    }

    // Enter in a single-line input saves; the tag input and textareas handle it themselves.
    function onFieldsKeydown(e: KeyboardEvent) {
        if (e.key !== 'Enter' || e.isComposing || e.defaultPrevented) return;
        const t = e.target as HTMLElement;
        if (t.tagName !== 'INPUT' || !['text', 'url'].includes((t as HTMLInputElement).type)) return;
        if (t.closest('.tag-input')) return;
        e.preventDefault();
        void save();
    }

    const notFound = $derived(mode === 'edit' && !orig);
</script>

<Modal
    title={mode === 'create' ? 'Add bookmark' : notFound ? 'Bookmark not found' : 'Edit bookmark'}
    size="md"
    onclose={requestClose}
>
    {#if notFound}
        <p class="detail-empty">This bookmark does not exist or was deleted.</p>
    {:else}
        <!-- svelte-ignore a11y_no_static_element_interactions -->
        <div class="edit-form" onkeydown={onFieldsKeydown}>
            {#if existing}
                <p class="notice warn" role="status">
                    <strong>Already saved</strong>
                    Saved on {formatTimestamp(existing.date_added)}. Saving updates it.
                </p>
            {/if}

            <div class="url-field">
                <Field name="url" invalid={Boolean(form.errors.url)}>
                    <FieldLabel>URL</FieldLabel>
                    <Input
                        type="url"
                        value={form.url}
                        disabled={form.processing}
                        placeholder="https://"
                        autocomplete="off"
                        onValueChange={onUrlInput}
                        onblur={() => void runCheck()}
                    />
                    {#if form.errors.url}<FieldError>{form.errors.url}</FieldError>{/if}
                </Field>
                {#if checking}
                    <span class="small muted check-note" role="status"
                        ><Spinner size={12} label="Checking URL" /> Checking…</span
                    >
                {/if}
            </div>

            <Field name="title">
                <FieldLabel>Title</FieldLabel>
                <Input
                    value={form.title}
                    disabled={form.processing}
                    placeholder="Page title"
                    onValueChange={(v) => {
                        form.title = v;
                        touch('title');
                    }}
                />
            </Field>

            <div class="field">
                <label data-slot="field-label" for="{uid}-tags">Tags</label>
                <TagInput
                    id="{uid}-tags"
                    bind:tags={form.tags}
                    bind:text={tagText}
                    {suggestions}
                    disabled={form.processing}
                    onchange={() => touch('tags')}
                />
            </div>

            <Field name="description">
                <FieldLabel>Description</FieldLabel>
                <Textarea
                    rows={5}
                    disabled={form.processing}
                    value={form.description}
                    onValueChange={(v) => {
                        form.description = v;
                        touch('description');
                    }}
                />
            </Field>

            <Field name="notes">
                <FieldLabel>Notes</FieldLabel>
                <Textarea
                    rows={5}
                    disabled={form.processing}
                    placeholder="Add notes…"
                    value={form.notes}
                    onValueChange={(v) => {
                        form.notes = v;
                        touch('notes');
                    }}
                />
            </Field>

            <CheckField
                checked={form.unread}
                disabled={form.processing}
                onchange={(v) => {
                    form.unread = v;
                    touch('unread');
                }}>Mark as unread</CheckField
            >
        </div>
    {/if}

    {#snippet footer()}
        {#if notFound}
            <Button onclick={onclose}>Close</Button>
        {:else if confirmingDiscard}
            <span class="small footer-note">Discard changes?</span>
            <Button class="confirm-cancel" onclick={() => (confirmingDiscard = false)}>Keep editing</Button>
            <Button data-variant="destructive" onclick={onclose}>Discard</Button>
        {:else}
            <Button disabled={form.processing} onclick={requestClose}>Cancel</Button>
            <span class="grow"></span>
            <Button data-variant="solid" disabled={!canSave} onclick={save}>
                {#if form.processing}<Spinner size={12} label="Saving" />{/if}
                {saveLabel}
            </Button>
        {/if}
    {/snippet}
</Modal>
