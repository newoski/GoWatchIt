import { useEffect, useState } from "react";
import { API_BASE_URL } from "./const";

// The "Show Dashboard" setting (ezBEQ › Interface). Re-read when Configuration saves (the "gwi-config-saved" event).
export const CONFIG_SAVED = "gwi-config-saved";

export function useShowDashboard(): boolean | undefined {
    const [show, setShow] = useState<boolean | undefined>(undefined);
    useEffect(() => {
        const load = () =>
            fetch(`${API_BASE_URL}/config`)
                .then(r => r.json())
                .then(c => setShow(c?.ezbeq?.showdashboard !== false))
                .catch(() => setShow(true));
        load();
        window.addEventListener(CONFIG_SAVED, load);
        return () => window.removeEventListener(CONFIG_SAVED, load);
    }, []);
    return show;
}
