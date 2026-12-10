<script lang="ts">
    // Settings → API → Tokens: list, create (shown once) and revoke API tokens.
    import { tick } from 'svelte';
    import { page, router, useForm } from '@inertiajs/svelte';
    import { EllipsisIcon, KeyIcon, TrashIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { Field, FieldError, FieldLabel } from '@ui-sdk/svelte/field';
    import { Input } from '@ui-sdk/svelte/input';
    import { Menu, MenuContent, MenuItem, MenuTrigger } from '@ui-sdk/svelte/menu';
    import ConfirmDialog from '@/components/ConfirmDialog.svelte';
    import CopyButton from '@/components/CopyButton.svelte';
    import Modal from '@/components/Modal.svelte';
    import SettingsSection from '@/components/SettingsSection.svelte';
    import { formatRelativeTime, formatTimestamp } from '@/lib/format';
    import type { ApiToken, CreatedToken } from '@/types';

    let { tokens }: { tokens: ApiToken[] } = $props();

    const form = useForm({ name: '' });
    let creating = $state(false);
    // The server flashes a new token to this page once; it is kept until Done.
    let created = $state<CreatedToken | null>(null);
    $effect(() => {
        const flashed = page.flash.created_token as CreatedToken | undefined;
        if (flashed) created = flashed;
    });

    let revoking = $state<ApiToken | null>(null);
    let busy = $state(false);

    async function focusSel(sel: string) {
        await tick();
        document.querySelector<HTMLElement>(sel)?.focus();
    }

    function openCreate() {
        form.reset();
        form.clearErrors();
        creating = true;
        void focusSel('.token-dialog input');
    }
    function closeCreate() {
        if (form.processing) return;
        creating = false;
        void focusSel('.new-token-trigger');
    }
    function create() {
        if (!form.name.trim() || form.processing) return;
        form.post('/tokens', {
            preserveScroll: true,
            onSuccess: () => {
                creating = false;
                void focusSel('.created-token-copy');
            },
        });
    }
    function done() {
        created = null;
        void focusSel('.new-token-trigger');
    }

    function revoke() {
        const token = revoking;
        if (!token || busy) return;
        busy = true;
        router.delete(`/tokens/${token.id}`, {
            preserveScroll: true,
            onSuccess: () => {
                revoking = null;
                void focusSel('.new-token-trigger');
            },
            onFinish: () => (busy = false),
        });
    }

    const countLabel = $derived(
        tokens.length === 0 ? 'No tokens created' : `${tokens.length} ${tokens.length === 1 ? 'token' : 'tokens'}`,
    );
</script>

<SettingsSection title="Tokens" description="Let the browser extension, scripts and agents use the API and MCP.">
    <div class="tokens-head">
        <span class:muted={!tokens.length}>{countLabel}</span>
        <Button data-variant="ghost" class="new-token-trigger" onclick={openCreate}>New token</Button>
    </div>
    {#each tokens as t (t.id)}
        <div class="token-row">
            <span class="token-tile" aria-hidden="true"><KeyIcon /></span>
            <div class="token-main">
                <span class="token-title">{t.name}</span>
                <span class="token-meta">
                    Created <span title={formatTimestamp(t.created_at)}>{formatRelativeTime(t.created_at)}</span>
                    ·
                    {#if t.last_used_at}Last used <span title={formatTimestamp(t.last_used_at)}
                            >{formatRelativeTime(t.last_used_at)}</span
                        >{:else}Never used{/if}
                </span>
            </div>
            <Menu>
                <MenuTrigger data-variant="ghost" aria-label="Actions for {t.name}">
                    <EllipsisIcon aria-hidden="true" />
                </MenuTrigger>
                <MenuContent aria-label="Actions for {t.name}">
                    <MenuItem value="revoke" onSelect={() => (revoking = t)}>
                        <TrashIcon aria-hidden="true" /> Revoke token
                    </MenuItem>
                </MenuContent>
            </Menu>
        </div>
    {/each}
</SettingsSection>

{#if created}
    <!-- Closes only with Done (not Escape or the backdrop), so the one-time token isn't lost. -->
    <Modal title={created.name} size="sm" closable={false} onclose={done}>
        <div class="token-dialog">
            <span class="token-label">Token</span>
            <div class="token-value">
                <code class="mono">{created.token}</code>
                <CopyButton class="created-token-copy" text={created.token} label="Copy token" />
            </div>
            <p class="token-hint">This token is shown only once. Copy it now.</p>
        </div>
        {#snippet footer()}
            <Button data-variant="solid" onclick={done}>Done</Button>
        {/snippet}
    </Modal>
{:else if creating}
    <Modal title="Create token" size="sm" onclose={closeCreate}>
        <form
            id="create-token"
            class="token-dialog"
            onsubmit={(e) => {
                e.preventDefault();
                create();
            }}
        >
            <Field name="name" invalid={Boolean(form.errors.name)}>
                <FieldLabel>Token name</FieldLabel>
                <Input
                    bind:value={form.name}
                    placeholder="A descriptive name, e.g. Chrome extension"
                    autocomplete="off"
                    disabled={form.processing}
                />
                {#if form.errors.name}<FieldError>{form.errors.name}</FieldError>{/if}
            </Field>
        </form>
        {#snippet footer()}
            <Button disabled={form.processing} onclick={closeCreate}>Cancel</Button>
            <Button data-variant="solid" disabled={form.processing || !form.name.trim()} onclick={create}>Create</Button>
        {/snippet}
    </Modal>
{/if}

{#if revoking}
    <ConfirmDialog
        title="Revoke “{revoking.name}”?"
        message="Apps using this token lose access right away. This can't be undone."
        confirmLabel="Revoke"
        {busy}
        onconfirm={revoke}
        oncancel={() => {
            revoking = null;
            void focusSel('.new-token-trigger');
        }}
    />
{/if}
