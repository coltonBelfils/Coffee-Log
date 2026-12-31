import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { ApiProblemError, type NoteTargetType, type UserNote } from "../api/client";
import { fetchMyNote, useDeleteNoteMutation, useUpsertNoteMutation } from "../state/notes";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";

export interface PrivateNotePanelProps {
  targetType: NoteTargetType;
  targetId: string;
  existingNote: UserNote | null | undefined;
  /** The page is a saved offline copy, which leaves the note out. Not the same as having no note. */
  withheld?: boolean;
  variant?: "section" | "compact";
  invalidateKeys?: readonly (readonly unknown[])[];
  placeholder?: string;
}

interface ConflictState {
  latestNote: UserNote | null;
  fetchingLatest: boolean;
  message: string;
}

export function PrivateNotePanel(props: PrivateNotePanelProps) {
  // A different target is a different note: start afresh rather than carry a draft across.
  return <NotePanel key={`${props.targetType}:${props.targetId}`} {...props} />;
}

function NotePanel({
  targetType,
  targetId,
  existingNote,
  withheld = false,
  variant = "section",
  invalidateKeys = [],
  placeholder = "Private reminders for yourself (e.g. what to ask for, best seat, or recipe tweaks).",
}: PrivateNotePanelProps) {
  const textareaId = useId();
  const headingId = useId();

  const upsertMutation = useUpsertNoteMutation(targetType, targetId, invalidateKeys);
  const deleteMutation = useDeleteNoteMutation(targetType, targetId, invalidateKeys);

  const [body, setBody] = useState(existingNote?.body ?? "");
  const [baseVersion, setBaseVersion] = useState<number | null>(existingNote?.version ?? null);
  const [hasSavedNote, setHasSavedNote] = useState(Boolean(existingNote));
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [conflict, setConflict] = useState<ConflictState | null>(null);
  const [statusMessage, setStatusMessage] = useState<{
    tone: "success" | "info" | "error";
    text: string;
  } | null>(null);

  const syncKey = existingNote
    ? `${existingNote.id}:${existingNote.version}:${existingNote.updated_at}`
    : "none";

  const [everLoaded, setEverLoaded] = useState(!withheld);
  const lastSyncKey = useRef(withheld ? null : syncKey);

  useEffect(() => {
    // A saved copy knows nothing about the note, so keep whatever is loaded or half-written.
    if (withheld || lastSyncKey.current === syncKey) {
      return;
    }
    lastSyncKey.current = syncKey;
    setEverLoaded(true);
    setBody(existingNote?.body ?? "");
    setBaseVersion(existingNote?.version ?? null);
    setHasSavedNote(Boolean(existingNote));
    setConfirmingDelete(false);
    setConflict(null);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [syncKey, withheld]);

  async function submitNote(versionToUse: number | null) {
    setStatusMessage(null);
    setConfirmingDelete(false);

    try {
      const saved = await upsertMutation.mutateAsync({
        body,
        version: versionToUse,
      });
      setBody(saved.body);
      setBaseVersion(saved.version);
      setHasSavedNote(true);
      setConflict(null);
      setStatusMessage({ tone: "success", text: "Private note saved." });
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 409) {
        setConflict({
          latestNote: null,
          fetchingLatest: true,
          message: "This note was updated in another tab or session. Your draft is preserved.",
        });
        try {
          const latest = await fetchMyNote(targetType, targetId);
          setConflict({
            latestNote: latest,
            fetchingLatest: false,
            message: latest
              ? "This note was updated elsewhere. Your draft is preserved below."
              : "This note was deleted elsewhere. Your draft is preserved below.",
          });
        } catch {
          setConflict({
            latestNote: null,
            fetchingLatest: false,
            message: "This note changed elsewhere. Your draft is preserved below.",
          });
        }
        return;
      }
      setStatusMessage({
        tone: "error",
        text: err instanceof Error ? err.message : "Failed to save private note.",
      });
    }
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    void submitNote(baseVersion);
  }

  function handleReloadLatest() {
    const latest = conflict?.latestNote ?? null;
    setBody(latest?.body ?? "");
    setBaseVersion(latest?.version ?? null);
    setHasSavedNote(Boolean(latest));
    setConflict(null);
    setStatusMessage({
      tone: "info",
      text: latest ? "Loaded latest private note." : "Cleared — note was deleted elsewhere.",
    });
  }

  function handleOverwriteLatest() {
    const latestVersion = conflict?.latestNote?.version ?? null;
    setConflict(null);
    void submitNote(latestVersion);
  }

  function handleDeleteConfirm() {
    setStatusMessage(null);
    deleteMutation.mutate(undefined, {
      onSuccess: () => {
        setBody("");
        setBaseVersion(null);
        setHasSavedNote(false);
        setConfirmingDelete(false);
        setConflict(null);
        setStatusMessage({ tone: "info", text: "Private note deleted." });
      },
      onError: (err) => {
        setStatusMessage({ tone: "error", text: err.message });
      },
    });
  }

  const formContent = !everLoaded ? (
    <p className="detail-muted">
      If you wrote a note here, it isn't kept on this device. You'll see it when you're connected.
    </p>
  ) : (
    <form className="private-note-form" onSubmit={handleSubmit}>
      {conflict ? (
        <Notice tone="error">
          <div className="private-note-conflict">
            <p>{conflict.message}</p>
            {conflict.latestNote ? (
              <p className="detail-muted">
                Latest saved version ({conflict.latestNote.version}):{" "}
                <em>{conflict.latestNote.body || "(empty)"}</em>
              </p>
            ) : null}
            <div className="detail-inline-confirm">
              <Button
                type="button"
                variant="secondary"
                disabled={conflict.fetchingLatest || upsertMutation.isPending}
                onClick={handleReloadLatest}
              >
                Reload latest
              </Button>
              <Button
                type="button"
                variant="primary"
                disabled={conflict.fetchingLatest}
                loading={upsertMutation.isPending}
                onClick={handleOverwriteLatest}
              >
                Save my text over latest
              </Button>
            </div>
          </div>
        </Notice>
      ) : null}

      {statusMessage ? <Notice tone={statusMessage.tone}>{statusMessage.text}</Notice> : null}

      <div className="ui-field">
        <label className="sr-only" htmlFor={textareaId}>
          My Private Note
        </label>
        <textarea
          id={textareaId}
          className="ui-field__input detail-textarea"
          rows={variant === "compact" ? 2 : 3}
          placeholder={placeholder}
          value={body}
          onChange={(e) => {
            setBody(e.target.value);
            if (statusMessage?.tone === "success" || statusMessage?.tone === "info") {
              setStatusMessage(null);
            }
          }}
        />
      </div>

      <div className="review-form__actions">
        <Button type="submit" loading={upsertMutation.isPending}>
          {hasSavedNote ? "Update private note" : "Save private note"}
        </Button>

        {hasSavedNote && !confirmingDelete ? (
          <Button
            type="button"
            variant="ghost"
            disabled={upsertMutation.isPending || deleteMutation.isPending}
            onClick={() => setConfirmingDelete(true)}
          >
            Delete note
          </Button>
        ) : null}

        {hasSavedNote && confirmingDelete ? (
          <div className="detail-inline-confirm" role="group" aria-label="Confirm delete private note">
            <span className="detail-muted">Delete your private note?</span>
            <Button
              type="button"
              variant="destructive"
              loading={deleteMutation.isPending}
              onClick={handleDeleteConfirm}
            >
              Confirm delete
            </Button>
            <Button
              type="button"
              variant="ghost"
              disabled={deleteMutation.isPending}
              onClick={() => setConfirmingDelete(false)}
            >
              Cancel
            </Button>
          </div>
        ) : null}
      </div>
    </form>
  );

  if (variant === "compact") {
    return (
      <div className="private-note-compact" role="region" aria-labelledby={headingId}>
        <div className="private-note-compact__header">
          <p className="detail-eyebrow detail-eyebrow--private">
            <svg width="11" height="11" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <rect x="3" y="7" width="10" height="7" rx="1.5" stroke="currentColor" strokeWidth="1.6" />
              <path
                d="M5.2 7V5a2.8 2.8 0 0 1 5.6 0v2"
                stroke="currentColor"
                strokeWidth="1.6"
                strokeLinecap="round"
              />
            </svg>
            <span>Personal · Only visible to you</span>
          </p>
          <h4 id={headingId} className="private-note-compact__title">
            My Private Note
          </h4>
          <p className="detail-muted">
            Visible only to you — never shared, aggregated, or searchable.
          </p>
        </div>
        {formContent}
      </div>
    );
  }

  return (
    <section
      className="detail-section detail-section--private-note"
      aria-labelledby={headingId}
    >
      <header className="detail-section__header">
        <div>
          <p className="detail-eyebrow detail-eyebrow--private">
            <svg width="11" height="11" viewBox="0 0 16 16" fill="none" aria-hidden="true">
              <rect x="3" y="7" width="10" height="7" rx="1.5" stroke="currentColor" strokeWidth="1.6" />
              <path
                d="M5.2 7V5a2.8 2.8 0 0 1 5.6 0v2"
                stroke="currentColor"
                strokeWidth="1.6"
                strokeLinecap="round"
              />
            </svg>
            <span>Personal · Only visible to you</span>
          </p>
          <h2 id={headingId} className="detail-section__title">
            My Private Note
          </h2>
          <p className="detail-muted">
            Visible only to you — never shared, aggregated, or searchable.
          </p>
        </div>
      </header>
      {formContent}
    </section>
  );
}
