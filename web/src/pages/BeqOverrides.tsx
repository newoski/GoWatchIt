import { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { Card, CardContent } from '../components/ui/card';
import { Button } from '../components/ui/button';
import { Badge } from '../components/ui/badge';
import { useToast } from '../components/providers/toast';
import { beqApi, type FixRow, type OverrideRow } from '../types/beq';

// what a BEQ correction does, in plain words
function fixText(f: FixRow): string {
    switch (f.kind) {
        case 'also_cut': return `Also fits ${f.value ? `the ${f.value} edition` : 'files with no edition'}`;
        case 'relabel': return `Treated as the ${f.value} edition`;
        case 'exclude': return 'Never loaded';
        case 'extra_codec': return `Also fits ${f.value} audio`;
        default: return f.kind;
    }
}

export default function BeqOverrides() {
    const { addToast } = useToast();
    const [overrides, setOverrides] = useState<OverrideRow[]>([]);
    const [fixes, setFixes] = useState<FixRow[]>([]);
    const [notes, setNotes] = useState<Record<string, string>>({});
    const fail = (e: unknown) => addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });

    const load = async () => {
        try {
            const o = await beqApi<OverrideRow[]>('/overrides');
            setOverrides(o);
            setNotes(Object.fromEntries(o.map(x => [x.titleKey, x.note || ''])));
            setFixes(await beqApi<FixRow[]>('/fixes'));
        } catch (e) {
            fail(e);
        }
    };
    useEffect(() => { load(); }, []);

    const saveNote = async (o: OverrideRow) => {
        const note = (notes[o.titleKey] || '').trim();
        if (note === (o.note || '')) return;
        try {
            await beqApi('/override/note', { method: 'POST', body: JSON.stringify({ titleKey: o.titleKey, note }) });
            addToast({ title: 'Saved', description: `Note for ${o.title}` });
            load();
        } catch (e) {
            fail(e);
        }
    };

    const clear = async (o: OverrideRow) => {
        if (!window.confirm(`${o.title}: remove the override and let GoWatchIt select the BEQ again?`)) return;
        try {
            await beqApi('/override', { method: 'POST', body: JSON.stringify({ titleKey: o.titleKey, mode: '' }) });
            addToast({ title: 'Saved', description: `${o.title}: GoWatchIt Selected` });
            load();
        } catch (e) {
            fail(e);
        }
    };

    const toggle = async (f: FixRow) => {
        await beqApi(`/fixes/${f.id}`, { method: 'POST', body: JSON.stringify({ enabled: !f.enabled }) }).catch(fail);
        load();
    };

    const remove = async (f: FixRow) => {
        if (!window.confirm(`Remove this correction for ${f.title || f.entryId}?`)) return;
        await beqApi(`/fixes/${f.id}`, { method: 'DELETE' }).catch(fail);
        load();
    };

    return (
        <Container className="max-w-5xl">
            <PageHeader title="Manual Overrides"
                description="Titles where you picked the BEQ yourself or disabled BEQ. Set them with BEQ Selection on Current matches; remove one here to let GoWatchIt select again. Notes are just for you." />
            <Card className="mb-6">
                <CardContent className="p-0 overflow-x-auto">
                    <table className="w-full min-w-[36rem] text-sm">
                        <thead className="bg-muted text-left">
                            <tr><th className="p-2">Title</th><th className="p-2">BEQ Selection</th><th className="p-2">Notes</th><th /></tr>
                        </thead>
                        <tbody>
                            {overrides.map(o => (
                                <tr key={o.titleKey} className="border-t border-border align-top">
                                    <td className="p-2">{o.title || o.titleKey}</td>
                                    <td className="p-2">
                                        {o.mode === 'never'
                                            ? <Badge variant="secondary">BEQ disabled</Badge>
                                            : <><Badge variant="secondary">Manual Override</Badge><div className="text-xs text-muted-foreground mt-1">{o.label || o.entryId}</div></>}
                                    </td>
                                    <td className="p-2">
                                        <input className="h-8 w-full min-w-[12rem] rounded-md border border-input bg-background px-2 text-sm"
                                            placeholder="Why (optional)" value={notes[o.titleKey] ?? ''}
                                            onChange={e => setNotes({ ...notes, [o.titleKey]: e.target.value })}
                                            onBlur={() => saveNote(o)}
                                            onKeyDown={e => { if (e.key === 'Enter') (e.target as HTMLInputElement).blur(); }} />
                                    </td>
                                    <td className="p-2 text-right"><Button size="sm" variant="ghost" onClick={() => clear(o)}>Remove</Button></td>
                                </tr>
                            ))}
                            {overrides.length === 0 && (
                                <tr><td colSpan={4} className="p-4 text-center text-muted-foreground">
                                    No Manual Overrides yet. Set one with BEQ Selection on <Link className="underline" to="/matches">Current matches</Link>.
                                </td></tr>
                            )}
                        </tbody>
                    </table>
                </CardContent>
            </Card>

            <h2 className="text-lg font-semibold mb-1">BEQ corrections from the review queue</h2>
            <p className="text-sm text-muted-foreground mb-3">
                Added when you approve an edition question in the review queue (e.g. "use it for this edition"). Each applies to that BEQ for every file it fits. Switch one off to pause it, or remove it.</p>
            <Card>
                <CardContent className="p-0 overflow-x-auto">
                    <table className="w-full min-w-[36rem] text-sm">
                        <thead className="bg-muted text-left">
                            <tr><th className="p-2">On</th><th className="p-2">Title</th><th className="p-2">BEQ</th><th className="p-2">What it does</th><th /></tr>
                        </thead>
                        <tbody>
                            {fixes.map(f => (
                                <tr key={f.id} className="border-t border-border">
                                    <td className="p-2"><input type="checkbox" checked={f.enabled} onChange={() => toggle(f)} aria-label="On" /></td>
                                    <td className="p-2">{f.title}</td>
                                    <td className="p-2 text-muted-foreground">{f.label || f.entryId}</td>
                                    <td className="p-2">{fixText(f)}</td>
                                    <td className="p-2 text-right"><Button size="sm" variant="ghost" onClick={() => remove(f)}>Remove</Button></td>
                                </tr>
                            ))}
                            {fixes.length === 0 && <tr><td colSpan={5} className="p-4 text-center text-muted-foreground">None.</td></tr>}
                        </tbody>
                    </table>
                </CardContent>
            </Card>
        </Container>
    );
}
