import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useLoginMutation } from "../state/auth";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";

export function LoginPage({ appName }: { appName: string }) {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const login = useLoginMutation();

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    login.mutate({ email, password });
  }

  return (
    <div className="auth-layout">
      <div className="auth-panel">
        <header className="auth-header">
          <span className="auth-brand">{appName}</span>
          <h1 className="auth-title">Sign in</h1>
          <p className="auth-subtitle">Enter your email and password to continue.</p>
        </header>

        <Card>
          <form className="auth-form" onSubmit={handleSubmit}>
            {login.error ? <Notice tone="error">{login.error.message}</Notice> : null}

            <TextField
              label="Email"
              name="email"
              type="email"
              autoComplete="email"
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

            <Button type="submit" fullWidth loading={login.isPending}>
              Sign in
            </Button>
          </form>

          <div className="auth-divider">Passkeys</div>
          <Button type="button" variant="secondary" fullWidth disabled>
            Passkey sign-in coming soon
          </Button>
        </Card>

        <p className="auth-footer">
          Have an invite code? <Link to="/register">Create an account</Link>
        </p>
      </div>
    </div>
  );
}
