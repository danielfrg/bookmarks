import test from 'node:test';
import assert from 'node:assert/strict';
import { DEFAULT_FILTERS, listQuery, listUrl } from './list-url.ts';

test('the default list is the bare path', () => {
    assert.equal(listUrl(DEFAULT_FILTERS), '/');
    assert.equal(listQuery(DEFAULT_FILTERS), '');
});

test('only non-default filters appear', () => {
    assert.equal(listUrl({ ...DEFAULT_FILTERS, q: 'rust #web' }), '/?q=rust+%23web');
    assert.equal(listUrl({ ...DEFAULT_FILTERS, filter: 'unread' }), '/?filter=unread');
    assert.equal(listUrl({ ...DEFAULT_FILTERS, sort: 'title_asc' }), '/?sort=title_asc');
    assert.equal(listUrl({ ...DEFAULT_FILTERS, page: 3 }), '/?page=3');
    assert.equal(
        listUrl({ q: 'a', filter: 'unread', sort: 'added_asc', page: 2, saved: 7 }),
        '/?q=a&filter=unread&sort=added_asc&saved=7&page=2',
    );
});

test('a dialog is added after the filters', () => {
    assert.equal(listUrl(DEFAULT_FILTERS, { view: 5 }), '/?view=5');
    assert.equal(listUrl({ ...DEFAULT_FILTERS, page: 2 }, { edit: 7 }), '/?page=2&edit=7');
    assert.equal(listUrl(DEFAULT_FILTERS, { create: { url: '', title: '' } }), '/?new=1');
    assert.equal(
        listUrl(DEFAULT_FILTERS, { create: { url: 'https://a.test/x?y=1', title: 'A & B' } }),
        '/?new=1&url=https%3A%2F%2Fa.test%2Fx%3Fy%3D1&title=A+%26+B',
    );
});
