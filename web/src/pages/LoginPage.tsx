import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { isWebAuthnSupported } from "../api/webauthn";
import { useLoginMutation, usePasskeyLoginMutation } from "../state/auth";
import { BrandMark } from "../components/ui/BrandMark";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";

export function LoginPage({
  appName,
  passkeysEnabled = false,
}: {
  appName: string;
  passkeysEnabled?: boolean;
}) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const login = useLoginMutation();
  const passkeyLogin = usePasskeyLoginMutation();

  const canUsePasskey = Boolean(passkeysEnabled) && isWebAuthnSupported();
  const activeError = passkeyLogin.error ?? login.error;

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    passkeyLogin.reset();
    login.mutate({ email, password });
  }

  function handlePasskeyLogin() {
    login.reset();
    passkeyLogin.mutate({ email: email.trim() || undefined });
  }

  return (
    <div className="auth-layout">
      <div className="auth-panel">
        <header className="auth-header">
          <span className="auth-brand">
            <BrandMark className="shell-brand-mark" />
            <span>{appName}</span>
          </span>
          <h1 className="auth-title">Sign in</h1>
          <p className="auth-subtitle">
            {canUsePasskey
              ? "Enter your email and password, or use a passkey to continue."
              : "Enter your email and password to continue."}
          </p>
        </header>

        <Card>
          <form className="auth-form" onSubmit={handleSubmit}>
            {activeError ? <Notice tone="error">{activeError.message}</Notice> : null}

            <TextField
              label="Email"
              name="email"
              type="email"
              autoComplete={canUsePasskey ? "username webauthn" : "email"}
              required
              value={email}
              onChange={(e) => setEmail(e.target.value)}
            />

            <TextField
              label="Password"
              name="password"
              type="password"
              autoComplete="current-password"
              required
              value={password}
              onChange={(e) => setPassword(e.target.value)}
            />

            <Button
              type="submit"
              fullWidth
              loading={login.isPending}
              disabled={passkeyLogin.isPending}
            >
              Sign in
            </Button>
          </form>

          {canUsePasskey ? (
            <>
              <div className="auth-divider">or</div>
              <Button
                type="button"
                variant="secondary"
                fullWidth
                loading={passkeyLogin.isPending}
                disabled={login.isPending}
                onClick={handlePasskeyLogin}
              >
                Sign in with passkey
              </Button>
            </>
          ) : null}
        </Card>

        <p className="auth-footer">
          Have an invite code? <Link to="/register">Create an account</Link>
        </p>
      </div>
    </div>
  );
}
