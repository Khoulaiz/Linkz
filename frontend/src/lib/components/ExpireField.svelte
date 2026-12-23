<script lang="ts">
	import { DatePicker, Portal, parseDate } from '@skeletonlabs/skeleton-svelte';
	import Icon from '@iconify/svelte';
	import calendarIcon from '@iconify-icons/lucide/calendar';
	import chevronLeftIcon from '@iconify-icons/lucide/chevron-left';
	import chevronRightIcon from '@iconify-icons/lucide/chevron-right';
	import { dayIn, daysUntil, localDay, maxExpireDays } from '#lib/linkz.ts';

	// Sets until when a bookmark is kept, by a number of days or by a date;
	// each field follows the other.
	let {
		/** date is a day like "2027-01-31", "" for none. */
		date = $bindable()
	}: { date: string } = $props();

	const days = $derived(date ? daysUntil(date) : undefined);
	/** over tells that date is not in the future; the fields are then empty, as they only take later days. */
	const over = $derived(days !== undefined && days < 1);
</script>

<div class="space-y-1">
	<!-- Two columns, so the row ends where the other fields do. -->
	<div class="grid grid-cols-[2fr_3fr] gap-4 sm:grid-cols-2">
		<label class="label">
			<span class="label-text">Expires in days</span>
			<input
				class="input"
				type="number"
				min="1"
				max={maxExpireDays}
				step="1"
				placeholder={over ? '' : 'Never'}
				value={over ? '' : days}
				oninput={(e) => (date = dayIn(e.currentTarget.valueAsNumber))}
			/>
		</label>
		<DatePicker
			class="gap-1"
			value={date && !over ? [parseDate(date)] : []}
			onValueChange={(e) => (date = e.value[0]?.toString() ?? '')}
			min={parseDate(dayIn(1))}
			max={parseDate(dayIn(maxExpireDays))}
			minView="day"
			maxView="day"
			locale={navigator.language}
			positioning={{ placement: 'bottom-end' }}
		>
			<div class="flex items-center justify-between">
				<DatePicker.Label class="label-text">Expires on</DatePicker.Label>
				{#if date}
					<button
						type="button"
						class="text-xs text-primary-700-300 hover:underline"
						aria-label="Remove the expiration"
						onclick={() => (date = '')}
					>
						Remove
					</button>
				{/if}
			</div>
			<DatePicker.Control>
				<DatePicker.Input placeholder={over ? '' : 'Never'} />
				<DatePicker.Trigger title="Pick a date">
					<Icon icon={calendarIcon} aria-hidden="true" />
				</DatePicker.Trigger>
			</DatePicker.Control>
			<!-- z-[60]: above the dialog. -->
			<Portal>
				<DatePicker.Positioner class="z-[60]">
					<DatePicker.Content class="shadow-xl">
						<DatePicker.View view="day">
							<DatePicker.Context>
								{#snippet children(picker)}
									<DatePicker.ViewControl class="items-center">
										<DatePicker.PrevTrigger>
											<Icon icon={chevronLeftIcon} aria-hidden="true" />
										</DatePicker.PrevTrigger>
										<DatePicker.RangeText class="text-sm font-semibold" />
										<DatePicker.NextTrigger>
											<Icon icon={chevronRightIcon} aria-hidden="true" />
										</DatePicker.NextTrigger>
									</DatePicker.ViewControl>
									<DatePicker.Table>
										<DatePicker.TableHead>
											<DatePicker.TableRow>
												{#each picker().weekDays as day (day.long)}
													<DatePicker.TableHeader aria-label={day.long}>
														{day.short}
													</DatePicker.TableHeader>
												{/each}
											</DatePicker.TableRow>
										</DatePicker.TableHead>
										<DatePicker.TableBody>
											{#each picker().weeks as week (week[0].toString())}
												<DatePicker.TableRow>
													{#each week as day (day.toString())}
														<DatePicker.TableCell value={day}>
															<DatePicker.TableCellTrigger>{day.day}</DatePicker.TableCellTrigger>
														</DatePicker.TableCell>
													{/each}
												</DatePicker.TableRow>
											{/each}
										</DatePicker.TableBody>
									</DatePicker.Table>
								{/snippet}
							</DatePicker.Context>
						</DatePicker.View>
					</DatePicker.Content>
				</DatePicker.Positioner>
			</Portal>
		</DatePicker>
	</div>
	{#if over}
		<p class="text-xs text-warning-700-300">
			{days === 0 ? 'This bookmark expires today.' : `This bookmark expired on ${localDay(date)}.`}
		</p>
	{/if}
</div>
