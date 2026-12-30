// The linkz file, loaded once in the browser and shared by all routes.
import { createToaster } from '@skeletonlabs/skeleton-svelte';
import { currentMode, load, store, type Mode } from './appearance.ts';
import {
	addTag,
	loadAccess,
	loadLinkz,
	moveBookmark,
	parseQuery,
	sortModes,
	type Access,
	type Bookmark,
	type Draft,
	type LinkzFile,
	type SortMode
} from './linkz.ts';

class LinkzData {
	file = $state<LinkzFile>();
	error = $state<string>();
	access = $state<Access>();
	version = $derived(this.access?.version);
	upgradeRequired = $derived(
		this.access && (this.file?.minWriterVersion ?? 1) > this.access.writerVersion
	);
	write = $derived(this.access?.write && !this.upgradeRequired);
}

/** linkzData is filled by loadOnce; both fields stay unset while loading. */
export const linkzData = new LinkzData();

/** toaster shows messages in the corner of the page; the layout renders it. */
export const toaster = createToaster({ placement: 'bottom-end' });

/** warningId is the toast for the server's warning about the linkz file. */
const warningId = 'linkz-file';

let started = false;

let reloads = 0;

function reload(): void {
	// Only the latest reload counts: an earlier one may be answered later.
	const n = ++reloads;
	loadLinkz()
		.then((f) => {
			if (n !== reloads) return;
			linkzData.file = f;
			linkzData.error = undefined;
		})
		.catch((e: unknown) => {
			if (n === reloads) linkzData.error = e instanceof Error ? e.message : String(e);
		});
}

/**
 * listen follows the server's events on the linkz file (see GET /events):
 * "reload" loads the file again and ends a warning, "warning" shows a toast. The browser
 * reconnects by itself; the file is loaded again then, as it may have
 * changed meanwhile.
 *
 * A hidden page does not listen: browsers allow only about six connections
 * to a server, so more open tabs than that would block each other.
 */
function listen(): void {
	let events: EventSource | undefined;
	/** missed tells that the file may have changed while nothing listened. */
	let missed = document.hidden;
	function follow() {
		if (document.hidden) {
			events?.close();
			events = undefined;
			return;
		}
		if (events) return;
		events = new EventSource('/events');
		// Not dismiss: while a toast fades out, a new one with its id is lost.
		const endWarning = () => toaster.remove(warningId);
		events.addEventListener('open', () => {
			endWarning(); // the server repeats one that still applies
			if (missed) reload();
			missed = true;
		});
		events.addEventListener('reload', () => {
			endWarning();
			reload();
		});
		events.addEventListener('warning', (e) => {
			const { message } = JSON.parse((e as MessageEvent<string>).data) as { message: string };
			// Stays until the file is fixed, or the user closes it.
			// The id keeps the server's repeat after a reconnect from adding another.
			toaster.warning({
				id: warningId,
				title: 'Linkz file',
				description: message,
				duration: Infinity
			});
		});
	}
	document.addEventListener('visibilitychange', follow);
	follow();
}

/** loadOnce fetches /data the first time it is called and follows changes to it. */
export function loadOnce(): void {
	if (started) return;
	started = true;
	reload();
	listen();
	// Without an answer the UI stays read-only, which is safe.
	loadAccess()
		.then((a) => {
			linkzData.access = a;
		})
		.catch((e: unknown) => console.error(e));
}

class Search {
	/** text is what the search field shows. */
	text = $state('');
	/** query is the search text in effect, set after the user stops typing. */
	query = $state('');
	terms = $derived(parseQuery(this.query));
	/** focusField puts the cursor into the search field; the field sets it. */
	focusField = () => {};

	/** addTag adds "#tag" to the search and applies it at once. */
	addTag(tag: string): void {
		this.text = addTag(this.text, tag);
		this.query = this.text;
		this.focusField();
	}

	/** setTag replaces the search with "#tag" and applies it at once. */
	setTag(tag: string): void {
		this.text = this.query = `#${tag}`;
		this.focusField();
	}
}

/** search filters the shown bookmarks; it lasts across routes. */
export const search = new Search();

const sortKey = 'linkz-sort';

class Sorting {
	/** mode is the order of the cards, remembered in the browser. */
	mode = $state<SortMode>(Sorting.stored());

	private static stored(): SortMode {
		const saved = load(sortKey);
		return sortModes.find((mode) => mode === saved) ?? sortModes[0];
	}

	/** next switches to the following sort mode. */
	next(): void {
		this.mode = sortModes[(sortModes.indexOf(this.mode) + 1) % sortModes.length];
		store(sortKey, this.mode);
	}
}

/** sorting orders the cards in every view. */
export const sorting = new Sorting();

const pinnedTitlesKey = 'linkz-pinned-titles';

class PinnedTitles {
	/** shown tells whether the pinned toolbar shows titles next to the icons, remembered in the browser. */
	shown = $state(load(pinnedTitlesKey) === 'true');

	/** show turns the titles on or off. */
	show(shown: boolean): void {
		this.shown = shown;
		store(pinnedTitlesKey, String(shown));
	}
}

/** pinnedTitles is a setting of this browser; the server does not know it. */
export const pinnedTitles = new PinnedTitles();

class Appearance {
	/** mode is the light or dark mode in effect; AppearanceControls changes it. */
	mode = $state<Mode>(typeof document === 'undefined' ? 'light' : currentMode());
}

/** appearance tells which icons fit the page. */
export const appearance = new Appearance();

class Drag {
	/** guid is the bookmark being dragged, if any. */
	guid = $state<string>();
}

/** drag tells drop targets that a card is being dragged. */
export const drag = new Drag();

class Editing {
	/** bookmark is the bookmark or folder in the edit dialog. */
	bookmark = $state<Bookmark>();
	/** parent is the GUID of the folder that gets a new folder or link, "" for the top level. */
	parent = $state<string>();
	/** kind is what is created in parent. */
	kind = $state<'folder' | 'link'>('folder');
	/** returnFocus gets the focus back when the dialog closes. */
	returnFocus = $state<HTMLElement>();

	/** open edits bookmark. */
	open(bookmark: Bookmark, returnFocus: HTMLElement, notice?: string): void {
		this.returnFocus = returnFocus;
		this.notice = notice;
		this.draft = undefined;
		this.parent = undefined;
		this.bookmark = { ...bookmark, tags: bookmark.tags?.slice() };
	}

	/** draft fills in the new link, e.g. from a dropped link or /ui/new. */
	draft = $state<Draft>();
	/** notice is shown at the top of the dialog, e.g. why it edits instead of adding. */
	notice = $state<string>();

	/** create asks for a new folder or link in the folder with GUID parent, "" for the top level. */
	create(
		parent: string,
		returnFocus: HTMLElement,
		kind: 'folder' | 'link' = 'folder',
		draft?: Draft
	): void {
		this.returnFocus = returnFocus;
		this.bookmark = undefined;
		this.notice = undefined;
		this.draft = draft;
		this.kind = kind;
		this.parent = parent;
	}

	close(): void {
		this.draft = this.notice = undefined;
		this.bookmark = undefined;
		this.parent = undefined;
	}
}

/** editing tells the edit dialog (see EditDialog) what to edit or create; it is open while either is set. */
export const editing = new Editing();

/** moveTo moves the bookmark with guid into folder ("" for the top level). */
export async function moveTo(guid: string, folder: string): Promise<void> {
	linkzData.file = await moveBookmark(guid, folder);
}
