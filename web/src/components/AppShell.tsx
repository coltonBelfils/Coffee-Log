import type { ReactNode } from "react";
import { Link, Outlet, useLocation } from "react-router-dom";
import { PwaStatusBar } from "./PwaStatusBar";
import { BrandMark } from "./ui/BrandMark";

type NavPath = "/" | "/beans" | "/visits" | "/lists" | "/account";

const NAV_ITEMS: ReadonlyArray<{ to: NavPath; label: string; end: boolean }> = [
  { to: "/", label: "Explore", end: true },
  { to: "/beans", label: "Beans", end: false },
  { to: "/visits", label: "Visits", end: false },
  { to: "/lists", label: "Lists", end: false },
  { to: "/account", label: "Account", end: false },
];

function renderTabIcon(to: NavPath): ReactNode {
  switch (to) {
    case "/":
      return (
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <circle cx="12" cy="12" r="8.5" stroke="currentColor" strokeWidth="1.5" />
          <path
            d="M15.2 8.8l-2 4.8-4.4 1.6 1.8-4.6 4.6-1.8z"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinejoin="round"
          />
        </svg>
      );
    case "/beans":
      return (
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <ellipse
            cx="12"
            cy="12"
            rx="6.5"
            ry="8.5"
            transform="rotate(-18 12 12)"
            stroke="currentColor"
            strokeWidth="1.5"
          />
          <path
            d="M9.6 4.6c1.6 4.5-1.2 8.2.8 14.5"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
        </svg>
      );
    case "/visits":
      return (
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <rect x="4" y="5.5" width="16" height="14.5" rx="2.5" stroke="currentColor" strokeWidth="1.5" />
          <path
            d="M8 3.5v4M16 3.5v4M4 10h16"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
        </svg>
      );
    case "/lists":
      return (
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <path
            d="M6.5 4.5h11v15L12 16l-5.5 3.5v-15z"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinejoin="round"
          />
        </svg>
      );
    case "/account":
      return (
        <svg width="18" height="18" viewBox="0 0 24 24" fill="none" aria-hidden="true">
          <circle cx="12" cy="8.5" r="3.5" stroke="currentColor" strokeWidth="1.5" />
          <path
            d="M5.5 19.5c1.3-3.2 3.8-4.8 6.5-4.8s5.2 1.6 6.5 4.8"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
          />
        </svg>
      );
  }
}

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
      <a href="#main-content" className="skip-link">
        Skip to main content
      </a>

      <header className="shell-topbar">
        <div className="shell-topbar-inner">
          <Link to="/" className="shell-brand">
            <BrandMark className="shell-brand-mark" />
            <span>{appName}</span>
          </Link>
          <nav className="shell-nav" aria-label="Primary">
            {NAV_ITEMS.map((item) => {
              const active =
                item.to === "/"
                  ? location.pathname === "/"
                  : location.pathname.startsWith(item.to) ||
                    (item.to === "/beans" && inRoasters);
              return (
                <Link
                  key={item.to}
                  to={item.to}
                  className="shell-nav-link"
                  aria-current={linkAriaCurrent(item.to, active)}
                >
                  {item.label}
                </Link>
              );
            })}
          </nav>
        </div>
      </header>

      <PwaStatusBar appName={appName} />

      <main id="main-content" className="shell-main" tabIndex={-1}>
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
            <Link
              key={item.to}
              to={item.to}
              className="shell-tab-link"
              aria-current={linkAriaCurrent(item.to, active)}
            >
              <span className="shell-tab-icon" aria-hidden="true">
                {renderTabIcon(item.to)}
              </span>
              <span className="shell-tab-label">{item.label}</span>
            </Link>
          );
        })}
      </nav>
    </div>
  );
}
