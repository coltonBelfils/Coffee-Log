import { useEffect, useId, useState, type FormEvent } from "react";
import {
  ApiProblemError,
  type BinaryRating,
  type CoarseRating,
  type ShopReview,
  type Visibility,
} from "../api/client";
import { SHOP_BINARY_SCALES, SHOP_COARSE_SCALES } from "../config/ratings";
import { useDeleteShopReviewMutation, useUpsertShopReviewMutation } from "../state/shops";
import { BinaryRatingControl } from "./ui/BinaryRatingControl";
import { Button } from "./ui/Button";
import { CoarseRatingControl, type CoarseValue } from "./ui/CoarseRatingControl";
import { Notice } from "./ui/Notice";

export interface ShopReviewFormProps {
  shopId: string;
  existingReview: ShopReview | null | undefined;
  isMultiUser: boolean;
}

interface ReviewFormState {
  visibility: Visibility;
  overall_rating: CoarseRating;
  coffee_quality: CoarseRating;
  would_return: BinaryRating;
  worth_a_detour: BinaryRating;
  atmosphere: CoarseRating;
  seating_comfort: CoarseRating;
  workability: CoarseRating;
  service: CoarseRating;
  value: CoarseRating;
  food_and_menu: CoarseRating;
  noise_level: CoarseRating;
  seating_availability: CoarseRating;
  wifi_reliability: CoarseRating;
  body: string;
  pros: string;
  cons: string;
}

function toCoarse(v: CoarseRating | undefined): CoarseRating {
  return v === 1 || v === 2 || v === 3 ? v : null;
}

function toBinary(v: BinaryRating | undefined): BinaryRating {
  return typeof v === "boolean" ? v : null;
}

function buildInitialState(review: ShopReview | null | undefined): ReviewFormState {
  return {
    visibility: review?.visibility === "private" ? "private" : "public",
    overall_rating: toCoarse(review?.overall_rating),
    coffee_quality: toCoarse(review?.coffee_quality),
    would_return: toBinary(review?.would_return),
    worth_a_detour: toBinary(review?.worth_a_detour),
    atmosphere: toCoarse(review?.atmosphere),
    seating_comfort: toCoarse(review?.seating_comfort),
    workability: toCoarse(review?.workability),
    service: toCoarse(review?.service),
    value: toCoarse(review?.value),
    food_and_menu: toCoarse(review?.food_and_menu),
    noise_level: toCoarse(review?.noise_level),
    seating_availability: toCoarse(review?.seating_availability),
    wifi_reliability: toCoarse(review?.wifi_reliability),
    body: review?.body ?? "",
    pros: review?.pros ?? "",
    cons: review?.cons ?? "",
  };
}

function countDetailedFields(state: ReviewFormState): number {
  const ratings = [
    state.atmosphere,
    state.seating_comfort,
    state.workability,
    state.service,
    state.value,
    state.food_and_menu,
    state.noise_level,
    state.seating_availability,
    state.wifi_reliability,
  ];
  let count = ratings.filter((v) => v !== null).length;
  if (state.pros.trim()) {
    count += 1;
  }
  if (state.cons.trim()) {
    count += 1;
  }
  return count;
}

function optionalText(value: string): string | null {
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : null;
}

export function ShopReviewForm({ shopId, existingReview, isMultiUser }: ShopReviewFormProps) {
  const bodyId = useId();
  const prosId = useId();
  const consId = useId();
  const detailsPanelId = useId();

  const upsertMutation = useUpsertShopReviewMutation(shopId);
  const deleteMutation = useDeleteShopReviewMutation(shopId);

  const [form, setForm] = useState<ReviewFormState>(() => buildInitialState(existingReview));
  const [detailsOpen, setDetailsOpen] = useState<boolean>(
    () => countDetailedFields(buildInitialState(existingReview)) > 0,
  );
  const [statusMessage, setStatusMessage] = useState<{
    tone: "success" | "info" | "error";
    text: string;
  } | null>(null);
  const [confirmingDelete, setConfirmingDelete] = useState(false);

  const syncKey = existingReview
    ? `${existingReview.id}:${existingReview.version}:${existingReview.updated_at}`
    : "none";

  useEffect(() => {
    const next = buildInitialState(existingReview);
    setForm(next);
    if (countDetailedFields(next) > 0) {
      setDetailsOpen(true);
    }
    setConfirmingDelete(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [syncKey]);

  function updateField<K extends keyof ReviewFormState>(key: K, value: ReviewFormState[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
    if (statusMessage?.tone === "success" || statusMessage?.tone === "info") {
      setStatusMessage(null);
    }
  }

  function handleSubmit(e: FormEvent) {
    e.preventDefault();
    setStatusMessage(null);
    setConfirmingDelete(false);

    upsertMutation.mutate(
      {
        visibility: form.visibility,
        overall_rating: form.overall_rating,
        coffee_quality: form.coffee_quality,
        would_return: form.would_return,
        worth_a_detour: form.worth_a_detour,
        atmosphere: form.atmosphere,
        seating_comfort: form.seating_comfort,
        workability: form.workability,
        service: form.service,
        value: form.value,
        food_and_menu: form.food_and_menu,
        noise_level: form.noise_level,
        seating_availability: form.seating_availability,
        wifi_reliability: form.wifi_reliability,
        body: optionalText(form.body),
        pros: optionalText(form.pros),
        cons: optionalText(form.cons),
      },
      {
        onSuccess: () => {
          setStatusMessage({ tone: "success", text: "Review saved." });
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
        setForm(buildInitialState(null));
        setConfirmingDelete(false);
        setStatusMessage({ tone: "info", text: "Review deleted." });
      },
      onError: (err) => {
        setStatusMessage({ tone: "error", text: err.message });
      },
    });
  }

  const detailedCount = countDetailedFields(form);

  return (
    <form className="review-form" onSubmit={handleSubmit}>
      {isMultiUser ? (
        <div className="review-form__row">
          <h3 className="detail-subsection__title">Your review</h3>
        </div>
      ) : null}

      {statusMessage ? <Notice tone={statusMessage.tone}>{statusMessage.text}</Notice> : null}

      <div className="review-ratings-grid">
        <CoarseRatingControl
          label={SHOP_COARSE_SCALES.overall_rating.label}
          value={form.overall_rating as CoarseValue | null}
          onChange={(next) => updateField("overall_rating", next)}
          labels={SHOP_COARSE_SCALES.overall_rating.labels}
        />
        <CoarseRatingControl
          label={SHOP_COARSE_SCALES.coffee_quality.label}
          value={form.coffee_quality as CoarseValue | null}
          onChange={(next) => updateField("coffee_quality", next)}
          labels={SHOP_COARSE_SCALES.coffee_quality.labels}
        />
        <BinaryRatingControl
          label={SHOP_BINARY_SCALES.would_return.label}
          value={form.would_return}
          onChange={(next) => updateField("would_return", next)}
          negativeLabel={SHOP_BINARY_SCALES.would_return.negativeLabel}
          positiveLabel={SHOP_BINARY_SCALES.would_return.positiveLabel}
        />
        <BinaryRatingControl
          label={SHOP_BINARY_SCALES.worth_a_detour.label}
          value={form.worth_a_detour}
          onChange={(next) => updateField("worth_a_detour", next)}
          negativeLabel={SHOP_BINARY_SCALES.worth_a_detour.negativeLabel}
          positiveLabel={SHOP_BINARY_SCALES.worth_a_detour.positiveLabel}
        />
      </div>

      <div className="ui-field">
        <label className="ui-field__label" htmlFor={bodyId}>
          Review notes
        </label>
        <textarea
          id={bodyId}
          className="ui-field__input detail-textarea"
          rows={4}
          placeholder="What stood out about the coffee, space, or experience?"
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
            Detailed ratings &amp; observations
            {!detailsOpen && detailedCount > 0 ? ` (${detailedCount} set)` : ""}
          </span>
          <span className="review-disclosure__chevron" aria-hidden="true">
            {detailsOpen ? "Hide" : "Show"}
          </span>
        </button>

        {detailsOpen ? (
          <div id={detailsPanelId} className="review-disclosure__panel">
            <div className="review-subgroup">
              <h4 className="review-subgroup__title">Aspect ratings</h4>
              <div className="review-ratings-grid">
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.atmosphere.label}
                  value={form.atmosphere as CoarseValue | null}
                  onChange={(next) => updateField("atmosphere", next)}
                  labels={SHOP_COARSE_SCALES.atmosphere.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.seating_comfort.label}
                  value={form.seating_comfort as CoarseValue | null}
                  onChange={(next) => updateField("seating_comfort", next)}
                  labels={SHOP_COARSE_SCALES.seating_comfort.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.workability.label}
                  value={form.workability as CoarseValue | null}
                  onChange={(next) => updateField("workability", next)}
                  labels={SHOP_COARSE_SCALES.workability.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.service.label}
                  value={form.service as CoarseValue | null}
                  onChange={(next) => updateField("service", next)}
                  labels={SHOP_COARSE_SCALES.service.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.value.label}
                  value={form.value as CoarseValue | null}
                  onChange={(next) => updateField("value", next)}
                  labels={SHOP_COARSE_SCALES.value.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.food_and_menu.label}
                  value={form.food_and_menu as CoarseValue | null}
                  onChange={(next) => updateField("food_and_menu", next)}
                  labels={SHOP_COARSE_SCALES.food_and_menu.labels}
                />
              </div>
            </div>

            <div className="review-subgroup">
              <div className="review-subgroup__header">
                <h4 className="review-subgroup__title">Typical observations</h4>
                <p className="detail-muted">
                  Subjective impressions — separate from canonical shop facts
                </p>
              </div>
              <div className="review-ratings-grid">
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.noise_level.label}
                  value={form.noise_level as CoarseValue | null}
                  onChange={(next) => updateField("noise_level", next)}
                  labels={SHOP_COARSE_SCALES.noise_level.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.seating_availability.label}
                  value={form.seating_availability as CoarseValue | null}
                  onChange={(next) => updateField("seating_availability", next)}
                  labels={SHOP_COARSE_SCALES.seating_availability.labels}
                />
                <CoarseRatingControl
                  label={SHOP_COARSE_SCALES.wifi_reliability.label}
                  value={form.wifi_reliability as CoarseValue | null}
                  onChange={(next) => updateField("wifi_reliability", next)}
                  labels={SHOP_COARSE_SCALES.wifi_reliability.labels}
                />
              </div>
            </div>

            <div className="review-pros-cons">
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={prosId}>
                  Pros (optional)
                </label>
                <textarea
                  id={prosId}
                  className="ui-field__input detail-textarea"
                  rows={2}
                  value={form.pros}
                  onChange={(e) => updateField("pros", e.target.value)}
                />
              </div>
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={consId}>
                  Cons (optional)
                </label>
                <textarea
                  id={consId}
                  className="ui-field__input detail-textarea"
                  rows={2}
                  value={form.cons}
                  onChange={(e) => updateField("cons", e.target.value)}
                />
              </div>
            </div>
          </div>
        ) : null}
      </div>

      {isMultiUser ? (
        <div className="ui-rating" role="group" aria-label="Review visibility">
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
          {existingReview ? "Update review" : "Save review"}
        </Button>

        {existingReview && !confirmingDelete ? (
          <Button
            variant="ghost"
            disabled={upsertMutation.isPending || deleteMutation.isPending}
            onClick={() => setConfirmingDelete(true)}
          >
            Delete review
          </Button>
        ) : null}

        {existingReview && confirmingDelete ? (
          <div className="detail-inline-confirm" role="group" aria-label="Confirm delete review">
            <span className="detail-muted">Delete your review?</span>
            <Button
              variant="destructive"
              loading={deleteMutation.isPending}
              onClick={handleDeleteConfirm}
            >
              Confirm delete
            </Button>
            <Button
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
