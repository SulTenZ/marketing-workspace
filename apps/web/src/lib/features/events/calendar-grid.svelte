<script lang="ts">
	import { onMount, untrack } from 'svelte';
	import { Calendar, type DayCellInfo, type DayHeaderInfo, type EventInput } from 'fullcalendar';
	import classicTheme from 'fullcalendar/themes/classic';
	import dayGrid from 'fullcalendar/daygrid';
	import timeGrid from 'fullcalendar/timegrid';
	import interaction from 'fullcalendar/interaction';
	import indonesian from 'fullcalendar/locales/id';
	import 'fullcalendar/skeleton.css';
	import 'fullcalendar/themes/classic/theme.css';
	import 'fullcalendar/themes/classic/palette.css';
	import { toInputs } from '#lib/features/tasks/deadline.js';
	import { categoryColor, categoryLabel, hijriMonth } from './events.js';
	import type { CalendarItem, HijriDate } from './events.js';

	let {
		view,
		date,
		items,
		hijri,
		onpick,
		onopen
	}: {
		view: 'month' | 'week';
		date: string;
		items: CalendarItem[];
		hijri: HijriDate[];
		onpick: (date: string, time: string) => void;
		onopen: (url: string) => void;
	} = $props();

	const clock = { hour: '2-digit', minute: '2-digit' } as const;
	let element: HTMLElement;
	let calendar = $state.raw<Calendar>();
	const viewName = (wanted: typeof view) => (wanted === 'week' ? 'timeGridWeek' : 'dayGridMonth');

	function toEvent(item: CalendarItem): EventInput {
		const late = item.is_overdue ? ' (terlambat)' : item.status === 'done' ? ' (selesai)' : '';
		return {
			id: item.id,
			title: `${item.source_type === 'task' ? 'Tenggat: ' : ''}${item.title}${late}`,
			start: item.start,
			end: item.end ?? undefined,
			allDay: item.all_day,
			url: item.url,
			color: categoryColor[item.category],
			className: item.status === 'done' ? 'opacity-60' : '',
			extendedProps: { hint: `${categoryLabel[item.category]} · ${item.pic.display_name}` }
		};
	}

	/** Angka Masehi utama dan tanggal Hijriyah kecil di bawahnya. */
	function dayLabel(kind: 'cell' | 'header', dates: HijriDate[]) {
		const known = new Map(dates.map((each) => [each.gregorian_date, each]));
		return ({ date, text, view, isNarrow }: DayCellInfo | DayHeaderInfo) => {
			const main = document.createElement('span');
			main.textContent = text;
			// Kepala kolom bulan adalah nama hari, bukan satu tanggal.
			const found =
				(kind === 'cell') === (view.type === 'dayGridMonth') &&
				known.get(toInputs({ due_at: date.toISOString() }).date);
			if (!found || !text) return { domNodes: [main] };
			const small = document.createElement('span');
			small.className = 'hijri';
			small.textContent =
				found.hijri_day === 1 && !isNarrow ? `1 ${hijriMonth(found)}` : String(found.hijri_day);
			small.title = `${found.hijri_day} ${hijriMonth(found)} ${found.hijri_year} H${found.is_estimate ? ' (perkiraan)' : ''}`;
			return { domNodes: [main, small] };
		};
	}

	onMount(() => {
		const created = new Calendar(element, {
			plugins: [classicTheme, dayGrid, timeGrid, interaction],
			locale: indonesian,
			timeZone: 'Asia/Makassar',
			firstDay: 1,
			initialView: viewName(view),
			initialDate: date,
			headerToolbar: false,
			eventTimeFormat: clock,
			slotHeaderFormat: clock,
			dayMaxEvents: 4,
			scrollTime: '07:00:00',
			dateClick: ({ dateStr }) => onpick(dateStr.slice(0, 10), dateStr.slice(11, 16)),
			eventClick: ({ event, jsEvent }) => {
				if (jsEvent.metaKey || jsEvent.ctrlKey || jsEvent.shiftKey) return;
				jsEvent.preventDefault();
				onopen(event.url);
			},
			eventDidMount: ({ el, event }) => {
				el.title = `${event.title} · ${event.extendedProps.hint}`;
			}
		});
		created.render();
		calendar = created;
		return () => created.destroy();
	});

	$effect(() => {
		// Tampilan minggu digulir di dalam, mulai dari jam kerja.
		calendar?.setOption('height', view === 'week' ? 640 : 'auto');
		calendar?.changeView(viewName(view), date);
	});
	$effect(() => {
		const events = items.map(toEvent);
		untrack(() => calendar?.setOption('events', events));
	});
	$effect(() => {
		calendar?.setOption('dayCellTopContent', dayLabel('cell', hijri));
		calendar?.setOption('dayHeaderContent', dayLabel('header', hijri));
	});
</script>

<div bind:this={element}></div>

<style>
	div :global(.hijri) {
		margin-inline-start: 0.35em;
		font-size: 0.75em;
		font-weight: 400;
		color: var(--muted-foreground);
	}
</style>
