import { useEffect, useState } from "react";
import { useLocation } from "react-router-dom";
import { Layout, Menu, X } from "lucide-react";
import { Sidebar } from "../../pages/Sidebar";

interface AppLayoutProps {
    children: React.ReactNode;
}

// Desktop: fixed sidebar. Phone (below md): a top bar with a menu button that opens the sidebar as a drawer.
export function AppLayout({ children }: AppLayoutProps) {
    const [open, setOpen] = useState(false);
    const { pathname } = useLocation();
    useEffect(() => setOpen(false), [pathname]);

    return (
        <div className="min-h-screen bg-background">
            <Sidebar className="hidden md:flex" />
            <header className="md:hidden sticky top-0 z-30 flex h-14 items-center justify-between border-b border-border bg-background/95 px-4 backdrop-blur">
                <div className="flex items-center gap-2">
                    <Layout className="h-5 w-5 text-primary" />
                    <span className="font-semibold text-foreground">GoWatchIt</span>
                </div>
                <button type="button" aria-label="Menu" onClick={() => setOpen(true)}
                    className="rounded-lg p-2 text-muted-foreground hover:bg-accent hover:text-accent-foreground">
                    <Menu className="h-6 w-6" />
                </button>
            </header>
            {open && (
                <div className="md:hidden fixed inset-0 z-40">
                    <div className="absolute inset-0 bg-black/60" onClick={() => setOpen(false)} />
                    <Sidebar className="flex shadow-xl" onNavigate={() => setOpen(false)} />
                    <button type="button" aria-label="Close menu" onClick={() => setOpen(false)}
                        className="absolute left-[16.5rem] top-3 rounded-lg p-2 text-foreground">
                        <X className="h-6 w-6" />
                    </button>
                </div>
            )}
            <main className="min-w-0 md:ml-64">
                {children}
            </main>
        </div>
    );
}
