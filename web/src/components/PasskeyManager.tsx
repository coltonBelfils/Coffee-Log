import { useState, type FormEvent } from "react";
import type { PasskeyCredential } from "../api/client";
import { isWebAuthnSupported } from "../api/webauthn";
import {
  useDeletePasskeyMutation,
  usePasskeysQuery,
  useRegisterPasskeyMutation,
  useRenamePasskeyMutation,
} from "../state/auth";
import { Button } from "./ui/Button";
import { Card } from "./ui/Card";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString();
}

export function PasskeyEnrollmentPrompt({
  appName,
  onDone,
}: {
  appName: string;
  onDone: () => void;
}) {
  const [nickname, setNickname] = useState("");
  const register = useRegisterPasskeyMutation();

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    register.mutate(
      { nickname },
      {
        onSuccess: () => {
          onDone();
        },
      },
    );
  }

  return (
    <div className="auth-layout">
      <div className="auth-panel">
        <header className="auth-header">
          <span className="auth-brand">{appName}</span>
          <h1 className="auth-title">Add a passkey?</h1>
          <p className="auth-subtitle">
            Sign in faster next time with Face ID, Touch ID, or your device lock. You can always
            manage passkeys later in Account.
          </p>
        </header>

        <Card>
          <form className="auth-form" onSubmit={handleSubmit}>
            {register.error ? <Notice tone="error">{register.error.message}</Notice> : null}

            <TextField
              label="Device nickname (optional)"
              name="passkey_nickname"
              placeholder="e.g. MacBook Pro or iPhone"
              maxLength={100}
              value={nickname}
              onChange={(e) => setNickname(e.target.value)}
            />

            <Button type="submit" fullWidth loading={register.isPending}>
              Add a passkey
            </Button>

            <Button
              type="button"
              variant="ghost"
              fullWidth
              disabled={register.isPending}
              onClick={onDone}
            >
              Skip for now
            </Button>
          </form>
        </Card>
      </div>
    </div>
  );
}

export function PasskeyManager({ passkeysEnabled }: { passkeysEnabled: boolean }) {
  const supported = isWebAuthnSupported();
  const passkeysQuery = usePasskeysQuery(passkeysEnabled);
  const register = useRegisterPasskeyMutation();
  const rename = useRenamePasskeyMutation();
  const remove = useDeletePasskeyMutation();

  const [newNickname, setNewNickname] = useState("");
  const [editingId, setEditingId] = useState<string | null>(null);
  const [editingName, setEditingName] = useState("");
  const [actionError, setActionError] = useState<string | null>(null);
  const [statusMessage, setStatusMessage] = useState<string | null>(null);

  if (!passkeysEnabled) {
    return <Notice tone="info">Passkeys are not enabled on this server.</Notice>;
  }

  function handleAddPasskey(e: FormEvent) {
    e.preventDefault();
    setActionError(null);
    setStatusMessage(null);
    register.mutate(
      { nickname: newNickname },
      {
        onSuccess: (created) => {
          setNewNickname("");
          setStatusMessage(`Added passkey "${created.nickname}".`);
        },
        onError: (err) => {
          setActionError(err.message);
        },
      },
    );
  }

  function startRename(cred: PasskeyCredential) {
    setActionError(null);
    setStatusMessage(null);
    setEditingId(cred.id);
    setEditingName(cred.nickname);
  }

  function handleRenameSubmit(e: FormEvent, credentialId: string) {
    e.preventDefault();
    const trimmed = editingName.trim();
    if (!trimmed) {
      setActionError("Passkey nickname cannot be empty.");
      return;
    }
    setActionError(null);
    setStatusMessage(null);
    rename.mutate(
      { credentialId, nickname: trimmed },
      {
        onSuccess: (updated) => {
          setEditingId(null);
          setEditingName("");
          setStatusMessage(`Renamed passkey to "${updated.nickname}".`);
        },
        onError: (err) => {
          setActionError(err.message);
        },
      },
    );
  }

  function handleDelete(cred: PasskeyCredential) {
    setActionError(null);
    setStatusMessage(null);
    remove.mutate(
      { credentialId: cred.id },
      {
        onSuccess: () => {
          if (editingId === cred.id) {
            setEditingId(null);
            setEditingName("");
          }
          setStatusMessage(`Removed passkey "${cred.nickname}".`);
        },
        onError: (err) => {
          setActionError(err.message);
        },
      },
    );
  }

  return (
    <div className="stack-md">
      {actionError ? <Notice tone="error">{actionError}</Notice> : null}
      {statusMessage ? <Notice tone="success">{statusMessage}</Notice> : null}

      {passkeysQuery.isLoading ? (
        <p className="page-subtitle">Loading passkeys…</p>
      ) : passkeysQuery.error ? (
        <Notice tone="error">{passkeysQuery.error.message}</Notice>
      ) : passkeysQuery.data && passkeysQuery.data.length > 0 ? (
        <div className="key-value-list">
          {passkeysQuery.data.map((cred) => {
            const isEditing = editingId === cred.id;
            const isDeleting = remove.isPending && remove.variables?.credentialId === cred.id;
            const isRenaming = rename.isPending && rename.variables?.credentialId === cred.id;

            return (
              <div key={cred.id} className="key-value-row">
                {isEditing ? (
                  <form
                    className="auth-form"
                    style={{ width: "100%" }}
                    onSubmit={(e) => handleRenameSubmit(e, cred.id)}
                  >
                    <TextField
                      label="Passkey nickname"
                      value={editingName}
                      maxLength={100}
                      required
                      onChange={(e) => setEditingName(e.target.value)}
                    />
                    <div className="row-between">
                      <Button type="submit" loading={isRenaming}>
                        Save name
                      </Button>
                      <Button
                        type="button"
                        variant="ghost"
                        disabled={isRenaming}
                        onClick={() => {
                          setEditingId(null);
                          setEditingName("");
                        }}
                      >
                        Cancel
                      </Button>
                    </div>
                  </form>
                ) : (
                  <>
                    <div className="stack-sm">
                      <span>{cred.nickname}</span>
                      <span className="page-subtitle">
                        Added {formatDate(cred.created_at)} ·{" "}
                        {cred.last_used_at
                          ? `Last used ${formatDate(cred.last_used_at)}`
                          : "Never used"}
                      </span>
                      {cred.clone_warning ? (
                        <Notice tone="error">
                          Possible cloned authenticator detected. Remove this passkey if unexpected.
                        </Notice>
                      ) : null}
                    </div>
                    <div style={{ display: "flex", gap: "var(--space-2)", flexShrink: 0 }}>
                      <Button
                        type="button"
                        variant="secondary"
                        disabled={remove.isPending || rename.isPending}
                        onClick={() => startRename(cred)}
                      >
                        Rename
                      </Button>
                      <Button
                        type="button"
                        variant="destructive"
                        loading={isDeleting}
                        disabled={rename.isPending}
                        onClick={() => handleDelete(cred)}
                      >
                        Remove
                      </Button>
                    </div>
                  </>
                )}
              </div>
            );
          })}
        </div>
      ) : (
        <p className="page-subtitle">No passkeys registered yet.</p>
      )}

      {supported ? (
        <form className="auth-form" onSubmit={handleAddPasskey}>
          <TextField
            label="Device nickname (optional)"
            placeholder="e.g. MacBook Pro or iPhone"
            maxLength={100}
            value={newNickname}
            onChange={(e) => setNewNickname(e.target.value)}
          />
          <div>
            <Button type="submit" loading={register.isPending}>
              Add passkey
            </Button>
          </div>
        </form>
      ) : (
        <Notice tone="info">
          This browser does not support creating passkeys, though you can still rename or remove
          existing ones here.
        </Notice>
      )}
    </div>
  );
}
