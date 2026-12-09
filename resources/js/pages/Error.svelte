<script lang="ts">
    import { router } from '@inertiajs/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import EmptyState from '@/components/EmptyState.svelte';

    let { error }: { error: { status: number; message: string } } = $props();
</script>

<main class="main page">
    <EmptyState title={String(error.status)} description={error.message}>
        <Button onclick={() => router.visit('/')}>Back to bookmarks</Button>
    </EmptyState>
</main>
