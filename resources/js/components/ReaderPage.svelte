<script lang="ts">
    import { onMount, tick } from 'svelte';
    import { router } from '@inertiajs/svelte';
    import { ArrowLeftIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import Markdown from '@/components/Markdown.svelte';
    import { formatRelativeTime } from '@/lib/format';
    import { listQuery, listUrl } from '@/lib/list-url';
    import { displayTitle, hostOf } from '@/lib/query';
    import { DIALOG_PROPS, showDialog } from '@/lib/visit';
    import type { ListFilters, Reading } from '@/types';

    interface Props {
        reading: Reading;
        /** The list the reader was opened from. */
        filters: ListFilters;
    }
    let { reading, filters }: Props = $props();

    const bm = $derived(reading.bookmark);
    let busy = $state(false);
    let extractQueued = $state(false);
    let extractError = $state('');
    let refreshing = $state(false);
    let root = $state<HTMLElement>();
    let body = $state<HTMLElement>();

    function reextract() {
        busy = true;
        extractError = '';
        router.post(
            `/bookmarks/${reading.id}/reader/extract${listQuery(filters, { read: reading.id })}`,
            {},
            {
                preserveScroll: true,
                preserveState: true,
                onSuccess: () => (extractQueued = true),
                onError: (errors) => (extractError = Object.values(errors)[0] ?? 'The action failed.'),
                onFinish: () => (busy = false),
            },
        );
    }
    function refresh() {
        refreshing = true;
        router.reload({
            only: DIALOG_PROPS,
            onSuccess: () => (extractQueued = false),
            onFinish: () => (refreshing = false),
        });
    }

    // Links in the article open in a new tab.
    $effect(() => {
        const el = body;
        if (!el) return;
        const fix = () => {
            for (const a of el.querySelectorAll<HTMLAnchorElement>('a[href]')) {
                a.target = '_blank';
                a.rel = 'noopener noreferrer';
            }
        };
        fix();
        const observer = new MutationObserver(fix);
        observer.observe(el, { childList: true, subtree: true });
        return () => observer.disconnect();
    });

    onMount(() => {
        void tick().then(() => root?.focus());
    });

    const back = (e: MouseEvent) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        showDialog(filters);
    };
</script>

<svelte:head>
    <title>{bm ? `${displayTitle(bm)} · Bookmarks` : 'Bookmarks'}</title>
</svelte:head>

<main class="main reader-page" tabindex="-1" bind:this={root}>
    <div class="reader-col">
        <a class="reader-back" href={listUrl(filters)} onclick={back}>
            <ArrowLeftIcon aria-hidden="true" /> Bookmarks
        </a>

        {#if !bm}
            <div class="reader-state">
                <h2>Bookmark not found</h2>
                <p class="muted">It may have been deleted.</p>
            </div>
        {:else}
            <header class="reader-head">
                <h1>{displayTitle(bm)}</h1>
                <p class="reader-meta">
                    <a class="mono" href={bm.url} target="_blank" rel="noopener noreferrer">
                        {hostOf(bm.url) || bm.url}
                    </a>
                    <a href={bm.url} target="_blank" rel="noopener noreferrer">Original ↗</a>
                    {#if bm.latest_archive_url}
                        <a href={bm.latest_archive_url} target="_blank" rel="noopener noreferrer">Archive ↗</a>
                    {/if}
                    {#if reading.status === 'ok'}
                        <span class="muted">
                            {reading.word_count.toLocaleString()} words
                            {#if reading.extracted_at}· extracted {formatRelativeTime(reading.extracted_at)}{/if}
                        </span>
                    {/if}
                </p>
            </header>

            {#if reading.status === 'ok'}
                <article class="reader" bind:this={body}>
                    <Markdown source={reading.markdown} />
                </article>
            {:else}
                <div class="reader-state">
                    {#if reading.status === 'failed'}
                        <h2>Extraction failed</h2>
                        {#if reading.error}<p class="notice error">{reading.error}</p>{/if}
                    {:else}
                        <h2>No reader text yet</h2>
                    {/if}
                    {#if extractQueued}
                        <p role="status">Re-extract queued</p>
                        <Button onclick={refresh} disabled={refreshing}>Refresh</Button>
                    {:else}
                        <Button onclick={reextract} disabled={busy || bm.archive_count === 0}>Re-extract</Button>
                        {#if bm.archive_count === 0}
                            <p class="muted">Reader text is extracted from an archive; this bookmark has none.</p>
                        {/if}
                        {#if extractError}<p class="notice error" role="alert">{extractError}</p>{/if}
                    {/if}
                </div>
            {/if}
        {/if}
    </div>
</main>
