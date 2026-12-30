import { describe, expect, it, vi } from 'vitest';
import {
	findByUrl,
	sortLinks,
	readNewBookmark,
	droppedLink,
	pinnedBookmarks,
	addFolder,
	addLink,
	defaultExpireDate,
	deleteBookmark,
	findBookmark,
	addTag,
	bookmarkKey,
	countBookmarks,
	dayIn,
	daysUntil,
	editBookmark,
	expiredBookmarks,
	filterBookmarks,
	findFolder,
	folderTree,
	highlight,
	loadFavicon,
	type Favicon,
	siteOf,
	hostname,
	links,
	isFolder,
	loadAccess,
	loadSettings,
	saveSettings,
	loadLinkz,
	matches,
	moveBookmark,
	normalizeTag,
	parseQuery,
	saveTag,
	usedTags,
	matchingUrls,
	openable,
	parentGuid,
	folderPaths,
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
		['empty folder counts', [{ url: 'a', children: [] }], { links: 1, folders: 1 }]
	])('%s', (_, bookmarks, want) => {
		expect(countBookmarks(bookmarks)).toEqual(want);
	});
});

describe('droppedLink', () => {
	const drop = (data: Record<string, string>) => ({ getData: (t: string) => data[t] ?? '' });

	it('reads uri-list, Firefox titles and plain text', () => {
		expect(droppedLink(drop({ 'text/uri-list': '# from\r\nhttps://a.example/x\r\n' }))).toEqual({
			url: 'https://a.example/x'
		});
		expect(
			droppedLink(
				drop({
					'text/x-moz-url': 'https://a.example\nA page',
					'text/uri-list': 'https://a.example'
				})
			)
		).toEqual({ url: 'https://a.example', title: 'A page' });
		expect(droppedLink(drop({ 'text/plain': ' http://b.example ' }))).toEqual({
			url: 'http://b.example'
		});
	});

	it('refuses what is no web address', () => {
		expect(droppedLink(drop({ 'text/plain': 'just words' }))).toBeUndefined();
		expect(droppedLink(drop({ 'text/uri-list': 'javascript:alert(1)' }))).toBeUndefined();
		expect(droppedLink(drop({}))).toBeUndefined();
	});
});

describe('readNewBookmark', () => {
	const bookmarks = [
		{ guid: 'job', title: 'Job', children: [{ guid: 'tools', title: 'Tools', children: [] }] }
	];
	const read = (query: string) => readNewBookmark(new URLSearchParams(query), bookmarks);

	it('reads every field', () => {
		expect(
			read(
				'url=https://a.example&title=%20A%20&notes=n&tags=x,two words&tags=x,y&folder=job%20/%20tools'
			)
		).toEqual({
			draft: { url: 'https://a.example', title: 'A', notes: 'n', tags: ['x', 'two_words', 'y'] },
			folder: 'tools'
		});
		expect(read('folder=job').folder).toBe('job');
	});

	it.each([' - ', ' – ', ' — ', ' | ', ': '])(
		'moves a long subtitle after "%s" to notes',
		(separator) => {
			const notes = 'A practical guide to growing herbs on a balcony';
			const title = encodeURIComponent(`Garden${separator}${notes}`);
			expect(read(`url=https://a.example&title=${title}&folder=job`)).toEqual({
				draft: { url: 'https://a.example', title: 'Garden', notes },
				folder: 'job'
			});
		}
	);

	it('keeps the title up to the last separator followed by a long subtitle', () => {
		const notes = 'A practical guide to growing herbs on a balcony | Blog';
		expect(read(`url=https://a.example&title=Garden - Herbs: ${notes}`).draft).toMatchObject({
			title: 'Garden - Herbs',
			notes
		});
	});

	it('preserves short suffixes, unsplit titles and explicitly supplied notes', () => {
		const url = 'https://a.example';
		for (const title of [
			'A long article about growing herbs - Blog',
			'A practical guide to growing herbs on a balcony'
		]) {
			expect(read(`url=${url}&title=${title}`).draft).toEqual({ url, title });
		}
		const title = 'Garden: A practical guide to growing herbs on a balcony';
		expect(read(`url=${url}&title=${title}&notes=Mine`).draft).toEqual({
			url,
			title,
			notes: 'Mine'
		});
	});

	it('leaves out what is missing', () => {
		expect(read('')).toEqual({ draft: {}, folder: '' });
		expect(read('title=&tags=,&folder=nowhere')).toEqual({ draft: {}, folder: '' });
	});
});

describe('findByUrl', () => {
	const c = { guid: 'c', url: 'https://c.example/page' };
	const bookmarks = [
		{ guid: 'a', url: 'https://a.example/' },
		{ guid: 'f', children: [c] }
	];

	it('finds a bookmark at any depth, as the browser writes the URL', () => {
		expect(findByUrl(bookmarks, 'https://A.example')?.guid).toBe('a');
		expect(findByUrl(bookmarks, ' https://c.example/page ')).toBe(c);
		expect(findByUrl(bookmarks, 'https://c.example/other')).toBeUndefined();
	});
});

describe('dayIn and daysUntil', () => {
	// Late in the evening and over a change of the clocks, local days count.
	const now = new Date(2027, 1, 27, 23, 30);

	it.each([
		[1, '2027-02-28'],
		[2, '2027-03-01'],
		[60, '2027-04-28'],
		[307, '2027-12-31']
	])('%i days', (days, day) => {
		expect(dayIn(days, now)).toBe(day);
		expect(daysUntil(day, now)).toBe(days);
	});

	it('counts past days as negative', () => {
		expect(daysUntil('2027-02-27', now)).toBe(0);
		expect(daysUntil('2027-02-26', now)).toBe(-1);
	});

	it.each([0, -1, 1.5, NaN, 1e9])('has no day for %d', (days) => {
		expect(dayIn(days, now)).toBe('');
	});
});

describe('expiredBookmarks', () => {
	it('finds links with a past date at every depth', () => {
		const now = new Date(2027, 0, 31, 12);
		const past = { guid: 'p', url: 'https://p.example', expireDate: '2027-01-30' };
		const today = { guid: 't', url: 'https://t.example', expireDate: '2027-01-31' };
		const never = { guid: 'n', url: 'https://n.example' };
		const folder = { guid: 'f', expireDate: '2027-01-01', children: [never, past] };

		expect(expiredBookmarks([today, folder, never], now)).toEqual([past]);
	});
});

describe('defaultExpireDate', () => {
	it('counts the days of the folder itself from today', () => {
		const now = new Date(2027, 0, 31, 12);
		const sub = { guid: 's', children: [] };
		const tmp = { guid: 't', defaultExpireDays: 30, children: [sub] };

		expect(defaultExpireDate([tmp], 't', now)).toBe('2027-03-02');
		expect(defaultExpireDate([tmp], 's', now)).toBe('');
		expect(defaultExpireDate([tmp], '', now)).toBe('');
	});
});

describe('pinnedBookmarks', () => {
	it('finds pinned links at every depth, in file order', () => {
		const a = { guid: 'a', url: 'https://a.example', tags: ['x', 'pin'] };
		const b = { guid: 'b', url: 'https://b.example', tags: ['pinned', 'Pin'] };
		const c = { guid: 'c', url: 'https://c.example', tags: ['pin'] };
		const folderLink = { guid: 'f', url: 'https://f.example', tags: ['pin'], children: [c] };
		const plainFolder = { guid: 'g', tags: ['pin'], children: [b] };

		expect(pinnedBookmarks([b, folderLink, plainFolder, a])).toEqual([
			{ ...folderLink, children: undefined },
			c,
			a
		]);
		expect(pinnedBookmarks([b])).toEqual([]);
	});
});

describe('isFolder', () => {
	it.each<[Bookmark, boolean]>([
		[{ url: 'a' }, false],
		[{ children: [] }, true],
		[{ children: [{ url: 'a' }] }, true]
	])('%o is %s', (b, want) => {
		expect(isFolder(b)).toBe(want);
	});
});

describe('siteOf', () => {
	it.each([
		['https://www.example.com/a/b?q=1#x', 'https://www.example.com'],
		['http://localhost:8888/ui', 'http://localhost:8888'],
		['https://user:secret@example.com/', 'https://example.com'],
		['javascript:alert(1)', undefined],
		['mailto:a@example.com', undefined],
		['https://', undefined],
		['', undefined]
	])('%s', (url, want) => {
		expect(siteOf(url)).toBe(want);
	});
});

describe('loadFavicon', () => {
	const src = '/favicon?url=https%3A%2F%2Fa.example%2F%3Fb%3D1%26c&theme=dark';
	const icon = { src, dark: false };
	it('tells an icon for dark backgrounds', async () => {
		const headers = { 'Linkz-Favicon-Theme': 'dark' };
		const fetchFn = async () => new Response('x', { headers });
		expect((await loadFavicon('https://a.example/', 'dark', fetchFn))?.dark).toBe(true);
	});

	it.each([
		['found', [200], icon],
		['found after waiting', [202, 202, 200], icon],
		['no icon', [204], undefined],
		['no icon after waiting', [202, 204], undefined],
		['not a bookmark', [404], undefined],
		['never found', Array(7).fill(202), undefined],
		['server gone', [], undefined]
	] as [string, number[], Favicon | undefined][])('%s', async (_, statuses, want) => {
		vi.useFakeTimers();
		try {
			const left = [...statuses];
			const fetchFn = vi.fn(async () => {
				const status = left.shift();
				if (!status) throw new TypeError('Failed to fetch');
				return new Response(null, { status });
			});
			const got = loadFavicon('https://a.example/?b=1&c', 'dark', fetchFn);
			await vi.runAllTimersAsync();
			expect(await got).toEqual(want);
			expect(left).toEqual([]);
			expect(fetchFn).toHaveBeenCalledWith(src, expect.anything());
		} finally {
			vi.useRealTimers();
		}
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

describe('loadAccess', () => {
	it('returns whether the user may write, and the version', async () => {
		const fetchFn = async (input: RequestInfo | URL) => {
			expect(input).toBe('/access');
			return new Response('{"write":false,"version":"1.2.3 (abc1234)","writerVersion":2}');
		};

		await expect(loadAccess(fetchFn as typeof fetch)).resolves.toEqual({
			write: false,
			writerVersion: 2,
			version: '1.2.3 (abc1234)'
		});
	});

	it('fails on HTTP errors', async () => {
		const fetchFn = async () => new Response('{}', { status: 401, statusText: 'Unauthorized' });

		await expect(loadAccess(fetchFn as typeof fetch)).rejects.toThrow('401 Unauthorized');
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
			{ defaultExpireDays: 30, children: [{ url: 'd' }] }
		];

		expect(folderTree(bookmarks)).toEqual([
			{
				id: 'g1',
				title: 'Private',
				notes: 'mine',
				count: 3,
				children: [
					{ id: 'g1/1', title: 'Sub', count: 2 },
					{ id: 'g1/2', title: 'Empty', count: 0 }
				]
			},
			{ id: 'root/2', title: 'Untitled folder', count: 1, defaultExpireDays: 30 }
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

describe('parseQuery', () => {
	const found = (input: string, text: string) => matches({ title: text }, parseQuery(input));

	it.each<[string, string, boolean]>([
		['git', 'GitHub', true],
		['GIT', 'github', true],
		['GitHub', 'GitHub docs', true],
		['GitHub', 'github docs', false],
		['gitHub', 'GITHUB', false],
		['a.b', 'axb', false],
		['a.b', 'see a.b', true],
		['(x)', 'call (x)', true],
		['ä', 'ÄRGER', true]
	])('%s in %s: %s', (input, text, want) => {
		expect(found(input, text)).toBe(want);
	});

	it('ignores extra whitespace and a lone #', () => {
		expect(parseQuery('  foo   bar ')).toHaveLength(2);
		expect(parseQuery('   ')).toEqual([]);
		expect(parseQuery('# foo')).toHaveLength(1);
	});

	it('marks #words as tag terms', () => {
		expect(parseQuery('foo #bar').map((t) => [t.re.source, t.tag])).toEqual([
			['foo', false],
			['bar', true]
		]);
	});
});

describe('matches', () => {
	const b: Bookmark = {
		url: 'https://svelte.dev/docs',
		title: 'Svelte',
		notes: 'Runes guide',
		tags: ['frontend', 'JS']
	};

	it.each<[string, boolean]>([
		['', true],
		['svelte', true],
		['dev/do', true],
		['rune', true],
		['svelte rune', true],
		['svelte react', false],
		['tags', false],
		['front', false],
		['#front', true],
		['#js', true],
		['#svelte', false],
		['svelte #end', true],
		['svelte #end #css', false],
		['#JS Svelte', true],
		['#Js', false]
	])('%s: %s', (input, want) => {
		expect(matches(b, parseQuery(input))).toBe(want);
	});
});

describe('filterBookmarks', () => {
	const tree: Bookmark[] = [
		{ title: 'Svelte', url: 'https://svelte.dev' },
		{
			title: 'Tools',
			children: [
				{ title: 'Vite', url: 'https://vite.dev' },
				{ title: 'CSS', children: [{ title: 'Tailwind', url: 'https://tailwindcss.com' }] }
			]
		}
	];
	const titles = (bs: Bookmark[]): string[] =>
		bs.flatMap((b) => [b.title!, ...titles(b.children ?? [])]);

	it.each<[string, string[]]>([
		['', ['Svelte', 'Tools', 'Vite', 'CSS', 'Tailwind']],
		['.dev', ['Svelte', 'Tools', 'Vite']],
		['tail', ['Tools', 'CSS', 'Tailwind']],
		['tools', ['Tools', 'Vite', 'CSS', 'Tailwind']],
		['vite dev', ['Tools', 'Vite']],
		['nothing', []]
	])('%s', (input, want) => {
		expect(titles(filterBookmarks(tree, parseQuery(input)))).toEqual(want);
	});

	it('leaves the input alone', () => {
		filterBookmarks(tree, parseQuery('tail'));
		expect(tree[1].children).toHaveLength(2);
	});
});

describe('highlight', () => {
	const marked = (text: string, input: string) =>
		highlight(text, parseQuery(input))
			.map((p) => (p.match ? `[${p.text}]` : p.text))
			.join('');

	it.each<[string, string, string]>([
		['Svelte', '', 'Svelte'],
		['Svelte docs', 'sv', '[Sv]elte docs'],
		['abcd', 'abc bcd', '[abcd]'],
		['ab ab', 'b', 'a[b] a[b]'],
		['a and b', 'a b', '[a] [a]nd [b]'],
		['', 'x', ''],
		['frontend', '#end', 'frontend']
	])('%s with %s', (text, input, want) => {
		expect(marked(text, input)).toBe(want);
	});

	it('applies only tag terms to tags', () => {
		const parts = highlight('frontend', parseQuery('front #end'), true);
		expect(parts.map((p) => (p.match ? `[${p.text}]` : p.text)).join('')).toBe('front[end]');
	});
});

describe('links', () => {
	it('returns every bookmark with a URL, folders with a URL included', () => {
		const tree: Bookmark[] = [
			{ title: 'a', url: 'https://a' },
			{ title: 'f', url: 'https://f', children: [{ title: 'b', url: 'https://b' }] },
			{ title: 'g', children: [{ title: 'no url' }, { title: 'c', url: 'https://c' }] }
		];
		expect(links(tree).map((b) => b.title)).toEqual(['a', 'f', 'b', 'c']);
		expect(links([])).toEqual([]);
	});
});

describe('openable', () => {
	it.each([
		['https://a.example', 'https://a.example'],
		['chrome://bookmarks', 'chrome://bookmarks'],
		['not a url', 'not a url'],
		['javascript:alert(1)', undefined],
		[' JavaScript:alert(1)', undefined],
		['java\nscript:alert(1)', undefined]
	])('%j', (url, want) => {
		expect(openable(url)).toBe(want);
	});
});

describe('matchingUrls', () => {
	const file: Bookmark[] = [
		{ title: 'word', url: 'https://pinned.example', tags: ['pin'] },
		{ title: 'word', url: 'javascript:alert(1)' },
		{ guid: 'f', title: 'Folder', children: [{ title: 'word', url: 'https://inside.example' }] }
	];
	it.each<[string, string, Parameters<typeof matchingUrls>[2], string[]]>([
		['all bookmarks, no scripts', 'word', {}, ['https://pinned.example', 'https://inside.example']],
		['only pinned ones', 'word', { pinned: true }, ['https://pinned.example']],
		['only those in the folder', 'word', { folder: 'f' }, ['https://inside.example']],
		['unknown folder', 'word', { folder: 'x' }, []],
		['no search', '', {}, []]
	])('%s', (_, query, page, want) => {
		expect(matchingUrls(file, parseQuery(query), page)).toEqual(want);
	});
});

describe('usedTags', () => {
	it('returns the tags at every depth once, sorted, with their counts', () => {
		const tree: Bookmark[] = [
			{ url: 'https://a', tags: ['web', 'css'] },
			{ title: 'f', tags: ['dir'], children: [{ url: 'https://b', tags: ['css', 'Apps'] }] },
			{ url: 'https://c' }
		];
		expect(usedTags(tree)).toEqual([
			['Apps', 1],
			['css', 2],
			['dir', 1],
			['web', 1]
		]);
		expect(usedTags([])).toEqual([]);
	});
});

describe('addTag', () => {
	it.each<[string, string, string]>([
		['', 'css', '#css'],
		['grid', 'css', 'grid #css'],
		['  grid  ', 'css', 'grid #css'],
		['grid #css', 'css', 'grid #css'],
		['grid #CSS', 'css', 'grid #CSS'],
		['grid', 'GitHub', 'grid #github'],
		['', 'GitHub', '#github'],
		['', 'VW', '#VW'],
		['Grid', 'GitHub', 'Grid #GitHub']
	])('%s + %s', (text, tag, want) => {
		expect(addTag(text, tag)).toBe(want);
	});
});

describe('normalizeTag', () => {
	it.each([
		['go', 'go'],
		['two words', 'two_words'],
		[' a\tb ', '_a_b_'],
		['#go', 'go'],
		['##go#1', 'go#1'],
		['#', ''],
		['', '']
	])('%j becomes %j', (tag, want) => {
		expect(normalizeTag(tag)).toBe(want);
	});
});

describe('saveTag', () => {
	it('posts the tag as JSON and returns the tags', async () => {
		let request: Request | undefined;
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json({ tags: ['a', 'b'] });
		};

		await expect(saveTag('g/1', 'b', fetchFn as typeof fetch)).resolves.toEqual(['a', 'b']);
		expect(request?.method).toBe('POST');
		expect(new URL(request!.url).pathname).toBe('/bookmarks/g%2F1/tags');
		expect(request?.headers.get('Content-Type')).toBe('application/json');
		expect(await request?.json()).toEqual({ tag: 'b' });
	});

	it('throws the server error', async () => {
		const fetchFn = async () =>
			Response.json({ error: 'the linkz file was changed on disk' }, { status: 409 });

		await expect(saveTag('g', 'b', fetchFn as typeof fetch)).rejects.toThrow('changed on disk');
	});

	it('throws the status without a JSON body', async () => {
		const fetchFn = async () =>
			new Response('oops', { status: 500, statusText: 'Internal Server Error' });

		await expect(saveTag('g', 'b', fetchFn as typeof fetch)).rejects.toThrow(
			'500 Internal Server Error'
		);
	});
});

describe('moveBookmark', () => {
	it('posts the folder and returns the changed file', async () => {
		let request: Request | undefined;
		const file = { bookmarks: [{ guid: 'f', children: [{ guid: 'b', url: 'u' }] }] };
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json(file);
		};

		await expect(moveBookmark('b', 'f', fetchFn as typeof fetch)).resolves.toEqual(file);
		expect(new URL(request!.url).pathname).toBe('/bookmarks/b/move');
		expect(await request?.json()).toEqual({ folder: 'f' });
	});

	it('throws the server error', async () => {
		const fetchFn = async () =>
			Response.json({ error: 'cannot move the last bookmark out of a folder' }, { status: 409 });

		await expect(moveBookmark('b', '', fetchFn as typeof fetch)).rejects.toThrow('last bookmark');
	});
});

describe('editBookmark', () => {
	it('posts title and notes and returns the changed file', async () => {
		let request: Request | undefined;
		const file = { bookmarks: [{ guid: 'f', title: 'T', notes: 'N', children: [] }] };
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json(file);
		};

		await expect(
			editBookmark(
				'f',
				{ title: 'Old', children: [{ guid: 'child' }] },
				{ title: 'T', notes: 'N' },
				fetchFn as typeof fetch
			)
		).resolves.toEqual(file);
		expect(new URL(request!.url).pathname).toBe('/bookmarks/f/edit');
		expect(await request?.json()).toEqual({ original: { title: 'Old' }, title: 'T', notes: 'N' });
	});

	it('posts the URL if given', async () => {
		let body: unknown;
		const fetchFn = async (_: RequestInfo | URL, init?: RequestInit) => {
			body = JSON.parse(String(init?.body));
			return Response.json({ bookmarks: [] });
		};

		const original = { url: 'https://old', tags: ['one'], updated_at: '2026-01-02T00:00:00Z' };
		await editBookmark(
			'b',
			original,
			{ title: 'T', notes: '', url: 'https://x' },
			fetchFn as typeof fetch
		);
		expect(body).toEqual({ original, title: 'T', notes: '', url: 'https://x' });
	});
});

describe('addFolder', () => {
	it('posts parent, title and notes and returns the changed file', async () => {
		let request: Request | undefined;
		const file = { bookmarks: [{ guid: 'f', title: 'New', children: [] }] };
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json(file);
		};

		await expect(
			addFolder('p', { title: 'New', notes: '' }, fetchFn as typeof fetch)
		).resolves.toEqual(file);
		expect(new URL(request!.url).pathname).toBe('/folders');
		expect(await request?.json()).toEqual({ parent: 'p', title: 'New', notes: '' });
	});

	it('fails with the server error', async () => {
		const fetchFn = async () => Response.json({ error: 'not a folder' }, { status: 409 });

		await expect(addFolder('b', { title: '', notes: '' }, fetchFn as typeof fetch)).rejects.toThrow(
			'not a folder'
		);
	});
});

describe('addLink', () => {
	it('posts parent, title, url and notes', async () => {
		let request: Request | undefined;
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json({ bookmarks: [] });
		};

		await addLink('p', { title: 'T', url: 'https://x', notes: '' }, fetchFn as typeof fetch);
		expect(new URL(request!.url).pathname).toBe('/bookmarks');
		expect(await request?.json()).toEqual({ parent: 'p', title: 'T', url: 'https://x', notes: '' });
	});
});

describe('deleteBookmark', () => {
	it('sends DELETE and returns the changed file', async () => {
		let request: Request | undefined;
		const file = { bookmarks: [] };
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json(file);
		};

		await expect(deleteBookmark('a/b', fetchFn as typeof fetch)).resolves.toEqual(file);
		expect(request?.method).toBe('DELETE');
		expect(new URL(request!.url).pathname).toBe('/bookmarks/a%2Fb');
	});

	it('fails with the server error', async () => {
		const fetchFn = async () => Response.json({ error: 'not found' }, { status: 404 });

		await expect(deleteBookmark('x', fetchFn as typeof fetch)).rejects.toThrow('not found');
	});
});

describe('findBookmark', () => {
	const bookmarks = [
		{ guid: 'a', url: 'u' },
		{ guid: 'f', children: [{ guid: 'b', url: 'v' }] }
	];

	it('finds links and folders at any depth', () => {
		expect(findBookmark(bookmarks, 'b')).toBe(bookmarks[1].children![0]);
		expect(findBookmark(bookmarks, 'f')).toBe(bookmarks[1]);
		expect(findBookmark(bookmarks, 'x')).toBeUndefined();
	});
});

describe('parentGuid and folderPaths', () => {
	const bookmarks: Bookmark[] = [
		{ guid: 'a', url: 'u' },
		{ guid: 'f', title: 'Job', children: [{ guid: 'g', children: [{ guid: 'b', url: 'v' }] }] },
		{ guid: 'e', title: 'Empty', children: [] }
	];

	it('finds the folder holding a bookmark', () => {
		expect(parentGuid(bookmarks, 'a')).toBe('');
		expect(parentGuid(bookmarks, 'g')).toBe('f');
		expect(parentGuid(bookmarks, 'b')).toBe('g');
		expect(parentGuid(bookmarks, 'x')).toBeUndefined();
	});

	it('lists every folder with its path', () => {
		expect(folderPaths(bookmarks)).toEqual([
			{ guid: 'f', path: 'Job' },
			{ guid: 'g', path: 'Job / Untitled folder' },
			{ guid: 'e', path: 'Empty' }
		]);
	});
});

describe('sortLinks', () => {
	const links: Bookmark[] = [
		{ title: 'beta', updated_at: '2026-01-02T00:00:00Z' },
		{ title: 'Alpha 10', updated_at: '2026-01-03T00:00:00+01:00' },
		{ url: 'https://zeta.example', created_at: '2026-01-01T00:00:00Z' },
		{ title: 'alpha 9' }
	];
	const titles = (bs: Bookmark[]) => bs.map((b) => b.title || b.url);

	it.each([
		['title-asc', ['alpha 9', 'Alpha 10', 'beta', 'https://zeta.example']],
		['title-desc', ['https://zeta.example', 'beta', 'Alpha 10', 'alpha 9']],
		['updated-desc', ['Alpha 10', 'beta', 'https://zeta.example', 'alpha 9']],
		['updated-asc', ['alpha 9', 'https://zeta.example', 'beta', 'Alpha 10']]
	] as const)('%s', (mode, want) => {
		expect(titles(sortLinks(links, mode))).toEqual(want);
	});

	it('keeps the input as it is', () => {
		sortLinks(links, 'title-desc');
		expect(titles(links)[0]).toBe('beta');
	});
});

describe('settings', () => {
	const config = {
		linkz_file: '~/l.json',
		linkz_password: '',
		poll_interval: '',
		favicons: true,
		bindExtern: false,
		password: '',
		write_password: ''
	};
	const settings = { path: '/c.toml', port: 8888, config, overrides: {} };

	it('loads and saves the config', async () => {
		let request: Request | undefined;
		const fetchFn = async (input: RequestInfo | URL, init?: RequestInit) => {
			request = new Request(new URL(String(input), 'http://x'), init);
			return Response.json(settings);
		};

		await expect(loadSettings(fetchFn as typeof fetch)).resolves.toEqual(settings);
		expect(request?.method).toBe('GET');
		await expect(saveSettings(config, fetchFn as typeof fetch)).resolves.toEqual(settings);
		expect(request?.method).toBe('POST');
		expect(new URL(request!.url).pathname).toBe('/settings');
		await expect(request!.json()).resolves.toEqual(config);
	});

	it("shows the server's error", async () => {
		const fetchFn = async () => Response.json({ error: 'sign in first' }, { status: 403 });

		await expect(loadSettings(fetchFn as typeof fetch)).rejects.toThrow('sign in first');
		await expect(saveSettings(config, fetchFn as typeof fetch)).rejects.toThrow('sign in first');
	});
});
