import { router } from '@inertiajs/svelte';
import { listUrl } from '@/lib/list-url';
import type { Dialog, ListFilters } from '@/types';

/** The props that describe the open dialog; reloading only these leaves the list untouched. */
export const DIALOG_PROPS = ['viewing', 'editing', 'draft', 'reading'];

/** Shows the list with these filters and no dialog. */
export function showList(filters: ListFilters): void {
    router.get(listUrl(filters), {}, { preserveState: true });
}

/** Opens a dialog over the current list, or closes it when `dialog` is empty. */
export function showDialog(filters: ListFilters, dialog: Dialog = {}, options: { replace?: boolean } = {}): void {
    router.get(
        listUrl(filters, dialog),
        {},
        { preserveState: true, preserveScroll: true, only: DIALOG_PROPS, replace: options.replace },
    );
}
