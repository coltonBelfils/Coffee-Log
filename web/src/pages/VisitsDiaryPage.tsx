import { useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import type { CoarseRating, Visit, Visibility } from "../api/client";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { CoarseRatingControl, type CoarseValue } from "../components/ui/CoarseRatingControl";
import { Notice } from "../components/ui/Notice";
import { SkeletonList } from "../components/ui/Skeleton";
import { TextField } from "../components/ui/TextField";
import { formatCoarseValue, SHOP_COARSE_SCALES } from "../config/ratings";
import { useAuthStatus } from "../state/auth";
import {
  formatVisitTimestamp,
  fromLocalDateTimeInput,
  STAY_DURATION_LABELS,
  STAY_DURATION_OPTIONS,
  toLocalDateTimeInput,
  useDeleteVisitMutation,
  useMyVisitsInfiniteQuery,
  useUpdateVisitMutation,
  type StayDuration,
} from "../state/visits";
import "./BeansLibraryPage.css";
import "./ShopDetailPage.css";

export function VisitsDiaryPage() {
  const authStatusQuery = useAuthStatus();
  const isMultiUser = (authStatusQuery.data?.user_count ?? 1) > 1;
  const diaryQuery = useMyVisitsInfiniteQuery();
  const updateMutation = useUpdateVisitMutation();
  const deleteMutation = useDeleteVisitMutation();

  const [editingId, setEditingId] = useState<string | null>(null);
  const [editVisitedAt, setEditVisitedAt] = useState("");
  const [editStay, setEditStay] = useState<StayDuration | null>(null);
  const [editOrdered, setEditOrdered] = useState("");
  const [editNoise, setEditNoise] = useState<CoarseRating>(null);
  const [editSeating, setEditSeating] = useState<CoarseRating>(null);
  const [editWifi, setEditWifi] = useState<CoarseRating>(null);
  const [editNote, setEditNote] = useState("");
  const [editVisibility, setEditVisibility] = useState<Visibility>("public");
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "info" | "error"; text: string } | null>(
    null,
  );

  const visits = useMemo(
    () => diaryQuery.data?.pages.flatMap((p) => p.items) ?? [],
    [diaryQuery.data],
  );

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
    setNotice(null);
  }

  function handleSave(e: FormEvent, visitId: string) {
    e.preventDefault();
    const iso = fromLocalDateTimeInput(editVisitedAt);
    if (!iso) {
      setNotice({ tone: "error", text: "Please enter a valid date and time." });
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
        onError: (err) => setNotice({ tone: "error", text: err.message }),
      },
    );
  }

  function handleDelete(visit: Visit) {
    deleteMutation.mutate(
      { visitId: visit.id, visitShopId: visit.shop_id },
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
    <div className="catalog-page">
      <header className="catalog-header">
        <div className="page-header">
          <h1 className="page-title">Visits</h1>
          <p className="page-subtitle">
            {diaryQuery.isLoading
              ? "Loading visit diary…"
              : diaryQuery.isError && visits.length === 0
                ? "Visits unavailable"
                : visits.length === 1
                  ? "1 check-in across your shops"
                  : `${visits.length} check-ins across your shops`}
          </p>
        </div>
        <Link to="/" className="ui-button ui-button--secondary">
          Explore shops
        </Link>
      </header>

      {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}

      {diaryQuery.isError ? (
        <Notice tone="error">Unable to load visit diary: {diaryQuery.error.message}</Notice>
      ) : null}

      {diaryQuery.isLoading ? (
        <div className="stack-md">
          <p className="page-subtitle sr-only">Loading visits…</p>
          <SkeletonList count={3} />
        </div>
      ) : diaryQuery.isError && visits.length === 0 ? null : visits.length === 0 ? (
        <Card
          title="No visits logged yet"
          description="Open any coffee shop and check in to track what you ordered and how noisy or busy it felt at that time of day."
        >
          <div>
            <Link to="/" className="ui-button ui-button--primary">
              Browse shops
            </Link>
          </div>
        </Card>
      ) : (
        <div className="catalog-item-list">
          {visits.map((visit) => {
            const isEditing = editingId === visit.id;
            const isDeleting = confirmDeleteId === visit.id;
            const obs: string[] = [];
            const noiseText = formatCoarseValue(visit.noise_level, SHOP_COARSE_SCALES.noise_level.labels);
            if (noiseText) obs.push(`Noise: ${noiseText}`);
            const seatText = formatCoarseValue(
              visit.seating_availability,
              SHOP_COARSE_SCALES.seating_availability.labels,
            );
            if (seatText) obs.push(`Seating: ${seatText}`);
            const wifiText = formatCoarseValue(
              visit.wifi_reliability,
              SHOP_COARSE_SCALES.wifi_reliability.labels,
            );
            if (wifiText) obs.push(`Wi-Fi: ${wifiText}`);

            return (
              <article key={visit.id} className="catalog-item-row">
                <div className="catalog-item-row__top">
                  <div className="catalog-item-row__main">
                    <div className="catalog-item-row__heading">
                      <Link to={`/shops/${visit.shop_id}`} className="catalog-item-row__title">
                        {visit.shop_name || "Coffee shop"}
                      </Link>
                      <span className="detail-muted">
                        {formatVisitTimestamp(visit.visited_at, visit.shop_timezone)}
                      </span>
                    </div>
                    <div className="detail-chip-list">
                      {visit.stay_duration ? (
                        <span className="shop-fact-chip">
                          {STAY_DURATION_LABELS[visit.stay_duration]}
                        </span>
                      ) : null}
                      {visit.visibility === "private" ? (
                        <span className="shop-pill shop-pill--neutral">Private</span>
                      ) : null}
                      {obs.map((chip) => (
                        <span key={chip} className="shop-fact-chip">
                          {chip}
                        </span>
                      ))}
                    </div>
                    {visit.what_ordered?.trim() ? (
                      <p className="detail-muted">Ordered: {visit.what_ordered.trim()}</p>
                    ) : null}
                    {visit.note?.trim() ? (
                      <p className="other-review-card__body">{visit.note.trim()}</p>
                    ) : null}
                  </div>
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
                          onClick={() => handleDelete(visit)}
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
                </div>

                {isEditing ? (
                  <form
                    className="inline-catalog-form inline-catalog-form--nested"
                    onSubmit={(e) => handleSave(e, visit.id)}
                  >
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
                    <Button type="submit" loading={updateMutation.isPending}>
                      Save changes
                    </Button>
                  </form>
                ) : null}
              </article>
            );
          })}

          {diaryQuery.hasNextPage ? (
            <div className="explore-load-more">
              <Button
                type="button"
                variant="secondary"
                loading={diaryQuery.isFetchingNextPage}
                onClick={() => void diaryQuery.fetchNextPage()}
              >
                Load more visits
              </Button>
            </div>
          ) : null}
        </div>
      )}
    </div>
  );
}
