import { NavLink, Outlet, useLocation } from "react-router-dom";
import { BrandMark } from "./ui/BrandMark";

const NAV_ITEMS = [
  { to: "/", label: "Explore", end: true },
  { to: "/beans", label: "Beans", end: false },
  { to: "/visits", label: "Visits", end: false },
  { to: "/lists", label: "Lists", end: false },
  { to: "/account", label: "Account", end: false },
] as const;

export function AppShell({ appName }: { appName: string }) {
  const location = useLocation();
  const inRoasters = location.pathname.startsWith("/roasters");

  function linkAriaCurrent(itemTo: string, isActive: boolean): "page" | undefined {
    if (isActive || (itemTo === "/beans" && inRoasters)) {
      return "page";
    }
    return undefined;
  }

  return (
    <div className="shell">
      <header className="shell-topbar">
        <div className="shell-topbar-inner">
          <NavLink to="/" className="shell-brand">
            <BrandMark className="shell-brand-mark" />
            <span>{appName}</span>
          </NavLink>
          <nav className="shell-nav" aria-label="Primary">
            {NAV_ITEMS.map((item) => {
              const active =
                item.to === "/"
                  ? location.pathname === "/"
                  : location.pathname.startsWith(item.to) ||
                    (item.to === "/beans" && inRoasters);
              return (
                <NavLink
                  key={item.to}
                  to={item.to}
                  end={item.end}
                  className="shell-nav-link"
                  aria-current={linkAriaCurrent(item.to, active)}
                >
                  {item.label}
                </NavLink>
              );
            })}
          </nav>
        </div>
      </header>

      <main className="shell-main">
        <Outlet />
      </main>

      <nav className="shell-tabbar" aria-label="Primary mobile">
        {NAV_ITEMS.map((item) => {
          const active =
            item.to === "/"
              ? location.pathname === "/"
              : location.pathname.startsWith(item.to) ||
                (item.to === "/beans" && inRoasters);
          return (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.end}
              className="shell-tab-link"
              aria-current={linkAriaCurrent(item.to, active)}
            >
              {item.label}
            </NavLink>
          );
        })}
      </nav>
    </div>
  );
}
