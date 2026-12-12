import { ConfigOption } from "../../types/config";
import { ConfigInput } from "./Input";
import { Separator } from "../ui/seperator";

interface ConfigFieldProps {
    option: ConfigOption;
    value: any;
    sectionValues?: Record<string, unknown>;
    onChange: (section: string, key: string, value: any) => void;
}
export function ConfigField({ option, value, sectionValues, onChange }: ConfigFieldProps) {
    const handleChange = (newValue: any) => {
      onChange(option.section, option.key, newValue);
    };
  
    return (
      <div>
        <div className="space-y-2 py-4">
          {/* phone: label above its control (checkboxes stay beside their label); wider screens: side by side */}
          <div className={option.wide ? "space-y-3"
            : option.type === 'checkbox' ? "flex justify-between items-center gap-4"
            : "flex flex-col gap-2 md:flex-row md:justify-between md:items-center md:gap-6"}>
            <div className="min-w-0">
              <label
                htmlFor={`${option.section}-${option.key}`}
                className="block text-sm font-medium"
              >
                {option.label}
              </label>
              {option.description && (
                <p className="text-sm text-muted-foreground">
                  {option.description}
                </p>
              )}
            </div>
            <div className={option.wide || option.type === 'checkbox' ? "shrink-0" : "w-full md:w-auto md:shrink-0 [&>input]:w-full [&>select]:w-full md:[&>input]:w-auto md:[&>select]:w-auto"}>
              <ConfigInput
                option={option}
                value={value}
                sectionValues={sectionValues}
                onChange={handleChange}
              />
            </div>
          </div>
        </div>
        <Separator className="mt-2" />
      </div>
    );
  }