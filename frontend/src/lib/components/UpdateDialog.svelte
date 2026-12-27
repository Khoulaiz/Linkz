<script lang="ts">
	import { Dialog, Portal } from '@skeletonlabs/skeleton-svelte';
	import { onMount } from 'svelte';
	import { load, store } from '#lib/appearance.ts';
	import { isNewer, latestRelease, releases, stableTag, type Release } from '#lib/updates.ts';
	import type { Access } from '#lib/linkz.ts';

	let {
		version,
		installation,
		open = $bindable(false)
	}: {
		version: string;
		installation: NonNullable<Access['installation']>;
		open: boolean;
	} = $props();

	const brew = 'brew upgrade --cask linkz';
	const autoKey = 'linkz-update-checks';
	const lastKey = 'linkz-last-update-check';
	const day = 86400000;
	const development = $derived(installation.kind === 'development');
	let automatic = $state(false);
	let latest = $state<Release>();
	let busy = $state(false);
	let error = $state('');
	let copyStatus = $state('');
	let checkedAt = 0;
	const available = $derived(latest && !development && isNewer(latest.tag, version));

	async function check() {
		if (busy) return;
		busy = true;
		error = '';
		checkedAt = Date.now();
		if (automatic) store(lastKey, JSON.stringify({ time: checkedAt, ...latest }));
		try {
			latest = await latestRelease(installation.archive);
			if (automatic) store(lastKey, JSON.stringify({ time: checkedAt, ...latest }));
		} catch (e) {
			error = e instanceof Error ? e.message : 'Could not reach GitHub.';
		} finally {
			busy = false;
		}
	}

	// New tabs share the last check. Record the attempt before fetching so an
	// offline browser won't retry on every new tab.
	let timer: ReturnType<typeof setTimeout>;
	function schedule() {
		clearTimeout(timer);
		automatic = load(autoKey) === 'true';
		if (!automatic || development) return;
		try {
			const cached = JSON.parse(load(lastKey) ?? 'null');
			if (
				Number.isSafeInteger(cached?.time) &&
				cached.time >= checkedAt &&
				cached.time <= Date.now()
			) {
				checkedAt = cached.time;
				if (typeof cached.tag === 'string' && stableTag.test(cached.tag)) {
					latest = {
						tag: cached.tag,
						archive: cached.archive === installation.archive ? installation.archive : undefined
					};
				}
			}
		} catch {
			// Ignore damaged browser storage.
		}
		if (Date.now() - checkedAt >= day) void check();
		timer = setTimeout(schedule, checkedAt + day - Date.now());
	}
	onMount(() => {
		schedule();
		return () => clearTimeout(timer);
	});

	async function copy() {
		try {
			await navigator.clipboard.writeText(brew);
			copyStatus = 'Copied';
		} catch {
			copyStatus = 'Select the command and copy it manually.';
		}
	}
</script>

<svelte:window
	onstorage={(e) => {
		if (e.key === autoKey || e.key === lastKey || e.key === null) schedule();
	}}
/>

<Dialog
	{open}
	onOpenChange={(e) => {
		open = e.open;
		copyStatus = '';
	}}
>
	<Dialog.Trigger
		class="inline-flex cursor-pointer items-center gap-1 text-xs hover:underline max-md:leading-none {available
			? 'font-semibold text-primary-700-300'
			: 'text-surface-600-400'}"
		title="Linkz {version} · Check for updates"
		aria-label={available
			? `Linkz ${latest?.tag} available. View update`
			: `Linkz ${version}. Check for updates`}
	>
		{version.split(' ')[0]}
		{#if available}<span class="badge preset-filled-primary-500">Update</span>{/if}
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content
				class="max-h-[90dvh] w-full max-w-md space-y-4 overflow-y-auto card bg-surface-100-900 p-6 shadow-xl"
			>
				<Dialog.Title class="h4">Linkz updates</Dialog.Title>
				<Dialog.Description class="text-sm">Installed version {version}</Dialog.Description>
				<div class="space-y-2 text-sm" role="status">
					{#if latest}
						<p class="font-semibold">
							{available
								? `Linkz ${latest.tag} is available`
								: development
									? `Latest release ${latest.tag}`
									: 'No newer stable release found.'}
						</p>
						<a class="anchor" href="{releases}/tag/{latest.tag}" target="_blank" rel="noreferrer">
							Release notes for {latest.tag}
						</a>
					{/if}
					{#if error}<p class="text-error-700-300" role="alert">
							Could not check for updates. {error}
						</p>{/if}
				</div>
				<div class="space-y-2 rounded-container bg-surface-200-800 p-4 text-sm">
					{#if installation.kind === 'homebrew'}
						<p>
							Homebrew manages this installation. Run this command in Terminal to upgrade Linkz.
						</p>
						<div class="flex flex-wrap items-center justify-between gap-2">
							<code class="select-all">{brew}</code>
							<button type="button" class="btn preset-tonal btn-sm" onclick={copy}>
								Copy command
							</button>
						</div>
						{#if copyStatus}<p role="status">{copyStatus}</p>{/if}
					{:else if development}
						<p>
							This is a development build. Update your source and rebuild with <code>
								task build
							</code>.
						</p>
					{:else if installation.kind === 'standalone'}
						<p>
							For a standalone installation, unpack the archive, stop Linkz, replace the executable
							and restart it.
						</p>
						{#if available && latest?.archive}
							<a
								class="btn preset-filled-primary-500 btn-sm"
								href="{releases}/download/{latest.tag}/{latest.archive}"
								rel="noreferrer"
							>
								Download {latest.archive}
							</a>
						{/if}
					{:else}
						<p>
							Use the same method you used to install Linkz, or ask your administrator to upgrade
							it.
						</p>
					{/if}
					<a class="block anchor" href={releases} target="_blank" rel="noreferrer">
						All releases on GitHub
					</a>
				</div>
				{#if !development}
					<label class="flex items-center gap-2 text-sm">
						<input
							type="checkbox"
							class="checkbox"
							checked={automatic}
							onchange={(e) => {
								if (e.currentTarget.checked && latest)
									store(lastKey, JSON.stringify({ time: checkedAt, ...latest }));
								store(autoKey, String(e.currentTarget.checked));
								schedule();
								e.currentTarget.checked = automatic;
								if (!automatic && load(autoKey) === null) error = 'Browser storage is unavailable.';
							}}
						/>
						Check GitHub daily in this browser
					</label>
				{/if}
				<p class="text-xs text-surface-600-400">
					Checks contact GitHub for public release information. Your bookmarks stay on this server.
					Nothing installs automatically.
				</p>
				<footer class="flex flex-wrap justify-end gap-2">
					<Dialog.CloseTrigger class="btn preset-tonal">Close</Dialog.CloseTrigger>
					<button
						type="button"
						class="btn preset-filled-primary-500"
						disabled={busy}
						onclick={check}
					>
						{busy ? 'Checking…' : 'Check for updates'}
					</button>
				</footer>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
