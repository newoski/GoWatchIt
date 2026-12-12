import { useEffect, useState } from 'react';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { Card, CardContent } from '../components/ui/card';
import { Button } from '../components/ui/button';
import { useToast } from '../components/providers/toast';
import { beqApi, type FixRow } from '../types/beq';

const KINDS: Record<string, string> = {
    also_cut: 'Also good for cut… (blank = plain files)',
    relabel: 'Relabel (treat its edition as…)',
    exclude: 'Exclude (never load)',
    extra_codec: 'Extra codec (also valid for…)',
};

export default function BeqFixes() {
    const { addToast } = useToast();
    const [fixes, setFixes] = useState<FixRow[]>([]);
    const [form, setForm] = useState({ entryId: '', kind: 'relabel', value: '', title: '', note: '' });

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
            setForm({ entryId: '', kind: 'relabel', value: '', title: '', note: '' });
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
                description="Corrections to single catalogue entries, applied before the rules. Switch one off to stop it without deleting it. Approving a blank BEQ for an edition file in the review queue adds an \u201calso good for this cut\u201d fix here." />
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
                    <div className="text-xs text-muted-foreground">The BEQ's entry ID is shown on the Current matches page (open a title).</div>
                    <div className="flex flex-wrap gap-2">
                        <input className={input} placeholder="Entry ID" value={form.entryId} onChange={e => setForm({ ...form, entryId: e.target.value })} />
                        <select className={input} value={form.kind} onChange={e => setForm({ ...form, kind: e.target.value })}>
                            {Object.entries(KINDS).map(([k, v]) => <option key={k} value={k}>{v}</option>)}
                        </select>
                        {form.kind !== 'exclude' && (
                            <input className={input} placeholder={form.kind === 'relabel' ? 'Edition, e.g. Extended' : form.kind === 'also_cut' ? 'Cut, e.g. Extended (blank = plain)' : 'Codec, e.g. DTS-HD MA 5.1'}
                                value={form.value} onChange={e => setForm({ ...form, value: e.target.value })} />
                        )}
                        <input className={input} placeholder="Title (for the list)" value={form.title} onChange={e => setForm({ ...form, title: e.target.value })} />
                        <input className={`${input} flex-1`} placeholder="Note" value={form.note} onChange={e => setForm({ ...form, note: e.target.value })} />
                        <Button size="sm" onClick={add} disabled={!form.entryId}>Add</Button>
                    </div>
                </CardContent>
            </Card>
        </Container>
    );
}
