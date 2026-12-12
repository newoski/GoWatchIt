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
                key: 'kodifaststart',
                label: 'Start on Kodi\'s Play Signal (Faster)',
                description: 'Plex tells GoWatchIt a film started about 7 s after Kodi does. With this on, GoWatchIt also checks Kodi once a second while nothing plays and loads the BEQ as soon as Kodi starts (matched to the Plex item by file name); Plex\'s webhook that follows is recognised. Works on its own once Kodi\'s address is set (or Plex has reported the player) and Kodi answers; while Kodi doesn\'t answer it checks every 30 s and Plex\'s webhook does the work.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'kodibackstop',
                label: 'Kodi Backstop for Missed Plex Events',
                description: 'Plex sometimes doesn\'t send a resume or a stop. While a movie plays, GoWatchIt also watches Kodi: if Kodi plays again after a pause, or stops, and Plex says nothing for 2 checks, GoWatchIt reloads or unloads the BEQ itself.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'kodiurl',
                label: 'Kodi Address',
                description: 'Kodi\'s web server (Settings > Services > Control). Blank = the Plex player\'s address, port 8080.',
                type: 'kodiAddress',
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
                description: 'Used when the Kodi address has no port. Blank = 8080 (Kodi\'s default).',
                type: 'port',
                placeholder: '8080',
                section: 'ezbeq'
            },
            {
                key: 'kodipollseconds',
                label: 'Kodi Check Interval (s)',
                description: 'How often GoWatchIt asks Kodi which track is playing.',
                type: 'numberChoice',
                options: [{ label: 'Default (5 s)', value: '0' }, { label: '2 s', value: '2' }, { label: '3 s', value: '3' }, { label: '5 s', value: '5' }, { label: '10 s', value: '10' }, { label: '15 s', value: '15' }, { label: '30 s', value: '30' }],
                section: 'ezbeq'
            },
            {
                key: 'kodiconfirmpolls',
                label: 'Checks Before a Switch Counts',
                description: 'A new track must show on this many checks in a row before the BEQ changes, so flicking through tracks doesn\'t reload BEQs.',
                type: 'numberChoice',
                options: [{ label: 'Default (2 checks)', value: '0' }, { label: '1 check (switch at once)', value: '1' }, { label: '2 checks', value: '2' }, { label: '3 checks', value: '3' }, { label: '4 checks', value: '4' }, { label: '5 checks', value: '5' }],
                section: 'ezbeq'
            },
            {
                key: 'koditimeoutseconds',
                label: 'Kodi Answer Timeout (s)',
                description: 'How long to wait for Kodi before using the track Plex has stored.',
                type: 'numberChoice',
                options: [{ label: 'Default (4 s)', value: '0' }, { label: '2 s', value: '2' }, { label: '4 s', value: '4' }, { label: '6 s', value: '6' }, { label: '10 s', value: '10' }, { label: '15 s', value: '15' }],
                section: 'ezbeq'
            },
            {
                key: 'scanmovielibraries',
                label: 'Scan: Movie Libraries',
                description: 'Which Plex movie libraries the "Scan whole library" button checks.',
                type: 'movieLibraries',
                placeholder: 'Movies, 4K Movies',
                section: 'ezbeq'
            },
            {
                key: 'scantvlibraries',
                label: 'Scan: TV Libraries',
                description: 'Which Plex TV libraries the scan checks (only when TV BEQ is on).',
                type: 'tvLibraries',
                placeholder: 'TV Shows',
                section: 'ezbeq'
            },
            {
                key: 'mediafolders',
                label: 'Media Folders: What Each Holds',
                description: 'Optional: tell GoWatchIt what a folder holds. "Movies and TV" decides per file: a name with a season and episode (Show.Name.101, S01E02, 1x02) is a TV episode, anything else a movie. "TV only" makes every file an episode, even without numbers in its name (the show is the folder name). "Movies only" never guesses episodes. A folder not listed counts as "Movies and TV"; Plex TV libraries are always TV. The most specific folder wins, so you can set a parent and override a sub-folder. Check any file with "Check a file" on the Current matches page.',
                type: 'mediaFolders', wide: true,
                placeholder: '/movies = movies; /movies/Marvel Collection = both; /tv = tv',
                section: 'ezbeq'
            },
            {
                key: 'episodefilepatterns',
                label: 'Episode File Names (Advanced)',
                description: 'Leave blank. Built in: Show.Name.101.Title (season 1, episode 01), Show - S01E02 (also S01.E02, S01 E02, s01e02, S01E02E03), Show - 1x02, Show Season 1 Episode 2, and S01E02 / 1x02 with no show (the show is then the folder name). To use your own instead: regular expressions with (?P<show>…) (?P<season>…) (?P<episode>…) groups, several separated by ||.',
                type: 'text',
                section: 'ezbeq'
            },
            {
                key: 'cliptitlepatterns',
                label: 'Post-Credits Clip Titles (Advanced)',
                description: 'Plex titles that look like a post-credits clip ("Iron Man Post Credits Scene #2", "Shang-Chi Mid-Credits Scene") load the film\'s BEQ. Leave blank for the built-in rule. Advanced: your own regular expressions, separated by ||; the film is the title with the match removed.',
                type: 'text',
                section: 'ezbeq'
            },
            {
                key: 'unknownlanguage',
                label: 'Language When Plex Has None',
                description: 'When Plex doesn\'t know a track\'s language, prefer BEQs made for this language.',
                type: 'language',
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
                label: 'Auto-approve Editions the Thread Confirms',
                description: 'A BEQ that names no edition loads for a file with an edition when its author said in the BEQ thread it fits that edition. Off = those go to the review queue too.',
                type: 'checkbox',
                defaultValue: true,
                section: 'ezbeq'
            },
            {
                key: 'offercutforplain',
                label: 'Offer Edition BEQs for Files With No Edition',
                description: 'Your file doesn\'t name an edition, and the only BEQ for its track is for one (e.g. "Final Cut", "Extended"). On = that BEQ waits in the review queue, so you can confirm your file is that edition. Off = nothing loads. (Replaces the old Loose Edition Matching, which loaded it without asking.)',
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
                description: 'Authors in order of preference: use the arrows to reorder. Authors not listed are still used when none of these has a BEQ for the title. Recommended: aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007.',
                type: 'authorOrder',
                placeholder: 'aron7awol, t1g8rsfan, mobe1969, mikejl, kaelaria, halcyon888, bombaycat007',
                section: 'ezbeq'
            },
            {
                key: 'blacklistauthor',
                label: 'BEQ Blacklisted Authors',
                description: 'Tick authors whose BEQs should never load. Wins over Preferred Authors.',
                type: 'authorSet', wide: true,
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