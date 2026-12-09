<script lang="ts">
    import type { Snippet } from 'svelte';
    import { Preferences } from '@ui-sdk/svelte/preferences';
    import TopBar from '@/components/TopBar.svelte';
    import { colorScheme } from '@/lib/color-scheme';

    let { children }: { children: Snippet } = $props();
</script>

<Preferences preferences={[colorScheme]}>
    <TopBar />
    {@render children()}
</Preferences>
