import { Card, CardHeader, CardTitle, CardContent } from "../ui/card";
import { ConfigOption, ConfigValue } from "../../types/config";
import { ConfigToggle } from "./Toggle";
import { ConfigField } from "./Field";

interface ConfigSectionProps {
    name: string;
    title?: string;
    options: ConfigOption[];
    values: ConfigValue;
    onChange: (section: string, key: string, value: any) => void;
}

export function ConfigSection({ name, title, options, values, onChange }: ConfigSectionProps) {
    const isEnabled = Boolean(values[name]?.enabled);
    const displayName = title || name.charAt(0).toUpperCase() + name.slice(1);
    const shown = options.filter(opt => opt.key !== 'enabled');

    return (
        <Card className="mb-6">
            <CardHeader>
                <CardTitle>{displayName}</CardTitle>
            </CardHeader>
            <CardContent className="space-y-4">
                <ConfigToggle
                    section={name}
                    title={displayName}
                    enabled={isEnabled}
                    onChange={onChange}
                />

                {isEnabled && (
                    <div className="space-y-4 mt-4">
                        {shown.map((option, i) => (
                            <div key={option.key} className="space-y-4">
                                {option.group && option.group !== shown[i - 1]?.group && (
                                    <h3 className="pt-4 first:pt-0 border-b border-border pb-1 text-base font-semibold text-foreground">
                                        {option.group}
                                    </h3>
                                )}
                                <ConfigField
                                    option={option}
                                    value={values[name]?.[option.key]}
                                    sectionValues={values[name] as Record<string, unknown> | undefined}
                                    onChange={onChange}
                                />
                            </div>
                        ))}
                    </div>
                )}
            </CardContent>
        </Card>
    );
}