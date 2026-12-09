import type { ListFilters } from '@/types';

export const DEFAULT_FILTERS: ListFilters = { q: '', filter: 'all', sort: 'added_desc', page: 1 };

/** The list URL for the filters, defaults omitted: "/" for the default list. */
export function listUrl(filters: ListFilters): string {
    const params = new URLSearchParams();
    if (filters.q) params.set('q', filters.q);
    if (filters.filter !== DEFAULT_FILTERS.filter) params.set('filter', filters.filter);
    if (filters.sort !== DEFAULT_FILTERS.sort) params.set('sort', filters.sort);
    if (filters.page > 1) params.set('page', String(filters.page));
    const search = params.toString();
    return search ? `/?${search}` : '/';
}

/**
 * The search box text after the committed query changes. Typing that has not
 * been committed yet (or differs only by surrounding whitespace) is kept.
 */
export function syncSearchText(prevQ: string, nextQ: string, text: string): string {
    if (nextQ === prevQ) return text;
    return nextQ === text.trim() ? text : nextQ;
}
