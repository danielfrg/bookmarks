import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import type { Tag } from '../types.ts';
import { filterTags, moveItem, normalizeTagName, wouldMerge } from './pages.ts';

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

describe('moveItem', () => {
    it('moves up and down', () => {
        assert.deepEqual(moveItem([1, 2, 3], 1, -1), [2, 1, 3]);
        assert.deepEqual(moveItem([1, 2, 3], 1, 1), [1, 3, 2]);
    });
    it('is a no-op at the ends and does not mutate', () => {
        const ids = [1, 2, 3];
        assert.deepEqual(moveItem(ids, 0, -1), [1, 2, 3]);
        assert.deepEqual(moveItem(ids, 2, 1), [1, 2, 3]);
        assert.notEqual(moveItem(ids, 1, 1), ids);
        assert.deepEqual(ids, [1, 2, 3]);
    });
});
