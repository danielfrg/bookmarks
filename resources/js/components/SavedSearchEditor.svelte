<script lang="ts">
    import { untrack } from 'svelte';
    import { useForm } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { Field, FieldError, FieldLabel } from '@ui-sdk/svelte/field';
    import { Input } from '@ui-sdk/svelte/input';
    import {
        SegmentedControl,
        SegmentedControlIndicator,
        SegmentedControlItem,
    } from '@ui-sdk/svelte/segmented-control';
    import Modal from '@/components/Modal.svelte';
    import Spinner from '@/components/Spinner.svelte';
    import TagInput from '@/components/TagInput.svelte';
    import { commitTagText } from '@/lib/query';
    import type { SavedSearch } from '@/types';

    interface Props {
        /** The saved search to edit; null creates a new one. */
        savedSearch: SavedSearch | null;
        suggestions: string[];
        onclose: () => void;
    }
    let { savedSearch, suggestions, onclose }: Props = $props();

    const uid = $props.id();
    const original = untrack(() => savedSearch);
    const form = useForm({
        name: original?.name ?? '',
        // `query` is a method of the form, so the field has another name here.
        search: original?.query ?? '',
        any_tags: [...(original?.any_tags ?? [])],
        all_tags: [...(original?.all_tags ?? [])],
        excluded_tags: [...(original?.excluded_tags ?? [])],
        filter_unread: original?.filter_unread ?? 'off',
    });
    let anyText = $state('');
    let allText = $state('');
    let excludedText = $state('');
    let searchError = $state('');

    function save() {
        if (form.processing) return;
        searchError = '';
        form.transform(({ search, ...data }) => ({
            ...data,
            name: data.name.trim(),
            query: search.trim(),
            any_tags: commitTagText(data.any_tags, anyText),
            all_tags: commitTagText(data.all_tags, allText),
            excluded_tags: commitTagText(data.excluded_tags, excludedText),
        }));
        const options = {
            preserveScroll: true,
            onSuccess: onclose,
            onError: (errors: Record<string, string>) => (searchError = errors.query ?? ''),
        };
        if (original) form.put(`/saved-searches/${original.id}`, options);
        else form.post('/saved-searches', options);
    }
    function onKeydown(e: KeyboardEvent) {
        if (e.key !== 'Enter' || e.isComposing || e.defaultPrevented) return;
        const t = e.target as HTMLElement;
        if (t.tagName !== 'INPUT' || t.closest('.tag-input')) return;
        e.preventDefault();
        save();
    }
</script>

<Modal title={original ? 'Edit saved search' : 'New saved search'} size="md" onclose={() => !form.processing && onclose()}>
    <!-- svelte-ignore a11y_no_static_element_interactions -->
    <div class="edit-form" onkeydown={onKeydown}>
        <Field name="name" invalid={form.errors.name ? true : undefined}>
            <FieldLabel>Name</FieldLabel>
            <Input bind:value={form.name} required disabled={form.processing} />
            {#if form.errors.name}<FieldError>{form.errors.name}</FieldError>{/if}
        </Field>
        <Field name="search" invalid={searchError ? true : undefined}>
            <FieldLabel>Search</FieldLabel>
            <Input class="mono" bind:value={form.search} disabled={form.processing} placeholder="Search terms" />
            {#if searchError}<FieldError>{searchError}</FieldError>{/if}
        </Field>
        <div class="field">
            <label data-slot="field-label" for="{uid}-any">Any of these tags</label>
            <TagInput
                id="{uid}-any"
                bind:tags={form.any_tags}
                bind:text={anyText}
                {suggestions}
                disabled={form.processing}
            />
        </div>
        <div class="field">
            <label data-slot="field-label" for="{uid}-all">All of these tags</label>
            <TagInput
                id="{uid}-all"
                bind:tags={form.all_tags}
                bind:text={allText}
                {suggestions}
                disabled={form.processing}
            />
        </div>
        <div class="field">
            <label data-slot="field-label" for="{uid}-excl">Excluded tags</label>
            <TagInput
                id="{uid}-excl"
                bind:tags={form.excluded_tags}
                bind:text={excludedText}
                {suggestions}
                disabled={form.processing}
            />
        </div>
        <Field name="unread">
            <FieldLabel>Unread</FieldLabel>
            <SegmentedControl
                value={form.filter_unread}
                disabled={form.processing}
                onValueChange={(v) => v && (form.filter_unread = v as SavedSearch['filter_unread'])}
            >
                <SegmentedControlIndicator />
                <SegmentedControlItem value="off">Off</SegmentedControlItem>
                <SegmentedControlItem value="yes">Yes</SegmentedControlItem>
                <SegmentedControlItem value="no">No</SegmentedControlItem>
            </SegmentedControl>
        </Field>
    </div>
    {#snippet footer()}
        <Button disabled={form.processing} onclick={onclose}>Cancel</Button>
        <span class="grow"></span>
        <Button data-variant="solid" disabled={form.processing} onclick={save}>
            {#if form.processing}<Spinner size={12} label="Saving" />{/if}
            Save
        </Button>
    {/snippet}
</Modal>
