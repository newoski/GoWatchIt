import { ConfigSection } from './config';

// This object stores all config options
export const CONFIG_SCHEMA: ConfigSection[] = [
    {
        name: 'ezbeq',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: 'Use EzBEQ',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'url',
                label: 'EzBEQ URL',
                description: 'EzBEQ hostname or IP',
                type: 'text',
                defaultValue: 'ezbeq.local',
                placeholder: 'ezbeq.local',
                section: 'ezbeq'
            },
            {
                key: 'port',
                label: 'EzBEQ Port',
                description: 'EzBEQ Port',
                type: 'text',
                defaultValue: '8080',
                placeholder: '8080',
                section: 'ezbeq'
            },
            {
                key: 'scheme',
                label: 'EzBEQ Scheme',
                description: 'EzBEQ Scheme',
                type: 'select',
                options: [
                    { label: 'HTTP', value: 'http' },
                    { label: 'HTTPS', value: 'https' }
                ],
                section: 'ezbeq'
            },
            {
                key: 'normalinputgaindb',
                label: 'Normal Input Gain (dB)',
                description: 'MiniDSP input gain set on every BEQ load and unload. The BEQ catalogue\'s MV is a whole-track volume change for the AVR, so it is never applied to the MiniDSP. Leave at 0 unless you run lower input gain for headroom.',
                type: 'number',
                min: -72,
                max: 12,
                step: 0.5,
                defaultValue: 0,
                section: 'ezbeq'
            },
            {
                key: 'dryrun',
                label: 'Dryrun',
                description: 'Load EzBEQ in dryrun mode which will not actually load the profile but will just show you what it would do.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'enabletvbeq',
                label: 'TV BEQ',
                description: 'Enable searching BEQ for TV Shows (player dependent)',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'notifyonload',
                label: 'Notify On Load',
                description: 'Notify you on BEQ Load/Issues (requires Home Assistant)',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'notifyonunload',
                label: 'Notify On Unload',
                description: 'Notify you on BEQ Unload/Issues (requires Home Assistant)',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'exactcodecdetection',
                label: 'Exact Codec Detection',
                description: 'Read the audio format from Plex\'s technical fields (codec, profile, channels), e.g. DTS:X, LPCM 5.1, DD 5.1. Off = GoWatchIt\'s original logic, which reads display names.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'koditracklookup',
                label: 'Ask Kodi Which Track Is Playing',
                description: 'With PlexKodiConnect, Plex doesn\'t know which audio track Kodi picked. Off = use the track Plex has stored.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'kodifollowswitches',
                label: 'Follow Track Switches',
                description: 'While a movie plays, keep checking Kodi; a track switch that holds (2 checks, 5 s apart, by default) chooses the BEQ again (stereo unloads, back to Atmos reloads).',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'kodiurl',
                label: 'Kodi Address',
                description: 'Kodi\'s web server (Settings > Services > Control). Blank = the Plex player\'s address, port 8080.',
                type: 'text',
                placeholder: '192.168.50.234:8080',
                section: 'ezbeq'
            },
            {
                key: 'kodiuser',
                label: 'Kodi Username',
                description: 'Only if Kodi asks for one',
                type: 'text',
                section: 'ezbeq'
            },
            {
                key: 'kodipassword',
                label: 'Kodi Password',
                description: 'Only if Kodi asks for one',
                type: 'password',
                section: 'ezbeq'
            },
            {
                key: 'kodiport',
                label: 'Kodi Port',
                description: 'Used when the Kodi address has no port. Blank = 8080.',
                type: 'text',
                placeholder: '8080',
                section: 'ezbeq'
            },
            {
                key: 'kodipollseconds',
                label: 'Kodi Check Interval (s)',
                description: 'Seconds between track checks while playing. 0 = 5.',
                type: 'number', min: 0, max: 60, step: 1, defaultValue: 0,
                section: 'ezbeq'
            },
            {
                key: 'kodiconfirmpolls',
                label: 'Checks Before a Switch Counts',
                description: 'A new track must show on this many checks in a row before the BEQ changes (ignores quick flips). 0 = 2.',
                type: 'number', min: 0, max: 10, step: 1, defaultValue: 0,
                section: 'ezbeq'
            },
            {
                key: 'koditimeoutseconds',
                label: 'Kodi Answer Timeout (s)',
                description: 'How long to wait for Kodi before using Plex\'s stored track. 0 = 4.',
                type: 'number', min: 0, max: 30, step: 1, defaultValue: 0,
                section: 'ezbeq'
            },
            {
                key: 'scanmovielibraries',
                label: 'Scan: Movie Libraries',
                description: 'Plex movie libraries the "Scan whole library" button checks, comma separated. Blank = all movie libraries; none = skip movies.',
                type: 'text',
                placeholder: 'Movies, 4K Movies',
                section: 'ezbeq'
            },
            {
                key: 'scantvlibraries',
                label: 'Scan: TV Libraries',
                description: 'Plex TV libraries the scan checks (only with TV BEQ on), comma separated. Blank = all TV libraries; none = skip TV.',
                type: 'text',
                placeholder: 'TV Shows',
                section: 'ezbeq'
            },
            {
                key: 'episodefilepatterns',
                label: 'TV in Movie Libraries: Episode File Names',
                description: 'Files in a movie library whose name looks like an episode are treated as TV episodes, anywhere in the library. Built in: Show.Name.101.Title.mkv (season 1, episode 01, the Disney+/WEB-DL style) and Show Name - S01E02 - Title.mkv. Leave blank to use those. Advanced: your own regular expressions with (?P<show>…) (?P<season>…) (?P<episode>…) groups, several separated by ||; they replace the built-in ones. Test with “Check a file” on the Current matches page.',
                type: 'text',
                section: 'ezbeq'
            },
            {
                key: 'tvpaths',
                label: 'TV in Movie Libraries: TV Folders',
                description: 'Only needed if you keep TV episodes inside a movie library (Plex TV libraries are handled automatically). List the folders that hold them, comma separated, as Plex shows the path (Get Info → Files); part of the path is enough. Each sub-folder is taken as the show name: /media/Movies/Series/Loki (2021)/… → show "Loki". Season and episode come from the file name when it has them. Test a path with “Check a file” on the Current matches page.',
                type: 'text',
                placeholder: '/media/Movies/Series',
                section: 'ezbeq'
            },
            {
                key: 'cliptitlepatterns',
                label: 'TV in Movie Libraries: Post-Credits Clip Titles',
                description: 'Plex titles that look like a post-credits clip ("Iron Man Post Credits Scene #2", "Shang-Chi Mid-Credits Scene") load the film\'s BEQ. Leave blank for the built-in rule. Advanced: your own regular expressions, separated by ||; the film is the title with the match removed.',
                type: 'text',
                section: 'ezbeq'
            },
            {
                key: 'skippaths',
                label: 'Never-BEQ Folders',
                description: 'Files under these folders never get a BEQ (concerts, sports, home videos), comma separated (part of the path is enough). Paths as Plex sees them.',
                type: 'text',
                placeholder: '/media/Concerts, /media/Sports',
                section: 'ezbeq'
            },
            {
                key: 'unknownlanguage',
                label: 'Language When Plex Has None',
                description: 'Language assumed for a track Plex has no language for (BEQs for that language are preferred). Blank = English.',
                type: 'text',
                placeholder: 'English',
                section: 'ezbeq'
            },
            {
                key: 'holdaicreated',
                label: 'Hold AI-made BEQs for Review',
                description: 'BEQs the author marked "AI Created" wait in the review queue until approved. Off = treat them like any other BEQ.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'autoapprovethreadcuts',
                label: 'Auto-approve Cuts the Thread Confirms',
                description: 'A blank BEQ (no cut named) loads for an edition file when its author said in the BEQ thread it fits that cut. Off = those go to the review queue too.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'offercutforplain',
                label: 'Offer Cut-Labelled BEQs for Plain Files',
                description: 'Your file has no cut named, and the only BEQ for its track is labelled with one (e.g. "Final Cut", "Extended"). On = that BEQ waits in the review queue, so you can confirm your file is that cut. Off = nothing loads. (Replaces the old Loose Edition Matching, which loaded it without asking.)',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'approveresolutionnotes',
                label: 'Approve "UHD only" / "Blu-ray only" Warnings',
                description: 'Warnings that only restrict the resolution, which GoWatchIt checks itself. On = approved as a category instead of one by one.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'approvecodecnotes',
                label: 'Approve "Only for the X track" Warnings',
                description: 'Warnings that only restrict the codec, which the codec check already enforces. On = approved as a category.',
                type: 'checkbox',
                defaultValue: false,
                section: 'ezbeq'
            },
            {
                key: 'preferredauthor',
                label: 'BEQ Preferred Authors',
                description: 'Authors in order of preference, comma separated. Other authors are still used when none of these has a BEQ for the title. Leave blank to use any. Recommended (closest to aron7awol first): aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007',
                type: 'text',
                placeholder: 'aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007',
                section: 'ezbeq'
            },
            {
                key: 'blacklistauthor',
                label: 'BEQ Blacklisted Authors',
                description: 'Authors to never load, comma separated. Wins over Preferred Authors.',
                type: 'text',
                placeholder: 'author1, author2',
                section: 'ezbeq'
            },
            {
                key: 'slots',
                label: 'MiniDSP Slots',
                description: 'Which slot(s) to load into. Set this to your MiniDSP preset slot.',
                type: 'numberArray',
                defaultValue: [1],
                section: 'ezbeq'
            },

            // TODO: maybe support this
            // {
            //     key: 'stopplexifmismatch',
            //     label: 'Stop Plex On Mismatch',
            //     description: 'Send a Stop to Plex if its transcoding incorrectly',
            //     type: 'checkbox',
            //     defaultValue: false,
            //     section: 'ezbeq'
            // },

            // TODO: maybe support this
            // {
            //     key: 'useavrcodecsearch',
            //     label: 'Use AVR For Codec Lookup',
            //     description: 'Use a supported AVR to get the codec instead of Plex metadata. Could be more accurate.',
            //     type: 'checkbox',
            //     defaultValue: false,
            //     section: 'ezbeq'
            // },
            // {
            //     key: 'avrbrand',
            //     label: 'Source',
            //     description: 'Supported AVR brands - Currently only supports "denon" for all Denon and Marantz',
            //     type: 'select',
            //     options: [{ label: 'Denon', value: 'denon' }],
            //     section: 'ezbeq'
            // },
            // {
            //     key: 'avrip',
            //     label: 'AVR IP address',
            //     description: 'IP Address for your AVR - "x.x.x.x"',
            //     type: 'text',
            //     placeholder: 'x.x.x.x',
            //     section: 'ezbeq'
            // }
        ]
    },
    {
        name: 'homeassistant',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: 'Use Home Assistant features',
                type: 'checkbox',
                defaultValue: false,
                section: 'homeassistant'
            },
            {
                key: 'url',
                label: 'Home Assistant URL',
                description: 'URL - host name or IP',
                type: 'text',
                defaultValue: 'homeassistant.local',
                placeholder: 'homeassistant.local',
                section: 'homeassistant'
            },
            {
                key: 'port',
                label: 'Home Assistant Port',
                description: 'Port',
                type: 'text',
                defaultValue: '8123',
                placeholder: '8123',
                section: 'homeassistant'
            },
            {
                key: 'scheme',
                label: 'Home Assistant Scheme',
                description: 'Scheme',
                type: 'select',
                options: [
                    { label: 'HTTP', value: 'http' },
                    { label: 'HTTPS', value: 'https' }
                ],
                section: 'homeassistant'
            },
            {
                key: 'token',
                label: 'Home Assistant token',
                description: 'HA User token - "ey.xyz" get a token from your user profile',
                type: 'text',
                placeholder: 'ey.xyz',
                section: 'homeassistant'
            },
            {
                key: 'notifyendpointname',
                label: 'Notify Endpoint Name',
                description: 'Name of the Home Assistant notify endpoint (like your phone)',
                type: 'text',
                placeholder: 'notify.mobile_app_iphone',
                section: 'homeassistant'
            },
            {
                key: "notifydisplaytime",
                label: "Notify Display Time",
                description: "How long to show the notification in seconds. Automatically converted to milliseconds.",
                type: "number",
                defaultValue: 15,
                section: "homeassistant"
            }

        ]
    },
    {
        name: 'plex',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: 'Use Native Plex integration (webhooks)',
                type: 'checkbox',
                defaultValue: false,
                section: 'plex'
            },
            {
                key: 'url',
                label: 'Plex URL',
                description: 'IP or domain of your plex server',
                type: 'text',
                placeholder: 'plex.local',
                section: 'plex'
            },
            {
                key: 'port',
                label: 'Plex port',
                description: 'port',
                type: 'text',
                defaultValue: '32400',
                section: 'plex'
            },
            {
                key: 'scheme',
                label: 'Plex Scheme',
                description: 'Scheme',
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
                description: 'Your primary account, will filter webhooks so others don\'t trigger. Leave blank if you don\'t want to filter on any accounts',
                type: 'text',
                section: 'plex'
            },
            {
                key: 'deviceuuidfilter',
                label: 'Device UUID Filter',
                description: 'The client identifier of the device to filter webhooks for. You should set this to your theater player UUID so other players don\'t trigger BEQ.',
                type: 'text',
                section: 'plex'
            }
        ]
    },
    {
        name: 'Generic Media Player WIP - Not Supported',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enabled',
                description: 'WIP',
                type: 'checkbox',
                defaultValue: false,
                section: 'jellyfin'
            },
            {
                key: 'skiptmdb',
                label: 'Allow Skipping TMDB Check',
                description: 'Jellyfin doesn\'t have robust metadata services like Plex so some items can just be entirely missing TMDB. If checked, BEQ matching will allow skipping TMDB if its not found from Jellyfin.',
                type: 'checkbox',
                defaultValue: false,
                section: 'jellyfin'
            },
            {
                key: 'url',
                label: 'Jellyfin URL',
                description: 'IP or domain of your server',
                type: 'text',
                placeholder: 'x.x.x.x',
                section: 'jellyfin'
            },
            {
                key: 'port',
                label: 'jellyfin port',
                description: 'port - "8096"',
                type: 'text',
                defaultValue: '8096',
                section: 'jellyfin'
            },
            {
                key: 'ownernamefilter',
                label: 'Owner Name Filter',
                description: 'Your main owner account, will filter webhooks so others don\'t trigger. Leave blank if you don\'t want to filter on accounts',
                type: 'text',
                section: 'jellyfin'
            },
            {
                key: 'deviceuuidfilter',
                label: 'Device UUID Filter',
                description: 'The client identifier of the device to filter webhooks for.',
                type: 'text',
                section: 'jellyfin'
            },
            {
                key: 'userid',
                label: 'User ID',
                description: 'The GUID of your user. Get this from your jellyfin profile page -> check the url',
                type: 'text',
                section: 'jellyfin'
            },
            {
                key: 'apitoken',
                label: 'API Token',
                description: 'The Jellyfin API token from Dashboard -> Admin -> API Keys',
                type: 'text',
                section: 'jellyfin'
            }
        ]
    },
    {
        name: 'signal WIP - Not Supported',
        enabled: false,
        options: [
            {
                key: 'enabled',
                label: 'Enable HDMI Signal Sync',
                description: 'if you want to pause plex until hdmi sync is done',
                type: 'checkbox',
                defaultValue: false,
                section: 'signal'
            },
            {
                key: 'source',
                label: 'Source',
                description: 'What source to use for HDMI sync info. Either wait X seconds or attributes from a MadVR Envy',
                type: 'select',
                options: [
                    { label: 'Madvr Envy', value: 'envy' },
                    { label: 'Time', value: 'time' }
                ],
                section: 'signal'
            },
            {
                key: 'time',
                label: 'Sync Time',
                description: 'Time to wait for HDMI sync to finish. In seconds e.g "15". Leave blank if using Madvr Envy',
                type: 'text',
                section: 'signal'
            },
            {
                key: 'envy',
                label: 'Madvr Envy Name',
                description: 'Entity name of the madvr envy like "envy". Leave blank if using time. NOTE: this doesnt\' work unless your sync time is really long. I recommend using time.',
                type: 'text',
                section: 'signal'
            },
            {
                key: 'playermachineidentifier',
                label: 'Player Machine Identifier',
                description: 'Optional if not using hdmi sync - get this from "http://(player ip):32500/resources". Required for pausing/playing signal.',
                type: 'text',
                section: 'signal'
            },
            {
                key: 'playerip',
                label: 'Player IP',
                description: 'Optional if not using hdmi sync - IP of your CLIENT device (like a shield)',
                type: 'text',
                placeholder: 'x.x.x.x',
                section: 'signal'
            }
        ]
    }
];