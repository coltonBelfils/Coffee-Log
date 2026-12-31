import { useState, type FormEvent } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { ApiProblemError } from "../api/client";
import { useRegisterMutation } from "../state/auth";
import { BrandMark } from "../components/ui/BrandMark";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";

export function RegisterPage({
  appName,
  onAccountCreated,
}: {
  appName: string;
  onAccountCreated?: () => void;
}) {
  const [searchParams] = useSearchParams();
  const linkCode = searchParams.get("invite")?.trim() ?? "";
  const [inviteCode, setInviteCode] = useState(linkCode);
  const [displayName, setDisplayName] = useState("");
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const register = useRegisterMutation();

  const fieldErrors =
    register.error instanceof ApiProblemError ? register.error.fieldErrors() : {};

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    register.mutate(
      {
        invite_code: inviteCode,
        display_name: displayName,
        email,
        password,
      },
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
          <h1 className="auth-title">Create account</h1>
          <p className="auth-subtitle">Join with an invite code from the instance admin.</p>
        </header>

        <Card>
          <form className="auth-form" onSubmit={handleSubmit}>
            {register.error ? (
              <Notice tone="error">{register.error.message}</Notice>
            ) : null}

            <TextField
              label="Invite code"
              name="invite_code"
              autoComplete="off"
              required
              value={inviteCode}
              hint={
                linkCode && inviteCode === linkCode ? "Filled in from your invite link." : undefined
              }
              onChange={(e) => setInviteCode(e.target.value)}
              error={fieldErrors.invite_code}
            />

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
              hint="At least 10 characters."
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              error={fieldErrors.password}
            />

            <Button type="submit" fullWidth loading={register.isPending}>
              Create account
            </Button>
          </form>
        </Card>

        <p className="auth-footer">
          Already have an account? <Link to="/login">Sign in</Link>
        </p>
      </div>
    </div>
  );
}
