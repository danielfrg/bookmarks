<script lang="ts">
    import { tick, type Snippet } from 'svelte';
    import { Preferences } from '@ui-sdk/svelte/preferences';
    import ShortcutsModal from '@/components/ShortcutsModal.svelte';
    import TopBar from '@/components/TopBar.svelte';
    import { colorScheme } from '@/lib/color-scheme';
    import { shortcutFor } from '@/lib/keys';
    import { ui } from '@/lib/ui.svelte';

    let { children }: { children: Snippet } = $props();

    // Help opens from "?" on every page; the list handles the other shortcuts.
    let helpTrigger: HTMLElement | null = null;
    $effect(() => {
        if (!ui.helpOpen) return;
        const active = document.activeElement;
        helpTrigger = active instanceof HTMLElement && active !== document.body ? active : null;
    });
    async function closeHelp() {
        ui.helpOpen = false;
        const trigger = helpTrigger;
        helpTrigger = null;
        await tick();
        requestAnimationFrame(() => {
            if (document.querySelector('[role=dialog]')) return;
            (trigger?.isConnected ? trigger : document.querySelector<HTMLElement>('main'))?.focus();
        });
    }
    function onKeydown(e: KeyboardEvent) {
        if (e.defaultPrevented || ui.helpOpen || shortcutFor(e) !== 'help') return;
        if (document.querySelector('[role=dialog], [role=alertdialog]')) return;
        ui.helpOpen = true;
        e.preventDefault();
    }
</script>

<svelte:window onkeydown={onKeydown} />

<Preferences preferences={[colorScheme]}>
    <TopBar />
    {@render children()}

    {#if ui.helpOpen}
        <ShortcutsModal onclose={closeHelp} />
    {/if}
</Preferences>
