import { useId, useState } from "react";
import type { EntityRevision } from "../api/client";
import { diffSnapshots } from "../state/revisionDiff";
import { useRevisionsQuery, type RevisionEntityType } from "../state/revisions";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import "./RevisionHistoryPanel.css";

export interface RevisionHistoryPanelProps {
  entityType: RevisionEntityType;
  entityId: string;
  currentVersion: number;
  isMultiUser: boolean;
}

/** A collapsed "Edit history" button that loads and lists catalog edits once opened. */
export function RevisionHistoryPanel(props: RevisionHistoryPanelProps) {
  const [open, setOpen] = useState(false);
  const panelId = useId();
  return (
    <div className="revision-history">
      <Button
        variant="ghost"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => setOpen((prev) => !prev)}
      >
        Edit history
      </Button>
      {open ? (
        <div id={panelId}>
          <RevisionList {...props} />
        </div>
      ) : null}
    </div>
  );
}

function RevisionList({
  entityType,
  entityId,
  currentVersion,
  isMultiUser,
}: RevisionHistoryPanelProps) {
  const revisionsQuery = useRevisionsQuery(entityType, entityId, currentVersion);
  const loaded = revisionsQuery.data?.pages.flatMap((page) => page.items) ?? [];
  // The oldest loaded edit has nothing to be compared with until the next page arrives.
  const shown = revisionsQuery.hasNextPage ? loaded.slice(0, -1) : loaded;

  if (revisionsQuery.isLoading) {
    return (
      <p className="detail-muted" role="status">
        Loading edit history…
      </p>
    );
  }
  return (
    <div className="stack-md">
      <ol className="revision-list">
        {shown.map((revision, idx) => (
          <RevisionEntry
            key={revision.id}
            revision={revision}
            previous={loaded[idx + 1]}
            showEditor={isMultiUser}
          />
        ))}
      </ol>
      {revisionsQuery.isError ? (
        <>
          <Notice tone="error">
            Unable to load edit history: {revisionsQuery.error.message}
          </Notice>
          <div>
            <Button
              variant="secondary"
              onClick={() =>
                void (loaded.length > 0 ? revisionsQuery.fetchNextPage() : revisionsQuery.refetch())
              }
            >
              Retry
            </Button>
          </div>
        </>
      ) : revisionsQuery.hasNextPage ? (
        <div>
          <Button
            variant="secondary"
            loading={revisionsQuery.isFetchingNextPage}
            onClick={() => void revisionsQuery.fetchNextPage()}
          >
            Show older edits
          </Button>
        </div>
      ) : null}
    </div>
  );
}

interface RevisionEntryProps {
  revision: EntityRevision;
  previous: EntityRevision | undefined;
  showEditor: boolean;
}

function RevisionEntry({ revision, previous, showEditor }: RevisionEntryProps) {
  const changes = previous ? diffSnapshots(previous.snapshot_json, revision.snapshot_json) : [];
  const title = revision.change_summary ?? (previous ? "Edited" : "Added to the catalog");
  return (
    <li className="revision-entry">
      <p className="revision-entry__title">{title}</p>
      <p className="detail-muted">
        Version {revision.version} ·{" "}
        <time dateTime={revision.created_at}>
          {new Date(revision.created_at).toLocaleString(undefined, {
            dateStyle: "medium",
            timeStyle: "short",
          })}
        </time>
        {showEditor ? ` · ${revision.changed_by_display_name ?? "Former member"}` : null}
      </p>
      {changes.length > 0 ? (
        <dl className="revision-changes">
          {changes.map((change) => (
            <div key={change.key} className="revision-change">
              <dt>{change.label}</dt>
              <dd>
                <span className="revision-change__from">{change.from ?? "Not set"}</span>
                <span aria-hidden="true"> → </span>
                <span className="sr-only"> changed to </span>
                <span>{change.to ?? "Not set"}</span>
              </dd>
            </div>
          ))}
        </dl>
      ) : previous ? (
        <p className="detail-muted">Saved without changing any fields.</p>
      ) : null}
      <details className="revision-raw">
        <summary>Raw data</summary>
        <pre className="mono">{JSON.stringify(revision.snapshot_json, null, 2)}</pre>
      </details>
    </li>
  );
}
