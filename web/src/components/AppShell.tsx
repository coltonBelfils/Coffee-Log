import { NavLink, Outlet } from "react-router-dom";

const NAV_ITEMS = [
  { to: "/", label: "Explore", end: true },
  { to: "/beans", label: "Beans", end: false },
  { to: "/lists", label: "Lists", end: false },
  { to: "/account", label: "Account", end: false },
] as const;

export function AppShell({ appName }: { appName: string }) {
  return (
    <div className="shell">
      <header className="shell-topbar">
        <div className="shell-topbar-inner">
          <NavLink to="/" className="shell-brand">
            {appName}
          </NavLink>
          <nav className="shell-nav" aria-label="Primary">
            {NAV_ITEMS.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                end={item.end}
                className="shell-nav-link"
              >
                {item.label}
              </NavLink>
            ))}
          </nav>
        </div>
      </header>

      <main className="shell-main">
        <Outlet />
      </main>

      <nav className="shell-tabbar" aria-label="Primary mobile">
        {NAV_ITEMS.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            end={item.end}
            className="shell-tab-link"
          >
            {item.label}
          </NavLink>
        ))}
      </nav>
    </div>
  );
}
