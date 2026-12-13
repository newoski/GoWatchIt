import { useEffect, useState } from 'react';
import { beqApi } from '../../types/beq';

// Pickers for the BEQ settings: choices come from Plex (libraries, folders) and the BEQ catalogue (authors,
// languages) so settings are picked, not typed. Each falls back to a plain text box when its source can't be
// reached, and says why.

const box = 'rounded-md border border-border bg-background p-2 text-sm';
const small = 'rounded-md border border-border bg-background px-2 py-1 text-sm';

// one request per page load for each source
const cache: Record<string, Promise<unknown>> = {};
function useSource<T>(path: string): { data: T | null; error: string } {
    const [data, setData] = useState<T | null>(null);
    const [error, setError] = useState('');
    useEffect(() => {
        if (!cache[path]) cache[path] = beqApi<T>(path);
        (cache[path] as Promise<T>).then(setData).catch(e => {
            delete cache[path];
            setError((e as Error).message);
        });
    }, [path]);
    return { data, error };
}

export interface CatalogueMeta { authors: string[]; languages: string[]; audioTypes: string[] }
export interface PlexLibrary { key: string; title: string; type: 'movie' | 'show'; locations: string[] }

export function useCatalogue() { return useSource<CatalogueMeta>('/catalogue'); }

function Fallback({ error, value, onChange, placeholder }: { error: string; value: string; onChange: (v: string) => void; placeholder?: string }) {
    return (
        <div className="space-y-1 w-full max-w-xl">
            <input className={`${box} w-full`} value={value} placeholder={placeholder} onChange={e => onChange(e.target.value)} />
            <div className="text-xs text-destructive">Couldn't load the choices ({error}); type it instead.</div>
        </div>
    );
}

// ---- Media folders: rows of folder + what it holds ----

const FOLDER_TYPES = [
    { value: 'both', label: 'Movies and TV (decide per file)' },
    { value: 'movies', label: 'Movies only' },
    { value: 'tv', label: 'TV only' },
];

interface FolderRow { path: string; type: string }

export function parseFolders(v: string): FolderRow[] {
    return String(v || '').split(/[;\n]/).map(x => x.trim()).filter(Boolean).map(x => {
        const i = x.lastIndexOf('=');
        if (i < 0) return { path: x, type: 'both' };
        const t = x.slice(i + 1).trim().toLowerCase();
        return { path: x.slice(0, i).trim(), type: t === 'mixed' ? 'both' : t === 'movie' ? 'movies' : t === 'shows' ? 'tv' : t };
    });
}

function joinFolders(rows: FolderRow[]): string {
    return rows.filter(r => r.path.trim()).map(r => `${r.path.trim()} = ${r.type}`).join('; ');
}

export function MediaFoldersEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
    const { data, error } = useSource<{ folders: string[]; scanned: number }>('/plex/folders');
    // rows live here (so a new, still empty row stays on screen); the saved value is the filled-in rows
    const [rows, setRows] = useState<(FolderRow & { typing?: boolean })[]>(() => parseFolders(value));
    useEffect(() => {
        // only when the saved value changes from outside (page load, reset); our own edits already match it
        setRows(current => joinFolders(current) === joinFolders(parseFolders(value)) ? current : parseFolders(value));
    }, [value]);
    const set = (next: (FolderRow & { typing?: boolean })[]) => {
        setRows(next);
        onChange(joinFolders(next));
    };
    const folders = data?.folders || [];
    const used = new Set(rows.map(r => r.path.toLowerCase()));

    return (
        <div className="space-y-2 w-full">
            {rows.length === 0 && <div className="text-sm text-muted-foreground">No folders listed: every folder is "Movies and TV (decide per file)".</div>}
            {rows.map((r, i) => {
                const known = folders.some(f => f.toLowerCase() === r.path.toLowerCase());
                const freeText = r.typing || (!!r.path && !known && !!data) || !!error;
                return (
                    <div key={i} className="flex flex-wrap items-center gap-2">
                        {freeText ? (
                            <input className={`${small} flex-1 min-w-[280px]`} value={r.path} placeholder="Folder path, as Plex shows it"
                                onChange={e => set(rows.map((x, j) => j === i ? { ...x, path: e.target.value } : x))} />
                        ) : (
                            <select className={`${small} flex-1 min-w-[280px]`} value={r.path}
                                onChange={e => set(rows.map((x, j) => j === i ? (e.target.value === '__type' ? { ...x, typing: true } : { ...x, path: e.target.value }) : x))}>
                                <option value="">Choose a folder…</option>
                                {folders.map(f => (
                                    <option key={f} value={f} disabled={used.has(f.toLowerCase()) && f.toLowerCase() !== r.path.toLowerCase()}>{f}</option>
                                ))}
                                <option value="__type">Type a path instead…</option>
                            </select>
                        )}
                        <span className="text-sm">holds</span>
                        <select className={small} value={r.type} onChange={e => set(rows.map((x, j) => j === i ? { ...x, type: e.target.value } : x))}>
                            {FOLDER_TYPES.map(t => <option key={t.value} value={t.value}>{t.label}</option>)}
                            {!FOLDER_TYPES.some(t => t.value === r.type) && <option value={r.type}>{r.type} (not valid: pick one)</option>}
                        </select>
                        <button type="button" className="text-sm text-destructive hover:underline" onClick={() => set(rows.filter((_, j) => j !== i))}>Remove</button>
                        {freeText && data && r.path && !known && (
                            <span className="text-xs text-muted-foreground w-full">Not a folder Plex reported; check the spelling against Plex's Get Info → Files.</span>
                        )}
                        {!r.path && <span className="text-xs text-muted-foreground w-full">Choose a folder; a row without one isn't saved.</span>}
                    </div>
                );
            })}
            <button type="button" className="text-sm hover:underline" onClick={() => setRows([...rows, { path: '', type: 'both' }])}>+ Add a folder</button>
            <div className="text-xs text-muted-foreground">
                {error ? `Couldn't list Plex's folders (${error}); type paths instead.`
                    : data ? (data.scanned ? 'Folders come from your Plex libraries and the titles found by the last scan.'
                        : 'Only the library folders are listed until you run "Scan whole library" on the Current matches page; then their sub-folders appear too.')
                        : 'Loading folders from Plex…'}
            </div>
        </div>
    );
}

// ---- Plex libraries for the scan ----

export function LibraryPicker({ value, onChange, kind }: { value: string; onChange: (v: string) => void; kind: 'movie' | 'show' }) {
    const { data, error } = useSource<PlexLibrary[]>('/plex/libraries');
    if (error) return <Fallback error={error} value={value} onChange={onChange} placeholder="Library names, comma separated" />;
    if (!data) return <span className="text-sm text-muted-foreground">Loading libraries…</span>;
    const libs = data.filter(l => l.type === kind);
    const v = String(value || '').trim();
    const mode = v === '' ? 'all' : v.toLowerCase() === 'none' ? 'none' : 'some';
    const picked = new Set(mode === 'some' ? v.split(',').map(x => x.trim().toLowerCase()) : []);
    const toggle = (title: string, on: boolean) => {
        const next = libs.filter(l => (l.title.toLowerCase() === title.toLowerCase() ? on : picked.has(l.title.toLowerCase()))).map(l => l.title);
        onChange(next.length ? next.join(', ') : 'none');
    };
    const missing = [...picked].filter(p => !libs.some(l => l.title.toLowerCase() === p));
    return (
        <div className="space-y-1 text-sm">
            <select className={small} value={mode} onChange={e => onChange(e.target.value === 'all' ? '' : e.target.value === 'none' ? 'none' : libs.map(l => l.title).join(', '))}>
                <option value="all">All {kind === 'movie' ? 'movie' : 'TV'} libraries</option>
                <option value="some">Only the ones I tick</option>
                <option value="none">None</option>
            </select>
            {mode === 'some' && libs.map(l => (
                <label key={l.key} className="flex items-center gap-2">
                    <input type="checkbox" checked={picked.has(l.title.toLowerCase())} onChange={e => toggle(l.title, e.target.checked)} />
                    {l.title} <span className="text-xs text-muted-foreground">{l.locations.join(', ')}</span>
                </label>
            ))}
            {libs.length === 0 && <div className="text-xs text-muted-foreground">Plex has no {kind === 'movie' ? 'movie' : 'TV'} libraries.</div>}
            {missing.length > 0 && <div className="text-xs text-destructive">Not found in Plex: {missing.join(', ')}. Untick or re-pick.</div>}
        </div>
    );
}

// ---- Authors ----

// the recommended order (closest to aron7awol's approach first)
const RECOMMENDED_AUTHORS = ['aron7awol', 't1g8rsfan', 'mobe1969', 'mikejl', 'kaelaria', 'halcyon888', 'bombaycat007'];

export function AuthorOrderEditor({ value, onChange }: { value: string; onChange: (v: string) => void }) {
    const { data, error } = useCatalogue();
    const list = String(value || '').split(',').map(x => x.trim()).filter(Boolean);
    if (error) return <Fallback error={error} value={value} onChange={onChange} placeholder="author1, author2" />;
    const set = (l: string[]) => onChange(l.join(', '));
    const move = (i: number, d: number) => {
        const l = [...list];
        const [x] = l.splice(i, 1);
        l.splice(i + d, 0, x);
        set(l);
    };
    const others = (data?.authors || []).filter(a => !list.some(x => x.toLowerCase() === a.toLowerCase()));
    const recommended = RECOMMENDED_AUTHORS.filter(a => !data || data.authors.includes(a));
    return (
        <div className="space-y-1 text-sm min-w-[260px]">
            {list.join(',') !== recommended.join(',') && (
                <button type="button" className="text-xs hover:underline" onClick={() => set(recommended)}>Use the recommended order</button>
            )}
            {list.length === 0 && <div className="text-muted-foreground">No order: any author.</div>}
            {list.map((a, i) => (
                <div key={a} className="flex items-center gap-2">
                    <span className="w-6 text-right text-muted-foreground">{i + 1}.</span>
                    <span className="flex-1">{a}{data && !data.authors.some(x => x.toLowerCase() === a.toLowerCase()) && <span className="text-xs text-destructive"> (not in the catalogue)</span>}</span>
                    <button type="button" disabled={i === 0} onClick={() => move(i, -1)} className="px-1 disabled:opacity-30" aria-label="Move up">↑</button>
                    <button type="button" disabled={i === list.length - 1} onClick={() => move(i, 1)} className="px-1 disabled:opacity-30" aria-label="Move down">↓</button>
                    <button type="button" onClick={() => set(list.filter((_, j) => j !== i))} className="px-1 text-destructive" aria-label="Remove">✕</button>
                </div>
            ))}
            {others.length > 0 && (
                <select className={small} value="" onChange={e => e.target.value && set([...list, e.target.value])}>
                    <option value="">+ Add an author…</option>
                    {others.map(a => <option key={a} value={a}>{a}</option>)}
                </select>
            )}
        </div>
    );
}

// UHD trust line: pick the last trusted author in the current author order; the list shows who is above and below
export function UHDTrustLinePicker({ value, order, onChange }: { value: string; order: string; onChange: (v: string) => void }) {
    const list = order.split(',').map(x => x.trim()).filter(Boolean);
    const cut = list.findIndex(a => a.toLowerCase() === value.trim().toLowerCase());
    return (
        <div className="space-y-2 text-sm min-w-[260px]">
            <select className={small} value={cut >= 0 ? list[cut] : 'none'} onChange={e => onChange(e.target.value)}>
                <option value="none">No one (author order only)</option>
                {list.map((a, i) => <option key={a} value={a}>{i === 0 ? a : `${list[0]} … ${a}`}</option>)}
            </select>
            <div className="rounded-md border border-border p-2 space-y-0.5">
                {list.map((a, i) => (
                    <div key={a}>
                        <span className={i <= cut ? '' : 'text-muted-foreground'}>{i + 1}. {a}</span>
                        {i === cut && i < list.length - 1 && <div className="my-1 border-t-2 border-dashed border-primary text-[10px] uppercase tracking-wide text-primary pt-0.5">Disc preference ends here</div>}
                    </div>
                ))}
                {list.length === 0 && <div className="text-muted-foreground">Set Preferred Authors first.</div>}
                {value.trim() && value !== 'none' && cut < 0 && list.length > 0 && <div className="text-xs text-destructive">"{value}" isn't in Preferred Authors: no one gets the UHD preference.</div>}
            </div>
        </div>
    );
}

export function AuthorSetPicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
    const { data, error } = useCatalogue();
    if (error) return <Fallback error={error} value={value} onChange={onChange} placeholder="author1, author2" />;
    if (!data) return <span className="text-sm text-muted-foreground">Loading authors…</span>;
    const picked = new Set(String(value || '').split(',').map(x => x.trim().toLowerCase()).filter(Boolean));
    const toggle = (a: string, on: boolean) => {
        const next = data.authors.filter(x => (x === a ? on : picked.has(x.toLowerCase())));
        onChange(next.join(', '));
    };
    return (
        <div className="grid grid-cols-2 gap-x-4 gap-y-1 text-sm">
            {data.authors.map(a => (
                <label key={a} className="flex items-center gap-2">
                    <input type="checkbox" checked={picked.has(a.toLowerCase())} onChange={e => toggle(a, e.target.checked)} />{a}
                </label>
            ))}
        </div>
    );
}

// ---- Language ----

export function LanguagePicker({ value, onChange }: { value: string; onChange: (v: string) => void }) {
    const { data, error } = useCatalogue();
    if (error) return <Fallback error={error} value={value} onChange={onChange} placeholder="English" />;
    const langs = data?.languages || [];
    return (
        <select className={box} value={String(value || '')} onChange={e => onChange(e.target.value)}>
            <option value="">English (default)</option>
            {langs.filter(l => l !== 'English').map(l => <option key={l} value={l}>{l}</option>)}
            {value && !langs.includes(String(value)) && <option value={String(value)}>{String(value)} (not in the catalogue)</option>}
        </select>
    );
}

// ---- Port: digits only ----

export function PortInput({ value, onChange, placeholder }: { value: string; onChange: (v: string) => void; placeholder?: string }) {
    const v = String(value ?? '');
    const bad = v !== '' && !(Number(v) >= 1 && Number(v) <= 65535 && /^\d+$/.test(v));
    return (
        <div className="space-y-1">
            <input type="number" min={1} max={65535} className={`${box} w-32`} value={v} placeholder={placeholder}
                onChange={e => onChange(e.target.value.replace(/\D/g, ''))} />
            {bad && <div className="text-xs text-destructive">1–65535, or blank</div>}
        </div>
    );
}

// ---- Kodi address with a Test button (uses the values on the form, before saving) ----

export function KodiAddressInput({ value, onChange, placeholder, others }: { value: string; onChange: (v: string) => void; placeholder?: string; others: Record<string, unknown> }) {
    const [result, setResult] = useState<{ ok: boolean; message: string } | null>(null);
    const [busy, setBusy] = useState(false);
    const test = async () => {
        setBusy(true);
        try {
            setResult(await beqApi<{ ok: boolean; message: string }>('/kodi/test', {
                method: 'POST',
                body: JSON.stringify({ address: value, port: String(others.kodiport ?? ''), user: String(others.kodiuser ?? ''), password: String(others.kodipassword ?? '') }),
            }));
        } catch (e) {
            setResult({ ok: false, message: (e as Error).message });
        }
        setBusy(false);
    };
    return (
        <div className="space-y-1 max-w-md">
            <div className="flex gap-2">
                <input className={`${box} flex-1`} value={value} placeholder={placeholder} onChange={e => { onChange(e.target.value.trim()); setResult(null); }} />
                <button type="button" className={`${small} hover:bg-muted`} onClick={test} disabled={busy}>{busy ? 'Testing…' : 'Test'}</button>
            </div>
            {result && <div className={`text-xs ${result.ok ? 'text-green-600' : 'text-destructive'}`}>{result.message}</div>}
        </div>
    );
}
