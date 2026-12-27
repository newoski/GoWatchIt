import { ConfigSection } from './config';

// This object stores all config options
export const CONFIG_SCHEMA: ConfigSection[] = [
    {
        name: 'ezbeq',
        title: 'ezBEQ',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: 'Load BEQs with ezBEQ',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Connection'
            },
            {
                key: 'url',
                label: 'ezBEQ Address',
                description: 'Host name or IP of the ezBEQ server',
                type: 'text',
                defaultValue: 'ezbeq.local',
                placeholder: 'ezbeq.local',
                section: 'ezbeq',
                group: 'Connection'
            },
            {
                key: 'port',
                label: 'ezBEQ Port',
                description: 'Usually 8080',
                type: 'text',
                defaultValue: '8080',
                placeholder: '8080',
                section: 'ezbeq',
                group: 'Connection'
            },
            {
                key: 'scheme',
                label: 'ezBEQ Scheme',
                description: 'HTTP unless your ezBEQ uses HTTPS',
                type: 'select',
                options: [
                    { label: 'HTTP', value: 'http' },
                    { label: 'HTTPS', value: 'https' }
                ],
                section: 'ezbeq',
                group: 'Connection'
            },
            {
                key: 'slots',
                label: 'miniDSP Slots',
                description: 'miniDSP preset slot(s) to load BEQs into.',
                type: 'numberArray',
                defaultValue: [1],
                section: 'ezbeq',
                group: 'Loading'
            },
            {
                key: 'normalinputgaindb',
                label: 'Normal Input Gain (dB)',
                description: 'miniDSP input gain set on every BEQ load and unload. Leave at 0 unless you keep headroom. BEQ MV suggestions are a system-level (AVR) volume change and are never applied to the miniDSP.',
                type: 'number',
                min: -72,
                max: 12,
                step: 0.5,
                defaultValue: 0,
                section: 'ezbeq',
                group: 'Loading'
            },
            {
                key: 'dryrun',
                label: 'Test Mode',
                description: 'Log what would load, without loading anything.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Loading'
            },
            {
                key: 'enabletvbeq',
                label: 'TV BEQ',
                description: 'Load BEQs for TV episodes.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Loading'
            },
            {
                key: 'notifyonload',
                label: 'Notify On Load',
                description: 'Phone notification when a BEQ loads, is held for review or can\'t load (needs Home Assistant).',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Loading'
            },
            {
                key: 'notifyonunload',
                label: 'Notify On Unload',
                description: 'Phone notification when a BEQ unloads (needs Home Assistant).',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Loading'
            },
            {
                key: 'kodifaststart',
                label: 'Use Kodi Playback Signals',
                description: 'Loads the BEQ about 7 s faster when Kodi starts, and acts as a safety net when Plex misses a pause, resume or stop. Off = Plex\'s slower signals only.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodiclipfolders',
                label: 'Clip Folders',
                description: 'Clips Kodi plays straight from these folders (not in Plex), like your bass test samples, load the BEQ their film uses. The film comes from the "Title (Year)" in the file name. Folder names, separated by commas. Files whose name starts with _BEQ_ count too, wherever they are. Needs Use Kodi Playback Signals.',
                type: 'text',
                defaultValue: '_Samples',
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'koditracklookup',
                label: 'Ask Kodi Which Track Is Playing',
                description: 'With PlexKodiConnect, Plex doesn\'t know which audio track Kodi picked. Off = use the track Plex has stored.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodifollowswitches',
                label: 'Follow Track Switches',
                description: 'While a title plays, switching audio tracks in Kodi chooses the BEQ again (e.g. switching to stereo unloads it).',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodiurl',
                label: 'Kodi Address',
                description: 'Kodi\'s web server (in Kodi: Settings › Services › Control). Blank = the Plex player\'s address, port 8080.',
                type: 'kodiAddress',
                placeholder: '192.168.1.50:8080',
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodiuser',
                label: 'Kodi Username',
                description: 'Only if Kodi asks for one',
                type: 'text',
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodipassword',
                label: 'Kodi Password',
                description: 'Only if Kodi asks for one',
                type: 'password',
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodipollseconds',
                label: 'Kodi Check Interval',
                description: 'How often GoWatchIt asks Kodi which track is playing.',
                type: 'numberChoice',
                options: [{ label: '2 s', value: '2' }, { label: '3 s', value: '3' }, { label: '5 s (default)', value: '0' }, { label: '10 s', value: '10' }, { label: '15 s', value: '15' }, { label: '30 s', value: '30' }],
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'kodiconfirmpolls',
                label: 'Checks Before a Switch Counts',
                description: 'A new track must show on this many checks in a row before the BEQ changes, so flicking through tracks doesn\'t reload BEQs.',
                type: 'numberChoice',
                options: [{ label: '1 check (switch at once)', value: '1' }, { label: '2 checks (default)', value: '0' }, { label: '3 checks', value: '3' }, { label: '4 checks', value: '4' }, { label: '5 checks', value: '5' }],
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'koditimeoutseconds',
                label: 'Kodi Answer Timeout',
                description: 'How long to wait for Kodi before using the track Plex has stored.',
                type: 'numberChoice',
                options: [{ label: '2 s', value: '2' }, { label: '4 s (default)', value: '0' }, { label: '6 s', value: '6' }, { label: '10 s', value: '10' }, { label: '15 s', value: '15' }],
                section: 'ezbeq',
                group: 'Kodi'
            },
            {
                key: 'autoscantime',
                label: 'Scan Library Automatically',
                description: 'Scans the library once a day at this time, so new BEQs show on the Matches page, and ones that need a decision wait in the Review Queue, before you press play. If something is playing then, it waits until playback stops.',
                type: 'select',
                options: [{ label: 'Off', value: 'off' }, ...Array.from({ length: 48 }, (_, i) => {
                    const h = Math.floor(i / 2), m = i % 2 ? '30' : '00';
                    const value = `${String(h).padStart(2, '0')}:${m}`;
                    const label = `${h % 12 === 0 ? 12 : h % 12}:${m} ${h < 12 ? 'AM' : 'PM'}`;
                    return { label, value };
                })],
                section: 'ezbeq',
                group: 'Library Scan'
            },
            {
                key: 'scanmovielibraries',
                label: 'Movie Libraries',
                description: 'Plex movie libraries the "Scan whole library" button checks.',
                type: 'movieLibraries',
                placeholder: 'Movies, 4K Movies',
                section: 'ezbeq',
                group: 'Library Scan'
            },
            {
                key: 'scantvlibraries',
                label: 'TV Libraries',
                description: 'Plex TV libraries the scan checks (only when TV BEQ is on).',
                type: 'tvLibraries',
                placeholder: 'TV Shows',
                section: 'ezbeq',
                group: 'Library Scan'
            },
            {
                key: 'mediafolders',
                label: 'Media Folders',
                description: 'Tell GoWatchIt whether a folder holds movies, TV or both. A folder not listed counts as both: a file whose name has a season and episode (S01E02, 1x02, Show.Name.101) is an episode, anything else a movie. Plex TV libraries are always TV. The most specific folder wins, so a sub-folder can differ from its parent.',
                type: 'mediaFolders', wide: true,
                placeholder: '/movies = movies; /movies/Marvel Collection = both; /tv = tv',
                section: 'ezbeq',
                group: 'Library Scan'
            },
            {
                key: 'episodefilepatterns',
                label: 'Episode File Names (Advanced)',
                description: 'Leave blank. Built in: Show.Name.101.Title (season 1, episode 01), Show - S01E02 (also S01.E02, S01 E02, s01e02, S01E02E03), Show - 1x02, Show Season 1 Episode 2, and S01E02 / 1x02 with no show (the show is then the folder name). To use your own instead: regular expressions with (?P<show>…) (?P<season>…) (?P<episode>…) groups, several separated by ||.',
                type: 'text',
                section: 'ezbeq',
                group: 'Library Scan'
            },
            {
                key: 'cliptitlepatterns',
                label: 'Post-Credits Clip Titles (Advanced)',
                description: 'Plex titles that look like a post-credits clip ("Iron Man Post Credits Scene #2", "Shang-Chi Mid-Credits Scene") load the film\'s BEQ. Leave blank for the built-in rule. Advanced: your own regular expressions, separated by ||; the film is the title with the match removed.',
                type: 'text',
                section: 'ezbeq',
                group: 'Library Scan'
            },
            {
                key: 'exactcodecdetection',
                label: 'Exact Codec Detection',
                description: 'Read the audio format from Plex\'s technical fields (codec, profile, channels), e.g. DTS:X, LPCM 5.1. Off = read Plex\'s display names (original behaviour).',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Matching Rules'
            },
            {
                key: 'unknownlanguage',
                label: 'Language When Plex Has None',
                description: 'When Plex doesn\'t know a track\'s language, prefer BEQs made for this language.',
                type: 'language',
                placeholder: 'English',
                section: 'ezbeq',
                group: 'Matching Rules'
            },
            {
                key: 'holdaicreated',
                label: 'Hold AI-Made BEQs for Review',
                description: 'BEQs the author marked "AI Created" wait in the review queue until approved. Off = treat them like any other BEQ.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Review Queue'
            },
            {
                key: 'autoapprovethreadcuts',
                label: 'Accept Author Approvals',
                description: 'Use a BEQ for another edition when its author confirmed in the AVSForum BEQ thread that it fits. Off = those wait in the review queue too.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Review Queue'
            },
            {
                key: 'approveresolutionnotes',
                label: 'Approve "UHD Only" / "Blu-ray Only" Warnings',
                description: 'Warnings that only restrict the resolution, which GoWatchIt checks itself. On = approved as a category instead of one by one.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Review Queue'
            },
            {
                key: 'approvecodecnotes',
                label: 'Approve "Only for the X Track" Warnings',
                description: 'Warnings that only restrict the codec, which the codec check already enforces. On = approved as a category.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq',
                group: 'Review Queue'
            },
            {
                key: 'preferredauthor',
                label: 'Preferred Authors',
                description: 'In order of preference; use the arrows to reorder. Authors not listed are still used when none of these has a BEQ for the title. Recommended: aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007.',
                type: 'authorOrder',
                placeholder: 'aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007',
                section: 'ezbeq',
                group: 'Authors'
            },
            {
                key: 'uhdtrustthrough',
                label: 'Prefer UHD / Blu-ray BEQs From',
                description: 'A BEQ marked for your disc (UHD for a 4K file, Blu-ray for a 1080p file; in its edition or note) from these authors wins over BEQs not marked for it, even from a higher author. Marked BEQs from authors below the line never win on their own: if their bass differs by more than 10 dB from the pick, the title waits in the review queue ("UHD mix differs" / "Blu-ray mix differs").',
                type: 'uhdTrustLine', wide: true,
                section: 'ezbeq',
                group: 'Authors'
            },
            {
                key: 'blacklistauthor',
                label: 'Never Use These Authors',
                description: 'Tick authors whose BEQs should never load. Wins over Preferred Authors.',
                type: 'authorSet', wide: true,
                placeholder: 'author1, author2',
                section: 'ezbeq',
                group: 'Authors'
            },
            {
                key: 'showdashboard',
                label: 'Show Dashboard',
                description: 'Show the Dashboard page. Off = GoWatchIt opens on Configuration.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq',
                group: 'Interface'
            }
            // hidden: kodiport (Kodi Address takes host:port), kodibackstop (part of Use Kodi Playback Signals);
            // not supported yet: stopplexifmismatch, useavrcodecsearch, avrbrand, avrip
        ]
    },
    {
        name: 'homeassistant',
        title: 'Home Assistant',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: "Use Home Assistant (for notifications)",
                type: 'checkbox',
                defaultValue: false,
                section: 'homeassistant'
            },
            {
                key: 'url',
                label: 'Home Assistant Address',
                description: "Host name or IP of Home Assistant",
                type: 'text',
                defaultValue: 'homeassistant.local',
                placeholder: 'homeassistant.local',
                section: 'homeassistant'
            },
            {
                key: 'port',
                label: 'Home Assistant Port',
                description: "Usually 8123",
                type: 'text',
                defaultValue: '8123',
                placeholder: '8123',
                section: 'homeassistant'
            },
            {
                key: 'scheme',
                label: 'Home Assistant Scheme',
                description: "HTTP unless your Home Assistant uses HTTPS",
                type: 'select',
                options: [
                    { label: 'HTTP', value: 'http' },
                    { label: 'HTTPS', value: 'https' }
                ],
                section: 'homeassistant'
            },
            {
                key: 'token',
                label: 'Home Assistant Token',
                description: "A long-lived access token (Home Assistant: your profile › Security)",
                type: 'text',
                placeholder: 'ey.xyz',
                section: 'homeassistant'
            },
            {
                key: 'notifyendpointname',
                label: 'Notify Service',
                description: "The notify service for your phone, e.g. notify.mobile_app_iphone",
                type: 'text',
                placeholder: 'notify.mobile_app_iphone',
                section: 'homeassistant'
            },
            {
                key: "notifydisplaytime",
                label: 'Notification Display Time (s)',
                description: "Seconds the notification stays on screen.",
                type: "number",
                defaultValue: 15,
                section: "homeassistant"
            }

        ]
    },
    {
        name: 'plex',
        title: 'Plex',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: "Use Plex webhooks",
                type: 'checkbox',
                defaultValue: false,
                section: 'plex'
            },
            {
                key: 'url',
                label: 'Plex Address',
                description: "Host name or IP of your Plex server",
                type: 'text',
                placeholder: 'plex.local',
                section: 'plex'
            },
            {
                key: 'port',
                label: 'Plex Port',
                description: "Usually 32400",
                type: 'text',
                defaultValue: '32400',
                section: 'plex'
            },
            {
                key: 'scheme',
                label: 'Plex Scheme',
                description: "HTTP unless your Plex uses HTTPS",
                type: 'select',
                options: [
                    { label: 'HTTP', value: 'http' },
                    { label: 'HTTPS', value: 'https' }
                ],
                section: 'plex'
            },
            {
                key: 'ownernamefilter',
                label: 'Owner Name Filter',
                description: "Only this Plex account's playback triggers BEQs. Blank = any account.",
                type: 'text',
                section: 'plex'
            },
            {
                key: 'deviceuuidfilter',
                label: 'Device UUID Filter',
                description: "Only this player's playback triggers BEQs (set it to your theater player). Blank = any player.",
                type: 'text',
                section: 'plex'
            }
        ]
    }
    // not supported yet (hidden): Generic Media Player / Jellyfin, HDMI signal sync
];
