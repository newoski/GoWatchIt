import { useCallback, useEffect, useRef, useState } from 'react';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { Card, CardContent } from '../components/ui/card';
import { Badge } from '../components/ui/badge';
import { useToast } from '../components/providers/toast';
import { beqApi, statusText, type ActiveResponse, type QueueItem } from '../types/beq';
import { QueueCard, type QueueAction } from '../components/beq/QueueCard';

const POLL_MS = 2000;

const STATUS_TONE: Record<string, string> = {
    Loads: 'bg-emerald-600 text-white',
    Overridden: 'bg-emerald-600 text-white',
    Held: 'bg-amber-500 text-black',
    'No match': 'bg-muted text-foreground',
    Never: 'bg-muted text-foreground',
};

const STATUS_WORD: Record<string, string> = { Loads: 'BEQ loaded', Held: 'Held for review', 'No match': 'No BEQ' };

export default function ActiveMovie() {
    const { addToast } = useToast();
    const [data, setData] = useState<ActiveResponse | null>(null);
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);
    const timer = useRef<number | undefined>(undefined);

    const load = useCallback(async () => {
        try {
            setData(await beqApi<ActiveResponse>('/active'));
            setError('');
        } catch (e) {
            setError((e as Error).message);
        }
    }, []);

    useEffect(() => {
        load();
        timer.current = window.setInterval(load, POLL_MS);
        return () => window.clearInterval(timer.current);
    }, [load]);

    const act = async (path: QueueAction, it: QueueItem, pickId = '') => {
        setBusy(true);
        try {
            await beqApi(path, {
                method: 'POST',
                body: JSON.stringify({ entryId: it.entryId, digest: it.digest, titleKey: it.titleKey, pickId }),
            });
            const paused = data?.active.paused;
            addToast({
                title: path.endsWith('approve') ? 'Approved' : path.endsWith('block') ? 'Blocked' : 'Back in the queue',
                description: path.endsWith('approve') ? (paused ? 'It loads when you resume.' : 'Loading it now.') : it.label,
            });
        } catch (e) {
            addToast({ title: 'Error', description: (e as Error).message, variant: 'destructive' });
        } finally {
            setBusy(false);
            // the reload runs in the background: look again shortly
            window.setTimeout(load, 1500);
            load();
        }
    };

    const a = data?.active;
    const m = data?.match;
    const s = m?.subject;
    const queue = data?.queue || [];
    const name = s ? (s.kind === 'episode' || !s.year ? s.title : `${s.title} (${s.year})`) : '';

    return (
        <Container className="max-w-4xl">
            <PageHeader title="Active Movie"
                description="What's playing now, updated live. If its BEQ is held for review, approve it here: it loads straight away while the title is still playing (or when you resume, if paused)." />
            {error && <div className="mb-3 text-sm text-destructive">Can't reach GoWatchIt: {error}</div>}
            {!data ? (
                <div className="text-muted-foreground">Loading…</div>
            ) : !a?.playing ? (
                <Card><CardContent className="p-6 text-muted-foreground">Nothing playing.</CardContent></Card>
            ) : (
                <div className="space-y-3">
                    <Card>
                        <CardContent className="p-5 space-y-2">
                            <div className="flex items-center gap-2 flex-wrap">
                                <span className="text-xl font-semibold">{name || 'Playing'}</span>
                                {m && <span className={`rounded px-2 py-0.5 text-xs font-medium ${STATUS_TONE[m.status] || 'bg-muted'}`}>{STATUS_WORD[m.status] || statusText(m.status)}</span>}
                                {a.paused && <Badge variant="outline">Paused</Badge>}
                            </div>
                            {m && (m.status === 'Loads' || m.status === 'Overridden') && <div className="text-sm">{m.chosenText}</div>}
                            {m && <div className="text-sm text-muted-foreground">{m.why}</div>}
                            {s && (
                                <div className="text-xs text-muted-foreground">
                                    {[s.track, s.file?.Resolution === 'uhd' ? '4K' : s.file?.Resolution, s.file?.Edition].filter(Boolean).join(' · ')}
                                </div>
                            )}
                            {!m && <div className="text-sm text-muted-foreground">Choosing the BEQ…</div>}
                        </CardContent>
                    </Card>
                    {queue.map(it => <QueueCard key={`${it.entryId}-${it.digest}`} it={it} act={act} busy={busy} />)}
                </div>
            )}
        </Container>
    );
}
