import { describe, expect, it } from 'vitest';
import {
	bookmarkKey,
	countBookmarks,
	findFolder,
	folderTree,
	hostname,
	isFolder,
	loadLinkz,
	type Bookmark
} from './linkz.ts';

describe('countBookmarks', () => {
	it.each<[string, Bookmark[], { links: number; folders: number }]>([
		['empty', [], { links: 0, folders: 0 }],
		['flat', [{ url: 'a' }, { url: 'b' }], { links: 2, folders: 0 }],
		[
			'nested',
			[{ url: 'a' }, { children: [{ url: 'b' }, { children: [{ url: 'c' }] }] }],
			{ links: 3, folders: 2 }
		],
		['link with children', [{ url: 'a', children: [{ url: 'b' }] }], { links: 2, folders: 1 }],
		['empty children is no folder', [{ url: 'a', children: [] }], { links: 1, folders: 0 }]
	])('%s', (_, bookmarks, want) => {
		expect(countBookmarks(bookmarks)).toEqual(want);
	});
});

describe('isFolder', () => {
	it.each<[Bookmark, boolean]>([
		[{ url: 'a' }, false],
		[{ children: [] }, false],
		[{ children: [{ url: 'a' }] }, true]
	])('%o is %s', (b, want) => {
		expect(isFolder(b)).toBe(want);
	});
});

describe('hostname', () => {
	it.each([
		['https://www.example.com/path?q=1', 'example.com'],
		['https://mail.google.com', 'mail.google.com'],
		['http://localhost:8888/ui', 'localhost'],
		['not a url', 'not a url'],
		['', '']
	])('%s -> %s', (url, want) => {
		expect(hostname(url)).toBe(want);
	});
});

describe('loadLinkz', () => {
	it('returns the parsed file', async () => {
		const file = { bookmarks: [{ title: 'T', url: 'u' }] };
		const fetchFn = async (input: RequestInfo | URL) => {
			expect(input).toBe('/data');
			return new Response(JSON.stringify(file));
		};

		await expect(loadLinkz(fetchFn as typeof fetch)).resolves.toEqual(file);
	});

	it('fails on HTTP errors', async () => {
		const fetchFn = async () => new Response('{}', { status: 401, statusText: 'Unauthorized' });

		await expect(loadLinkz(fetchFn as typeof fetch)).rejects.toThrow('401 Unauthorized');
	});
});

describe('folderTree', () => {
	it('keeps only folders, with notes and link counts', () => {
		const bookmarks: Bookmark[] = [
			{ url: 'top' },
			{
				guid: 'g1',
				title: 'Private',
				notes: 'mine',
				children: [
					{ url: 'a' },
					{ title: 'Sub', children: [{ url: 'b' }, { url: 'c' }] },
					{ title: 'Empty', children: [] }
				]
			},
			{ children: [{ url: 'd' }] }
		];

		expect(folderTree(bookmarks)).toEqual([
			{
				id: 'g1',
				title: 'Private',
				notes: 'mine',
				count: 3,
				children: [{ id: 'g1/1', title: 'Sub', count: 2 }]
			},
			{ id: 'root/2', title: 'Untitled folder', count: 1 }
		]);
	});

	it('uses the same keys as bookmarkKey', () => {
		const b: Bookmark = { children: [{ url: 'a' }] };

		expect(folderTree([b], 'p')[0].id).toBe(bookmarkKey(b, 'p', 0));
	});
});

describe('findFolder', () => {
	const bookmarks: Bookmark[] = [
		{ url: 'top' },
		{
			guid: 'g1',
			title: 'A',
			children: [{ url: 'a' }, { title: 'Sub', children: [{ url: 'b' }] }]
		},
		{ title: 'No guid', children: [{ url: 'c' }] }
	];

	it.each([
		['top-level by guid', 'g1', 'A'],
		['nested without guid', 'g1/1', 'Sub'],
		['top-level without guid', 'root/2', 'No guid']
	])('%s', (_, key, title) => {
		expect(findFolder(bookmarks, key)?.title).toBe(title);
	});

	it.each([['unknown'], ['root/0']])(
		'returns undefined for %s (not a folder or missing)',
		(key) => {
			expect(findFolder(bookmarks, key)).toBeUndefined();
		}
	);

	it('finds every folder of folderTree', () => {
		const ids = (nodes: ReturnType<typeof folderTree>): string[] =>
			nodes.flatMap((n) => [n.id, ...ids(n.children ?? [])]);

		for (const id of ids(folderTree(bookmarks))) {
			expect(findFolder(bookmarks, id), id).toBeDefined();
		}
	});
});
