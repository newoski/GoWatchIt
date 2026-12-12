export interface ConfigOption {
    key: string;
    label: string;
    description: string;
    type: 'text' | 'checkbox' | 'number' | 'select' | 'password' | 'numberArray'
        | 'mediaFolders' | 'movieLibraries' | 'tvLibraries' | 'authorOrder' | 'authorSet' | 'language' | 'port' | 'kodiAddress' | 'numberChoice';
    // show the input under the label and description, full width (list editors)
    wide?: boolean;
    defaultValue?: string | boolean | number | number[];
    options?: { label: string; value: string }[];
    section: string;
    placeholder?: string;
    // number inputs only
    min?: number;
    max?: number;
    step?: number;
  }
  
  export interface ConfigValue {
    [key: string]: {
      [key: string]: string | boolean | number | number[];
    };
  }
  
  export interface ConfigSection {
    name: string;
    enabled: boolean;
    options: ConfigOption[];
  }