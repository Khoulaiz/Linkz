import { describe, expect, it } from 'vitest';
import { isNewer, latestRelease } from './updates.ts';

describe('release checks', () => {
	it.each([
		['v0.10.0', '0.9.9 (abc)', true],
		['v1.0.0', 'v1.0.0', false],
		['v1.0.0', '1.0.0-rc.1', true],
		['v1.0.0', '1.0.1', false],
		['v1.0.0', 'dev', false],
		['v1.1.0-beta', '1.0.0', false]
	])('compares %s with %s', (tag, installed, expected) => {
		expect(isNewer(tag, installed)).toBe(expected);
	});

	it('matches only the expected archive, without sending cookies or the page URL', async () => {
		const archive = 'Linkz_Linux_arm64.tar.gz';
		const fetchFn = async (url: RequestInfo | URL, options?: RequestInit) => {
			expect(url).toBe('https://api.github.com/repos/Khoulaiz/Linkz/releases/latest');
			expect(options).toMatchObject({ credentials: 'omit', referrerPolicy: 'no-referrer' });
			return Response.json({
				tag_name: 'v1.2.3',
				assets: [{ name: archive, browser_download_url: 'https://other.example' }]
			});
		};
		await expect(latestRelease(archive, fetchFn)).resolves.toEqual({ tag: 'v1.2.3', archive });
		await expect(latestRelease('Linkz_Windows_arm64.zip', fetchFn)).resolves.toEqual({
			tag: 'v1.2.3'
		});
	});

	it.each([{ draft: true }, { prerelease: true }, { tag_name: '../../other' }])(
		'rejects invalid release %j',
		async (fields) => {
			await expect(
				latestRelease(undefined, async () => Response.json({ tag_name: 'v1.0.0', ...fields }))
			).rejects.toThrow('stable');
		}
	);

	it('reports a rate limit', async () => {
		await expect(
			latestRelease(undefined, async () => new Response(null, { status: 403 }))
		).rejects.toThrow('403');
	});
});
