import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Tag } from '../types.ts';
import { filterTags, normalizeTagName, wouldMerge } from './pages.ts';

const tags: Tag[] = [
    { id: 1, name: 'go', count: 3 },
    { id: 2, name: 'Svelte', count: 1 },
    { id: 3, name: 'rust', count: 0 },
];

describe('wouldMerge', () => {
    it('finds another tag case-insensitively', () => {
        assert.equal(wouldMerge(tags, 1, '#SVELTE')?.id, 2);
    });
    it('ignores itself, blanks and new names', () => {
        assert.equal(wouldMerge(tags, 1, 'GO'), null);
        assert.equal(wouldMerge(tags, 1, '  '), null);
        assert.equal(wouldMerge(tags, 1, 'zig'), null);
    });
});

describe('tag names', () => {
    it('normalizes tag names', () => {
        assert.equal(normalizeTagName(' #Foo '), 'foo');
    });
    it('filters tags', () => {
        assert.deepEqual(
            filterTags(tags, '#sv').map((t) => t.id),
            [2],
        );
        assert.equal(filterTags(tags, '').length, 3);
    });
});
