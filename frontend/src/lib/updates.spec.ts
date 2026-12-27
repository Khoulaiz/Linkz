import { describe, expect, it } from 'vitest';
import { isNewer, latestRelease, upgradeInstallation, upgradeLinkz } from './updates.ts';

describe('upgrade controls', () => {
	it.each([
		['localhost', true, false, true],
		['server', true, false, false],
		['server', true, true, true],
		['linkz.example.org', true, true, true],
		['linkz.example.org', false, true, false]
	] as const)('checks %s, write=%s, remote=%s', (hostname, write, remoteUpdates, visible) => {
		const installation = { kind: 'standalone' as const, remoteUpdates };
		const access = { version: '1.0.5', writerVersion: 1, write, installation };
		expect(upgradeInstallation(access, hostname)).toEqual(visible ? installation : undefined);
	});
});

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

describe('Linkz upgrades', () => {
	it('checks the restarted server without repeating a disconnected POST', async () => {
		const requests: string[] = [];
		const result = await upgradeLinkz('0.7.0 (abc)', 'v0.7.1', async (url, options) => {
			requests.push(String(url));
			if (url === '/upgrade') {
				expect(options).toMatchObject({
					method: 'POST',
					headers: { 'X-Linkz-Upgrade': '1', 'X-Linkz-Release': 'v0.7.1' }
				});
				throw new TypeError('Connection closed');
			}
			return Response.json({ version: '0.7.1 (def)' });
		});
		expect(requests).toEqual(['/upgrade', '/access']);
		expect(result).toBe('v0.7.1');
	});

	it('does not claim success if the running version is unchanged', async () => {
		await expect(
			upgradeLinkz('0.7.1', 'v0.7.2', async () => Response.json({ version: '0.7.1' }))
		).rejects.toThrow('restart Linkz');
	});

	it('requires the requested release or newer', async () => {
		await expect(
			upgradeLinkz('1.0.0', 'v1.0.2', async () => Response.json({ version: '1.0.1' }))
		).rejects.toThrow('restart Linkz');
	});

	it('reports conflicts from another tab', async () => {
		await expect(
			upgradeLinkz('0.7.0', 'v0.7.1', async () =>
				Response.json({ error: 'Already running' }, { status: 409 })
			)
		).rejects.toThrow('Already running');
	});
});

it.each([
	[undefined, 'q1ke1v5KtEofNbfCP6ZvQgGcoav7KWZ_vuIIOIVB5NQ'],
	['ABCDEFGH23456789', 'mnhQDSmDQF6WQgJZv_8117tqYmNiVnyPXxXyEIUj93g']
] as const)(
	'sends a fresh admin proof only to the upgrade endpoint (salt %s)',
	async (adminSalt, expected) => {
		const requests: string[] = [];
		const result = await upgradeLinkz(
			'1.2.2',
			'v1.2.3',
			async (url, options) => {
				requests.push(String(url));
				expect(JSON.stringify(options)).not.toContain('test-ä');
				if (url === '/upgrade') {
					expect(options?.headers).toMatchObject({
						'X-Linkz-Challenge': 'example-challenge',
						'X-Linkz-Proof': expected
					});
					return new Response(null, { status: 202 });
				}
				expect(options?.headers).toBeUndefined();
				return Response.json({
					version: '1.2.3',
					installation: { adminChallenge: 'example-challenge', adminSalt }
				});
			},
			'test-ä'
		);
		expect(requests).toEqual(['/access', '/upgrade', '/access']);
		expect(result).toBe('v1.2.3');
	}
);
