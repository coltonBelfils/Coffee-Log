import { useState, type FormEvent } from "react";
import type { User } from "../api/client";
import { DEFAULT_APP_NAME } from "../config/brand";
import { useCreateInviteMutation, useInvitesQuery, useLogoutMutation } from "../state/auth";
import { useTheme, type ThemePreference } from "../state/theme";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";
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
  const invites = useInvitesQuery(isAdmin);
  const createInvite = useCreateInviteMutation();

  const [label, setLabel] = useState("");
  const [maxUses, setMaxUses] = useState("1");
  const [copied, setCopied] = useState(false);

  function handleCreateInvite(e: FormEvent) {
    e.preventDefault();
    setCopied(false);
    const parsedUses = Number.parseInt(maxUses, 10);
    createInvite.mutate(
      {
        label: label.trim() || undefined,
        max_uses: Number.isFinite(parsedUses) && parsedUses > 0 ? parsedUses : 1,
        expires_in_hours: 168,
      },
      {
        onSuccess: () => {
          setLabel("");
          setMaxUses("1");
        },
      },
    );
  }

  async function handleCopyCode(code: string) {
    try {
      await navigator.clipboard.writeText(code);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  }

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
          description="Create single-use or multi-use invite codes for additional users."
        >
          <form className="auth-form" onSubmit={handleCreateInvite}>
            {createInvite.error ? (
              <Notice tone="error">{createInvite.error.message}</Notice>
            ) : null}

            <TextField
              label="Label (optional)"
              placeholder="e.g. Friend"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
            />
            <TextField
              label="Max uses"
              type="number"
              min={1}
              max={100}
              value={maxUses}
              onChange={(e) => setMaxUses(e.target.value)}
            />
            <div>
              <Button type="submit" loading={createInvite.isPending}>
                Create invite
              </Button>
            </div>
          </form>

          {createInvite.data ? (
            <Notice tone="success">
              <div className="row-between">
                <span>
                  New invite code: <strong className="mono">{createInvite.data.code}</strong>
                </span>
                <Button
                  variant="secondary"
                  onClick={() => void handleCopyCode(createInvite.data.code)}
                >
                  {copied ? "Copied" : "Copy"}
                </Button>
              </div>
            </Notice>
          ) : null}

          {invites.isLoading ? (
            <p className="page-subtitle">Loading invites…</p>
          ) : invites.error ? (
            <Notice tone="error">{invites.error.message}</Notice>
          ) : invites.data && invites.data.length > 0 ? (
            <div className="key-value-list">
              {invites.data.map((inv) => (
                <div key={inv.id} className="key-value-row">
                  <div className="stack-sm">
                    <span>{inv.label ?? "Invite"}</span>
                    <span className="page-subtitle">
                      Expires {new Date(inv.expires_at).toLocaleDateString()}
                    </span>
                  </div>
                  <span className="mono">
                    {inv.used_count}/{inv.max_uses} used
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <p className="page-subtitle">No invites created yet.</p>
          )}
        </Card>
      ) : null}
    </div>
  );
}
