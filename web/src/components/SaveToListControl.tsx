import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import type { ListTargetType, User } from "../api/client";
import {
  useCreateListMutation,
  useListMembershipMutation,
  useListsForTargetQuery,
} from "../state/lists";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";
import "./SaveToListControl.css";

export interface SaveToListControlProps {
  targetType: ListTargetType;
  targetId: string;
  targetName: string;
  currentUser: User | null | undefined;
  isMultiUser: boolean;
  /** Which edge of the button the desktop popover lines up with. */
  align?: "start" | "end";
}

export function SaveToListControl(props: SaveToListControlProps) {
  const { align = "end", targetName } = props;
  const [open, setOpen] = useState(false);
  const panelId = useId();
  const containerRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    if (!open) {
      return;
    }
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") {
        setOpen(false);
        triggerRef.current?.focus();
      }
    }
    function handlePointerDown(e: PointerEvent) {
      if (!containerRef.current?.contains(e.target as Node)) {
        setOpen(false);
      }
    }
    document.addEventListener("keydown", handleKeyDown);
    document.addEventListener("pointerdown", handlePointerDown);
    return () => {
      document.removeEventListener("keydown", handleKeyDown);
      document.removeEventListener("pointerdown", handlePointerDown);
    };
  }, [open]);

  if (!props.currentUser) {
    return null;
  }

  return (
    <div
      ref={containerRef}
      className={`save-to-list save-to-list--${align}`}
      onBlur={(e) => {
        if (e.relatedTarget && !e.currentTarget.contains(e.relatedTarget)) {
          setOpen(false);
        }
      }}
    >
      <Button
        ref={triggerRef}
        variant="secondary"
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? panelId : undefined}
        onClick={() => setOpen((prev) => !prev)}
      >
        Save to list
      </Button>
      {open ? (
        <SaveToListPanel
          {...props}
          key={`${props.targetType}:${props.targetId}`}
          id={panelId}
          label={`Save ${targetName} to a list`}
          ownerId={props.currentUser.id}
          onClose={() => {
            setOpen(false);
            triggerRef.current?.focus();
          }}
        />
      ) : null}
    </div>
  );
}

interface SaveToListPanelProps extends SaveToListControlProps {
  id: string;
  label: string;
  ownerId: string;
  onClose: () => void;
}

function SaveToListPanel({
  id,
  label,
  ownerId,
  targetType,
  targetId,
  isMultiUser,
  onClose,
}: SaveToListPanelProps) {
  const panelRef = useRef<HTMLDivElement>(null);
  const listsQuery = useListsForTargetQuery(targetType, targetId, true);
  const membership = useListMembershipMutation();
  const createList = useCreateListMutation();
  const [newName, setNewName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [status, setStatus] = useState("");

  const lists = listsQuery.data?.filter((list) => list.owner_id === ownerId);
  const creating = createList.isPending;

  useEffect(() => {
    panelRef.current?.focus();
  }, []);

  function handleToggle(listId: string, listName: string, saved: boolean) {
    setError(null);
    membership.mutate(
      { listId, targetType, targetId, saved },
      {
        onError: (err) =>
          setError(`Couldn't ${saved ? "save to" : "remove from"} ${listName}: ${err.message}`),
      },
    );
  }

  async function handleCreate(e: FormEvent) {
    e.preventDefault();
    const name = newName.trim();
    if (!name || creating) {
      return;
    }
    setError(null);
    let listId: string;
    try {
      listId = (await createList.mutateAsync({ name })).id;
    } catch (err) {
      setError(err instanceof Error ? err.message : "Failed to create list.");
      return;
    }
    setNewName("");
    try {
      await membership.mutateAsync({ listId, targetType, targetId, saved: true });
      setStatus(`Saved to new list ${name}.`);
    } catch {
      setError(`Created ${name}, but couldn't save to it. Tick it to try again.`);
    }
  }

  return (
    <div
      ref={panelRef}
      id={id}
      className="save-to-list__panel"
      role="dialog"
      aria-label={label}
      tabIndex={-1}
    >
      <div className="save-to-list__header">
        <p className="save-to-list__title">Save to list</p>
        <Button variant="ghost" onClick={onClose}>
          Done
        </Button>
      </div>
      <p className="sr-only" role="status">
        {status}
      </p>
      {error ? <Notice tone="error">{error}</Notice> : null}

      {lists ? (
        <>
          <ul className="save-to-list__options">
            {lists.map((list) => (
              <li key={list.id}>
                <label className="save-to-list__option">
                  <input
                    type="checkbox"
                    checked={list.contains_target ?? false}
                    onChange={(e) => handleToggle(list.id, list.name, e.target.checked)}
                  />
                  <span className="save-to-list__name">{list.name}</span>{" "}
                  {isMultiUser && list.visibility === "public" ? (
                    <span className="shop-pill shop-pill--neutral">Public</span>
                  ) : null}
                </label>
              </li>
            ))}
          </ul>
          <form className="save-to-list__create" onSubmit={(e) => void handleCreate(e)}>
            <TextField
              label="New list"
              maxLength={120}
              value={newName}
              onChange={(e) => setNewName(e.target.value)}
            />
            <Button type="submit" variant="secondary" disabled={!newName.trim()} loading={creating}>
              Create &amp; save
            </Button>
          </form>
        </>
      ) : listsQuery.isError ? (
        <>
          <Notice tone="error">Unable to load your lists: {listsQuery.error.message}</Notice>
          <div>
            <Button variant="secondary" onClick={() => void listsQuery.refetch()}>
              Retry
            </Button>
          </div>
        </>
      ) : (
        <p className="detail-muted" role="status">
          Loading your lists…
        </p>
      )}
    </div>
  );
}
