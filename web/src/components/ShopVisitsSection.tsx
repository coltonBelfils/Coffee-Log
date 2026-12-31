import { useId, useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import type { CoarseRating, User, Visit, Visibility } from "../api/client";
import { formatCoarseValue, SHOP_COARSE_SCALES } from "../config/ratings";
import {
  formatVisitTimestamp,
  fromLocalDateTimeInput,
  STAY_DURATION_LABELS,
  STAY_DURATION_OPTIONS,
  toLocalDateTimeInput,
  useCreateVisitMutation,
  useDeleteVisitMutation,
  useShopVisitsInfiniteQuery,
  useUpdateVisitMutation,
  type StayDuration,
} from "../state/visits";
import { Button } from "./ui/Button";
import { CoarseRatingControl, type CoarseValue } from "./ui/CoarseRatingControl";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

export interface ShopVisitsSectionProps {
  shopId: string;
  shopTimezone?: string | null;
  currentUser: User | null | undefined;
  isMultiUser: boolean;
}

export function ShopVisitsSection({
  shopId,
  shopTimezone,
  currentUser,
  isMultiUser,
}: ShopVisitsSectionProps) {
  const headingId = useId();
  const visitedAtId = useId();
  const noteId = useId();

  const visitsQuery = useShopVisitsInfiniteQuery(shopId);
  const createMutation = useCreateVisitMutation(shopId);
  const updateMutation = useUpdateVisitMutation(shopId);
  const deleteMutation = useDeleteVisitMutation(shopId);

  const [showLogForm, setShowLogForm] = useState(false);
  const [visitedAt, setVisitedAt] = useState(() => toLocalDateTimeInput());
  const [stayDuration, setStayDuration] = useState<StayDuration | null>(null);
  const [whatOrdered, setWhatOrdered] = useState("");
  const [noiseLevel, setNoiseLevel] = useState<CoarseRating>(null);
  const [seatingAvail, setSeatingAvail] = useState<CoarseRating>(null);
  const [wifiRel, setWifiRel] = useState<CoarseRating>(null);
  const [note, setNote] = useState("");
  const [visibility, setVisibility] = useState<Visibility>("public");
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "info" | "error"; text: string } | null>(
    null,
  );

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editVisitedAt, setEditVisitedAt] = useState("");
  const [editStay, setEditStay] = useState<StayDuration | null>(null);
  const [editOrdered, setEditOrdered] = useState("");
  const [editNoise, setEditNoise] = useState<CoarseRating>(null);
  const [editSeating, setEditSeating] = useState<CoarseRating>(null);
  const [editWifi, setEditWifi] = useState<CoarseRating>(null);
  const [editNote, setEditNote] = useState("");
  const [editVisibility, setEditVisibility] = useState<Visibility>("public");
  const [editError, setEditError] = useState<string | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  const visits = useMemo(
    () => visitsQuery.data?.pages.flatMap((page) => page.items) ?? [],
    [visitsQuery.data],
  );

  function resetCreateForm() {
    setVisitedAt(toLocalDateTimeInput());
    setStayDuration(null);
    setWhatOrdered("");
    setNoiseLevel(null);
    setSeatingAvail(null);
    setWifiRel(null);
    setNote("");
    setVisibility("public");
    setFormError(null);
  }

  function handleCreateSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    setNotice(null);
    const iso = fromLocalDateTimeInput(visitedAt);
    if (!iso) {
      setFormError("Please enter a valid visit date and time.");
      return;
    }

    createMutation.mutate(
      {
        visited_at: iso,
        stay_duration: stayDuration,
        what_ordered: whatOrdered.trim() || null,
        noise_level: noiseLevel,
        seating_availability: seatingAvail,
        wifi_reliability: wifiRel,
        note: note.trim() || null,
        visibility: isMultiUser ? visibility : "public",
      },
      {
        onSuccess: () => {
          resetCreateForm();
          setShowLogForm(false);
          setNotice({ tone: "success", text: "Visit logged." });
        },
        onError: (err) => setFormError(err.message),
      },
    );
  }

  function beginEdit(visit: Visit) {
    setEditingId(visit.id);
    setConfirmDeleteId(null);
    setEditVisitedAt(toLocalDateTimeInput(new Date(visit.visited_at)));
    setEditStay(visit.stay_duration ?? null);
    setEditOrdered(visit.what_ordered ?? "");
    setEditNoise(visit.noise_level ?? null);
    setEditSeating(visit.seating_availability ?? null);
    setEditWifi(visit.wifi_reliability ?? null);
    setEditNote(visit.note ?? "");
    setEditVisibility(visit.visibility === "private" ? "private" : "public");
    setEditError(null);
  }

  function handleEditSubmit(e: FormEvent, visitId: string) {
    e.preventDefault();
    setEditError(null);
    const iso = fromLocalDateTimeInput(editVisitedAt);
    if (!iso) {
      setEditError("Please enter a valid visit date and time.");
      return;
    }
    updateMutation.mutate(
      {
        visitId,
        body: {
          visited_at: iso,
          stay_duration: editStay,
          what_ordered: editOrdered.trim() || null,
          noise_level: editNoise,
          seating_availability: editSeating,
          wifi_reliability: editWifi,
          note: editNote.trim() || null,
          visibility: isMultiUser ? editVisibility : "public",
        },
      },
      {
        onSuccess: () => {
          setEditingId(null);
          setNotice({ tone: "success", text: "Visit updated." });
        },
        onError: (err) => setEditError(err.message),
      },
    );
  }

  function handleDeleteConfirm(visitId: string) {
    deleteMutation.mutate(
      { visitId, visitShopId: shopId },
      {
        onSuccess: () => {
          setConfirmDeleteId(null);
          setNotice({ tone: "info", text: "Visit deleted." });
        },
        onError: (err) => setNotice({ tone: "error", text: err.message }),
      },
    );
  }

  return (
    <section className="detail-section detail-section--reviews" aria-labelledby={headingId}>
      <header className="detail-section__header">
        <div>
          <p className="detail-eyebrow">Time-of-day observations · Check-in log</p>
          <h2 id={headingId} className="detail-section__title">
            Visits
            {visits.length > 0 ? <span className="detail-count-badge">{visits.length}</span> : null}
          </h2>
        </div>
        <div className="detail-header__actions">
          <Link to="/visits" className="ui-button ui-button--ghost">
            Full visit diary
          </Link>
          <Button
            type="button"
            variant={showLogForm ? "ghost" : "secondary"}
            onClick={() => {
              setNotice(null);
              setShowLogForm((open) => {
                if (!open) {
                  setVisitedAt(toLocalDateTimeInput());
                } else {
                  resetCreateForm();
                }
                return !open;
              });
            }}
          >
            {showLogForm ? "Cancel" : "Log visit"}
          </Button>
        </div>
      </header>

      {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}

      {showLogForm ? (
        <form className="inline-catalog-form" onSubmit={handleCreateSubmit}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}

          <div className="inline-catalog-grid">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={visitedAtId}>
                Date &amp; time
              </label>
              <input
                id={visitedAtId}
                type="datetime-local"
                className="ui-field__input"
                value={visitedAt}
                onChange={(e) => setVisitedAt(e.target.value)}
              />
            </div>
            <TextField
              label="What you ordered (optional)"
              placeholder="e.g. Washed Ethiopian pour-over"
              value={whatOrdered}
              onChange={(e) => setWhatOrdered(e.target.value)}
            />
          </div>

          <div className="ui-rating" role="group" aria-label="Stay duration">
            <div className="ui-rating__header">
              <span className="ui-rating__label">Stay duration</span>
              <span className="ui-rating__state">
                {stayDuration ? STAY_DURATION_LABELS[stayDuration] : "Not set"}
              </span>
            </div>
            <div className="ui-segmented">
              <button
                type="button"
                className="ui-segmented__option"
                aria-pressed={stayDuration === null}
                onClick={() => setStayDuration(null)}
              >
                Unset
              </button>
              {STAY_DURATION_OPTIONS.map((opt) => (
                <button
                  key={opt}
                  type="button"
                  className="ui-segmented__option"
                  aria-pressed={stayDuration === opt}
                  onClick={() => setStayDuration(stayDuration === opt ? null : opt)}
                >
                  {STAY_DURATION_LABELS[opt]}
                </button>
              ))}
            </div>
          </div>

          <div className="review-ratings-grid">
            <CoarseRatingControl
              label={SHOP_COARSE_SCALES.noise_level.label}
              value={noiseLevel as CoarseValue | null}
              onChange={(next) => setNoiseLevel(next)}
              labels={SHOP_COARSE_SCALES.noise_level.labels}
            />
            <CoarseRatingControl
              label={SHOP_COARSE_SCALES.seating_availability.label}
              value={seatingAvail as CoarseValue | null}
              onChange={(next) => setSeatingAvail(next)}
              labels={SHOP_COARSE_SCALES.seating_availability.labels}
            />
            <CoarseRatingControl
              label={SHOP_COARSE_SCALES.wifi_reliability.label}
              value={wifiRel as CoarseValue | null}
              onChange={(next) => setWifiRel(next)}
              labels={SHOP_COARSE_SCALES.wifi_reliability.labels}
            />
          </div>

          <div className="ui-field">
            <label className="ui-field__label" htmlFor={noteId}>
              Visit note (optional)
            </label>
            <textarea
              id={noteId}
              className="ui-field__input detail-textarea"
              rows={2}
              placeholder="How was the shop at this time of day?"
              value={note}
              onChange={(e) => setNote(e.target.value)}
            />
          </div>

          {isMultiUser ? (
            <div className="ui-rating" role="group" aria-label="Visit visibility">
              <div className="ui-rating__header">
                <span className="ui-rating__label">Visibility</span>
                <span className="ui-rating__state">
                  {visibility === "public" ? "Public" : "Private"}
                </span>
              </div>
              <div className="ui-segmented">
                <button
                  type="button"
                  className="ui-segmented__option"
                  aria-pressed={visibility === "public"}
                  onClick={() => setVisibility("public")}
                >
                  Public
                </button>
                <button
                  type="button"
                  className="ui-segmented__option"
                  aria-pressed={visibility === "private"}
                  onClick={() => setVisibility("private")}
                >
                  Private
                </button>
              </div>
            </div>
          ) : null}

          <div>
            <Button type="submit" loading={createMutation.isPending}>
              Save visit
            </Button>
          </div>
        </form>
      ) : null}

      {visitsQuery.isLoading ? (
        <p className="detail-muted">Loading visits…</p>
      ) : visitsQuery.isError ? (
        <Notice tone="error">Unable to load visits: {visitsQuery.error.message}</Notice>
      ) : visits.length === 0 ? (
        <p className="detail-muted">
          No visits logged yet. Check in to capture how noise, seating, and Wi-Fi behave across mornings and weekends.
        </p>
      ) : (
        <div className="catalog-item-list">
          {visits.map((visit) => {
            const isOwner = currentUser?.id === visit.user_id;
            const isEditing = editingId === visit.id;
            const isDeleting = confirmDeleteId === visit.id;
            const obs: string[] = [];
            const noiseText = formatCoarseValue(visit.noise_level, SHOP_COARSE_SCALES.noise_level.labels);
            if (noiseText) {
              obs.push(`Noise: ${noiseText}`);
            }
            const seatText = formatCoarseValue(
              visit.seating_availability,
              SHOP_COARSE_SCALES.seating_availability.labels,
            );
            if (seatText) {
              obs.push(`Seating: ${seatText}`);
            }
            const wifiText = formatCoarseValue(
              visit.wifi_reliability,
              SHOP_COARSE_SCALES.wifi_reliability.labels,
            );
            if (wifiText) {
              obs.push(`Wi-Fi: ${wifiText}`);
            }

            return (
              <article key={visit.id} className="catalog-item-row">
                <div className="catalog-item-row__top">
                  <div className="catalog-item-row__main">
                    <div className="catalog-item-row__heading">
                      <span className="catalog-item-row__title">
                        {formatVisitTimestamp(visit.visited_at, shopTimezone)}
                      </span>
                      {isMultiUser ? (
                        <span className="detail-muted">
                          {isOwner ? "You" : visit.author_display_name}
                        </span>
                      ) : null}
                      {visit.stay_duration ? (
                        <span className="shop-fact-chip">
                          {STAY_DURATION_LABELS[visit.stay_duration]}
                        </span>
                      ) : null}
                      {visit.visibility === "private" ? (
                        <span className="shop-pill shop-pill--neutral">Private</span>
                      ) : null}
                    </div>
                    {visit.what_ordered?.trim() ? (
                      <p className="detail-muted">Ordered: {visit.what_ordered.trim()}</p>
                    ) : null}
                    {obs.length > 0 ? (
                      <div className="detail-chip-list">
                        {obs.map((chip) => (
                          <span key={chip} className="shop-fact-chip">
                            {chip}
                          </span>
                        ))}
                      </div>
                    ) : null}
                    {visit.note?.trim() ? (
                      <p className="other-review-card__body">{visit.note.trim()}</p>
                    ) : null}
                  </div>
                  {isOwner ? (
                    <div className="catalog-item-row__actions">
                      <Button
                        type="button"
                        variant="ghost"
                        onClick={() => (isEditing ? setEditingId(null) : beginEdit(visit))}
                      >
                        {isEditing ? "Cancel" : "Edit"}
                      </Button>
                      {!isDeleting ? (
                        <Button
                          type="button"
                          variant="ghost"
                          onClick={() => {
                            setConfirmDeleteId(visit.id);
                            setEditingId(null);
                          }}
                        >
                          Delete
                        </Button>
                      ) : (
                        <div className="detail-inline-confirm">
                          <Button
                            type="button"
                            variant="destructive"
                            loading={deleteMutation.isPending}
                            onClick={() => handleDeleteConfirm(visit.id)}
                          >
                            Confirm
                          </Button>
                          <Button
                            type="button"
                            variant="ghost"
                            onClick={() => setConfirmDeleteId(null)}
                          >
                            Cancel
                          </Button>
                        </div>
                      )}
                    </div>
                  ) : null}
                </div>

                {isEditing ? (
                  <form
                    className="inline-catalog-form inline-catalog-form--nested"
                    onSubmit={(e) => handleEditSubmit(e, visit.id)}
                  >
                    {editError ? <Notice tone="error">{editError}</Notice> : null}
                    <div className="inline-catalog-grid">
                      <div className="ui-field">
                        <label className="ui-field__label">Date &amp; time</label>
                        <input
                          type="datetime-local"
                          className="ui-field__input"
                          value={editVisitedAt}
                          onChange={(e) => setEditVisitedAt(e.target.value)}
                        />
                      </div>
                      <TextField
                        label="What you ordered"
                        value={editOrdered}
                        onChange={(e) => setEditOrdered(e.target.value)}
                      />
                    </div>
                    <div className="ui-rating" role="group" aria-label="Edit stay duration">
                      <div className="ui-rating__header">
                        <span className="ui-rating__label">Stay duration</span>
                        <span className="ui-rating__state">
                          {editStay ? STAY_DURATION_LABELS[editStay] : "Not set"}
                        </span>
                      </div>
                      <div className="ui-segmented">
                        <button
                          type="button"
                          className="ui-segmented__option"
                          aria-pressed={editStay === null}
                          onClick={() => setEditStay(null)}
                        >
                          Unset
                        </button>
                        {STAY_DURATION_OPTIONS.map((opt) => (
                          <button
                            key={opt}
                            type="button"
                            className="ui-segmented__option"
                            aria-pressed={editStay === opt}
                            onClick={() => setEditStay(editStay === opt ? null : opt)}
                          >
                            {STAY_DURATION_LABELS[opt]}
                          </button>
                        ))}
                      </div>
                    </div>
                    <div className="review-ratings-grid">
                      <CoarseRatingControl
                        label={SHOP_COARSE_SCALES.noise_level.label}
                        value={editNoise as CoarseValue | null}
                        onChange={(next) => setEditNoise(next)}
                        labels={SHOP_COARSE_SCALES.noise_level.labels}
                      />
                      <CoarseRatingControl
                        label={SHOP_COARSE_SCALES.seating_availability.label}
                        value={editSeating as CoarseValue | null}
                        onChange={(next) => setEditSeating(next)}
                        labels={SHOP_COARSE_SCALES.seating_availability.labels}
                      />
                      <CoarseRatingControl
                        label={SHOP_COARSE_SCALES.wifi_reliability.label}
                        value={editWifi as CoarseValue | null}
                        onChange={(next) => setEditWifi(next)}
                        labels={SHOP_COARSE_SCALES.wifi_reliability.labels}
                      />
                    </div>
                    <div className="ui-field">
                      <label className="ui-field__label">Visit note</label>
                      <textarea
                        className="ui-field__input detail-textarea"
                        rows={2}
                        value={editNote}
                        onChange={(e) => setEditNote(e.target.value)}
                      />
                    </div>
                    {isMultiUser ? (
                      <div className="ui-segmented">
                        <button
                          type="button"
                          className="ui-segmented__option"
                          aria-pressed={editVisibility === "public"}
                          onClick={() => setEditVisibility("public")}
                        >
                          Public
                        </button>
                        <button
                          type="button"
                          className="ui-segmented__option"
                          aria-pressed={editVisibility === "private"}
                          onClick={() => setEditVisibility("private")}
                        >
                          Private
                        </button>
                      </div>
                    ) : null}
                    <div className="review-form__actions">
                      <Button type="submit" loading={updateMutation.isPending}>
                        Save changes
                      </Button>
                    </div>
                  </form>
                ) : null}
              </article>
            );
          })}

          {visitsQuery.hasNextPage ? (
            <div className="explore-load-more">
              <Button
                type="button"
                variant="secondary"
                loading={visitsQuery.isFetchingNextPage}
                onClick={() => void visitsQuery.fetchNextPage()}
              >
                Load more visits
              </Button>
            </div>
          ) : null}
        </div>
      )}
    </section>
  );
}
