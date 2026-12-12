import { useEffect, useState } from 'react';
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
    blank_edition: 'BEQ names no edition; your file has one',
    cut_for_plain: 'BEQ for an edition; your file names none',
    special: 'Series BEQ for a season 0 special',
    tie: 'Tie: pick one',
    pin_updated: 'Pinned BEQ updated',
};

const STATUS_TEXT: Record<string, string> = {
    approved: 'Approved',
    blocked: 'Blocked',
    resolved: 'No longer needed',
};

export default function BeqReview() {
    const { addToast } = useToast();
    const [items, setItems] = useState<QueueItem[]>([]);
    const [show, setShow] = useState<'pending' | ''>('pending');

    const load = async () => {
        try {
            setItems(await beqApi<QueueItem[]>(`/queue?status=${show}`));
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };
    useEffect(() => { load(); }, [show]);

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

    const approveRecommended = async () => {
        try {
            const r = await beqApi<{ approved: number }>('/queue/approve-recommended', { method: 'POST' });
            addToast({ title: 'Approved', description: `${r.approved} informational warning(s) approved` });
            load();
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        }
    };

    return (
        <Container className="max-w-5xl">
            <PageHeader title="Review queue"
                description="BEQs that never load on their own: author warnings, AI-made BEQs, BEQs that name no edition for a file that has one, BEQs for an edition when your file names none, and ties. Approve or block once; an updated BEQ comes back for review. Blocking an edition item only blocks it for that file. Changed your mind? Use Undo under All." />
            <div className="flex flex-wrap gap-2 mb-4">
                <Button size="sm" variant={show === 'pending' ? 'default' : 'outline'} onClick={() => setShow('pending')}>Waiting</Button>
                <Button size="sm" variant={show === '' ? 'default' : 'outline'} onClick={() => setShow('')}>All</Button>
                <Button size="sm" variant="secondary" onClick={approveRecommended}>Approve all recommended</Button>
                <span className="basis-full md:basis-auto md:flex-1 text-xs text-muted-foreground self-center">
                    "Recommended": warnings that only give information (an MV figure, a bit rate, a filter depth).
                    "UHD only" / "only for the Atmos track" warnings have their own switches in Configuration.
                </span>
            </div>
            <div className="space-y-3">
                {items.map(it => (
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
                            {it.kind === 'tie' && it.status === 'pending' ? (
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
                {items.length === 0 && <div className="text-muted-foreground">Nothing waiting for review.</div>}
            </div>
        </Container>
    );
}
