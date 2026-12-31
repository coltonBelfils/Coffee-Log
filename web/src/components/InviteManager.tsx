import { useEffect, useRef, useState, type FormEvent } from "react";
import type { Invite } from "../api/client";
import { useCreateInviteMutation, useInvitesQuery, useRevokeInviteMutation } from "../state/auth";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";
import "./InviteManager.css";

type InviteStatus = "active" | "used" | "expired" | "revoked";

const STATUS_LABELS: Record<InviteStatus, string> = {
  active: "Active",
  used: "Used",
  expired: "Expired",
  revoked: "Revoked",
};

function inviteStatus(invite: Invite): InviteStatus {
  if (invite.revoked_at) {
    return "revoked";
  }
  if (invite.used_count >= invite.max_uses) {
    return "used";
  }
  return new Date(invite.expires_at).getTime() <= Date.now() ? "expired" : "active";
}

function formatDate(iso: string): string {
  return new Date(iso).toLocaleDateString(undefined, { dateStyle: "medium" });
}

/** When an invite ends or ended; a used-up invite needs no date. */
function describeEnd(invite: Invite, status: InviteStatus): string {
  switch (status) {
    case "active":
      return ` · Expires ${formatDate(invite.expires_at)}`;
    case "expired":
      return ` · Expired ${formatDate(invite.expires_at)}`;
    case "revoked":
      return invite.revoked_at ? ` · Revoked ${formatDate(invite.revoked_at)}` : "";
    case "used":
      return "";
  }
}

export function InviteManager() {
  const createInvite = useCreateInviteMutation();
  const invitesQuery = useInvitesQuery(true);
  const [label, setLabel] = useState("");
  const [maxUses, setMaxUses] = useState("1");
  const [days, setDays] = useState("7");

  const created = createInvite.data;
  const createdIsRevoked = invitesQuery.data?.some(
    (invite) => invite.id === created?.invite.id && invite.revoked_at !== null,
  );

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    createInvite.mutate(
      {
        label: label.trim() || undefined,
        max_uses: Number.parseInt(maxUses, 10),
        expires_in_hours: Number.parseInt(days, 10) * 24,
      },
      {
        onSuccess: () => {
          setLabel("");
          setMaxUses("1");
        },
      },
    );
  }

  return (
    <div className="stack-md">
      <form className="auth-form" onSubmit={handleSubmit}>
        {createInvite.error ? <Notice tone="error">{createInvite.error.message}</Notice> : null}
        <TextField
          label="Label (optional)"
          placeholder="e.g. Friend"
          value={label}
          onChange={(e) => setLabel(e.target.value)}
        />
        <div className="invite-limits">
          <TextField
            label="Max uses"
            type="number"
            required
            min={1}
            max={100}
            value={maxUses}
            onChange={(e) => setMaxUses(e.target.value)}
          />
          <TextField
            label="Expires after (days)"
            type="number"
            required
            min={1}
            max={30}
            value={days}
            onChange={(e) => setDays(e.target.value)}
          />
        </div>
        <div>
          <Button type="submit" loading={createInvite.isPending}>
            Create invite
          </Button>
        </div>
      </form>

      {created && !createdIsRevoked ? <NewInvite key={created.code} code={created.code} /> : null}
      <InviteList />
    </div>
  );
}

function NewInvite({ code }: { code: string }) {
  const [copied, setCopied] = useState<"link" | "code" | "failed" | null>(null);
  const link = `${window.location.origin}/register?invite=${encodeURIComponent(code)}`;

  async function copy(what: "link" | "code") {
    try {
      await navigator.clipboard.writeText(what === "link" ? link : code);
      setCopied(what);
    } catch {
      setCopied("failed");
    }
  }

  return (
    <div className="invite-new">
      <p>
        <strong>Invite ready.</strong> Share it now: the code is only shown this once.
      </p>
      <p className="mono invite-new__value">{link}</p>
      <p>
        Code: <span className="mono invite-new__value">{code}</span>
      </p>
      <div className="review-form__actions">
        <Button variant="secondary" onClick={() => void copy("link")}>
          {copied === "link" ? "Link copied" : "Copy link"}
        </Button>
        <Button variant="ghost" onClick={() => void copy("code")}>
          {copied === "code" ? "Code copied" : "Copy code"}
        </Button>
      </div>
      {copied === "failed" ? (
        <Notice tone="error">
          Your browser didn't allow copying. Select the link or code above and copy it by hand.
        </Notice>
      ) : null}
    </div>
  );
}

function InviteList() {
  const invitesQuery = useInvitesQuery(true);
  const revokeInvite = useRevokeInviteMutation();
  const [showPast, setShowPast] = useState(false);
  const [confirmingId, setConfirmingId] = useState<string | null>(null);
  const statusRef = useRef<HTMLDivElement>(null);
  const revoked = revokeInvite.isSuccess;

  // The revoked row leaves the list, so its confirmation is the next thing to focus.
  useEffect(() => {
    if (revoked) {
      statusRef.current?.focus();
    }
  }, [revoked]);

  if (invitesQuery.isLoading) {
    return (
      <p className="page-subtitle" role="status">
        Loading invites…
      </p>
    );
  }
  if (!invitesQuery.data) {
    return (
      <>
        <Notice tone="error">Unable to load invites: {invitesQuery.error?.message}</Notice>
        <div>
          <Button variant="secondary" onClick={() => void invitesQuery.refetch()}>
            Retry
          </Button>
        </div>
      </>
    );
  }

  const active = invitesQuery.data.filter((invite) => inviteStatus(invite) === "active");
  const past = invitesQuery.data.filter((invite) => inviteStatus(invite) !== "active");
  const shown = showPast ? past : active;

  function handleRevoke(invite: Invite) {
    revokeInvite.mutate(invite.id, { onSuccess: () => setConfirmingId(null) });
  }

  return (
    <div className="stack-sm">
      {past.length > 0 ? (
        <div className="ui-segmented invite-filter" role="group" aria-label="Filter invites">
          <button
            type="button"
            className="ui-segmented__option"
            aria-pressed={!showPast}
            onClick={() => setShowPast(false)}
          >
            Active ({active.length})
          </button>
          <button
            type="button"
            className="ui-segmented__option"
            aria-pressed={showPast}
            onClick={() => setShowPast(true)}
          >
            Past ({past.length})
          </button>
        </div>
      ) : null}
      {revoked ? (
        <div ref={statusRef} tabIndex={-1} className="invite-status">
          <Notice tone="info">Invite revoked. Its code no longer works.</Notice>
        </div>
      ) : null}
      {revokeInvite.error ? <Notice tone="error">{revokeInvite.error.message}</Notice> : null}

      {shown.length === 0 ? (
        <p className="page-subtitle">
          {invitesQuery.data.length === 0 ? "No invites created yet." : "No active invites."}
        </p>
      ) : (
        <ul className="invite-list">
          {shown.map((invite) => {
            const status = inviteStatus(invite);
            const name = invite.label ?? "Invite";
            return (
              <li key={invite.id} className="invite-row">
                <div className="invite-row__main">
                  <div className="invite-row__heading">
                    <span className="invite-row__name">{name}</span>
                    <span
                      className={`shop-pill shop-pill--${status === "active" ? "positive" : "neutral"}`}
                    >
                      {STATUS_LABELS[status]}
                    </span>
                  </div>
                  <span className="detail-muted">
                    {invite.used_count} of {invite.max_uses} used
                    {describeEnd(invite, status)}
                  </span>
                </div>
                {status !== "active" ? null : confirmingId === invite.id ? (
                  <div
                    className="detail-inline-confirm"
                    role="group"
                    aria-label={`Confirm revoking ${name}`}
                  >
                    <Button
                      variant="destructive"
                      autoFocus
                      loading={revokeInvite.isPending}
                      onClick={() => handleRevoke(invite)}
                    >
                      Confirm revoke
                    </Button>
                    <Button
                      variant="ghost"
                      disabled={revokeInvite.isPending}
                      onClick={() => setConfirmingId(null)}
                    >
                      Cancel
                    </Button>
                  </div>
                ) : (
                  <Button
                    variant="ghost"
                    aria-label={`Revoke ${name}`}
                    onClick={() => {
                      revokeInvite.reset();
                      setConfirmingId(invite.id);
                    }}
                  >
                    Revoke
                  </Button>
                )}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}
