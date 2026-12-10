<script lang="ts">
    import { untrack } from 'svelte';
    import { page, router } from '@inertiajs/svelte';
    import { CheckIcon, ChevronDownIcon, PlusIcon, SearchIcon, TagIcon, XIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { Input, InputClear, InputGroup } from '@ui-sdk/svelte/input';
    import {
        SegmentedControl,
        SegmentedControlIndicator,
        SegmentedControlItem,
    } from '@ui-sdk/svelte/segmented-control';
    import {
        Select,
        SelectContent,
        SelectItem,
        SelectItemIndicator,
        SelectLabel,
        SelectTrigger,
        SelectValue,
    } from '@ui-sdk/svelte/select';
    import { Toggle } from '@ui-sdk/svelte/toggle';
    import { ThemeToggle } from '@/design-system/custom/theme-toggle';
    import { colorScheme } from '@/lib/color-scheme';
    import { DEFAULT_FILTERS, listUrl } from '@/lib/list-url';
    import { syncSearchText } from '@/lib/query';
    import { ui } from '@/lib/ui.svelte';
    import { showDialog } from '@/lib/visit';
    import type { Filter, ListFilters, Sort } from '@/types';

    const filters = $derived((page.props.filters as ListFilters | undefined) ?? DEFAULT_FILTERS);
    const onList = $derived(page.component === 'Bookmarks/Index');

    let text = $state('');
    let timer: ReturnType<typeof setTimeout> | undefined;

    // Follow external changes (links, back/forward) without fighting typing.
    let lastQ = '';
    $effect(() => {
        const q = filters.q;
        // `text` is read untracked: typing must not re-run this effect.
        const next = untrack(() => syncSearchText(lastQ, q, text));
        if (next !== untrack(() => text)) {
            clearTimeout(timer);
            text = next;
        }
        lastQ = q;
    });

    function visitList(patch: Partial<ListFilters>) {
        router.get(listUrl({ ...filters, page: 1, ...patch }), {}, { preserveState: true });
    }

    function submit(value: string) {
        clearTimeout(timer);
        // Searching from another page goes to the list.
        if (value.trim() !== filters.q || !onList) visitList({ q: value.trim() });
    }
    function onInput(value: string, reason: string) {
        clearTimeout(timer);
        if (reason === 'clear-press') submit('');
        else timer = setTimeout(() => submit(value), 300);
    }

    const filterOptions: { value: Filter; label: string }[] = [
        { value: 'all', label: 'All' },
        { value: 'unread', label: 'Unread' },
    ];
    const sorts: { value: Sort; label: string }[] = [
        { value: 'added_desc', label: 'Newest' },
        { value: 'added_asc', label: 'Oldest' },
        { value: 'title_asc', label: 'Title A–Z' },
        { value: 'title_desc', label: 'Title Z–A' },
    ];
    const links = [
        { component: 'Tags/Index', href: '/tags', label: 'Tags' },
        { component: 'SavedSearches/Index', href: '/saved', label: 'Saved searches' },
        { component: 'Settings/Show', href: '/settings/general', label: 'Settings' },
    ];
</script>

<header class="topbar">
    <div class="topbar-inner">
        <div class="topbar-row">
            <Button class="wordmark" data-variant="ghost" onclick={() => router.visit('/')}>Bookmarks</Button>
            <span class="grow"></span>
            <nav class="toplinks" aria-label="Pages">
                {#each links as l (l.href)}
                    <Button
                        data-variant={page.component === l.component ? 'secondary' : 'ghost'}
                        aria-current={page.component === l.component ? 'page' : undefined}
                        onclick={() => router.visit(l.href)}>{l.label}</Button
                    >
                {/each}
            </nav>
            <ThemeToggle {colorScheme} />
        </div>
        <div class="topbar-row controls">
            <InputGroup class="search-wrap">
                <SearchIcon aria-hidden="true" />
                <Input
                    type="search"
                    bind:value={text}
                    placeholder={'Search… #tag !unread "phrase"'}
                    aria-label="Search bookmarks"
                    autocomplete="off"
                    onValueChange={(value, details) => onInput(value, details.reason)}
                    onkeydown={(e) => e.key === 'Enter' && submit(text)}
                />
                <InputClear aria-label="Clear search"><XIcon aria-hidden="true" /></InputClear>
            </InputGroup>
            {#if onList}
                <SegmentedControl
                    aria-label="Filter"
                    value={filters.filter}
                    onValueChange={(v) => v && visitList({ filter: v as Filter })}
                >
                    <SegmentedControlIndicator />
                    {#each filterOptions as f (f.value)}
                        <SegmentedControlItem value={f.value}>{f.label}</SegmentedControlItem>
                    {/each}
                </SegmentedControl>
            {/if}
            <span class="grow"></span>
            {#if onList}
                <span class="panel-toggle">
                    <Button aria-expanded={ui.panelOpen} onclick={() => (ui.panelOpen = !ui.panelOpen)}
                        ><TagIcon aria-hidden="true" /> Tags</Button
                    >
                </span>
            {/if}
            <Button
                class="add-trigger"
                data-variant="solid"
                onclick={() => showDialog(onList ? filters : DEFAULT_FILTERS, { create: { url: '', title: '' } })}
                ><PlusIcon aria-hidden="true" /> Add</Button
            >
            {#if onList}
                <Toggle
                    class="select-trigger"
                    pressed={ui.selecting}
                    onPressedChange={() => (ui.selecting = !ui.selecting)}
                    title="Select bookmarks for bulk actions">Select</Toggle
                >
                <Select items={sorts} value={filters.sort} onValueChange={(v) => v && visitList({ sort: v as Sort })}>
                    <SelectLabel class="sr-only">Sort</SelectLabel>
                    <SelectTrigger>
                        <SelectValue />
                        <ChevronDownIcon aria-hidden="true" />
                    </SelectTrigger>
                    <SelectContent>
                        {#each sorts as item (item.value)}
                            <SelectItem value={item.value}>
                                {item.label}
                                <SelectItemIndicator><CheckIcon aria-hidden="true" /></SelectItemIndicator>
                            </SelectItem>
                        {/each}
                    </SelectContent>
                </Select>
            {/if}
            <Button
                class="help-trigger"
                aria-label="Help"
                title="Shortcuts and search help (?)"
                onclick={() => (ui.helpOpen = true)}>?</Button
            >
        </div>
    </div>
</header>
