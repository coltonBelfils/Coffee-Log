import { useEffect, useId, useState, type FormEvent, type KeyboardEvent } from "react";
import {
  ApiProblemError,
  type BeanReview,
  type BinaryRating,
  type CoarseRating,
  type Visibility,
} from "../api/client";
import { BEAN_BINARY_SCALES, BEAN_COARSE_SCALES } from "../config/ratings";
import { useDeleteBeanReviewMutation, useUpsertBeanReviewMutation } from "../state/catalog";
import { useShopsInfiniteQuery } from "../state/shops";
import { BinaryRatingControl } from "./ui/BinaryRatingControl";
import { Button } from "./ui/Button";
import { CoarseRatingControl, type CoarseValue } from "./ui/CoarseRatingControl";
import { Notice } from "./ui/Notice";

const BREW_METHOD_PRESETS = [
  "V60",
  "Espresso",
  "AeroPress",
  "Chemex",
  "Kalita Wave",
  "French Press",
  "Cold Brew",
] as const;

export interface BeanReviewFormProps {
  beanId: string;
  existingReview: BeanReview | null | undefined;
  isMultiUser: boolean;
}

interface BeanReviewFormState {
  visibility: Visibility;
  overall_rating: CoarseRating;
  would_buy_again: BinaryRating;
  sensory_acidity: CoarseRating;
  sensory_sweetness: CoarseRating;
  sensory_body: CoarseRating;
  sensory_clarity: CoarseRating;
  personal_tasting_notes: string[];
  brew_method: string;
  recipe_notes: string;
  purchased_at_shop_id: string;
  roast_date: string;
  body: string;
}

function toCoarse(v: CoarseRating | undefined): CoarseRating {
  return v === 1 || v === 2 || v === 3 ? v : null;
}

function toBinary(v: BinaryRating | undefined): BinaryRating {
  return typeof v === "boolean" ? v : null;
}

function buildState(review: BeanReview | null | undefined): BeanReviewFormState {
  return {
    visibility: review?.visibility === "private" ? "private" : "public",
    overall_rating: toCoarse(review?.overall_rating),
    would_buy_again: toBinary(review?.would_buy_again),
    sensory_acidity: toCoarse(review?.sensory_acidity),
    sensory_sweetness: toCoarse(review?.sensory_sweetness),
    sensory_body: toCoarse(review?.sensory_body),
    sensory_clarity: toCoarse(review?.sensory_clarity),
    personal_tasting_notes: review?.personal_tasting_notes ?? [],
    brew_method: review?.brew_method ?? "",
    recipe_notes: review?.recipe_notes ?? "",
    purchased_at_shop_id: review?.purchased_at_shop_id ?? "",
    roast_date: review?.roast_date ?? "",
    body: review?.body ?? "",
  };
}

function countDetails(state: BeanReviewFormState): number {
  let count = [
    state.sensory_acidity,
    state.sensory_sweetness,
    state.sensory_body,
    state.sensory_clarity,
  ].filter((v) => v !== null).length;
  if (state.brew_method.trim()) count += 1;
  if (state.recipe_notes.trim()) count += 1;
  if (state.roast_date.trim()) count += 1;
  if (state.purchased_at_shop_id.trim()) count += 1;
  return count;
}

export function BeanReviewForm({ beanId, existingReview, isMultiUser }: BeanReviewFormProps) {
  const noteInputId = useId();
  const bodyId = useId();
  const brewMethodId = useId();
  const recipeId = useId();
  const roastDateId = useId();
  const shopSelectId = useId();
  const detailsPanelId = useId();

  const upsertMutation = useUpsertBeanReviewMutation(beanId);
  const deleteMutation = useDeleteBeanReviewMutation(beanId);
  const [form, setForm] = useState<BeanReviewFormState>(() => buildState(existingReview));
  const [noteDraft, setNoteDraft] = useState("");
  const [detailsOpen, setDetailsOpen] = useState<boolean>(
    () => countDetails(buildState(existingReview)) > 0,
  );
  const [confirmingDelete, setConfirmingDelete] = useState(false);
  const [statusMessage, setStatusMessage] = useState<{
    tone: "success" | "info" | "error";
    text: string;
  } | null>(null);

  const shopsQuery = useShopsInfiniteQuery({}, 100);
  const shopOptions = shopsQuery.data?.pages.flatMap((p) => p.items) ?? [];

  const syncKey = existingReview
    ? `${existingReview.id}:${existingReview.version}:${existingReview.updated_at}`
    : "none";

  useEffect(() => {
    const next = buildState(existingReview);
    setForm(next);
    if (countDetails(next) > 0) {
      setDetailsOpen(true);
    }
    setConfirmingDelete(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [syncKey]);

  function updateField<K extends keyof BeanReviewFormState>(key: K, value: BeanReviewFormState[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
    if (statusMessage?.tone === "success" || statusMessage?.tone === "info") {
      setStatusMessage(null);
    }
  }

  function addPersonalNote() {
    const trimmed = noteDraft.trim();
    if (!trimmed) {
      return;
    }
    if (
      !form.personal_tasting_notes.some((n) => n.toLowerCase() === trimmed.toLowerCase())
    ) {
      updateField("personal_tasting_notes", [...form.personal_tasting_notes, trimmed]);
    }
    setNoteDraft("");
  }

  function handleNoteKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addPersonalNote();
    }
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setStatusMessage(null);
    setConfirmingDelete(false);

    const pending = noteDraft.trim();
    const tastingNotes =
      pending &&
      !form.personal_tasting_notes.some((n) => n.toLowerCase() === pending.toLowerCase())
        ? [...form.personal_tasting_notes, pending]
        : form.personal_tasting_notes;
    if (pending) {
      setNoteDraft("");
    }

    upsertMutation.mutate(
      {
        visibility: isMultiUser ? form.visibility : "public",
        overall_rating: form.overall_rating,
        would_buy_again: form.would_buy_again,
        sensory_acidity: form.sensory_acidity,
        sensory_sweetness: form.sensory_sweetness,
        sensory_body: form.sensory_body,
        sensory_clarity: form.sensory_clarity,
        personal_tasting_notes: tastingNotes,
        brew_method: form.brew_method.trim() || null,
        recipe_notes: form.recipe_notes.trim() || null,
        purchased_at_shop_id: form.purchased_at_shop_id.trim() || null,
        roast_date: form.roast_date.trim() || null,
        body: form.body.trim() || null,
      },
      {
        onSuccess: () => {
          setStatusMessage({ tone: "success", text: "Bean review saved." });
        },
        onError: (err) => {
          if (err instanceof ApiProblemError) {
            const fields = err.fieldErrors();
            const fieldMessages = Object.entries(fields)
              .map(([k, msg]) => `${k}: ${msg}`)
              .join("; ");
            setStatusMessage({
              tone: "error",
              text: fieldMessages ? `${err.message} (${fieldMessages})` : err.message,
            });
          } else {
            setStatusMessage({ tone: "error", text: err.message });
          }
        },
      },
    );
  }

  function handleDeleteConfirm() {
    setStatusMessage(null);
    deleteMutation.mutate(undefined, {
      onSuccess: () => {
        setForm(buildState(null));
        setConfirmingDelete(false);
        setStatusMessage({ tone: "info", text: "Bean review deleted." });
      },
      onError: (err) => setStatusMessage({ tone: "error", text: err.message }),
    });
  }

  const detailCount = countDetails(form);

  return (
    <form className="review-form" onSubmit={handleSubmit}>
      {isMultiUser ? (
        <div className="review-form__row">
          <h3 className="detail-subsection__title">Your review &amp; brew notes</h3>
        </div>
      ) : null}

      {statusMessage ? <Notice tone={statusMessage.tone}>{statusMessage.text}</Notice> : null}

      <div className="review-ratings-grid">
        <CoarseRatingControl
          label={BEAN_COARSE_SCALES.overall_rating.label}
          value={form.overall_rating as CoarseValue | null}
          onChange={(next) => updateField("overall_rating", next)}
          labels={BEAN_COARSE_SCALES.overall_rating.labels}
        />
        <BinaryRatingControl
          label={BEAN_BINARY_SCALES.would_buy_again.label}
          value={form.would_buy_again}
          onChange={(next) => updateField("would_buy_again", next)}
          negativeLabel={BEAN_BINARY_SCALES.would_buy_again.negativeLabel}
          positiveLabel={BEAN_BINARY_SCALES.would_buy_again.positiveLabel}
        />
      </div>

      <div className="ui-field">
        <label className="ui-field__label" htmlFor={noteInputId}>
          Personal tasting notes (distinct from bag notes)
        </label>
        <div className="explore-search-row">
          <input
            id={noteInputId}
            type="text"
            className="ui-field__input explore-search-input"
            placeholder="e.g. White peach, black tea (press Enter to add)"
            value={noteDraft}
            onChange={(e) => setNoteDraft(e.target.value)}
            onKeyDown={handleNoteKeyDown}
          />
          <Button type="button" variant="secondary" onClick={addPersonalNote}>
            Add note
          </Button>
        </div>
        {form.personal_tasting_notes.length > 0 ? (
          <div className="detail-chip-list">
            {form.personal_tasting_notes.map((tag) => (
              <button
                key={tag}
                type="button"
                className="explore-chip explore-chip--active"
                aria-label={`Remove ${tag}`}
                onClick={() =>
                  updateField(
                    "personal_tasting_notes",
                    form.personal_tasting_notes.filter((t) => t !== tag),
                  )
                }
              >
                {tag} ×
              </button>
            ))}
          </div>
        ) : null}
      </div>

      <div className="ui-field">
        <label className="ui-field__label" htmlFor={bodyId}>
          Review notes
        </label>
        <textarea
          id={bodyId}
          className="ui-field__input detail-textarea"
          rows={3}
          placeholder="How did this roast taste across your brews?"
          value={form.body}
          onChange={(e) => updateField("body", e.target.value)}
        />
      </div>

      <div className="review-disclosure">
        <button
          type="button"
          className="review-disclosure__toggle"
          aria-expanded={detailsOpen}
          aria-controls={detailsPanelId}
          onClick={() => setDetailsOpen((open) => !open)}
        >
          <span>
            Brew recipe &amp; sensory profile
            {!detailsOpen && detailCount > 0 ? ` (${detailCount} set)` : ""}
          </span>
          <span className="review-disclosure__chevron" aria-hidden="true">
            {detailsOpen ? "Hide" : "Show"}
          </span>
        </button>

        {detailsOpen ? (
          <div id={detailsPanelId} className="review-disclosure__panel">
            <div className="review-subgroup">
              <h4 className="review-subgroup__title">Brew notes &amp; recipe</h4>
              <div className="detail-chip-list" role="group" aria-label="Brew method presets">
                {BREW_METHOD_PRESETS.map((preset) => (
                  <button
                    key={preset}
                    type="button"
                    className={`explore-chip${
                      form.brew_method === preset ? " explore-chip--active" : ""
                    }`}
                    aria-pressed={form.brew_method === preset}
                    onClick={() =>
                      updateField("brew_method", form.brew_method === preset ? "" : preset)
                    }
                  >
                    {preset}
                  </button>
                ))}
              </div>
              <div className="inline-catalog-grid">
                <div className="ui-field">
                  <label className="ui-field__label" htmlFor={brewMethodId}>
                    Brew method
                  </label>
                  <input
                    id={brewMethodId}
                    type="text"
                    className="ui-field__input"
                    placeholder="e.g. V60, Espresso"
                    value={form.brew_method}
                    onChange={(e) => updateField("brew_method", e.target.value)}
                  />
                </div>
                <div className="ui-field">
                  <label className="ui-field__label" htmlFor={roastDateId}>
                    Roast date (optional)
                  </label>
                  <input
                    id={roastDateId}
                    type="date"
                    className="ui-field__input"
                    value={form.roast_date}
                    onChange={(e) => updateField("roast_date", e.target.value)}
                  />
                </div>
              </div>
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={recipeId}>
                  Recipe notes (dose, yield, grind, water temp, time)
                </label>
                <textarea
                  id={recipeId}
                  className="ui-field__input detail-textarea"
                  rows={3}
                  placeholder="e.g. 15g / 250g at 94°C, 22 clicks, 2:45 total"
                  value={form.recipe_notes}
                  onChange={(e) => updateField("recipe_notes", e.target.value)}
                />
              </div>
              {shopOptions.length > 0 || form.purchased_at_shop_id ? (
                <div className="ui-field">
                  <label className="ui-field__label" htmlFor={shopSelectId}>
                    Purchased at shop (optional)
                  </label>
                  <select
                    id={shopSelectId}
                    className="ui-field__input"
                    value={form.purchased_at_shop_id}
                    onChange={(e) => updateField("purchased_at_shop_id", e.target.value)}
                  >
                    <option value="">Not specified</option>
                    {shopOptions.map((shop) => (
                      <option key={shop.id} value={shop.id}>
                        {shop.name}
                      </option>
                    ))}
                  </select>
                </div>
              ) : null}
            </div>

            <div className="review-subgroup">
              <h4 className="review-subgroup__title">Sensory profile</h4>
              <div className="review-ratings-grid">
                <CoarseRatingControl
                  label={BEAN_COARSE_SCALES.sensory_acidity.label}
                  value={form.sensory_acidity as CoarseValue | null}
                  onChange={(next) => updateField("sensory_acidity", next)}
                  labels={BEAN_COARSE_SCALES.sensory_acidity.labels}
                />
                <CoarseRatingControl
                  label={BEAN_COARSE_SCALES.sensory_sweetness.label}
                  value={form.sensory_sweetness as CoarseValue | null}
                  onChange={(next) => updateField("sensory_sweetness", next)}
                  labels={BEAN_COARSE_SCALES.sensory_sweetness.labels}
                />
                <CoarseRatingControl
                  label={BEAN_COARSE_SCALES.sensory_body.label}
                  value={form.sensory_body as CoarseValue | null}
                  onChange={(next) => updateField("sensory_body", next)}
                  labels={BEAN_COARSE_SCALES.sensory_body.labels}
                />
                <CoarseRatingControl
                  label={BEAN_COARSE_SCALES.sensory_clarity.label}
                  value={form.sensory_clarity as CoarseValue | null}
                  onChange={(next) => updateField("sensory_clarity", next)}
                  labels={BEAN_COARSE_SCALES.sensory_clarity.labels}
                />
              </div>
            </div>
          </div>
        ) : null}
      </div>

      {isMultiUser ? (
        <div className="ui-rating" role="group" aria-label="Bean review visibility">
          <div className="ui-rating__header">
            <span className="ui-rating__label">Visibility</span>
            <span className="ui-rating__state">
              {form.visibility === "public" ? "Public" : "Private"}
            </span>
          </div>
          <div className="ui-segmented">
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={form.visibility === "public"}
              onClick={() => updateField("visibility", "public")}
            >
              Public
            </button>
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={form.visibility === "private"}
              onClick={() => updateField("visibility", "private")}
            >
              Private
            </button>
          </div>
        </div>
      ) : null}

      <div className="review-form__actions">
        <Button type="submit" loading={upsertMutation.isPending}>
          {existingReview ? "Update bean review" : "Save bean review"}
        </Button>

        {existingReview && !confirmingDelete ? (
          <Button
            type="button"
            variant="ghost"
            disabled={upsertMutation.isPending || deleteMutation.isPending}
            onClick={() => setConfirmingDelete(true)}
          >
            Delete review
          </Button>
        ) : null}

        {existingReview && confirmingDelete ? (
          <div className="detail-inline-confirm" role="group" aria-label="Confirm delete bean review">
            <span className="detail-muted">Delete your review?</span>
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
}
