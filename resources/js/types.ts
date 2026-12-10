export type Filter = 'all' | 'unread';
export type Sort = 'added_desc' | 'added_asc' | 'modified_desc' | 'modified_asc' | 'title_asc' | 'title_desc';

export interface ListFilters {
    q: string;
    filter: Filter;
    sort: Sort;
    page: number;
}

/** The dialog open over the list, if any. */
export interface Dialog {
    view?: number;
    edit?: number;
    create?: { url: string; title: string };
}

export interface Bookmark {
    id: number;
    url: string;
    title: string;
    description: string;
    notes: string;
    tags: string[];
    unread: boolean;
    favicon_url: string;
    preview_image_url: string;
    web_archive_url: string;
    date_added: string;
    date_modified: string;
    archive_count: number;
    basic_capture_only: boolean;
    latest_archive_url: string;
    reader_status: string;
}

export interface Tag {
    id: number;
    name: string;
    count: number;
}

/** A bookmark opened in a dialog; `bookmark` is null when it does not exist. */
export interface Opened {
    id: number;
    bookmark: Bookmark | null;
}

/** The bookmark being added, and the one already saved under its URL, if any. */
export interface Draft {
    url: string;
    title: string;
    existing: Bookmark | null;
}

export type SettingsSection = 'general' | 'metadata' | 'auto-tagging' | 'import-export' | 'api';
