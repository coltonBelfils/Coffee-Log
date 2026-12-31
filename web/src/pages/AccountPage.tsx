import type { User } from "../api/client";
import { DEFAULT_APP_NAME } from "../config/brand";
import { useLogoutMutation } from "../state/auth";
import { useTheme, type ThemePreference } from "../state/theme";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { InviteManager } from "../components/InviteManager";
import { PasskeyManager } from "../components/PasskeyManager";

const THEME_OPTIONS: Array<{ value: ThemePreference; label: string }> = [
  { value: "system", label: "System" },
  { value: "light", label: "Light" },
  { value: "dark", label: "Dark" },
];

export function AccountPage({
  user,
  appName = DEFAULT_APP_NAME,
  passkeysEnabled = false,
}: {
  user: User;
  appName?: string;
  passkeysEnabled?: boolean;
}) {
  const { theme, setTheme } = useTheme();
  const logout = useLogoutMutation();
  const isAdmin = user.role === "admin";

  return (
    <div className="stack-md">
      <header className="page-header">
        <h1 className="page-title">Account</h1>
        <p className="page-subtitle">Profile, appearance, security, and invites.</p>
      </header>

      <Card title="Profile">
        <div className="key-value-list">
          <div className="key-value-row">
            <span className="key-label">Name</span>
            <span>{user.display_name}</span>
          </div>
          <div className="key-value-row">
            <span className="key-label">Email</span>
            <span>{user.email}</span>
          </div>
          <div className="key-value-row">
            <span className="key-label">Role</span>
            <span>{user.role}</span>
          </div>
        </div>
        <div>
          <Button variant="secondary" loading={logout.isPending} onClick={() => logout.mutate()}>
            Sign out
          </Button>
        </div>
      </Card>

      <Card title="Appearance" description={`Choose how ${appName} adapts to your screen.`}>
        <div className="ui-segmented" role="group" aria-label="Appearance">
          {THEME_OPTIONS.map((opt) => (
            <button
              key={opt.value}
              type="button"
              className="ui-segmented__option"
              aria-pressed={theme === opt.value}
              onClick={() => setTheme(opt.value)}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </Card>

      <Card
        title="Passkeys"
        description="Sign in with Face ID, Touch ID, or a security key alongside your email and password."
      >
        <PasskeyManager passkeysEnabled={passkeysEnabled} />
      </Card>

      {isAdmin ? (
        <Card
          title="Invites"
          description="Create a link or code that lets someone else join."
        >
          <InviteManager />
        </Card>
      ) : null}
    </div>
  );
}
