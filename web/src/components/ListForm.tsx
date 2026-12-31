import { useId, useState, type FormEvent } from "react";
import type { CreateListRequest, UserList, Visibility } from "../api/client";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

export interface ListFormProps {
  /** The list being edited; leave out to create one. */
  list?: UserList;
  isMultiUser: boolean;
  pending: boolean;
  error: string | null;
  onSubmit: (values: Partial<CreateListRequest>) => void;
  onCancel: () => void;
}

/** Built-in lists keep their name, so the name field and value are left out for them. */
export function ListForm({ list, isMultiUser, pending, error, onSubmit, onCancel }: ListFormProps) {
  const descriptionId = useId();
  const [name, setName] = useState(list?.name ?? "");
  const [description, setDescription] = useState(list?.description ?? "");
  const [visibility, setVisibility] = useState<Visibility>(list?.visibility ?? "private");
  const [nameError, setNameError] = useState<string | undefined>();
  const canRename = !list?.is_system;

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (canRename && !name.trim()) {
      setNameError("Give the list a name.");
      return;
    }
    onSubmit({
      ...(canRename ? { name: name.trim() } : {}),
      description: description.trim() || null,
      ...(isMultiUser ? { visibility } : {}),
    });
  }

  return (
    <form className="inline-catalog-form" onSubmit={handleSubmit} noValidate>
      {error ? <Notice tone="error">{error}</Notice> : null}
      {canRename ? (
        <TextField
          label="Name"
          autoFocus
          maxLength={120}
          placeholder="e.g. Portland weekend"
          value={name}
          error={nameError}
          onChange={(e) => {
            setName(e.target.value);
            setNameError(undefined);
          }}
        />
      ) : null}
      <div className="ui-field">
        <label className="ui-field__label" htmlFor={descriptionId}>
          Description (optional)
        </label>
        <textarea
          id={descriptionId}
          className="ui-field__input detail-textarea"
          rows={2}
          maxLength={2000}
          autoFocus={!canRename}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
      </div>
      {isMultiUser ? (
        <div className="ui-rating" role="group" aria-label="List visibility">
          <div className="ui-rating__header">
            <span className="ui-rating__label">Visibility</span>
            <span className="ui-rating__state">
              {visibility === "public"
                ? "Other members can see this list and everything in it"
                : "Only you can see this list"}
            </span>
          </div>
          <div className="ui-segmented">
            {(["private", "public"] as const).map((option) => (
              <button
                key={option}
                type="button"
                className="ui-segmented__option"
                aria-pressed={visibility === option}
                onClick={() => setVisibility(option)}
              >
                {option === "public" ? "Public" : "Private"}
              </button>
            ))}
          </div>
        </div>
      ) : null}
      <div className="review-form__actions">
        <Button type="submit" loading={pending}>
          {list ? "Save changes" : "Create list"}
        </Button>
        <Button variant="ghost" disabled={pending} onClick={onCancel}>
          Cancel
        </Button>
      </div>
    </form>
  );
}
