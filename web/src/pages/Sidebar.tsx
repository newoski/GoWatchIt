import { NavLink } from "react-router-dom";
import { Layout, LayoutDashboard, Settings, Logs, ListChecks, Inbox, Wrench, GitBranch, PlayCircle } from "lucide-react";
import { cn } from "../lib/utils";
import { useShowDashboard } from "../lib/showDashboard";

const navItems = [
  {
    title: "Dashboard",
    href: "/",
    icon: LayoutDashboard
  },
  {
    title: "Active Movie",
    href: "/active",
    icon: PlayCircle
  },
  {
    title: "Configuration",
    href: "/configuration",
    icon: Settings
  },
  {
    title: "Logic",
    href: "/logic",
    icon: GitBranch
  },
  {
    title: "Review queue",
    href: "/review",
    icon: Inbox
  },
  {
    title: "Manual Overrides",
    href: "/overrides",
    icon: Wrench
  },
  {
    title: "Logs",
    href: "/logs",
    icon: Logs
  },
  {
    title: "Current matches",
    href: "/matches",
    icon: ListChecks
  }
] as const;

export function Sidebar({ className, onNavigate }: { className?: string; onNavigate?: () => void }) {
  const showDashboard = useShowDashboard();
  const items = navItems.filter(item => item.href !== "/" || showDashboard !== false);
  return (
    <div className={cn("h-screen w-64 flex-col fixed left-0 top-0 z-50 border-r border-border bg-background", className)}>
      <div className="p-4">
        <div className="flex items-center gap-2 mb-6">
          <Layout className="h-6 w-6 text-primary" />
          <span className="text-lg font-semibold text-foreground">
            GoWatchIt
          </span>
        </div>

        <nav className="space-y-2">
          {items.map((item) => (
            <NavLink
              key={item.href}
              to={item.href}
              end={item.href === "/"}
              onClick={onNavigate}
              className={({ isActive }) =>
                cn(
                  "flex items-center w-full rounded-lg px-3 py-2.5 md:py-2 transition-colors",
                  isActive
                    ? "bg-primary text-primary-foreground"
                    : "text-muted-foreground hover:bg-accent hover:text-accent-foreground"
                )
              }
            >
              <item.icon className="mr-2 h-4 w-4" />
              {item.title}
            </NavLink>
          ))}
        </nav>
      </div>
    </div>
  );
}