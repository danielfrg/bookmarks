export type Filter = 'all' | 'unread';
export type Sort = 'added_desc' | 'added_asc' | 'title_asc' | 'title_desc';

export interface ListFilters {
    q: string;
    filter: Filter;
    sort: Sort;
    page: number;
}

export type SettingsSection = 'general' | 'metadata' | 'auto-tagging' | 'import-export' | 'api';
