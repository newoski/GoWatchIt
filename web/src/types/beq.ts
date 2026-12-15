import { API_BASE_URL } from '../lib/const';

export interface BeqEntry {
    id: string;
    title: string;
    year: number;
    audioTypes: string[];
    author: string;
    edition: string;
    note: string;
    warning: string[] | null;
    language: string;
    digest: string;
    label?: string;
}

export interface BeqHold {
    Kind: string;
    Category: string;
    Text: string;
    RelabelTo: string;
}

export interface BeqCandidate {
    Entry: BeqEntry;
    OK: boolean;
    Reason: string;
    Hold: BeqHold | null;
}

export interface BeqSubject {
    titleKey: string;
    ratingKey: string;
    title: string;
    year: number;
    kind: string;
    kindSource?: string;
    parent?: string;
    file: { Codec: string; Resolution: string; Edition: string; Languages: string[] | null; Season?: number; Episode?: number };
    track: string;
    trackSource: string;
    codecSource: string;
    fileName: string;
}

export interface BeqMatch {
    subject: BeqSubject;
    status: 'Loads' | 'Held' | 'No match' | 'Overridden' | 'Never';
    chosen?: BeqEntry;
    chosenText: string;
    codec: string;
    why: string;
    held?: BeqCandidate;
    ties?: BeqEntry[];
    candidates: BeqCandidate[];
    override?: { Mode: string; EntryID: string; Digest: string } | null;
    checkedAt: number;
    source: string;
}

export interface QueueItem {
    entryId: string;
    digest: string;
    titleKey: string;
    title: string;
    year: number;
    label: string;
    kind: string;
    category: string;
    text: string;
    relabelTo: string;
    ties?: BeqEntry[];
    status: string;
    createdAt: number;
    lastSeen: number;
}

export interface FixRow {
    id: number;
    entryId: string;
    kind: 'relabel' | 'also_cut' | 'exclude' | 'extra_codec';
    value: string;
    enabled: boolean;
    title: string;
    label: string;
    note: string;
}

export interface OverrideRow {
    titleKey: string;
    mode: 'pin' | 'never';
    entryId: string;
    digest: string;
    title: string;
    label: string;
    entryTitle: string;
    note: string;
    updatedAt: number;
}

// how the page names a match status: Overridden / Never are Manual Override / BEQ disabled
export function statusText(s: string): string {
    return s === 'Overridden' ? 'Manual Override' : s === 'Never' ? 'BEQ disabled' : s;
}

export interface ScanStatus {
    running: boolean;
    done: number;
    total: number;
    started: number;
    finished: number;
    error: string;
    counts: Record<string, number>;
    newHolds: number;
    nextAuto?: number;
    autoWaiting?: boolean;
    removed?: number;
}

// author · edition · codecs; GoWatchIt sends the label (edition only when it names one), older records fall back here
export function entryLabel(e: BeqEntry): string {
    if (e.label) return e.label;
    const ed = (e.edition || '').trim();
    let s = [e.author, ed, (e.audioTypes || []).join('/')].filter(Boolean).join(' · ');
    if (e.language && e.language !== 'English' && e.language !== 'Unknown') s += ` · ${e.language}`;
    return s;
}

export async function beqApi<T>(path: string, init?: RequestInit): Promise<T> {
    const res = await fetch(`${API_BASE_URL}/beq${path}`, {
        ...init,
        headers: { 'Content-Type': 'application/json', ...(init?.headers || {}) },
    });
    const body = await res.json().catch(() => ({}));
    if (!res.ok) {
        throw new Error((body as { error?: string }).error || `HTTP ${res.status}`);
    }
    return body as T;
}

export interface Classification {
    kind: 'movie' | 'episode' | 'clip';
    show?: string;
    film?: string;
    season?: number;
    episode?: number;
    how: string;
    skipped: boolean;
    skipWhy?: string;
    warnings?: string[];
}

export interface ActiveResponse {
    active: { playing: boolean; paused: boolean; titleKey?: string; since?: number };
    match?: BeqMatch;
    queue?: QueueItem[];
}
