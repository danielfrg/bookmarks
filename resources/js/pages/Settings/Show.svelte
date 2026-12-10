<script lang="ts">
    import { page, router } from '@inertiajs/svelte';
    import { MinusIcon, PlusIcon } from '@lucide/svelte';
    import { Button } from '@ui-sdk/svelte/button';
    import { Field, FieldDescription, FieldLabel } from '@ui-sdk/svelte/field';
    import { FileInput, FileInputTrigger } from '@ui-sdk/svelte/file-input';
    import {
        NumberInput,
        NumberInputControl,
        NumberInputDecrement,
        NumberInputGroup,
        NumberInputIncrement,
    } from '@ui-sdk/svelte/number-input';
    import { Tabs, TabsList, TabsPanel, TabsTab } from '@ui-sdk/svelte/tabs';
    import { Textarea } from '@ui-sdk/svelte/textarea';
    import CopyButton from '@/components/CopyButton.svelte';
    import PageHeader from '@/components/PageHeader.svelte';
    import SettingsSection from '@/components/SettingsSection.svelte';
    import Spinner from '@/components/Spinner.svelte';
    import SwitchField from '@/components/SwitchField.svelte';
    import TokensSection from '@/components/TokensSection.svelte';
    import { clampItemsPerPage, importSummary, MAX_ITEMS_PER_PAGE, MIN_ITEMS_PER_PAGE } from '@/lib/pages';
    import type { ApiToken, ImportResult, Settings, SettingsSection as SectionId } from '@/types';

    interface Props {
        section: SectionId;
        settings: Settings;
        /** Only on the API section. */
        tokens?: ApiToken[];
    }
    let { section, settings, tokens = [] }: Props = $props();

    const categories: { id: SectionId; label: string }[] = [
        { id: 'general', label: 'General' },
        { id: 'metadata', label: 'Metadata' },
        { id: 'auto-tagging', label: 'Auto-tagging' },
        { id: 'import-export', label: 'Import & export' },
        { id: 'api', label: 'API' },
    ];

    // ---- saving: each control sends only its own setting ----
    let saving = $state(0);
    let saved = $state(false);
    let saveError = $state('');
    let savedTimer: ReturnType<typeof setTimeout> | undefined;
    $effect(() => () => clearTimeout(savedTimer));

    function save(changes: Partial<Settings>) {
        saving++;
        saved = false;
        saveError = '';
        clearTimeout(savedTimer);
        router.patch(`/settings/${section}`, changes, {
            preserveScroll: true,
            preserveState: true,
            onSuccess: () => {
                if (saving > 1) return;
                saved = true;
                savedTimer = setTimeout(() => (saved = false), 2000);
            },
            onError: (errors) => (saveError = Object.values(errors)[0] ?? 'The settings could not be saved.'),
            onFinish: () => saving--,
        });
    }

    // The text controls keep what is being typed; they follow the server when it changes.
    let perPage = $state('');
    let rules = $state('');
    $effect(() => {
        perPage = String(settings.items_per_page);
    });
    $effect(() => {
        rules = settings.auto_tag_rules;
    });

    function savePerPage() {
        const n = clampItemsPerPage(perPage);
        perPage = String(n);
        if (n !== settings.items_per_page) save({ items_per_page: n });
    }
    function saveRules() {
        if (rules !== settings.auto_tag_rules) save({ auto_tag_rules: rules });
    }

    // Agents connect here; it is this site's address, whatever host it is reached at.
    const mcpUrl = `${window.location.origin}/mcp`;

    // ---- import ----
    let importing = $state(false);
    let importError = $state('');
    const imported = $derived(page.flash.imported as ImportResult | undefined);
    const nothingImported = $derived(!!imported && imported.created + imported.updated + imported.skipped === 0);

    function onFile(files: File[]) {
        const file = files[0];
        if (!file) return;
        importing = true;
        importError = '';
        router.post(
            '/import/netscape',
            { file },
            {
                preserveScroll: true,
                forceFormData: true,
                onError: (errors) => (importError = Object.values(errors)[0] ?? 'The file could not be imported.'),
                onFinish: () => (importing = false),
            },
        );
    }
</script>

<main class="main page settings-page">
    <PageHeader title="Settings">
        <span class="save-status small" role="status" aria-live="polite">
            {#if saved}Saved{/if}
        </span>
    </PageHeader>
    {#if saveError}<p class="notice error" role="alert">{saveError}</p>{/if}
    <Tabs
        class="settings-layout"
        orientation="vertical"
        bind:value={() => section, (id) => id && id !== section && router.visit(`/settings/${id}`)}
    >
        <TabsList aria-label="Settings sections">
            {#each categories as c (c.id)}
                <TabsTab value={c.id}>{c.label}</TabsTab>
            {/each}
        </TabsList>
        <TabsPanel value="general" class="settings-panel">
            <SettingsSection title="General">
                <div class="setting">
                    <SwitchField
                        label="New bookmarks are unread by default"
                        checked={settings.default_unread}
                        onchange={(v) => save({ default_unread: v })}
                    />
                </div>
                <div class="setting">
                    <Field name="items-per-page" class="per-page">
                        <FieldLabel>Items per page</FieldLabel>
                        <NumberInput
                            min={MIN_ITEMS_PER_PAGE}
                            max={MAX_ITEMS_PER_PAGE}
                            step={1}
                            value={Number(perPage) || null}
                            onValueChange={(v) => (perPage = v === null ? '' : String(v))}
                            onValueCommit={savePerPage}
                        >
                            <NumberInputGroup>
                                <NumberInputDecrement aria-label="Fewer items"
                                    ><MinusIcon aria-hidden="true" /></NumberInputDecrement
                                >
                                <NumberInputControl />
                                <NumberInputIncrement aria-label="More items"
                                    ><PlusIcon aria-hidden="true" /></NumberInputIncrement
                                >
                            </NumberInputGroup>
                        </NumberInput>
                        <FieldDescription>Between {MIN_ITEMS_PER_PAGE} and {MAX_ITEMS_PER_PAGE}.</FieldDescription>
                    </Field>
                </div>
            </SettingsSection>
        </TabsPanel>
        <TabsPanel value="metadata" class="settings-panel">
            <SettingsSection title="Metadata" description="What the server fetches for each bookmark.">
                <div class="setting">
                    <SwitchField
                        label="Download favicons"
                        checked={settings.favicons_enabled}
                        onchange={(v) => save({ favicons_enabled: v })}
                    />
                </div>
                <div class="setting">
                    <SwitchField
                        label="Download preview images"
                        checked={settings.previews_enabled}
                        onchange={(v) => save({ previews_enabled: v })}
                    />
                </div>
                <div class="setting">
                    <SwitchField
                        label="Save new bookmarks to the Internet Archive (Wayback Machine)"
                        checked={settings.wayback_enabled}
                        onchange={(v) => save({ wayback_enabled: v })}
                    />
                </div>
            </SettingsSection>
        </TabsPanel>
        <TabsPanel value="auto-tagging" class="settings-panel">
            <SettingsSection
                title="Auto-tagging"
                description="Add tags to new bookmarks automatically based on their URL."
            >
                <div class="setting stacked rules-field">
                    <Field name="auto-tag-rules">
                        <FieldLabel>Rules</FieldLabel>
                        <Textarea
                            class="mono"
                            rows={8}
                            spellcheck="false"
                            placeholder={'youtube.com video\nreddit.com/r/Music music reddit'}
                            bind:value={rules}
                        />
                    </Field>
                    <p class="small muted">
                        One rule per line: a URL pattern (host, optional path, query or #fragment) followed by the
                        tags to add, for example <code class="mono">reddit.com/r/Music music reddit</code>. A host
                        matches its subdomains too; a path matches itself and its subpaths. No wildcards.
                    </p>
                    <div>
                        <Button
                            data-variant="solid"
                            disabled={rules === settings.auto_tag_rules || saving > 0}
                            onclick={saveRules}>Save rules</Button
                        >
                    </div>
                </div>
            </SettingsSection>
        </TabsPanel>
        <TabsPanel value="import-export" class="settings-panel">
            <SettingsSection title="Import & export" description="Move bookmarks in or out as a Netscape HTML file.">
                <div class="setting stacked">
                    <span class="label">Import</span>
                    <FileInput value={[]} accept=".html,.htm" disabled={importing} onValueChange={onFile}>
                        <FileInputTrigger>Choose an HTML file</FileInputTrigger>
                    </FileInput>
                    {#if importing}
                        <span class="small muted" role="status"><Spinner size={12} label="Importing" /> Importing…</span>
                    {:else if importError}
                        <p class="notice error" role="alert">{importError}</p>
                    {:else if nothingImported}
                        <p class="small warn-note" role="status">No bookmarks found in this file</p>
                    {:else if imported}
                        <p class="small" role="status">{importSummary(imported)}</p>
                    {/if}
                </div>
                <div class="setting stacked">
                    <span class="label">Export</span>
                    <p class="small">
                        <a href="/export/netscape" download="bookmarks.html">Download all bookmarks (.html)</a>
                    </p>
                </div>
            </SettingsSection>
        </TabsPanel>
        <TabsPanel value="api" class="settings-panel">
            <SettingsSection title="API" description="For agents and other apps.">
                <div class="setting stacked">
                    <p class="small with-copy">
                        MCP: <code class="mono">{mcpUrl}</code>
                        <CopyButton text={mcpUrl} label="Copy MCP URL" />
                    </p>
                    <p class="small muted">
                        Agents search, read and add bookmarks through this address. Other apps use the REST API
                        under <code class="mono">/api</code> with a token.
                    </p>
                </div>
            </SettingsSection>
            <TokensSection {tokens} />
        </TabsPanel>
    </Tabs>
</main>
