import { Card, CardContent } from '../ui/card';
import { Button } from '../ui/button';
import { Badge } from '../ui/badge';
import { entryLabel, type QueueItem } from '../../types/beq';

export const KIND_TEXT: Record<string, string> = {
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
export const PICK_EACH = new Set(['tie', 'uhd_mix', 'bd_mix']);

const STATUS_TEXT: Record<string, string> = {
    approved: 'Approved',
    blocked: 'Blocked',
    resolved: 'No longer needed',
};

export type QueueAction = '/queue/approve' | '/queue/block' | '/queue/undo';

// one review queue item with its Approve / Block / pick buttons (Review queue and Active pages)
export function QueueCard({ it, act, busy = false }: { it: QueueItem; act: (path: QueueAction, it: QueueItem, pickId?: string) => void; busy?: boolean }) {
    return (
        <Card>
            <CardContent className="p-4 space-y-2">
                <div className="flex items-center gap-2 flex-wrap">
                    <span className="font-semibold">{it.title} {it.year ? `(${it.year})` : ''}</span>
                    <Badge variant="outline">{KIND_TEXT[it.kind] || it.kind}</Badge>
                    {it.category && it.category !== 'other' && <Badge variant="secondary">{it.category}</Badge>}
                    {it.status !== 'pending' && <Badge>{STATUS_TEXT[it.status] || it.status}</Badge>}
                    {(it.status === 'approved' || it.status === 'blocked') && (
                        <Button size="sm" variant="ghost" disabled={busy} onClick={() => act('/queue/undo', it)}>Undo</Button>
                    )}
                </div>
                <div className="text-sm">{it.label}</div>
                <div className="text-sm text-muted-foreground">{it.text}</div>
                {PICK_EACH.has(it.kind) && it.status === 'pending' ? (
                    <div className="space-y-1">
                        {(it.ties || []).map(t => (
                            <div key={t.id} className="flex items-center gap-2">
                                <Button size="sm" disabled={busy} onClick={() => act('/queue/approve', it, t.id)}>Use this one</Button>
                                <span className="text-sm">{entryLabel(t)}{t.note ? ` · ${t.note}` : ''}</span>
                            </div>
                        ))}
                    </div>
                ) : it.status === 'pending' && (
                    <div className="flex gap-2">
                        <Button size="sm" disabled={busy} onClick={() => act('/queue/approve', it)}>
                            {it.kind === 'blank_edition' ? `Approve: use it for "${it.relabelTo}"` : it.kind === 'cut_for_plain' ? 'Approve: my file is that edition' : it.kind === 'special' ? 'Approve: use it for this special' : 'Approve'}
                        </Button>
                        <Button size="sm" variant="destructive" disabled={busy} onClick={() => act('/queue/block', it)}>Block</Button>
                    </div>
                )}
            </CardContent>
        </Card>
    );
}
