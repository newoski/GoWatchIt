import { ConfigOption } from "../../types/config";
import { AuthorOrderEditor, AuthorSetPicker, UHDTrustLinePicker, LanguagePicker, LibraryPicker, MediaFoldersEditor, PortInput, KodiAddressInput } from "./BeqPickers";

interface ConfigInputProps {
    option: ConfigOption;
    value: any;
    sectionValues?: Record<string, unknown>;
    onChange: (value: any) => void;
}

export function ConfigInput({ option, value, sectionValues, onChange }: ConfigInputProps) {
    const id = `${option.section}-${option.key}`;
    const baseClass = "rounded-md border border-border bg-background p-2";

    switch (option.type) {
        case 'mediaFolders':
            return <MediaFoldersEditor value={String(value ?? '')} onChange={onChange} />;
        case 'movieLibraries':
            return <LibraryPicker kind="movie" value={String(value ?? '')} onChange={onChange} />;
        case 'tvLibraries':
            return <LibraryPicker kind="show" value={String(value ?? '')} onChange={onChange} />;
        case 'authorOrder':
            return <AuthorOrderEditor value={String(value ?? '')} onChange={onChange} />;
        case 'uhdTrustLine':
            return <UHDTrustLinePicker value={String(value ?? '')} order={String(sectionValues?.preferredauthor ?? '')} onChange={onChange} />;
        case 'authorSet':
            return <AuthorSetPicker value={String(value ?? '')} onChange={onChange} />;
        case 'language':
            return <LanguagePicker value={String(value ?? '')} onChange={onChange} />;
        case 'kodiAddress':
            return <KodiAddressInput value={String(value ?? '')} onChange={onChange} placeholder={option.placeholder} others={sectionValues ?? {}} />;
        case 'port':
            return <PortInput value={String(value ?? '')} onChange={onChange} placeholder={option.placeholder} />;

        case 'numberChoice':
            // a number picked from a list (stored as a number)
            return (
                <select id={id} value={String(value ?? 0)} onChange={e => onChange(Number(e.target.value))} className={baseClass}>
                    {option.options?.map(opt => <option key={opt.value} value={opt.value}>{opt.label}</option>)}
                    {!option.options?.some(o => o.value === String(value ?? 0)) && <option value={String(value)}>{String(value)}</option>}
                </select>
            );

        case 'checkbox':
            return (
                <input
                    type="checkbox"
                    id={id}
                    checked={Boolean(value)}
                    onChange={e => onChange(e.target.checked)}
                    className="h-4 w-4 rounded border-border bg-background"
                />
            );

        case 'select':
            return (
                <select
                    id={id}
                    value={String(value ?? '')}
                    onChange={e => onChange(e.target.value)}
                    className={baseClass}
                >
                    {option.options?.map(opt => (
                        <option key={opt.value} value={opt.value}>
                            {opt.label}
                        </option>
                    ))}
                </select>
            );

        case 'numberArray':
            // Handle slots as checkboxes for numbers 1-4
            const slots = Array.isArray(value) ? value : [];
            return (
                <div className="flex gap-4">
                    {[1, 2, 3, 4].map(num => (
                        <label key={num} className="flex items-center gap-2">
                            <input
                                type="checkbox"
                                checked={slots.includes(num)}
                                onChange={e => {
                                    const newSlots = e.target.checked
                                        ? [...slots, num].sort((a, b) => a - b)
                                        : slots.filter(slot => slot !== num);
                                    onChange(newSlots);
                                }}
                                className="h-4 w-4 rounded border-border bg-background"
                            />
                            <span className="text-sm">{num}</span>
                        </label>
                    ))}
                </div>
            );

        case 'password':
            return (
                <input
                    type="password"
                    id={id}
                    value={String(value ?? '')}
                    onChange={e => onChange(e.target.value)}
                    placeholder={option.placeholder}
                    className={baseClass}
                />
            );

        case 'number':
            return (
                <input
                    type="number"
                    id={id}
                    value={value ?? ''}
                    onChange={e => onChange(e.target.valueAsNumber)}
                    placeholder={option.placeholder}
                    min={option.min}
                    max={option.max}
                    step={option.step ?? 'any'}
                    className={baseClass}
                />
            );

        default:
            return (
                <input
                    type="text"
                    id={id}
                    value={String(value ?? '')}
                    onChange={e => onChange(e.target.value)}
                    placeholder={option.placeholder}
                    className={baseClass}
                />
            );
    }
}