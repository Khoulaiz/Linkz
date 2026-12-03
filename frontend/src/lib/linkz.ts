// Types and helpers for the linkz file served by the Go server under /data.
// See internal/schema/linkz_file.json. created_at and updated_at are left
// out on purpose: the UI does not show them.

export interface Bookmark {
	guid?: string;
	title?: string;
	url?: string;
	notes?: string;
	tags?: string[];
	children?: Bookmark[];
}

export interface LinkzFile {
	bookmarks: Bookmark[];
}

/** isFolder reports whether b groups other bookmarks. */
export function isFolder(b: Bookmark): boolean {
	return (b.children?.length ?? 0) > 0;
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

/** loadLinkz fetches the linkz file from the server. */
export async function loadLinkz(fetchFn: typeof fetch = fetch): Promise<LinkzFile> {
	const res = await fetchFn('/data');
	if (!res.ok) {
		throw new Error(`loading /data failed: ${res.status} ${res.statusText}`);
	}
	return (await res.json()) as LinkzFile;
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
		if (children.length) node.children = children;
		return [node];
	});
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

/**
 * parseQuery turns search input into one pattern per word. The search ignores
 * case unless the input mixes upper and lower case letters.
 */
export function parseQuery(input: string): RegExp[] {
	const caseSensitive = /\p{Lu}/u.test(input) && /\p{Ll}/u.test(input);
	return input
		.split(/\s+/)
		.filter(Boolean)
		.map((w) => new RegExp(w.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&'), caseSensitive ? 'gu' : 'giu'));
}

/** matches reports whether every pattern is found in the url, title or notes of b. */
export function matches(b: Bookmark, patterns: RegExp[]): boolean {
	const fields = [b.url, b.title, b.notes].filter((f): f is string => !!f);
	return patterns.every((re) => fields.some((f) => f.search(re) >= 0));
}

/**
 * filterBookmarks returns the bookmarks that match patterns. A folder stays
 * with all its contents if it matches itself, else with its matching contents.
 */
export function filterBookmarks(bookmarks: Bookmark[], patterns: RegExp[]): Bookmark[] {
	if (!patterns.length) return bookmarks;
	return bookmarks.flatMap((b) => {
		if (matches(b, patterns)) return [b];
		if (!isFolder(b)) return [];
		const children = filterBookmarks(b.children!, patterns);
		return children.length ? [{ ...b, children }] : [];
	});
}

/** Part is a piece of text that a search pattern matched, or not. */
export interface Part {
	text: string;
	match: boolean;
}

/** highlight splits text into matched and unmatched parts; overlapping matches merge. */
export function highlight(text: string, patterns: RegExp[]): Part[] {
	const hit = new Array<boolean>(text.length).fill(false);
	for (const re of patterns) {
		for (const m of text.matchAll(re)) hit.fill(true, m.index, m.index + m[0].length);
	}
	const parts: Part[] = [];
	for (let i = 0; i < text.length; ) {
		let j = i;
		while (j < text.length && hit[j] === hit[i]) j++;
		parts.push({ text: text.slice(i, j), match: hit[i] });
		i = j;
	}
	return parts;
}
