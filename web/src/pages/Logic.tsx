import { useEffect, useState, type ReactNode } from 'react';
import { Link } from 'react-router-dom';
import { ArrowDown, Ban, CheckCircle2, Filter, Hand, Search, Trophy, Volume2, UserCheck } from 'lucide-react';
import { Container } from '../components/layout/Container';
import { PageHeader } from '../components/layout/PageHeader';
import { API_BASE_URL } from '../lib/const';
import { CONFIG_SAVED } from '../lib/showDashboard';

// The selection rules as GoWatchIt applies them, drawn from the saved settings (re-read when Configuration saves,
// and every 15 s). Keep in step with internal/beq/select.go.

type Cfg = Record<string, unknown>;

function useEzbeqConfig(): Cfg | null {
    const [cfg, setCfg] = useState<Cfg | null>(null);
    useEffect(() => {
        const load = () => fetch(`${API_BASE_URL}/config`).then(r => r.json()).then(c => setCfg(c?.ezbeq || {})).catch(() => { });
        load();
        const id = setInterval(load, 15000);
        window.addEventListener(CONFIG_SAVED, load);
        return () => { clearInterval(id); window.removeEventListener(CONFIG_SAVED, load); };
    }, []);
    return cfg;
}

const list = (v: unknown) => String(v ?? '').split(',').map(x => x.trim()).filter(x => x && x.toLowerCase() !== 'none');

function OnOff({ on, yes = 'On', no = 'Off' }: { on: boolean; yes?: string; no?: string }) {
    return (
        <span className={`inline-flex items-center rounded-full px-2 py-0.5 text-[11px] font-medium ${on ? 'bg-primary/15 text-primary' : 'bg-muted text-muted-foreground'}`}>
            {on ? yes : no}
        </span>
    );
}

function Chip({ children, dim }: { children: ReactNode; dim?: boolean }) {
    return <span className={`inline-flex items-center rounded-md border px-2 py-0.5 text-xs ${dim ? 'border-border text-muted-foreground' : 'border-primary/40'}`}>{children}</span>;
}

const TONES = {
    blue: 'border-sky-500/40 bg-sky-500/5 text-sky-500',
    amber: 'border-amber-500/40 bg-amber-500/5 text-amber-500',
    red: 'border-rose-500/40 bg-rose-500/5 text-rose-500',
    green: 'border-emerald-500/40 bg-emerald-500/5 text-emerald-500',
    violet: 'border-violet-500/40 bg-violet-500/5 text-violet-500',
} as const;

function Stage({ icon, tone, kicker, title, summary, children }: {
    icon: ReactNode; tone: keyof typeof TONES; kicker: string; title: string; summary: string; children: ReactNode;
}) {
    return (
        <section className={`rounded-xl border ${TONES[tone].split(' ')[0]} bg-card`}>
            <header className="flex items-start gap-3 p-4 pb-2">
                <div className={`mt-0.5 rounded-lg border p-2 ${TONES[tone]}`}>{icon}</div>
                <div>
                    <div className={`text-[11px] font-semibold uppercase tracking-wider ${TONES[tone].split(' ').pop()}`}>{kicker}</div>
                    <h2 className="text-lg font-semibold leading-tight">{title}</h2>
                    <p className="text-sm text-muted-foreground mt-0.5">{summary}</p>
                </div>
            </header>
            <div className="px-4 pb-4 grid gap-2 md:grid-cols-2">{children}</div>
        </section>
    );
}

function Rule({ title, children, wide, setting }: { title: string; children: ReactNode; wide?: boolean; setting?: ReactNode }) {
    return (
        <div className={`rounded-lg border border-border bg-background/60 p-3 ${wide ? 'md:col-span-2' : ''}`}>
            <div className="flex items-center justify-between gap-2">
                <div className="font-medium text-sm">{title}</div>
                {setting}
            </div>
            <div className="text-sm text-muted-foreground mt-1 space-y-1">{children}</div>
        </div>
    );
}

function Down({ text }: { text: string }) {
    return (
        <div className="flex items-center justify-center gap-2 py-2 text-xs text-muted-foreground">
            <ArrowDown className="h-4 w-4" /> {text}
        </div>
    );
}

// one step of the winner ladder: compared top to bottom, the first one where two BEQs differ decides
function Rung({ title, children, highlight }: { title: string; children?: ReactNode; highlight?: boolean }) {
    return (
        <div className="relative pl-6">
            <span className={`absolute left-0 top-1.5 h-3 w-3 rounded-full border-2 ${highlight ? 'border-violet-500 bg-violet-500' : 'border-violet-500 bg-background'}`} />
            <div className="text-sm font-medium">{title}</div>
            {children && <div className="text-sm text-muted-foreground">{children}</div>}
        </div>
    );
}

export default function Logic() {
    const c = useEzbeqConfig();
    if (!c) return <Container className="max-w-5xl"><PageHeader title="Logic" description="Loading the settings…" /></Container>;

    const order = list(c.preferredauthor);
    const black = list(c.blacklistauthor);
    const through = String(c.uhdtrustthrough ?? '').trim().toLowerCase();
    const cut = order.findIndex(a => a.toLowerCase() === through);
    const kodi = Boolean(c.koditracklookup);
    const slots = Array.isArray(c.slots) ? (c.slots as number[]) : [];
    const lang = String(c.unknownlanguage || '') || 'English';

    return (
        <Container className="max-w-5xl">
            <PageHeader title="Logic"
                description="How GoWatchIt picks the BEQ for what's playing, with your current settings. Every BEQ for the title goes through these stages in order; change a setting in Configuration and this page follows." />

            <Stage icon={<Hand className="h-5 w-5" />} tone="green" kicker="Before anything else" title="Your own choice"
                summary="A Manual Override or Disable BEQ on a title skips the rules below.">
                <Rule title="Manual Override">That BEQ loads, whatever the rules would pick. If its author updates it, it waits in the review queue as "Manual Override BEQ updated" until you OK the new version.</Rule>
                <Rule title="Disable BEQ">Nothing loads for that title.</Rule>
                <Rule wide title="Where">Set with BEQ Selection on <Link className="underline" to="/matches">Current matches</Link>; all of them are listed on <Link className="underline" to="/overrides">Manual Overrides</Link>.</Rule>
            </Stage>
            <Down text="no override: find the BEQs" />

            <Stage icon={<Search className="h-5 w-5" />} tone="blue" kicker="Find" title="BEQs made for this title"
                summary="Only BEQs for the same movie or episode are considered.">
                <Rule title="Movies">Looked up by the TMDB ID Plex has for the movie. No ID in Plex: no BEQ ("Plex has no TMDB ID for this file").</Rule>
                <Rule title="TV episodes" setting={<OnOff on={Boolean(c.enabletvbeq)} />}>
                    The show's BEQs, for the right season; a BEQ that lists episodes must list this one. Season 0 specials only load a BEQ made for specials; a whole-series BEQ waits in the review queue.
                </Rule>
            </Stage>
            <Down text="each BEQ found must pass every check" />

            <Stage icon={<Filter className="h-5 w-5" />} tone="red" kicker="Must match" title="Checks a BEQ has to pass"
                summary="Fail any one and that BEQ is never used for this file.">
                <Rule title="Audio track" setting={<OnOff on={kodi} yes="Track from Kodi" no="Track from Plex" />}>
                    Made for the exact format of the track that's playing (e.g. DTS-HD MA 5.1 ≠ DTS-HD MA 7.1).
                    {kodi ? ` Kodi says which track is playing${c.kodifollowswitches ? ', and a track switch re-picks the BEQ' : ''}.` : ' Plex says which track is selected.'}
                    {' '}Codec detection: <OnOff on={Boolean(c.exactcodecdetection)} yes="exact" no="original GoWatchIt logic" />
                </Rule>
                <Rule title="Language">Made for the track's language. A track with no language counts as <Chip>{lang}</Chip></Rule>
                <Rule title="Edition">
                    A file with no edition (or Theatrical) uses BEQs with no edition. A file with an edition (Extended, Director's Cut…) uses BEQs for that edition. An edition BEQ is never used for a file without that edition.
                </Rule>
                <Rule title="Author notes on format">A note like "UHD only" or "Blu-ray only" keeps the BEQ off files of the other format.</Rule>
                <Rule title="Never-use authors">
                    {black.length ? <span className="flex flex-wrap gap-1">{black.map(a => <Chip key={a}>{a}</Chip>)}</span> : 'None set.'}
                </Rule>
                <Rule title="Blocked by you">A BEQ you blocked in the review queue (until its author updates it).</Rule>
            </Stage>
            <Down text="BEQs that passed: any that need your OK?" />

            <Stage icon={<Ban className="h-5 w-5" />} tone="amber" kicker="Waits for your OK" title="Held in the review queue"
                summary="If the BEQ that would win is held, nothing loads until you approve it (you get a notification when you play it).">
                <Rule title="Author warnings">
                    Held, one by one. Categories approved automatically:
                    <span className="flex flex-wrap gap-1 pt-1">
                        <Chip dim={!c.approveresolutionnotes}>"UHD / Blu-ray only": {c.approveresolutionnotes ? 'auto-approved' : 'held'}</Chip>
                        <Chip dim={!c.approvecodecnotes}>"Only for the X track": {c.approvecodecnotes ? 'auto-approved' : 'held'}</Chip>
                    </span>
                </Rule>
                <Rule title="AI-made BEQs" setting={<OnOff on={Boolean(c.holdaicreated)} yes="Held" no="Treated like any BEQ" />}>BEQs whose author marked them "AI Created".</Rule>
                <Rule title="BEQ with no edition, file with one" setting={<OnOff on={Boolean(c.autoapprovethreadcuts)} yes="Author approvals accepted" no="Always held" />}>
                    Held, unless its author confirmed in the AVSForum thread that it fits this edition (Accept Author Approvals).
                </Rule>
                <Rule title="Season 0 specials">A BEQ for the whole series or another season waits for your OK.</Rule>
            </Stage>
            <Down text="more than one BEQ left: pick the winner" />

            <Stage icon={<Trophy className="h-5 w-5" />} tone="violet" kicker="Winner" title="Comparing the BEQs that are left"
                summary="Checked from the top down; the first point where two BEQs differ decides.">
                <div className="md:col-span-2 rounded-lg border border-border bg-background/60 p-3">
                    <div className="space-y-3 border-l-2 border-violet-500/30 ml-1.5 pl-0">
                        {Boolean(c.holdaicreated) && <Rung title="Hand-made first">A hand-made BEQ beats an AI-made one, even one made for this episode. AI-made BEQs only come up when nothing hand-made fits your track.</Rung>}
                        <Rung title="Episode-specific">A BEQ made for this episode beats one for the whole season.</Rung>
                        <Rung title="Best edition fit">The BEQ that names your file's edition most closely.</Rung>
                        <Rung title="Disc label">A BEQ marked for the other format (Blu-ray on a 4K file) drops below the rest. Read from its edition or its note.</Rung>
                        <Rung highlight title="Disc preference">
                            {cut >= 0
                                ? <>A BEQ marked for your disc (UHD for a 4K file, Blu-ray for a 1080p file) from <b>{order.slice(0, cut + 1).join(', ')}</b> beats BEQs not marked for it, even from a higher author.</>
                                : <>Off: no author gets it (set "Prefer UHD / Blu-ray BEQs From" in Configuration).</>}
                        </Rung>
                        <Rung highlight title="Author order">
                            <span className="flex flex-wrap items-center gap-1 pt-1">
                                {order.map((a, i) => (
                                    <span key={a} className="flex items-center gap-1">
                                        <Chip dim={cut >= 0 && i > cut}>{a}{cut >= 0 && i <= cut ? ' · disc' : ''}</Chip>
                                        {i === cut && i < order.length - 1 && <span className="mx-1 h-5 border-l-2 border-dashed border-violet-500" title="Disc preference ends here" />}
                                        {i < order.length - 1 && i !== cut && <span className="text-muted-foreground">›</span>}
                                    </span>
                                ))}
                                {order.length === 0 && 'No order set: any author.'}
                            </span>
                            {order.length > 0 && <span className="block pt-1">Authors not listed come after these.</span>}
                        </Rung>
                        <Rung title="Most specific">A BEQ made for just your track's format beats one listed for several.</Rung>
                        <Rung title="Tie-break words">Words the BEQ's edition shares with your file name (e.g. Criterion, Remastered, IMAX).</Rung>
                        <Rung title={'"Version 2" note'}>A BEQ noted as updated or version 2.</Rung>
                    </div>
                </div>
                <Rule title="Same filters">BEQs with identical filters under different labels aren't a real choice: one is used.</Rule>
                <Rule title="Still tied">Equal on everything: waits in the review queue as "Tie" for you to pick one.</Rule>
                <Rule wide title="UHD / Blu-ray mix differs">
                    The pick isn't marked for your disc, while an author below the line has one marked for it (UHD for a 4K file, Blu-ray for a 1080p file) with bass more than 10 dB apart: that disc may have a different mix, so it waits for you to pick.
                </Rule>
            </Stage>
            <Down text="one winner" />

            <Stage icon={<Volume2 className="h-5 w-5" />} tone="green" kicker="Load" title="Sending it to the miniDSP"
                summary="What happens when the winner loads and when playback ends.">
                <Rule title="Where" setting={<OnOff on={!c.dryrun} yes="Live" no="Test Mode: nothing sent" />}>
                    miniDSP slot{slots.length === 1 ? '' : 's'} <Chip>{slots.length ? slots.join(', ') : 'none set'}</Chip>, input gain set to <Chip>{Number(c.normalinputgaindb ?? 0)} dB</Chip>. The catalogue's MV figure is never applied.
                </Rule>
                <Rule title="When" setting={<OnOff on={Boolean(c.kodifaststart)} yes="Kodi signals" no="Plex only" />}>
                    {c.kodifaststart
                        ? 'Loads as soon as Kodi starts playing (about 7 s before Plex reports it). Pausing in Kodi unloads it; playing again reloads it; stopping unloads it.'
                        : 'Loads when Plex reports playback; unloads on pause and stop.'}
                </Rule>
                <Rule wide title="Notifications">
                    <span className="flex flex-wrap gap-1">
                        <Chip dim={!c.notifyonload}><UserCheck className="h-3 w-3 mr-1" />On load: {c.notifyonload ? 'on' : 'off'}</Chip>
                        <Chip dim={!c.notifyonunload}>On unload: {c.notifyonunload ? 'on' : 'off'}</Chip>
                        <Chip dim={!c.notifyonload}><CheckCircle2 className="h-3 w-3 mr-1" />Held BEQ: {c.notifyonload ? 'every play' : 'off (follows On load)'}</Chip>
                    </span>
                </Rule>
            </Stage>
            <p className="text-xs text-muted-foreground pt-4">Reflects the saved settings; it updates when you save Configuration.</p>
        </Container>
    );
}
