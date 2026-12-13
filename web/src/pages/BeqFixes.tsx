import { useEffect, useMemo, useState } from 'react';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { Card, CardContent } from '../components/ui/card';
import { Button } from '../components/ui/button';
import { useToast } from '../components/providers/toast';
import { beqApi, entryLabel, type BeqMatch, type FixRow } from '../types/beq';
import { useCatalogue } from '../components/config/BeqPickers';

// common cut names for the pickers (anything else: "Other…")
const CUTS = ['Extended', "Director's Cut", 'Unrated', 'Theatrical', 'Ultimate', 'Special Edition', 'Final Cut', 'IMAX'];

const KINDS: Record<string, string> = {
    also_cut: 'Also good for edition…',
    relabel: 'Relabel (treat its edition as…)',
    exclude: 'Exclude (never load)',
    extra_codec: 'Extra codec (also valid for…)',
};

export default function BeqFixes() {
    const { addToast } = useToast();
    const [fixes, setFixes] = useState<FixRow[]>([]);
    const empty = { entryId: '', kind: 'also_cut', value: '', title: '', label: '', note: '' };
    const [form, setForm] = useState(empty);
    const [matches, setMatches] = useState<BeqMatch[]>([]);
    const [titleKey, setTitleKey] = useState('');
    const [titleSearch, setTitleSearch] = useState('');
    const [otherValue, setOtherValue] = useState(false);
    const { data: catalogue } = useCatalogue();
    useEffect(() => { beqApi<BeqMatch[]>('/matches').then(setMatches).catch(() => setMatches([])); }, []);
    const titles = useMemo(() => {
        const q = titleSearch.trim().toLowerCase();
        return matches.filter(m => (m.candidates || []).length > 0 && (!q || m.subject.title.toLowerCase().includes(q)))
            .sort((a, b) => a.subject.title.localeCompare(b.subject.title)).slice(0, 300);
    }, [matches, titleSearch]);
    const picked = matches.find(m => m.subject.titleKey === titleKey);

    const load = async () => {
        try {
            setFixes(await beqApi<FixRow[]>('/fixes'));
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };
    useEffect(() => { load(); }, []);

    const toggle = async (f: FixRow) => {
        await beqApi(`/fixes/${f.id}`, { method: 'POST', body: JSON.stringify({ enabled: !f.enabled }) }).catch(e =>
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' }));
        load();
    };

    const remove = async (f: FixRow) => {
        if (!window.confirm(`Delete this fix for ${f.title || f.entryId}?`)) return;
        await beqApi(`/fixes/${f.id}`, { method: 'DELETE' }).catch(e =>
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' }));
        load();
    };

    const add = async () => {
        try {
            await beqApi('/fixes', { method: 'POST', body: JSON.stringify(form) });
            setForm(empty);
            setTitleKey('');
            setOtherValue(false);
            addToast({ title: 'Saved', description: 'Fix added' });
            load();
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };

    const input = 'h-8 rounded-md border border-input bg-background px-2 text-sm';

    return (
        <Container className="max-w-5xl">
            <PageHeader title="Fixes"
                description="Corrections to single catalogue entries, applied before the rules. Switch one off to stop it without deleting it. Approving a BEQ that names no edition for a file with an edition (in the review queue) adds an “also good for this edition” fix here." />
            <Card className="mb-4">
                <CardContent className="p-0">
                    <table className="w-full text-sm">
                        <thead className="bg-muted text-left">
                            <tr><th className="p-2">On</th><th className="p-2">Title</th><th className="p-2">BEQ</th><th className="p-2">Fix</th><th className="p-2">Note</th><th /></tr>
                        </thead>
                        <tbody>
                            {fixes.map(f => (
                                <tr key={f.id} className="border-t border-border">
                                    <td className="p-2"><input type="checkbox" checked={f.enabled} onChange={() => toggle(f)} /></td>
                                    <td className="p-2">{f.title}</td>
                                    <td className="p-2 text-muted-foreground">{f.label || f.entryId}</td>
                                    <td className="p-2">{KINDS[f.kind] || f.kind}{f.value ? `: ${f.value}` : ''}</td>
                                    <td className="p-2 text-muted-foreground">{f.note}</td>
                                    <td className="p-2"><Button size="sm" variant="ghost" onClick={() => remove(f)}>Delete</Button></td>
                                </tr>
                            ))}
                            {fixes.length === 0 && <tr><td colSpan={6} className="p-4 text-center text-muted-foreground">No fixes yet.</td></tr>}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
            <Card>
                <CardContent className="p-4 space-y-2">
                    <div className="font-semibold text-sm">Add a fix</div>
                    <div className="text-xs text-muted-foreground">Pick the title, then the BEQ, then what to change. Only titles with at least one BEQ in the catalogue are listed (a fix corrects a catalogue BEQ); they come from the Current matches page (run a scan first). For a title whose BEQ never matched, use "Find a BEQ" in that title's details on Current matches.</div>
                    <div className="flex flex-wrap gap-2 items-center">
                        <input className={`${input} w-48`} placeholder="Filter titles" value={titleSearch} onChange={e => setTitleSearch(e.target.value)} />
                        <select className={`${input} flex-1 min-w-[240px]`} value={titleKey}
                            onChange={e => { setTitleKey(e.target.value); setForm({ ...form, entryId: '', title: '', label: '' }); }}>
                            <option value="">Choose a title… ({titles.length} with BEQs)</option>
                            {titles.map(m => <option key={m.subject.titleKey} value={m.subject.titleKey}>{m.subject.title}{m.subject.year ? ` (${m.subject.year})` : ''}{m.subject.file.Edition ? ` · ${m.subject.file.Edition}` : ''}</option>)}
                        </select>
                    </div>
                    {picked && (
                        <div className="flex flex-wrap gap-2 items-center">
                            <select className={`${input} flex-1 min-w-[300px]`} value={form.entryId}
                                onChange={e => {
                                    const c = picked.candidates.find(x => x.Entry.id === e.target.value);
                                    setForm({ ...form, entryId: e.target.value, title: picked.subject.title, label: c ? entryLabel(c.Entry) : '' });
                                }}>
                                <option value="">Choose the BEQ…</option>
                                {picked.candidates.map(c => <option key={c.Entry.id} value={c.Entry.id}>{entryLabel(c.Entry)}{c.Reason ? ` — ${c.Reason}` : ''}</option>)}
                            </select>
                            <select className={input} value={form.kind} onChange={e => { setForm({ ...form, kind: e.target.value, value: '' }); setOtherValue(false); }}>
                                {Object.entries(KINDS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
                            </select>
                            {(form.kind === 'also_cut' || form.kind === 'relabel') && (otherValue ? (
                                <input className={input} placeholder="Edition name" value={form.value} onChange={e => setForm({ ...form, value: e.target.value })} />
                            ) : (
                                <select className={input} value={form.value} onChange={e => e.target.value === '__other' ? setOtherValue(true) : setForm({ ...form, value: e.target.value })}>
                                    {form.kind === 'also_cut' && <option value="">Plain / theatrical files</option>}
                                    {form.kind === 'relabel' && <option value="">Choose an edition…</option>}
                                    {picked.subject.file.Edition && <option value={picked.subject.file.Edition}>{picked.subject.file.Edition} (this file)</option>}
                                    {CUTS.filter(c => c !== picked.subject.file.Edition).map(c => <option key={c} value={c}>{c}</option>)}
                                    <option value="__other">Other…</option>
                                </select>
                            ))}
                            {form.kind === 'extra_codec' && (
                                <select className={input} value={form.value} onChange={e => setForm({ ...form, value: e.target.value })}>
                                    <option value="">Choose the audio type…</option>
                                    {picked.subject.file.Codec && <option value={picked.subject.file.Codec}>{picked.subject.file.Codec} (this file's track)</option>}
                                    {(catalogue?.audioTypes || []).filter(a => a !== picked.subject.file.Codec).map(a => <option key={a} value={a}>{a}</option>)}
                                </select>
                            )}
                        </div>
                    )}
                    <div className="flex flex-wrap gap-2">
                        <input className={`${input} flex-1`} placeholder="Note (optional)" value={form.note} onChange={e => setForm({ ...form, note: e.target.value })} />
                        <Button size="sm" onClick={add}
                            disabled={!form.entryId || ((form.kind === 'relabel' || form.kind === 'extra_codec') && !form.value.trim())}>Add</Button>
                    </div>
                </CardContent>
            </Card>
        </Container>
    );
}
