import { useEffect, useMemo, useState } from 'react';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { Card, CardContent } from '../components/ui/card';
import { Button } from '../components/ui/button';
import { Badge } from '../components/ui/badge';
import { useToast } from '../components/providers/toast';
import { beqApi, entryLabel, type QueueItem } from '../types/beq';

const KIND_TEXT: Record<string, string> = {
    warning: 'Author warning',
    ai: 'AI-made',
    blank_edition: 'Edition: BEQ has none',
    cut_for_plain: 'Edition: file has none',
    special: 'Season 0 special',
    tie: 'Tie',
    uhd_mix: 'UHD mix differs',
    bd_mix: 'Blu-ray mix differs',
    pin_updated: 'Manual Override BEQ updated',
};

// kinds where each item needs its own pick, so there's no Approve all / Block all
const PICK_EACH = new Set(['tie', 'uhd_mix', 'bd_mix']);

const STATUS_TEXT: Record<string, string> = {
    approved: 'Approved',
    blocked: 'Blocked',
    resolved: 'No longer needed',
};

export default function BeqReview() {
    const { addToast } = useToast();
    const [items, setItems] = useState<QueueItem[]>([]);
    const [show, setShow] = useState<'pending' | ''>('pending');
    const [kind, setKind] = useState('');
    const [busy, setBusy] = useState(false);

    const load = async () => {
        try {
            setItems(await beqApi<QueueItem[]>(`/queue?status=${show}`));
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };
    useEffect(() => { load(); }, [show]);

    const counts = useMemo(() => {
        const c: Record<string, number> = {};
        items.forEach(it => { c[it.kind] = (c[it.kind] || 0) + 1; });
        return c;
    }, [items]);
    // the picked type disappears from the list once it's empty (e.g. after Approve all): show everything again
    useEffect(() => { if (kind && !counts[kind]) setKind(''); }, [counts, kind]);
    const shown = kind ? items.filter(it => it.kind === kind) : items;
    const waiting = shown.filter(it => it.status === 'pending').length;

    const act = async (path: string, it: QueueItem, pickId = '') => {
        try {
            await beqApi(path, {
                method: 'POST',
                body: JSON.stringify({ entryId: it.entryId, digest: it.digest, titleKey: it.titleKey, pickId }),
            });
            addToast({ title: path.endsWith('approve') ? 'Approved' : path.endsWith('undo') ? 'Back in the queue' : 'Blocked', description: `${it.title}: ${it.label}` });
            load();
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };

    const bulk = async (action: 'approve' | 'block') => {
        const what = `${action === 'approve' ? 'Approve' : 'Block'} all ${waiting} waiting "${KIND_TEXT[kind] || kind}" item${waiting === 1 ? '' : 's'}?`;
        if (!window.confirm(what)) return;
        setBusy(true);
        try {
            const r = await beqApi<{ done: number }>('/queue/bulk', { method: 'POST', body: JSON.stringify({ kind, action }) });
            addToast({ title: action === 'approve' ? 'Approved' : 'Blocked', description: `${r.done} item${r.done === 1 ? '' : 's'}: ${KIND_TEXT[kind] || kind}` });
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        } finally {
            setBusy(false);
            load();
        }
    };

    const approveRecommended = async () => {
        try {
            const r = await beqApi<{ approved: number }>('/queue/approve-recommended', { method: 'POST' });
            addToast({ title: 'Approved', description: `${r.approved} info-only warning(s) approved` });
            load();
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };

    const select = 'h-8 rounded-md border border-input bg-background px-2 text-sm';

    return (
        <Container className="max-w-5xl">
            <PageHeader title="Review queue"
                description="BEQs GoWatchIt won't load without your OK: author warnings, AI-made BEQs, edition mismatches, season 0 specials, ties and UHD mixes that differ. Once approved, a BEQ is used until its author updates it; then it comes back here for approval." />
            <div className="flex flex-wrap items-center gap-2 mb-2">
                <Button size="sm" variant={show === 'pending' ? 'default' : 'outline'} onClick={() => setShow('pending')}>Waiting</Button>
                <Button size="sm" variant={show === '' ? 'default' : 'outline'} onClick={() => setShow('')}>All</Button>
                <select className={select} value={kind} onChange={e => setKind(e.target.value)} aria-label="Type">
                    <option value="">Every type ({items.length})</option>
                    {Object.keys(KIND_TEXT).filter(k => counts[k]).map(k => <option key={k} value={k}>{KIND_TEXT[k]} ({counts[k]})</option>)}
                </select>
                {kind && !PICK_EACH.has(kind) && waiting > 0 && (
                    <>
                        <Button size="sm" disabled={busy} onClick={() => bulk('approve')}>Approve all ({waiting})</Button>
                        <Button size="sm" variant="destructive" disabled={busy} onClick={() => bulk('block')}>Block all ({waiting})</Button>
                    </>
                )}
                {kind && PICK_EACH.has(kind) && <span className="text-xs text-muted-foreground">Each of these needs its own pick.</span>}
            </div>
            <div className="flex flex-wrap items-center gap-2 mb-4">
                <Button size="sm" variant="secondary" onClick={approveRecommended}>Approve all info-only warnings</Button>
                <span className="basis-full md:basis-auto md:flex-1 text-xs text-muted-foreground">
                    Info-only warnings just mention something (an MV figure, a bit rate, a filter depth). "UHD only" and "only for the Atmos track" warnings have their own switches in Configuration.</span>
            </div>
            <div className="space-y-3">
                {shown.map(it => (
                    <Card key={`${it.entryId}-${it.digest}-${it.titleKey}`}>
                        <CardContent className="p-4 space-y-2">
                            <div className="flex items-center gap-2 flex-wrap">
                                <span className="font-semibold">{it.title} {it.year ? `(${it.year})` : ''}</span>
                                <Badge variant="outline">{KIND_TEXT[it.kind] || it.kind}</Badge>
                                {it.category && it.category !== 'other' && <Badge variant="secondary">{it.category}</Badge>}
                                {it.status !== 'pending' && <Badge>{STATUS_TEXT[it.status] || it.status}</Badge>}
                                {(it.status === 'approved' || it.status === 'blocked') && (
                                    <Button size="sm" variant="ghost" onClick={() => act('/queue/undo', it)}>Undo</Button>
                                )}
                            </div>
                            <div className="text-sm">{it.label}</div>
                            <div className="text-sm text-muted-foreground">{it.text}</div>
                            {PICK_EACH.has(it.kind) && it.status === 'pending' ? (
                                <div className="space-y-1">
                                    {(it.ties || []).map(t => (
                                        <div key={t.id} className="flex items-center gap-2">
                                            <Button size="sm" onClick={() => act('/queue/approve', it, t.id)}>Use this one</Button>
                                            <span className="text-sm">{entryLabel(t)}{t.note ? ` · ${t.note}` : ''}</span>
                                        </div>
                                    ))}
                                </div>
                            ) : it.status === 'pending' && (
                                <div className="flex gap-2">
                                    <Button size="sm" onClick={() => act('/queue/approve', it)}>
                                        {it.kind === 'blank_edition' ? `Approve: use it for "${it.relabelTo}"` : it.kind === 'cut_for_plain' ? 'Approve: my file is that edition' : it.kind === 'special' ? 'Approve: use it for this special' : 'Approve'}
                                    </Button>
                                    <Button size="sm" variant="destructive" onClick={() => act('/queue/block', it)}>Block</Button>
                                </div>
                            )}
                        </CardContent>
                    </Card>
                ))}
                {shown.length === 0 && <div className="text-muted-foreground">Nothing waiting for review.</div>}
            </div>
        </Container>
    );
}
