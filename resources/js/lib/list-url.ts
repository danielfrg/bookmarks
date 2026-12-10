import type { Dialog, ListFilters } from '@/types';

export const DEFAULT_FILTERS: ListFilters = { q: '', filter: 'all', sort: 'added_desc', page: 1, saved: null };

/** The query string ("?..." or "") for the list's state, defaults omitted. */
export function listQuery(filters: ListFilters, dialog: Dialog = {}): string {
    const params = new URLSearchParams();
    if (filters.q) params.set('q', filters.q);
    if (filters.filter !== DEFAULT_FILTERS.filter) params.set('filter', filters.filter);
    if (filters.sort !== DEFAULT_FILTERS.sort) params.set('sort', filters.sort);
    if (filters.saved !== null) params.set('saved', String(filters.saved));
    if (filters.page > 1) params.set('page', String(filters.page));
    if (dialog.view !== undefined) params.set('view', String(dialog.view));
    if (dialog.edit !== undefined) params.set('edit', String(dialog.edit));
    if (dialog.read !== undefined) params.set('read', String(dialog.read));
    if (dialog.create) {
        params.set('new', '1');
        if (dialog.create.url) params.set('url', dialog.create.url);
        if (dialog.create.title) params.set('title', dialog.create.title);
    }
    const search = params.toString();
    return search ? `?${search}` : '';
}

/** The list URL for the state: "/" for the default list with no dialog. */
export function listUrl(filters: ListFilters, dialog: Dialog = {}): string {
    return `/${listQuery(filters, dialog)}`;
}
