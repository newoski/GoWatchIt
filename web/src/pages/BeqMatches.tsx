import { Fragment, useEffect, useMemo, useState } from 'react';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { Card, CardContent } from '../components/ui/card';
import { Button } from '../components/ui/button';
import { Badge } from '../components/ui/badge';
import { useToast } from '../components/providers/toast';
import { beqApi, entryLabel, type BeqEntry, type BeqMatch, type Classification, type ScanStatus } from '../types/beq';

const FILTERS = ['All', 'Loads', 'Held', 'No match', 'Overridden'] as const;
type Filter = (typeof FILTERS)[number];

function statusVariant(s: string): 'default' | 'secondary' | 'destructive' | 'outline' {
    switch (s) {
        case 'Loads': return 'default';
        case 'Held': return 'destructive';
        case 'Overridden': return 'secondary';
        default: return 'outline';
    }
}

function overrideMode(m: BeqMatch): string {
    return m.override?.Mode || '';
}

export default function BeqMatches() {
    const { addToast } = useToast();
    const [matches, setMatches] = useState<BeqMatch[]>([]);
    const [scan, setScan] = useState<ScanStatus | null>(null);
    const [filter, setFilter] = useState<Filter>('All');
    const [search, setSearch] = useState('');
    const [open, setOpen] = useState<string | null>(null);
    const [testPath, setTestPath] = useState('');
    const [testTitle, setTestTitle] = useState('');
    const [tested, setTested] = useState<Classification | null>(null);
    // "Find a BEQ": a catalogue search, to pin a BEQ that didn't match this title on its own
    const [findText, setFindText] = useState('');
    const [found, setFound] = useState<BeqEntry[] | null>(null);
    const [finding, setFinding] = useState(false);

    const checkFile = async () => {
        try {
            const q = new URLSearchParams({ path: testPath, title: testTitle });
            setTested(await beqApi<Classification>(`/classify?${q.toString()}`));
        } catch (e) {
            addToast({ title: 'Check a file', description: (e as Error).message, variant: 'destructive' });
        }
    };

    const load = async () => {
        try {
            setMatches(await beqApi<BeqMatch[]>('/matches'));
            setScan(await beqApi<ScanStatus>('/scan'));
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };

    useEffect(() => { load(); }, []);

    // poll while a scan runs
    useEffect(() => {
        if (!scan?.running) return;
        const id = setInterval(load, 3000);
        return () => clearInterval(id);
    }, [scan?.running]);

    const startScan = async () => {
        try {
            setScan(await beqApi<ScanStatus>('/scan', { method: 'POST' }));
        } catch (e) {
            addToast({ title: 'Scan', description: (e as Error).message, variant: 'destructive' });
        }
    };

    const findBeq = async () => {
        setFinding(true);
        try {
            setFound(await beqApi<BeqEntry[]>(`/search?text=${encodeURIComponent(findText.trim())}`));
        } catch (e) {
            addToast({ title: 'Find a BEQ', description: (e as Error).message, variant: 'destructive' });
        } finally {
            setFinding(false);
        }
    };

    const setOverride = async (m: BeqMatch, mode: string, entryId = '', picked?: BeqEntry) => {
        const entry = picked || (m.candidates || []).find(c => c.Entry.id === entryId)?.Entry;
        if (mode === 'pin' && !entry) return;
        if (mode === 'pin' && entry && m.subject.file.Codec && !(entry.audioTypes || []).includes(m.subject.file.Codec)) {
            if (!window.confirm(`This BEQ was made for ${entry.audioTypes.join('/')}; your track is ${m.subject.file.Codec}. Use it anyway?`)) return;
        }
        try {
            await beqApi('/override', {
                method: 'POST',
                body: JSON.stringify({
                    titleKey: m.subject.titleKey, mode, entryId: entry?.id || '', digest: entry?.digest || '',
                    title: m.subject.title, label: entry ? entryLabel(entry) : '', entryTitle: entry?.title || '',
                }),
            });
            addToast({ title: 'Saved', description: `${m.subject.title}: ${mode === 'pin' ? `always use ${entry ? entryLabel(entry) : 'this BEQ'}` : mode === 'never' ? 'never load a BEQ' : 'GoWatchIt picks'}` });
            setTimeout(load, 1500);
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };

    const shown = useMemo(() => {
        const q = search.trim().toLowerCase();
        return matches.filter(m => {
            const st = m.status === 'Never' ? 'Overridden' : m.status;
            if (filter !== 'All' && st !== filter) return false;
            if (!q) return true;
            return m.subject.title.toLowerCase().includes(q) || (m.chosenText || '').toLowerCase().includes(q)
                || (m.subject.parent || '').toLowerCase().includes(q);
        });
    }, [matches, filter, search]);

    // TV episodes are shown as one line per show, opening to its seasons, each opening to its episodes
    const [openShows, setOpenShows] = useState<Set<string>>(new Set());
    const [openSeasons, setOpenSeasons] = useState<Set<string>>(new Set());
    const toggle = (set: Set<string>, setter: (s: Set<string>) => void, key: string) => {
        const next = new Set(set);
        if (next.has(key)) next.delete(key); else next.add(key);
        setter(next);
    };
    type Row = { kind: 'title'; m: BeqMatch } | { kind: 'show'; show: string; seasons: [number, BeqMatch[]][]; all: BeqMatch[] };
    const rows = useMemo<Row[]>(() => {
        const shows = new Map<string, BeqMatch[]>();
        const out: Row[] = [];
        for (const m of shown) {
            if (m.subject.kind === 'episode' && m.subject.parent) {
                const list = shows.get(m.subject.parent) || [];
                list.push(m);
                shows.set(m.subject.parent, list);
            } else {
                out.push({ kind: 'title', m });
            }
        }
        for (const [show, all] of shows) {
            const bySeason = new Map<number, BeqMatch[]>();
            for (const m of all) {
                const n = m.subject.file.Season || 0;
                bySeason.set(n, [...(bySeason.get(n) || []), m]);
            }
            const seasons = [...bySeason.entries()].sort((a, b) => a[0] - b[0])
                .map(([n, eps]) => [n, eps.sort((a, b) => (a.subject.file.Episode || 0) - (b.subject.file.Episode || 0))] as [number, BeqMatch[]]);
            out.push({ kind: 'show', show, seasons, all });
        }
        const name = (r: Row) => (r.kind === 'show' ? r.show : r.m.subject.title).toLowerCase().replace(/^the /, '');
        return out.sort((a, b) => name(a).localeCompare(name(b)));
    }, [shown]);
    const searching = search.trim() !== '';
    const summary = (list: BeqMatch[]) => {
        const c: Record<string, number> = {};
        list.forEach(m => { const st = m.status === 'Never' ? 'Overridden' : m.status; c[st] = (c[st] || 0) + 1; });
        return Object.entries(c);
    };
    const episodeLabel = (m: BeqMatch) => {
        const se = m.subject.file.Season, ep = m.subject.file.Episode;
        const tag = se && ep ? `S${String(se).padStart(2, '0')}E${String(ep).padStart(2, '0')}` : '';
        let t = m.subject.title;
        // "Loki S01E01 · Glorious Purpose" or "Loki: Glorious Purpose" -> "Glorious Purpose"
        if (m.subject.parent && t.toLowerCase().startsWith(m.subject.parent.toLowerCase())) {
            t = t.slice(m.subject.parent.length).replace(/^[\s:·-]*(S\d+E\d+)?[\s:·-]*/i, '').trim() || t;
        }
        return [tag, t].filter(Boolean).join(' · ');
    };

    const counts = useMemo(() => {
        const c: Record<string, number> = {};
        matches.forEach(m => { const st = m.status === 'Never' ? 'Overridden' : m.status; c[st] = (c[st] || 0) + 1; });
        return c;
    }, [matches]);

    // one title (movie, clip or, indented, an episode) and its details row
    const titleRows = (m: BeqMatch, episode: boolean) => (
                                <Fragment key={m.subject.titleKey}>
                                    <tr className="border-t border-border align-top">
                                        <td className="p-2">
                                            <button className={`text-left hover:underline ${episode ? 'pl-14' : ''}`} onClick={() => { setOpen(open === m.subject.titleKey ? null : m.subject.titleKey); setFound(null); setFindText(''); }}>
                                                {episode ? episodeLabel(m) : `${m.subject.title} ${m.subject.year ? `(${m.subject.year})` : ''}`}
                                            </button>
                                            {!episode && m.subject.kind !== 'movie' && m.subject.kindSource && (
                                                <div className="text-xs text-muted-foreground">{m.subject.kindSource}</div>
                                            )}
                                            <div className={`text-xs text-muted-foreground ${episode ? 'pl-14' : ''}`}>
                                                {[m.subject.file.Resolution === 'uhd' ? '4K' : m.subject.file.Resolution, m.subject.file.Edition, m.subject.file.Codec || m.codec, (m.subject.file.Languages || []).join('/')].filter(Boolean).join(' · ')}
                                            </div>
                                        </td>
                                        <td className="p-2"><Badge variant={statusVariant(m.status)}>{m.status}</Badge></td>
                                        <td className="p-2">
                                            {m.chosenText || (m.status === 'Held' && m.held ? `(held) ${entryLabel(m.held.Entry)}` : '—')}
                                            <div className="md:hidden mt-1 text-xs text-muted-foreground">{m.why}</div>
                                        </td>
                                        <td className="p-2 text-muted-foreground hidden md:table-cell">{m.why}</td>
                                        <td className="p-2 space-y-1 min-w-[8.5rem]">
                                            <select className="h-8 w-full rounded-md border border-input bg-background px-1 text-sm"
                                                value={overrideMode(m) === 'pin' ? 'pin' : overrideMode(m)}
                                                onChange={e => {
                                                    if (e.target.value === 'pin') setOpen(m.subject.titleKey);
                                                    else setOverride(m, e.target.value);
                                                }}>
                                                <option value="">GoWatchIt picks</option>
                                                <option value="pin">Always use this BEQ…</option>
                                                <option value="never">Never load a BEQ</option>
                                            </select>
                                            {overrideMode(m) === 'pin' && (
                                                <div className="text-xs">Always using: {(() => {
                                                    const e = (m.candidates || []).find(c => c.Entry.id === m.override?.EntryID)?.Entry || m.chosen;
                                                    return e ? entryLabel(e) : 'a BEQ no longer in the catalogue (the rules decide until you pick another)';
                                                })()}</div>
                                            )}
                                        </td>
                                    </tr>
                                    {open === m.subject.titleKey && (
                                        <tr className="bg-muted/40">
                                            <td colSpan={5} className="p-3 text-xs">
                                                {/* on a phone the table scrolls sideways: keep the details on screen */}
                                                <div className="sticky left-3 w-[calc(100vw-4rem)] md:w-auto space-y-2 break-words">
                                                <div>
                                                    File: {m.subject.fileName} · {m.subject.track} (from {m.subject.trackSource}, codec by {m.subject.codecSource})
                                                </div>
                                                {episode && m.subject.kindSource && <div>{m.subject.kindSource}</div>}
                                                <div className="font-semibold">Every BEQ for this title (pick one to always use it):</div>
                                                <ul className="space-y-1">
                                                    {(m.candidates || []).map(c => (
                                                        <li key={c.Entry.id} className="flex flex-wrap items-center gap-2">
                                                            <Button size="sm" variant="outline" onClick={() => setOverride(m, 'pin', c.Entry.id)}>Always use</Button>
                                                            <span className={c.OK ? '' : 'text-muted-foreground'}>{entryLabel(c.Entry)}</span>
                                                            <span className="text-muted-foreground">
                                                                {c.Reason}{c.Hold ? ` · held: ${c.Hold.Text}` : ''} · id {c.Entry.id}
                                                            </span>
                                                        </li>
                                                    ))}
                                                    {(m.candidates || []).length === 0 && <li>No BEQ in the catalogue for this title.</li>}
                                                </ul>
                                                <div className="font-semibold pt-1">Find a BEQ (one that didn't match this title on its own, e.g. a different name or year):</div>
                                                <div className="flex flex-wrap gap-2">
                                                    <input className="h-8 rounded-md border border-input bg-background px-2 text-sm flex-1 min-w-[min(200px,100%)]"
                                                        placeholder="Title as the BEQ catalogue has it" value={findText}
                                                        onChange={e => setFindText(e.target.value)}
                                                        onKeyDown={e => { if (e.key === 'Enter' && findText.trim().length >= 2) findBeq(); }} />
                                                    <Button size="sm" variant="outline" onClick={findBeq} disabled={finding || findText.trim().length < 2}>
                                                        {finding ? 'Searching…' : 'Search'}
                                                    </Button>
                                                </div>
                                                {found && (
                                                    <ul className="space-y-1">
                                                        {found.map(e => (
                                                            <li key={e.id} className="flex flex-wrap items-center gap-2">
                                                                <Button size="sm" variant="outline" onClick={() => setOverride(m, 'pin', e.id, e)}>Always use</Button>
                                                                <span>{e.title} {e.year ? `(${e.year})` : ''}</span>
                                                                <span className="text-muted-foreground">{entryLabel(e)} · id {e.id}</span>
                                                            </li>
                                                        ))}
                                                        {found.length === 0 && <li className="text-muted-foreground">Nothing in the catalogue with that in its title.</li>}
                                                    </ul>
                                                )}
                                                </div>
                                            </td>
                                        </tr>
                                    )}
                                </Fragment>
                                );

    return (
        <Container className="max-w-6xl">
            <PageHeader title="Current matches" description="What each movie, episode and post-credits clip would load, and why. A BEQ choice you make applies from the next play." />
            <Card className="mb-4">
                <CardContent className="p-4 flex flex-wrap items-center gap-3">
                    <Button onClick={startScan} disabled={scan?.running}>
                        {scan?.running ? `Scanning ${scan.done}/${scan.total}…` : 'Scan whole library'}
                    </Button>
                    {FILTERS.map(f => (
                        <Button key={f} size="sm" variant={filter === f ? 'default' : 'outline'} onClick={() => setFilter(f)}>
                            {f}{f !== 'All' && counts[f] ? ` (${counts[f]})` : ''}
                        </Button>
                    ))}
                    <input className="h-8 rounded-md border border-input bg-background px-2 text-sm flex-1 min-w-[160px]"
                        placeholder="Search" value={search} onChange={e => setSearch(e.target.value)} />
                    <span className="text-xs text-muted-foreground">
                        {scan?.finished ? `Last scan: ${new Date(scan.finished * 1000).toLocaleString()}` : 'Not scanned yet'}
                        {scan?.error ? ` · ${scan.error}` : ''}
                        {scan?.newHolds ? ` · ${scan.newHolds} new in the review queue` : ''}
                    </span>
                </CardContent>
            </Card>

            <Card className="mb-4">
                <CardContent className="p-4 space-y-2">
                    <div className="text-sm font-medium">Check a file: movie, TV episode or post-credits clip?</div>
                    <div className="text-xs text-muted-foreground">
                        Files in a Plex TV library are always TV episodes. Anywhere else, the Media Folders setting decides (movies, tv or both);
                        a folder not listed counts as both: a file is a TV episode if its name has a season and episode in it
                        (e.g. <code>Show.Name.101.Title.mkv</code>, <code>Show - S01E02.mkv</code>, <code>Show - 1x02.mkv</code>), otherwise a movie.
                        A Plex title like "Iron Man Post Credits Scene" is a post-credits clip and uses the film's BEQ.
                        Paste a path as Plex shows it (Get Info → Files) to check it with your current settings.
                    </div>
                    <div className="flex flex-wrap gap-2">
                        <input className="h-8 rounded-md border border-input bg-background px-2 text-sm flex-[2] min-w-[min(240px,100%)]"
                            placeholder="File path, e.g. /media/Movies/Agatha.All.Along.101.Seekest.Thou.The.Road.mkv" value={testPath} onChange={e => setTestPath(e.target.value)} />
                        <input className="h-8 rounded-md border border-input bg-background px-2 text-sm flex-1 min-w-[160px]"
                            placeholder="Plex title (optional)" value={testTitle} onChange={e => setTestTitle(e.target.value)} />
                        <Button size="sm" onClick={checkFile} disabled={!testPath && !testTitle}>Check</Button>
                    </div>
                    {tested && (
                        <div className="text-sm">
                            <b>{tested.kind === 'episode' ? 'TV episode' : tested.kind === 'clip' ? 'Post-credits clip' : 'Movie'}</b>
                            {tested.kind === 'episode' && ` · show "${tested.show}"${tested.season ? ` · season ${tested.season}, episode ${tested.episode}` : ' · no season/episode found'}`}
                            {tested.kind === 'clip' && ` · uses "${tested.film}"'s BEQ`}
                            <div className="text-xs text-muted-foreground">{tested.how}</div>
                            {tested.skipped && <div className="text-xs">No BEQ for this file: {tested.skipWhy}</div>}
                            {(tested.warnings || []).map(w => <div key={w} className="text-xs text-destructive">{w}</div>)}
                        </div>
                    )}
                </CardContent>
            </Card>

            <Card>
                <CardContent className="p-0 overflow-x-auto">
                    <table className="w-full min-w-[34rem] md:min-w-0 text-sm">
                        <thead className="bg-muted text-left">
                            <tr>
                                <th className="p-2">Title</th>
                                <th className="p-2">Status</th>
                                <th className="p-2">Will load</th>
                                <th className="p-2 hidden md:table-cell">Why</th>
                                <th className="p-2">BEQ choice</th>
                            </tr>
                        </thead>
                        <tbody>
                            {rows.map(r => r.kind === 'title' ? titleRows(r.m, false) : (
                                <Fragment key={'show:' + r.show}>
                                    <tr className="border-t border-border align-top bg-muted/20">
                                        <td className="p-2" colSpan={2}>
                                            <button className="text-left font-medium hover:underline" onClick={() => toggle(openShows, setOpenShows, r.show)}>
                                                {openShows.has(r.show) || searching ? '▾' : '▸'} {r.show}
                                            </button>
                                            <div className="text-xs text-muted-foreground">
                                                TV · {r.all.length} episode{r.all.length === 1 ? '' : 's'} in {r.seasons.length} season{r.seasons.length === 1 ? '' : 's'}
                                            </div>
                                        </td>
                                        <td className="p-2" colSpan={3}>
                                            <div className="flex flex-wrap gap-1">
                                                {summary(r.all).map(([st, n]) => <Badge key={st} variant={statusVariant(st as BeqMatch['status'])}>{st} {n}</Badge>)}
                                            </div>
                                        </td>
                                    </tr>
                                    {(openShows.has(r.show) || searching) && r.seasons.map(([n, eps]) => {
                                        const key = r.show + '|' + n;
                                        const seasonOpen = openSeasons.has(key) || searching;
                                        return (
                                            <Fragment key={key}>
                                                <tr className="border-t border-border">
                                                    <td className="p-2 pl-8" colSpan={2}>
                                                        <button className="text-left hover:underline" onClick={() => toggle(openSeasons, setOpenSeasons, key)}>
                                                            {seasonOpen ? '▾' : '▸'} {n ? `Season ${n}` : 'Specials / no season'}
                                                        </button>
                                                        <span className="text-xs text-muted-foreground"> · {eps.length} episode{eps.length === 1 ? '' : 's'}</span>
                                                    </td>
                                                    <td className="p-2" colSpan={3}>
                                                        <div className="flex flex-wrap gap-1">
                                                            {summary(eps).map(([st, c]) => <Badge key={st} variant={statusVariant(st as BeqMatch['status'])}>{st} {c}</Badge>)}
                                                        </div>
                                                    </td>
                                                </tr>
                                                {seasonOpen && eps.map(m => titleRows(m, true))}
                                            </Fragment>
                                        );
                                    })}
                                </Fragment>
                            ))}
                            {shown.length === 0 && (
                                <tr><td colSpan={5} className="p-4 text-center text-muted-foreground">
                                    {matches.length === 0 ? 'Nothing yet: press "Scan whole library", or play a movie.' : 'No titles match the filter.'}
                                </td></tr>
                            )}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </Container>
    );
}
