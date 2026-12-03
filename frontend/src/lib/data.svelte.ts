// The linkz file, loaded once in the browser and shared by all routes.
import { loadLinkz, parseQuery, type LinkzFile } from './linkz.ts';

class LinkzData {
	file = $state<LinkzFile>();
	error = $state<string>();
}

/** linkzData is filled by loadOnce; both fields stay unset while loading. */
export const linkzData = new LinkzData();

let started = false;

/** loadOnce fetches /data the first time it is called. */
export function loadOnce(): void {
	if (started) return;
	started = true;
	loadLinkz()
		.then((f) => (linkzData.file = f))
		.catch((e: unknown) => (linkzData.error = e instanceof Error ? e.message : String(e)));
}

class Search {
	/** query is the search input, set after the user stops typing. */
	query = $state('');
	patterns = $derived(parseQuery(this.query));
}

/** search filters the shown bookmarks; it lasts across routes. */
export const search = new Search();
