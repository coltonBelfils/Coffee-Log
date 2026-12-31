import { useState, type FormEvent } from "react";
import { ApiProblemError } from "../api/client";
import { useBootstrapMutation } from "../state/auth";
import { BrandMark } from "../components/ui/BrandMark";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";

export function BootstrapPage({
  appName,
  onAccountCreated,
}: {
  appName: string;
  onAccountCreated?: () => void;
}) {
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const bootstrap = useBootstrapMutation();

  const fieldErrors =
    bootstrap.error instanceof ApiProblemError ? bootstrap.error.fieldErrors() : {};

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    bootstrap.mutate(
      { email, display_name: displayName, password },
      {
        onSuccess: () => {
          onAccountCreated?.();
        },
      },
    );
  }

  return (
    <div className="auth-layout">
      <div className="auth-panel">
        <header className="auth-header">
          <span className="auth-brand">
            <BrandMark className="shell-brand-mark" />
            <span>{appName}</span>
          </span>
          <h1 className="auth-title">Create admin account</h1>
          <p className="auth-subtitle">
            Set up your first account to start logging coffee shops, beans, and notes. Additional users join by invite only.
          </p>
        </header>

        <Card>
          <form className="auth-form" onSubmit={handleSubmit}>
            {bootstrap.error ? (
              <Notice tone="error">{bootstrap.error.message}</Notice>
            ) : null}

            <TextField
              label="Display name"
              name="display_name"
              autoComplete="name"
              required
              value={displayName}
              onChange={(e) => setDisplayName(e.target.value)}
              error={fieldErrors.display_name}
            />

            <TextField
              label="Email"
              name="email"
              type="email"
              autoComplete="email"
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              error={fieldErrors.email}
            />

            <TextField
              label="Password"
              name="password"
              type="password"
              autoComplete="new-password"
              required
              minLength={10}
              hint="At least 10 characters. You can add a passkey right after creating your account."
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              error={fieldErrors.password}
            />

            <Button type="submit" fullWidth loading={bootstrap.isPending}>
              Create account
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}
