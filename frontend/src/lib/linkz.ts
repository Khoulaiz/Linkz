// Types and helpers for the linkz file served by the Go server under /data.
// See internal/schema/linkz_file.json.

export interface Bookmark {
	guid?: string;
	title?: string;
	url?: string;
	notes?: string;
	tags?: string[];
	/** expireDate is the day until which the bookmark is kept, like "2027-01-31". */
	expireDate?: string;
	/** defaultExpireDays is, for a folder, after how many days a new bookmark in it expires. */
	defaultExpireDays?: number;
	created_at?: string;
	updated_at?: string;
	children?: Bookmark[];
}

/** sortModes are the orders the cards can be shown in; the toggle goes through them in turn. */
export const sortModes = ['title-asc', 'title-desc', 'updated-desc', 'updated-asc'] as const;
export type SortMode = (typeof sortModes)[number];

const byTitle = new Intl.Collator(undefined, { numeric: true, sensitivity: 'base' });
const updated = (b: Bookmark) => b.updated_at || b.created_at || '';

/**
 * sortLinks returns links in the order of mode: by title (or URL if it has
 * none), or by when they were last changed. Ties keep the file order.
 */
export function sortLinks(links: Bookmark[], mode: SortMode): Bookmark[] {
	const sign = mode.endsWith('-asc') ? 1 : -1;
	const compare = mode.startsWith('title')
		? (a: Bookmark, b: Bookmark) => byTitle.compare(a.title || a.url || '', b.title || b.url || '')
		: // Timestamps may differ in format, so compare them as times; missing ones count as oldest.
			(a: Bookmark, b: Bookmark) => (Date.parse(updated(a)) || 0) - (Date.parse(updated(b)) || 0);
	return links.toSorted((a, b) => sign * compare(a, b));
}

export interface LinkzFile {
	minWriterVersion?: number;
	bookmarks: Bookmark[];
}

/** isFolder reports whether b groups other bookmarks; a folder may be empty. */
export function isFolder(b: Bookmark): boolean {
	return b.children !== undefined;
}

/**
 * droppedLink returns the web address and, if the source names it, the
 * title of a link dropped from another tab or app, or undefined if the drop
 * holds no http(s) address.
 */
export function droppedLink(
	data: Pick<DataTransfer, 'getData'>
): { url: string; title?: string } | undefined {
	// Firefox: "url\ntitle"; text/uri-list: one URL per line, # starts a comment.
	const [mozUrl, mozTitle] = data.getData('text/x-moz-url').split('\n');
	const listed = data
		.getData('text/uri-list')
		.split(/\r?\n/)
		.find((l) => l.trim() && !l.startsWith('#'));
	const url = (mozUrl || listed || data.getData('text/plain')).trim();
	if (!/^https?:\/\//i.test(url) || !URL.canParse(url)) return undefined;
	const title = mozUrl === url ? mozTitle?.trim() : undefined;
	return title ? { url, title } : { url };
}

/** maxExpireDays limits how far ahead a bookmark can expire. */
export const maxExpireDays = 36500;

const dayMs = 24 * 60 * 60 * 1000;

/** today is the user's current day as UTC midnight, so days are always 24 hours apart. */
function today(now: Date): number {
	return Date.UTC(now.getFullYear(), now.getMonth(), now.getDate());
}

/** dayIn returns the day that is days after today, like "2027-01-31", or "" unless days is from 1 to maxExpireDays. */
export function dayIn(days: number, now = new Date()): string {
	if (!Number.isInteger(days) || days < 1 || days > maxExpireDays) return '';
	return new Date(today(now) + days * dayMs).toISOString().slice(0, 10);
}

/** daysUntil returns the number of days from today to day; it is negative for a past day. */
export function daysUntil(day: string, now = new Date()): number {
	return (Date.parse(day) - today(now)) / dayMs;
}

/** localDay returns day, like "2027-01-31", as the browser writes dates. */
export function localDay(day: string): string {
	return new Date(`${day}T00:00`).toLocaleDateString();
}

/**
 * expiredBookmarks returns the bookmarks at every depth whose expireDate is
 * before today. Folders do not expire, as they would take their contents along.
 */
export function expiredBookmarks(bookmarks: Bookmark[], now = new Date()): Bookmark[] {
	return bookmarks.flatMap((b) => {
		if (isFolder(b)) return expiredBookmarks(b.children!, now);
		return b.expireDate && daysUntil(b.expireDate, now) < 0 ? [b] : [];
	});
}

/** defaultExpireDate returns when a new bookmark in the folder with guid expires, "" for never. */
export function defaultExpireDate(bookmarks: Bookmark[], guid: string, now = new Date()): string {
	return dayIn(findBookmark(bookmarks, guid)?.defaultExpireDays ?? 0, now);
}

/** folderExpires describes the default expiration of a folder. */
export function folderExpires(days: number): string {
	return `New bookmarks in this folder expire in ${days} ${days === 1 ? 'day' : 'days'}`;
}

/** isPinned reports whether b has the tag "pin", which is what pins a bookmark. */
export function isPinned(b: Bookmark): boolean {
	return !!b.tags?.includes('pin');
}

/**
 * pinnedBookmarks returns the pinned links at every depth, in file order. A
 * pinned folder with a URL of its own comes as its link, without contents.
 */
export function pinnedBookmarks(bookmarks: Bookmark[]): Bookmark[] {
	return bookmarks.flatMap((b) => {
		const self = isPinned(b) && b.url ? [isFolder(b) ? { ...b, children: undefined } : b] : [];
		return isFolder(b) ? [...self, ...pinnedBookmarks(b.children!)] : self;
	});
}

/** countBookmarks counts links (entries with a URL) and folders at every depth. */
export function countBookmarks(bookmarks: Bookmark[]): { links: number; folders: number } {
	let links = 0;
	let folders = 0;
	for (const b of bookmarks) {
		if (b.url) links++;
		if (isFolder(b)) {
			folders++;
			const sub = countBookmarks(b.children!);
			links += sub.links;
			folders += sub.folders;
		}
	}
	return { links, folders };
}

/** hostname returns the host of url without "www.", or url itself if it does not parse. */
export function hostname(url: string): string {
	try {
		return new URL(url).hostname.replace(/^www\./, '');
	} catch {
		return url;
	}
}

/** siteOf returns the site that url belongs to, or undefined if url is not a web address. */
export function siteOf(url: string): string | undefined {
	return /^https?:/i.test(url) && URL.canParse(url) ? new URL(url).origin : undefined;
}

export interface Favicon {
	/** src is the address of the image. */
	src: string;
	/** dark tells that it is made for a dark background; others need a light one. */
	dark: boolean;
}

/**
 * loadFavicon returns the icon for the bookmark with url in the light or dark
 * mode, or undefined if there is none; it never throws. The server answers 202 while
 * it looks for the icon, so this asks again, less often each time.
 */
export async function loadFavicon(
	url: string,
	mode: 'light' | 'dark',
	fetchFn: typeof fetch = fetch
): Promise<Favicon | undefined> {
	const src = `/favicon?url=${encodeURIComponent(url)}&theme=${mode}`;
	try {
		for (let wait = 250; wait <= 16_000; wait *= 2) {
			// no-cache asks the server first, which may have icons turned off by now.
			const res = await fetchFn(src, { priority: 'low', cache: 'no-cache' });
			await res.blob(); // read to the end, so the image comes from the browser's cache
			if (res.status === 200) {
				return { src, dark: res.headers.get('Linkz-Favicon-Theme') === 'dark' };
			}
			if (res.status !== 202) return undefined;
			await new Promise((r) => setTimeout(r, wait));
		}
	} catch {
		// Without an icon the bookmark just shows its title.
	}
	return undefined;
}

/** loadLinkz fetches the linkz file from the server. */
export async function loadLinkz(fetchFn: typeof fetch = fetch): Promise<LinkzFile> {
	const res = await fetchFn('/data');
	if (!res.ok) {
		throw new Error(`loading /data failed: ${res.status} ${res.statusText}`);
	}
	return (await res.json()) as LinkzFile;
}

/** Access is what the server answers to GET /access. */
export interface Access {
	installation?: {
		kind: 'homebrew' | 'standalone' | 'development' | 'unknown';
		remoteUpdates?: boolean;
		adminChallenge?: string;
		adminSalt?: string;
		archive?: string;
	};
	writerVersion: number;
	/** write tells whether the user may change bookmarks. */
	write: boolean;
	/** version is the version of Linkz, e.g. "1.2.3 (abc1234)". */
	version: string;
}

/** loadAccess asks the server what the user may do and for its version. */
export async function loadAccess(fetchFn: typeof fetch = fetch): Promise<Access> {
	const res = await fetchFn('/access');
	if (!res.ok) {
		throw new Error(`loading /access failed: ${res.status} ${res.statusText}`);
	}
	return (await res.json()) as Access;
}

/**
 * normalizeTag drops leading "#"s, which the UI shows before every tag, and
 * replaces white space by "_", as the server does.
 */
export function normalizeTag(tag: string): string {
	return tag.replace(/^#+/, '').replace(/\s/g, '_');
}

/** post sends body as JSON to path and returns the JSON answer; without a body it sends DELETE. */
async function post<T>(path: string, body: unknown, fetchFn: typeof fetch): Promise<T> {
	const action = body === undefined ? 'delete' : path.slice(path.lastIndexOf('/') + 1);
	const res = await fetchFn(
		path,
		body === undefined
			? { method: 'DELETE' }
			: {
					method: 'POST',
					headers: { 'Content-Type': 'application/json' },
					body: JSON.stringify(body)
				}
	);
	const answer = (await res.json().catch(() => undefined)) as (T & { error?: string }) | undefined;
	if (!res.ok || !answer) {
		throw new Error(answer?.error ?? `${action} failed: ${res.status} ${res.statusText}`);
	}
	return answer;
}

/** saveTag adds tag to the bookmark with guid on the server and returns its tags. */
export async function saveTag(
	guid: string,
	tag: string,
	fetchFn: typeof fetch = fetch
): Promise<string[]> {
	return (await post<{ tags: string[] }>(bookmarkPath(guid, 'tags'), { tag }, fetchFn)).tags;
}

/**
 * moveBookmark moves the bookmark with guid into the folder with guid folder,
 * or to the top level for "", and returns the changed file.
 */
export function moveBookmark(
	guid: string,
	folder: string,
	fetchFn: typeof fetch = fetch
): Promise<LinkzFile> {
	return post<LinkzFile>(bookmarkPath(guid, 'move'), { folder }, fetchFn);
}

/** pinBookmark adds the tag "pin" to the bookmark with guid or removes it and returns the changed file. */
export function pinBookmark(
	guid: string,
	pinned: boolean,
	fetchFn: typeof fetch = fetch
): Promise<LinkzFile> {
	return post<LinkzFile>(bookmarkPath(guid, 'pin'), { pinned }, fetchFn);
}

/**
 * editBookmark sets the title, notes and, if given, the URL, the tags, the
 * expireDate ("" for none) and the defaultExpireDays (0 for none) of the
 * bookmark with guid and returns the changed file.
 */
export function editBookmark(
	guid: string,
	original: Bookmark,
	fields: {
		title: string;
		notes: string;
		url?: string;
		tags?: string[];
		expireDate?: string;
		defaultExpireDays?: number;
	},
	fetchFn: typeof fetch = fetch
): Promise<LinkzFile> {
	// Only send the fields checked by the server, never a folder's descendants.
	const { title, notes, url, tags, expireDate, defaultExpireDays, updated_at } = original;
	return post<LinkzFile>(
		bookmarkPath(guid, 'edit'),
		{
			...fields,
			original: { title, notes, url, tags, expireDate, defaultExpireDays, updated_at }
		},
		fetchFn
	);
}

/**
 * addFolder adds an empty folder to the folder with guid parent, or to the
 * top level for "", and returns the changed file.
 */
export function addFolder(
	parent: string,
	fields: { title: string; notes: string; defaultExpireDays?: number },
	fetchFn: typeof fetch = fetch
): Promise<LinkzFile> {
	return post<LinkzFile>('/folders', { parent, ...fields }, fetchFn);
}

/** addLink adds a bookmark to the folder with guid parent, like addFolder. */
export function addLink(
	parent: string,
	fields: { title: string; url: string; notes: string; tags?: string[]; expireDate?: string },
	fetchFn: typeof fetch = fetch
): Promise<LinkzFile> {
	return post<LinkzFile>('/bookmarks', { parent, ...fields }, fetchFn);
}

/** deleteBookmark deletes the bookmark with guid, a folder with all it holds, and returns the changed file. */
export function deleteBookmark(guid: string, fetchFn: typeof fetch = fetch): Promise<LinkzFile> {
	return post<LinkzFile>(`/bookmarks/${encodeURIComponent(guid)}`, undefined, fetchFn);
}

function bookmarkPath(guid: string, action: string): string {
	return `/bookmarks/${encodeURIComponent(guid)}/${action}`;
}

/** bookmarkKey identifies b among its siblings; parentKey is the key of its folder. */
export function bookmarkKey(b: Bookmark, parentKey: string, index: number): string {
	return b.guid || `${parentKey}/${index}`;
}

/** FolderNode is a folder in the sidebar tree; leaf bookmarks are left out. */
export interface FolderNode {
	id: string;
	title: string;
	notes?: string;
	defaultExpireDays?: number;
	/** count is the number of links in the folder, at every depth. */
	count: number;
	children?: FolderNode[];
}

/** folderTree returns the folder hierarchy of bookmarks, without the links. */
export function folderTree(bookmarks: Bookmark[], parentKey = 'root'): FolderNode[] {
	return bookmarks.flatMap((b, i) => {
		if (!isFolder(b)) return [];
		const id = bookmarkKey(b, parentKey, i);
		const children = folderTree(b.children!, id);
		const node: FolderNode = {
			id,
			title: b.title || 'Untitled folder',
			count: countBookmarks(b.children!).links
		};
		if (b.notes) node.notes = b.notes;
		if (b.defaultExpireDays) node.defaultExpireDays = b.defaultExpireDays;
		if (children.length) node.children = children;
		return [node];
	});
}

/** findBookmark returns the bookmark with guid, at any depth, or undefined. */
export function findBookmark(bookmarks: Bookmark[], guid: string): Bookmark | undefined {
	for (const b of bookmarks) {
		if (b.guid === guid) return b;
		const found = findBookmark(b.children ?? [], guid);
		if (found) return found;
	}
	return undefined;
}

/** parentGuid returns the GUID of the folder holding guid, "" at the top level, or undefined if there is no such bookmark. */
export function parentGuid(bookmarks: Bookmark[], guid: string, parent = ''): string | undefined {
	for (const b of bookmarks) {
		if (b.guid === guid) return parent;
		if (!b.children || !b.guid) continue;
		const found = parentGuid(b.children, guid, b.guid);
		if (found !== undefined) return found;
	}
	return undefined;
}

/** folderPaths lists the folders with a GUID at every depth, in file order, each with its path of titles. */
export function folderPaths(bookmarks: Bookmark[], prefix = ''): { guid: string; path: string }[] {
	return bookmarks.flatMap((b) => {
		if (!isFolder(b) || !b.guid) return [];
		const path = prefix + (b.title || 'Untitled folder');
		return [{ guid: b.guid, path }, ...folderPaths(b.children!, `${path} / `)];
	});
}

/** Draft holds the fields a new bookmark starts with; all are optional. */
export interface Draft {
	url?: string;
	title?: string;
	notes?: string;
	tags?: string[];
}

/**
 * readNewBookmark reads the query of /ui/new: url, title, notes, tags (comma
 * separated, may repeat) and folder, a folder's GUID or path like
 * "Job / Tools". An unknown folder means the top level ("").
 */
export function readNewBookmark(
	params: Pick<URLSearchParams, 'get' | 'getAll'>,
	bookmarks: Bookmark[]
): { draft: Draft; folder: string } {
	const text = (name: string) => params.get(name)?.trim() || undefined;
	const tags = [
		...new Set(
			params
				.getAll('tags')
				.flatMap((t) => t.split(','))
				.map((t) => normalizeTag(t.trim()))
				.filter(Boolean)
		)
	];
	const want = text('folder')?.toLowerCase();
	const folder = want
		? folderPaths(bookmarks).find((f) => f.guid === want || f.path.toLowerCase() === want)
		: undefined;
	const url = text('url');
	let title = text('title');
	let notes = text('notes');
	// Bookmarklets send document.title as one string. Keep short site names in the title.
	if (url && title && !notes) {
		const parts = title.match(/^(.+)(?: [-–—|] |: )(.{30,})$/u);
		if (parts) {
			title = parts[1].trim();
			notes = parts[2].trim();
		}
	}
	return {
		draft: {
			url,
			title,
			notes,
			tags: tags.length ? tags : undefined
		},
		folder: folder?.guid ?? ''
	};
}

/**
 * findByUrl returns the first bookmark with url, at any depth. URLs compare
 * as the browser writes them, so "https://A.example" finds "https://a.example/".
 */
export function findByUrl(bookmarks: Bookmark[], url: string): Bookmark | undefined {
	const canon = (u: string) => (URL.canParse(u) ? new URL(u).href : u);
	const want = canon(url.trim());
	for (const b of bookmarks) {
		if (b.url && canon(b.url) === want) return b;
		const found = findByUrl(b.children ?? [], url);
		if (found) return found;
	}
	return undefined;
}

/** findFolder returns the folder with key, at any depth, or undefined. */
export function findFolder(
	bookmarks: Bookmark[],
	key: string,
	parentKey = 'root'
): Bookmark | undefined {
	for (const [i, b] of bookmarks.entries()) {
		if (!isFolder(b)) continue;
		const k = bookmarkKey(b, parentKey, i);
		if (k === key) return b;
		const found = findFolder(b.children!, key, k);
		if (found) return found;
	}
	return undefined;
}

/** Term is one search word; a tag term (written "#word") searches the tags. */
export interface Term {
	re: RegExp;
	tag: boolean;
}

/**
 * parseQuery turns search input into one term per word. The search ignores
 * case unless the input mixes upper and lower case letters.
 */
export function parseQuery(input: string): Term[] {
	const caseSensitive = /\p{Lu}/u.test(input) && /\p{Ll}/u.test(input);
	return input
		.split(/\s+/)
		.filter(Boolean)
		.flatMap((w) => {
			const tag = w.startsWith('#');
			const text = tag ? w.slice(1) : w;
			if (!text) return []; // a lone "#"
			const re = new RegExp(
				text.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&'),
				caseSensitive ? 'gu' : 'giu'
			);
			return [{ re, tag }];
		});
}

/**
 * matches reports whether every term is found in b: a tag term in one of its
 * tags, any other term in its url, title or notes.
 */
export function matches(b: Bookmark, terms: Term[]): boolean {
	const fields = [b.url, b.title, b.notes].filter((f): f is string => !!f);
	return terms.every(({ re, tag }) =>
		(tag ? (b.tags ?? []) : fields).some((f) => f.search(re) >= 0)
	);
}

/**
 * filterBookmarks returns the bookmarks that match terms. A folder stays
 * with all its contents if it matches itself, else with its matching contents.
 */
export function filterBookmarks(bookmarks: Bookmark[], terms: Term[]): Bookmark[] {
	if (!terms.length) return bookmarks;
	return bookmarks.flatMap((b) => {
		if (matches(b, terms)) return [b];
		if (!isFolder(b)) return [];
		const children = filterBookmarks(b.children!, terms);
		return children.length ? [{ ...b, children }] : [];
	});
}

/** Part is a piece of text that a search term matched, or not. */
export interface Part {
	text: string;
	match: boolean;
}

/**
 * highlight splits text into matched and unmatched parts; overlapping matches
 * merge. Only tag terms apply to a tag, only the other terms to other text.
 */
export function highlight(text: string, terms: Term[], tag = false): Part[] {
	const hit = new Array<boolean>(text.length).fill(false);
	for (const t of terms) {
		if (t.tag !== tag) continue;
		for (const m of text.matchAll(t.re)) hit.fill(true, m.index, m.index + m[0].length);
	}
	const parts: Part[] = [];
	for (let i = 0; i < text.length;) {
		let j = i;
		while (j < text.length && hit[j] === hit[i]) j++;
		parts.push({ text: text.slice(i, j), match: hit[i] });
		i = j;
	}
	return parts;
}

/** links returns the bookmarks with a URL, at every depth. */
export function links(bookmarks: Bookmark[]): Bookmark[] {
	return bookmarks.flatMap((b) => [...(b.url ? [b] : []), ...links(b.children ?? [])]);
}

/**
 * openable returns url, or undefined for a script (javascript:), which would
 * run as part of Linkz. The server refuses to add one, but a file can hold it.
 */
export function openable(url: string): string | undefined {
	return URL.canParse(url) && new URL(url).protocol === 'javascript:' ? undefined : url;
}

/**
 * matchingUrls returns the URLs of the bookmarks that match terms on a page:
 * the Pinned page, the page of the folder with key folder, or else all bookmarks.
 */
export function matchingUrls(
	bookmarks: Bookmark[],
	terms: Term[],
	{ pinned = false, folder }: { pinned?: boolean; folder?: string } = {}
): string[] {
	if (!terms.length) return [];
	let scope = bookmarks;
	if (pinned) scope = pinnedBookmarks(bookmarks);
	else if (folder) scope = findFolder(bookmarks, folder)?.children ?? [];
	return links(filterBookmarks(scope, terms)).flatMap((b) => openable(b.url!) ?? []);
}

/**
 * usedTags returns the tags of bookmarks at every depth, sorted, each with
 * the number of bookmarks and folders that have it.
 */
export function usedTags(bookmarks: Bookmark[]): [tag: string, count: number][] {
	const counts = new Map<string, number>();
	const walk = (bs: Bookmark[]) =>
		bs.forEach((b) => {
			new Set(b.tags).forEach((t) => counts.set(t, (counts.get(t) ?? 0) + 1));
			walk(b.children ?? []);
		});
	walk(bookmarks);
	return [...counts].sort(([a], [b]) => a.localeCompare(b));
}

/**
 * addTag returns the search text with a "#tag" word appended, or text itself
 * if it already has that word. The tag is lowercased if it would otherwise
 * make a case-insensitive search case sensitive.
 */
export function addTag(text: string, tag: string): string {
	const words = text.split(/\s+/).filter(Boolean);
	const sensitive = (t: string) => parseQuery(t).some((term) => !term.re.flags.includes('i'));
	let word = `#${tag}`;
	if (!sensitive(text) && sensitive(`${text} ${word}`)) word = word.toLowerCase();
	if (words.some((w) => w.toLowerCase() === word.toLowerCase())) return text;
	return [...words, word].join(' ');
}

/** Config holds the config file settings the settings dialog changes; "" means unset. */
export interface Config {
	linkz_file: string;
	linkz_password: string;
	poll_interval: string;
	favicons: boolean;
	bindExtern: boolean;
	password: string;
	write_password: string;
}

/** Settings is what GET /settings answers. */
export interface Settings {
	/** path is the config file; it may not exist yet. */
	path: string;
	/** port the server runs on; changed only in the config file or with -port. */
	port: number;
	config: Config;
	/** overrides maps config keys to the command-line flag or argument that wins over them now. */
	overrides: Record<string, string>;
}

/** loadSettings fetches the config file settings; only users who may write get them. */
export async function loadSettings(fetchFn: typeof fetch = fetch): Promise<Settings> {
	const res = await fetchFn('/settings');
	const answer = (await res.json().catch(() => undefined)) as
		(Settings & { error?: string }) | undefined;
	if (!res.ok || !answer) {
		throw new Error(answer?.error ?? `loading /settings failed: ${res.status} ${res.statusText}`);
	}
	return answer;
}

/** saveSettings writes config to the config file and returns the settings then. */
export function saveSettings(config: Config, fetchFn: typeof fetch = fetch): Promise<Settings> {
	return post('/settings', config, fetchFn);
}
