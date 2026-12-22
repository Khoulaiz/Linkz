// Light/dark mode and Skeleton theme. Both live on <html> (data-mode and
// data-theme); an inline script in app.html applies the stored values before
// the first paint to avoid a flash. Each mode remembers its own theme.

export type Mode = 'light' | 'dark';

/** themes are the Skeleton themes imported in routes/layout.css. */
export const themes = [
	'catppuccin',
	'cerberus',
	'concord',
	'crimson',
	'dracula',
	'fennec',
	'hamlindigo',
	'legacy',
	'mint',
	'modern',
	'mona',
	'nosh',
	'nouveau',
	'pine',
	'reign',
	'rocket',
	'rose',
	'rosepine',
	'sahara',
	'seafoam',
	'terminus',
	'vintage',
	'vox',
	'wintry'
] as const;

export type Theme = (typeof themes)[number];

export const defaultTheme: Theme = 'cerberus';

// Keep these keys in sync with the inline script in app.html.
const modeKey = 'linkz-mode';
const themeKey = (mode: Mode) => `linkz-theme-${mode}`;

function isTheme(name: string | null | undefined): name is Theme {
	return themes.includes(name as Theme);
}

/** load returns the value remembered in the browser under key, or null. */
export function load(key: string): string | null {
	try {
		return localStorage.getItem(key);
	} catch {
		return null; // Storage can be blocked (private mode).
	}
}

/** store remembers value in the browser under key. */
export function store(key: string, value: string): void {
	try {
		localStorage.setItem(key, value);
	} catch {
		// Storage can be blocked (private mode); the value then lasts for this page only.
	}
}

/** currentMode returns the mode set on the document. */
export function currentMode(): Mode {
	return document.documentElement.dataset.mode === 'dark' ? 'dark' : 'light';
}

/** storedTheme returns the theme remembered for mode, or the default. */
export function storedTheme(mode: Mode): Theme {
	const name = load(themeKey(mode));
	return isTheme(name) ? name : defaultTheme;
}

/** syncFavicon updates the SVG tab icon to match the active theme colors. */
export function syncFavicon(): void {
	if (typeof getComputedStyle !== 'function' || !document.querySelector) return;
	const link = document.querySelector<HTMLLinkElement>('link[rel="icon"][type="image/svg+xml"]');
	const logo = document.querySelector<SVGSVGElement>('[data-linkz-logo]');
	if (!link || !logo) return;

	const rect = logo.querySelector('rect');
	const fgPath = logo.querySelector('path[data-fg]');
	if (!rect || !fgPath) return;

	const bg = getComputedStyle(rect).fill;
	const fg = getComputedStyle(fgPath).fill;
	if (!bg || !fg) return;

	const clone = logo.cloneNode(true) as SVGSVGElement;
	clone.removeAttribute('class');
	clone.removeAttribute('aria-hidden');
	clone.removeAttribute('data-linkz-logo');
	clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');
	clone.setAttribute('width', '64');
	clone.setAttribute('height', '64');
	clone.querySelector('rect')?.setAttribute('fill', bg);
	clone.querySelectorAll('path').forEach((p) => {
		p.setAttribute('fill', fg);
		p.removeAttribute('data-fg');
	});
	link.href = `data:image/svg+xml,${encodeURIComponent(new XMLSerializer().serializeToString(clone))}`;
}

/** setMode applies mode with its remembered theme and stores the mode. */
export function setMode(mode: Mode): Theme {
	const theme = storedTheme(mode);
	document.documentElement.dataset.mode = mode;
	document.documentElement.dataset.theme = theme;
	store(modeKey, mode);
	syncFavicon();
	return theme;
}

/** setTheme applies theme and remembers it for mode. */
export function setTheme(mode: Mode, theme: Theme): void {
	document.documentElement.dataset.theme = theme;
	store(themeKey(mode), theme);
	syncFavicon();
}
