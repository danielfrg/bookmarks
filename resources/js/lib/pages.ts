import type { Tag } from '@/types';

/** Tag names are stored lower-case without "#". */
export function normalizeTagName(name: string): string {
    return name.trim().replace(/^#+/, '').toLowerCase();
}

/** The other tag that renaming tag `id` to `newName` would merge into, if any (case-insensitive). */
export function wouldMerge(tags: Tag[], id: number, newName: string): Tag | null {
    const target = normalizeTagName(newName);
    if (!target) return null;
    return tags.find((t) => t.id !== id && t.name.toLowerCase() === target) ?? null;
}

export function filterTags(tags: Tag[], text: string): Tag[] {
    const needle = text.trim().replace(/^#+/, '').toLowerCase();
    return needle ? tags.filter((t) => t.name.toLowerCase().includes(needle)) : tags;
}
