export type Filter = 'all' | 'unread';
export type Sort = 'added_desc' | 'added_asc' | 'modified_desc' | 'modified_asc' | 'title_asc' | 'title_desc';

export interface ListFilters {
    q: string;
    filter: Filter;
    sort: Sort;
    page: number;
    /** The saved search applied to the list, if any. */
    saved: number | null;
}

/** The dialog open over the list, if any. */
export interface Dialog {
    view?: number;
    edit?: number;
    /** The bookmark open in the reader. */
    read?: number;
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

export interface Archive {
    id: number;
    source: 'extension' | 'server' | 'upload' | 'import';
    content_type: string;
    display_name: string;
    file_size: number;
    created_at: string;
    view_url: string;
    download_url: string;
}

/** A bookmark opened in a dialog; `bookmark` is null when it does not exist. */
export interface Opened {
    id: number;
    bookmark: Bookmark | null;
    /** Newest first. */
    archives: Archive[];
    /** Null when nothing was ever extracted. */
    reader: ReaderInfo | null;
}

export type ReaderStatus = 'ok' | 'failed' | 'none';

/** A bookmark's reader text without the text. */
export interface ReaderInfo {
    status: ReaderStatus;
    error: string;
    word_count: number;
    extracted_at: string;
}

/** A bookmark opened in the reader; `bookmark` is null when it does not exist. */
export interface Reading {
    id: number;
    bookmark: Bookmark | null;
    status: ReaderStatus;
    error: string;
    markdown: string;
    word_count: number;
    extracted_at: string | null;
}

/** The bookmark being added, and the one already saved under its URL, if any. */
export interface Draft {
    url: string;
    title: string;
    existing: Bookmark | null;
    /** What the page says about itself; empty when it could not be fetched. */
    metadata: { title: string; description: string; preview_image_url: string };
    /** What a new bookmark of this URL gets unless the form says otherwise. */
    auto_tags: string[];
    default_unread: boolean;
}

export interface SavedSearch {
    id: number;
    name: string;
    query: string;
    any_tags: string[];
    all_tags: string[];
    excluded_tags: string[];
    filter_unread: 'off' | 'yes' | 'no';
    order: number;
    date_created: string;
    date_modified: string;
}

export type BulkAction = 'delete' | 'tag' | 'untag' | 'read' | 'unread' | 'refresh_metadata' | 'capture' | 'extract';

export interface ApiToken {
    id: number;
    name: string;
    /** Start of the token after "bk_", for recognizing it. */
    prefix: string;
    created_at: string;
    last_used_at: string | null;
}

/** A token just created: the only time the full token is available. */
export interface CreatedToken {
    name: string;
    token: string;
}

export type SettingsSection = 'general' | 'metadata' | 'auto-tagging' | 'import-export' | 'api';

export interface Settings {
    default_unread: boolean;
    items_per_page: number;
    favicons_enabled: boolean;
    previews_enabled: boolean;
    wayback_enabled: boolean;
    auto_tag_rules: string;
}

/** What importing a Netscape file did. */
export interface ImportResult {
    created: number;
    updated: number;
    skipped: number;
}
