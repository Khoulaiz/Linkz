import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { defaultTheme, setMode, setTheme, storedTheme, themes } from './appearance.ts';

describe('themes', () => {
	it('are all the themes Skeleton ships', () => {
		// Lazy glob: only the file names are used, nothing is loaded.
		const files = Object.keys(
			import.meta.glob('/node_modules/@skeletonlabs/skeleton/src/themes/*.css')
		);
		const shipped = files.map((f) => f.replace(/^.*\/(.+)\.css$/, '$1')).sort();

		expect([...themes]).toEqual(shipped);
	});
});

describe('theme per mode', () => {
	let storage: Map<string, string>;
	let dataset: Record<string, string>;

	beforeEach(() => {
		storage = new Map();
		dataset = {};
		vi.stubGlobal('localStorage', {
			getItem: (k: string) => storage.get(k) ?? null,
			setItem: (k: string, v: string) => storage.set(k, v)
		});
		vi.stubGlobal('document', { documentElement: { dataset } });
	});

	afterEach(() => {
		vi.unstubAllGlobals();
	});

	it('uses the default theme when nothing is stored', () => {
		expect(setMode('dark')).toBe(defaultTheme);
		expect(dataset).toEqual({ mode: 'dark', theme: defaultTheme });
		expect(storage.get('linkz-mode')).toBe('dark');
	});

	it('remembers a theme for each mode', () => {
		setTheme('dark', 'dracula');
		setTheme('light', 'mint');

		expect(setMode('dark')).toBe('dracula');
		expect(dataset.theme).toBe('dracula');
		expect(setMode('light')).toBe('mint');
		expect(dataset.theme).toBe('mint');
	});

	it('ignores unknown stored themes', () => {
		storage.set('linkz-theme-light', 'gone');

		expect(storedTheme('light')).toBe(defaultTheme);
	});

	it('works when storage is blocked', () => {
		vi.stubGlobal('localStorage', {
			getItem: () => {
				throw new Error('blocked');
			},
			setItem: () => {
				throw new Error('blocked');
			}
		});

		setTheme('light', 'vox');
		expect(dataset.theme).toBe('vox');
		expect(setMode('light')).toBe(defaultTheme);
	});
});
