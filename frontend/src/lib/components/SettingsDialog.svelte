<script lang="ts">
	import type { Snippet } from 'svelte';
	import { Dialog, Portal, Switch } from '@skeletonlabs/skeleton-svelte';
	import Icon from '@iconify/svelte';
	import settingsIcon from '@iconify-icons/lucide/settings';
	import eyeIcon from '@iconify-icons/lucide/eye';
	import eyeOffIcon from '@iconify-icons/lucide/eye-off';
	import warningIcon from '@iconify-icons/lucide/triangle-alert';
	import { pinnedTitles, toaster } from '#lib/data.svelte.ts';
	import { loadSettings, saveSettings, type Config, type Settings } from '#lib/linkz.ts';

	// Shows and changes the config file. Saving writes the file; the server
	// notices the change and restarts with it.
	let open = $state(false);
	let settings = $state<Settings>();
	let config = $state<Config>(emptyConfig());
	let error = $state('');
	let busy = $state(false);
	/** visible holds the password fields shown in plain text. */
	let visible = $state<Record<string, boolean>>({});
	const keepPassword = '$linkz$keep';

	function emptyConfig(): Config {
		return {
			linkz_file: '',
			linkz_password: '',
			poll_interval: '',
			favicons: true,
			bindExtern: false,
			password: '',
			write_password: ''
		};
	}

	function message(e: unknown): string {
		return e instanceof Error ? e.message : String(e);
	}

	async function load() {
		error = '';
		settings = undefined;
		visible = {};
		try {
			settings = await loadSettings();
			config = { ...settings.config };
		} catch (e) {
			error = message(e);
		}
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		busy = true;
		error = '';
		try {
			settings = await saveSettings(config);
			config = { ...settings.config };
			open = false;
			toaster.success({
				title: 'Settings saved',
				description: 'Linkz restarts with them within a few seconds.'
			});
		} catch (e) {
			error = message(e);
		} finally {
			busy = false;
		}
	}
</script>

{#snippet override(key: string)}
	{@const by = settings?.overrides[key]}
	{#if by}
		<p class="flex gap-1.5 text-xs text-warning-700-300">
			<Icon icon={warningIcon} class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
			<span>
				{#if key === 'linkz_file'}
					Linkz was started with the file <code class="code">{by}</code> on the command line, which overrules
					this setting. Saving changes the config file, but the file from the command line is used until
					Linkz is started without it.
				{:else}
					The command-line switch <code class="code">{by}</code> currently overrules this setting. Saving
					changes the config file, but the switch wins until Linkz is started without it.
				{/if}
			</span>
		</p>
	{/if}
{/snippet}

{#snippet secret(
	key: 'linkz_password' | 'password' | 'write_password',
	label: string,
	help: string
)}
	<label class="label">
		<span class="label-text">{label}</span>
		<div class="flex gap-2">
			<input
				class="input"
				type={visible[key] ? 'text' : 'password'}
				autocomplete="new-password"
				placeholder={config[key] === keepPassword
					? 'Leave blank to keep current password'
					: 'Not set'}
				value={config[key] === keepPassword ? '' : config[key]}
				oninput={(event) => {
					config[key] =
						event.currentTarget.value ||
						(settings?.config[key] === keepPassword ? keepPassword : '');
				}}
			/>
			{#if config[key] === keepPassword}
				<button type="button" class="btn preset-tonal btn-sm" onclick={() => (config[key] = '')}>
					Remove
				</button>
			{:else}
				<button
					type="button"
					class="btn-icon shrink-0 preset-tonal"
					aria-label={visible[key] ? `Hide ${label.toLowerCase()}` : `Show ${label.toLowerCase()}`}
					title={visible[key] ? 'Hide' : 'Show'}
					onclick={() => (visible[key] = !visible[key])}
				>
					<Icon icon={visible[key] ? eyeOffIcon : eyeIcon} class="size-4" aria-hidden="true" />
				</button>
			{/if}
		</div>
		<span class="text-xs text-surface-600-400">{help}</span>
	</label>
{/snippet}

{#snippet group(title: string, content: Snippet)}
	<fieldset class="card border border-surface-300-700 px-4 pt-2 pb-4">
		<legend class="px-2 font-semibold">{title}</legend>
		<div class="grid gap-x-8 gap-y-4 md:grid-cols-2">
			{@render content()}
		</div>
	</fieldset>
{/snippet}

<Dialog
	{open}
	onOpenChange={(e) => {
		open = e.open;
		if (e.open) load();
	}}
>
	<Dialog.Trigger class="btn-icon hover:preset-tonal" aria-label="Settings" title="Settings">
		<Icon icon={settingsIcon} class="size-5" aria-hidden="true" />
	</Dialog.Trigger>
	<Portal>
		<Dialog.Backdrop class="fixed inset-0 z-50 bg-surface-950/50" />
		<Dialog.Positioner class="fixed inset-0 z-50 flex items-center justify-center p-4">
			<Dialog.Content
				class="max-h-[90dvh] w-full max-w-lg overflow-y-auto card bg-surface-100-900 p-6 shadow-xl md:max-w-4xl"
			>
				<form class="space-y-4" onsubmit={save}>
					<Dialog.Title class="h4">Settings</Dialog.Title>

					{#if !settings}
						{#if error}
							<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
						{:else}
							<p class="text-sm text-surface-600-400" aria-busy="true">Loading…</p>
						{/if}
					{:else}
						<Dialog.Description class="space-y-1 text-sm text-surface-700-300">
							<span class="block">The settings are saved in the config file</span>
							<code
								class="block card preset-tonal p-2 text-xs break-all whitespace-normal select-all"
							>
								{settings.path}
							</code>
							<span class="block text-xs text-surface-600-400">
								Linkz restarts with saved settings within a few seconds. You can also edit the file
								by hand.
							</span>
						</Dialog.Description>

						{#snippet server()}
							<label class="label md:col-span-2">
								<span class="label-text">Linkz file</span>
								<input
									class="input"
									type="text"
									placeholder="~/bookmarks/linkz.json"
									spellcheck="false"
									bind:value={config.linkz_file}
								/>
								<span class="text-xs text-surface-600-400">
									The bookmarks file. A leading “~” stands for your home directory.
								</span>
								{@render override('linkz_file')}
							</label>
							<label class="label">
								<span class="label-text">Port</span>
								<input class="input" type="number" value={settings?.port} readonly disabled />
								<span class="text-xs text-surface-600-400">
									Change it in the config file (<code class="code">port</code>) or with the
									<code class="code">-port</code> switch.
								</span>
								{@render override('port')}
							</label>
							<label class="label">
								<span class="label-text">Check for changes every</span>
								<input
									class="input"
									type="text"
									placeholder="5s"
									spellcheck="false"
									bind:value={config.poll_interval}
								/>
								<span class="text-xs text-surface-600-400">
									How often Linkz looks for changes made by other programs, like “500ms”, “5s” or
									“1m”; “0” turns it off. Empty means 5s.
								</span>
							</label>
						{/snippet}
						{@render group('Server', server)}

						{#snippet security()}
							<div class="space-y-1 md:col-span-2">
								<Switch
									checked={config.bindExtern}
									onCheckedChange={(e) => (config.bindExtern = e.checked)}
								>
									<Switch.Control class="h-4 w-8">
										<Switch.Thumb />
									</Switch.Control>
									<Switch.Label class="text-sm">Allow access from other computers</Switch.Label>
									<Switch.HiddenInput />
								</Switch>
								<p class="text-xs text-surface-600-400">
									Turning this on allows direct HTTP access on your network. It does not open a port
									on your router. Direct HTTP connections are unencrypted.
								</p>
								<p class="text-sm">
									For mobile access, we recommend Pangolin. Turn this on if Pangolin connects to
									Linkz over your local network. Require sign-in on the public HTTPS address. No
									router port forwarding is needed.
									<a
										class="anchor"
										href="https://github.com/Khoulaiz/Linkz#mobile-access-over-https"
										target="_blank"
										rel="noreferrer"
									>
										Set up HTTPS for mobile access
									</a>
								</p>
								{#if config.bindExtern && !config.password}
									<p class="flex gap-1.5 text-xs text-warning-700-300">
										<Icon icon={warningIcon} class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
										<span>
											Anyone who can reach Linkz can read your bookmarks{config.write_password
												? '.'
												: ' and change them.'}
										</span>
									</p>
								{/if}
								{@render override('bindExtern')}
							</div>
							{@render secret(
								'password',
								'Password',
								'Use the name “read” to sign in. Without a password, everyone can read.'
							)}
							{@render secret(
								'write_password',
								'Write password',
								'Use the name “write” to edit bookmarks and settings. Without a write password, everyone who can read can also edit.'
							)}
							{@render secret(
								'linkz_password',
								'Linkz file password',
								'Encrypts the linkz file on disk. A lost password cannot be recovered.'
							)}
							<p class="flex gap-2 self-center card preset-tonal-warning p-2 text-xs" role="note">
								<Icon icon={warningIcon} class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
								<span>
									Setting or changing this password encrypts the linkz file with it. If you share
									the file with other Linkz servers through sync, they cannot read it any more until
									you set the same password there. Older copies and backups keep the old password.
								</span>
							</p>
						{/snippet}
						{@render group('Security', security)}

						{#snippet features()}
							<div class="space-y-1 md:col-span-2">
								<Switch
									checked={config.favicons}
									onCheckedChange={(e) => (config.favicons = e.checked)}
								>
									<Switch.Control class="h-4 w-8">
										<Switch.Thumb />
									</Switch.Control>
									<Switch.Label class="text-sm">Show site icons</Switch.Label>
									<Switch.HiddenInput />
								</Switch>
								<p class="text-xs text-surface-600-400">
									Linkz asks the bookmarked sites for their icons. Turned off, it never contacts
									them. Reload open pages after a change.
								</p>
							</div>
						{/snippet}
						{@render group('Features', features)}

						{#snippet browser()}
							<div class="space-y-1 md:col-span-2">
								<Switch
									checked={pinnedTitles.shown}
									onCheckedChange={(e) => pinnedTitles.show(e.checked)}
								>
									<Switch.Control class="h-4 w-8">
										<Switch.Thumb />
									</Switch.Control>
									<Switch.Label class="text-sm">Show titles of pinned bookmarks</Switch.Label>
									<Switch.HiddenInput />
								</Switch>
								<p class="text-xs text-surface-600-400">
									Shows the title next to the icon. Applies at once, without saving, and only in
									this browser.
								</p>
							</div>
						{/snippet}
						{@render group('This browser', browser)}
					{/if}

					{#if settings && error}
						<p class="card preset-tonal-error p-2 text-sm" role="alert">{error}</p>
					{/if}

					<footer class="flex justify-end gap-2">
						<Dialog.CloseTrigger type="button" class="btn preset-tonal">Cancel</Dialog.CloseTrigger>
						<button
							type="submit"
							class="btn preset-filled-primary-500"
							disabled={!settings || busy}
						>
							{busy ? 'Saving…' : 'Save'}
						</button>
					</footer>
				</form>
			</Dialog.Content>
		</Dialog.Positioner>
	</Portal>
</Dialog>
