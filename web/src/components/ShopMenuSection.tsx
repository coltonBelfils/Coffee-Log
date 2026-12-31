import { useEffect, useId, useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import {
  ApiProblemError,
  type BinaryRating,
  type CoarseRating,
  type MenuItem,
  type MenuItemReview,
  type MenuItemReviewSummary,
  type User,
  type Visibility,
} from "../api/client";
import {
  formatBinaryValue,
  formatCoarseValue,
  MENU_ITEM_BINARY_SCALES,
  MENU_ITEM_COARSE_SCALES,
  summarizeCoarseMode,
} from "../config/ratings";
import { useBeansInfiniteQuery } from "../state/catalog";
import { isNoteWithheld } from "../state/notes";
import {
  formatMenuCategory,
  formatPriceCents,
  MENU_AVAILABILITY_LABELS,
  MENU_AVAILABILITY_OPTIONS,
  MENU_CATEGORY_OPTIONS,
  menuKeys,
  useCreateMenuItemMutation,
  useDeleteMenuItemMutation,
  useDeleteMenuItemReviewMutation,
  useMenuItemDetailQuery,
  useMenuItemReviewsQuery,
  useShopMenuItemsQuery,
  useUpdateMenuItemMutation,
  useUpsertMenuItemReviewMutation,
  type MenuAvailability,
} from "../state/menu";
import { MenuItemCommunitySummary } from "./CommunitySummaryPanel";
import { PrivateNotePanel } from "./PrivateNotePanel";
import { ReviewByline } from "./ReviewByline";
import { RevisionHistoryPanel } from "./RevisionHistoryPanel";
import { SaveToListControl } from "./SaveToListControl";
import { BinaryRatingControl } from "./ui/BinaryRatingControl";
import { Button } from "./ui/Button";
import { CoarseRatingControl, type CoarseValue } from "./ui/CoarseRatingControl";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

export interface ShopMenuSectionProps {
  shopId: string;
  currentUser: User | null | undefined;
  isMultiUser: boolean;
}

function parseOptionalPriceCents(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num < 0) {
    return NaN;
  }
  return Math.round(num * 100);
}

/** The shared verdict on an item, or null while the only public review is the caller's own. */
function formatMembersVerdict(
  summary: MenuItemReviewSummary | undefined,
  myReview: MenuItemReview | undefined,
): string | null {
  const mine = myReview?.visibility === "public" ? 1 : 0;
  if (!summary || summary.review_count <= mine) {
    return null;
  }
  const rating = summarizeCoarseMode(summary.rating, MENU_ITEM_COARSE_SCALES.rating.labels);
  if (!rating) {
    return null;
  }
  return rating.topLabel
    ? `Members: ${rating.topLabel}, ${rating.modeCount} of ${rating.total}`
    : `Members: mixed, ${rating.total} ratings`;
}

interface MenuItemDrawerProps {
  shopId: string;
  item: MenuItem;
  summary: MenuItemReviewSummary | undefined;
  initialReview: MenuItemReview | undefined;
  currentUser: User | null | undefined;
  isMultiUser: boolean;
  onItemDeleted: () => void;
}

interface OtherMenuItemReviewsProps {
  itemId: string;
  currentUser: User | null | undefined;
}

/** Stays out of the way until someone else has reviewed the item. */
function OtherMenuItemReviews({ itemId, currentUser }: OtherMenuItemReviewsProps) {
  const headingId = useId();
  const reviewsQuery = useMenuItemReviewsQuery(itemId, true);
  const others = reviewsQuery.data?.items.filter((review) => review.user_id !== currentUser?.id);

  if (reviewsQuery.isError) {
    return (
      <Notice tone="error">Unable to load other reviews: {reviewsQuery.error.message}</Notice>
    );
  }
  if (!others || others.length === 0) {
    return null;
  }
  return (
    <section className="stack-sm" aria-labelledby={headingId}>
      <h4 id={headingId} className="review-subgroup__title">
        Other reviews
      </h4>
      <div className="other-reviews-list">
        {others.map((review) => {
          const rating = formatCoarseValue(review.rating, MENU_ITEM_COARSE_SCALES.rating.labels);
          const again = formatBinaryValue(review.would_order_again);
          return (
            <article key={review.id} className="other-review-card">
              <ReviewByline author={review.author_display_name} updatedAt={review.updated_at} />
              {rating || again ? (
                <div className="detail-chip-list">
                  {rating ? <span className="shop-fact-chip">{rating}</span> : null}
                  {again ? <span className="shop-fact-chip">Order again: {again}</span> : null}
                </div>
              ) : null}
              {review.body?.trim() ? (
                <p className="other-review-card__body">{review.body.trim()}</p>
              ) : null}
            </article>
          );
        })}
      </div>
    </section>
  );
}

function MenuItemDrawer({
  shopId,
  item,
  summary,
  initialReview,
  currentUser,
  isMultiUser,
  onItemDeleted,
}: MenuItemDrawerProps) {
  const bodyId = useId();
  const editNameId = useId();
  const editCatId = useId();
  const editAvailId = useId();
  const editBeanId = useId();

  const detailQuery = useMenuItemDetailQuery(item.id, true);
  const upsertReview = useUpsertMenuItemReviewMutation(shopId);
  const deleteReview = useDeleteMenuItemReviewMutation(shopId);
  const updateItem = useUpdateMenuItemMutation(shopId);
  const deleteItem = useDeleteMenuItemMutation(shopId);
  const beansQuery = useBeansInfiniteQuery({}, 100, false);

  const effectiveReview = detailQuery.data ? detailQuery.data.my_review : initialReview ?? null;
  const effectiveSummary = detailQuery.data?.review_summary ?? summary;
  const effectiveNote = detailQuery.data?.my_note ?? null;

  const [rating, setRating] = useState<CoarseRating>(effectiveReview?.rating ?? null);
  const [wouldOrderAgain, setWouldOrderAgain] = useState<BinaryRating>(
    typeof effectiveReview?.would_order_again === "boolean"
      ? effectiveReview.would_order_again
      : null,
  );
  const [body, setBody] = useState(effectiveReview?.body ?? "");
  const [visibility, setVisibility] = useState<Visibility>(
    effectiveReview?.visibility === "private" ? "private" : "public",
  );
  const [reviewNotice, setReviewNotice] = useState<{
    tone: "success" | "info" | "error";
    text: string;
  } | null>(null);
  const [confirmDeleteReview, setConfirmDeleteReview] = useState(false);

  const [showEditForm, setShowEditForm] = useState(false);
  const [editName, setEditName] = useState(item.name);
  const [editCategory, setEditCategory] = useState(item.category);
  const [editAvailability, setEditAvailability] = useState<MenuAvailability>(item.availability);
  const [editPrice, setEditPrice] = useState(
    typeof item.price_cents === "number" ? (item.price_cents / 100).toFixed(2) : "",
  );
  const [editCurrency, setEditCurrency] = useState(item.currency ?? "USD");
  const [editDesc, setEditDesc] = useState(item.description ?? "");
  const [editBean, setEditBean] = useState(item.bean_id ?? "");
  const [editVersion, setEditVersion] = useState(item.version);
  const [editError, setEditError] = useState<string | null>(null);
  const [confirmDeleteItem, setConfirmDeleteItem] = useState(false);

  const reviewSyncKey = effectiveReview
    ? `${effectiveReview.id}:${effectiveReview.version}:${effectiveReview.updated_at}`
    : "none";

  useEffect(() => {
    setRating(effectiveReview?.rating ?? null);
    setWouldOrderAgain(
      typeof effectiveReview?.would_order_again === "boolean"
        ? effectiveReview.would_order_again
        : null,
    );
    setBody(effectiveReview?.body ?? "");
    setVisibility(effectiveReview?.visibility === "private" ? "private" : "public");
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [reviewSyncKey, item.id]);

  function handleSaveReview(e: FormEvent) {
    e.preventDefault();
    setReviewNotice(null);
    upsertReview.mutate(
      {
        itemId: item.id,
        body: {
          visibility: isMultiUser ? visibility : "public",
          rating,
          would_order_again: wouldOrderAgain,
          body: body.trim() || null,
        },
      },
      {
        onSuccess: () => setReviewNotice({ tone: "success", text: "Menu item review saved." }),
        onError: (err) => setReviewNotice({ tone: "error", text: err.message }),
      },
    );
  }

  function handleDeleteReview() {
    deleteReview.mutate(
      { itemId: item.id },
      {
        onSuccess: () => {
          setRating(null);
          setWouldOrderAgain(null);
          setBody("");
          setConfirmDeleteReview(false);
          setReviewNotice({ tone: "info", text: "Review deleted." });
        },
        onError: (err) => setReviewNotice({ tone: "error", text: err.message }),
      },
    );
  }

  async function handleSaveItemEdit(e: FormEvent) {
    e.preventDefault();
    setEditError(null);
    if (!editName.trim()) {
      setEditError("Item name is required.");
      return;
    }
    const priceCents = parseOptionalPriceCents(editPrice);
    if (Number.isNaN(priceCents)) {
      setEditError("Price must be a non-negative number.");
      return;
    }
    try {
      const updated = await updateItem.mutateAsync({
        itemId: item.id,
        body: {
          version: editVersion,
          name: editName.trim(),
          category: editCategory,
          availability: editAvailability,
          price_cents: priceCents,
          currency: priceCents !== null ? editCurrency.trim().toUpperCase() || "USD" : null,
          description: editDesc.trim() || null,
          bean_id: editBean || null,
        },
      });
      setEditVersion(updated.version);
      setShowEditForm(false);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 409) {
        setEditError("This menu item was updated elsewhere. Reloading latest version or retry.");
        const refetched = await detailQuery.refetch();
        if (refetched.data?.menu_item) {
          setEditVersion(refetched.data.menu_item.version);
        }
        return;
      }
      setEditError(err instanceof Error ? err.message : "Failed to update menu item.");
    }
  }

  function handleDeleteItem() {
    deleteItem.mutate(
      { itemId: item.id },
      {
        onSuccess: () => onItemDeleted(),
        onError: (err) => setEditError(err.message),
      },
    );
  }

  const availableBeans = beansQuery.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <div className="menu-drawer">
      {item.description?.trim() ? (
        <p className="detail-muted">{item.description.trim()}</p>
      ) : null}

      <SaveToListControl
        targetType="menu_item"
        targetId={item.id}
        targetName={item.name}
        currentUser={currentUser}
        isMultiUser={isMultiUser}
        align="start"
      />

      {isMultiUser && effectiveSummary && effectiveSummary.review_count > 0 ? (
        <MenuItemCommunitySummary summary={effectiveSummary} />
      ) : null}

      <form className="menu-review-form" onSubmit={handleSaveReview}>
        <p className="detail-eyebrow">
          {isMultiUser ? "Your rating & review" : "Review this item"}
        </p>
        {reviewNotice ? <Notice tone={reviewNotice.tone}>{reviewNotice.text}</Notice> : null}

        <div className="review-ratings-grid">
          <CoarseRatingControl
            label={MENU_ITEM_COARSE_SCALES.rating.label}
            value={rating as CoarseValue | null}
            onChange={(next) => setRating(next)}
            labels={MENU_ITEM_COARSE_SCALES.rating.labels}
          />
          <BinaryRatingControl
            label={MENU_ITEM_BINARY_SCALES.would_order_again.label}
            value={wouldOrderAgain}
            onChange={(next) => setWouldOrderAgain(next)}
            negativeLabel={MENU_ITEM_BINARY_SCALES.would_order_again.negativeLabel}
            positiveLabel={MENU_ITEM_BINARY_SCALES.would_order_again.positiveLabel}
          />
        </div>

        <div className="ui-field">
          <label className="ui-field__label" htmlFor={bodyId}>
            Review note (optional)
          </label>
          <textarea
            id={bodyId}
            className="ui-field__input detail-textarea"
            rows={2}
            placeholder="How was this drink or pastry?"
            value={body}
            onChange={(e) => setBody(e.target.value)}
          />
        </div>

        {isMultiUser ? (
          <div className="ui-rating" role="group" aria-label="Menu item review visibility">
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

        <div className="review-form__actions">
          <Button type="submit" loading={upsertReview.isPending}>
            {effectiveReview ? "Update item review" : "Save item review"}
          </Button>
          {effectiveReview && !confirmDeleteReview ? (
            <Button
              type="button"
              variant="ghost"
              onClick={() => setConfirmDeleteReview(true)}
            >
              Delete review
            </Button>
          ) : null}
          {effectiveReview && confirmDeleteReview ? (
            <div className="detail-inline-confirm">
              <Button
                type="button"
                variant="destructive"
                loading={deleteReview.isPending}
                onClick={handleDeleteReview}
              >
                Confirm delete
              </Button>
              <Button
                type="button"
                variant="ghost"
                onClick={() => setConfirmDeleteReview(false)}
              >
                Cancel
              </Button>
            </div>
          ) : null}
        </div>
      </form>

      {isMultiUser ? <OtherMenuItemReviews itemId={item.id} currentUser={currentUser} /> : null}

      {detailQuery.isLoading ? (
        <p className="detail-muted">Loading private note…</p>
      ) : (
        <PrivateNotePanel
          targetType="menu_item"
          targetId={item.id}
          existingNote={effectiveNote}
          withheld={isNoteWithheld(detailQuery.data)}
          variant="compact"
          invalidateKeys={[menuKeys.detail(item.id)]}
          placeholder="Private reminder about this offering (e.g. ask for half-sweet)."
        />
      )}

      <div className="menu-drawer__manage">
        <div className="review-form__actions">
          <Button
            type="button"
            variant="ghost"
            onClick={() => {
              setEditError(null);
              setEditName(item.name);
              setEditCategory(item.category);
              setEditAvailability(item.availability);
              setEditPrice(
                typeof item.price_cents === "number" ? (item.price_cents / 100).toFixed(2) : "",
              );
              setEditCurrency(item.currency ?? "USD");
              setEditDesc(item.description ?? "");
              setEditBean(item.bean_id ?? "");
              setEditVersion(item.version);
              setShowEditForm((open) => !open);
            }}
          >
            {showEditForm ? "Cancel item edit" : "Edit item facts"}
          </Button>
          {currentUser && !confirmDeleteItem ? (
            <Button
              type="button"
              variant="ghost"
              onClick={() => setConfirmDeleteItem(true)}
            >
              Delete item
            </Button>
          ) : null}
          {confirmDeleteItem ? (
            <div className="detail-inline-confirm">
              <span className="detail-muted">Delete this menu item?</span>
              <Button
                type="button"
                variant="destructive"
                loading={deleteItem.isPending}
                onClick={handleDeleteItem}
              >
                Confirm delete
              </Button>
              <Button
                type="button"
                variant="ghost"
                onClick={() => setConfirmDeleteItem(false)}
              >
                Cancel
              </Button>
            </div>
          ) : null}
        </div>

        {showEditForm ? (
          <form className="inline-catalog-form inline-catalog-form--nested" onSubmit={(e) => void handleSaveItemEdit(e)}>
            {editError ? <Notice tone="error">{editError}</Notice> : null}
            <div className="inline-catalog-grid">
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={editNameId}>
                  Name
                </label>
                <input
                  id={editNameId}
                  className="ui-field__input"
                  value={editName}
                  onChange={(e) => setEditName(e.target.value)}
                />
              </div>
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={editCatId}>
                  Category
                </label>
                <select
                  id={editCatId}
                  className="ui-field__input"
                  value={editCategory}
                  onChange={(e) => setEditCategory(e.target.value)}
                >
                  {MENU_CATEGORY_OPTIONS.map((cat) => (
                    <option key={cat} value={cat}>
                      {formatMenuCategory(cat)}
                    </option>
                  ))}
                </select>
              </div>
            </div>
            <div className="inline-catalog-grid inline-catalog-grid--triple">
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={editAvailId}>
                  Availability
                </label>
                <select
                  id={editAvailId}
                  className="ui-field__input"
                  value={editAvailability}
                  onChange={(e) => setEditAvailability(e.target.value as MenuAvailability)}
                >
                  {MENU_AVAILABILITY_OPTIONS.map((opt) => (
                    <option key={opt} value={opt}>
                      {MENU_AVAILABILITY_LABELS[opt]}
                    </option>
                  ))}
                </select>
              </div>
              <TextField
                label="Price"
                type="number"
                min="0"
                step="0.01"
                value={editPrice}
                onChange={(e) => setEditPrice(e.target.value)}
              />
              <TextField
                label="Currency"
                maxLength={3}
                value={editCurrency}
                onChange={(e) => setEditCurrency(e.target.value.toUpperCase())}
              />
            </div>
            <div className="inline-catalog-grid">
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={editBeanId}>
                  Linked bean (optional)
                </label>
                <select
                  id={editBeanId}
                  className="ui-field__input"
                  value={editBean}
                  onChange={(e) => setEditBean(e.target.value)}
                >
                  <option value="">None</option>
                  {availableBeans.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.name}
                    </option>
                  ))}
                </select>
              </div>
              <TextField
                label="Description (optional)"
                value={editDesc}
                onChange={(e) => setEditDesc(e.target.value)}
              />
            </div>
            <div>
              <Button type="submit" loading={updateItem.isPending}>
                Save item facts
              </Button>
            </div>
          </form>
        ) : null}
      </div>

      <RevisionHistoryPanel
        entityType="menu_item"
        entityId={item.id}
        currentVersion={item.version}
        isMultiUser={isMultiUser}
      />
    </div>
  );
}

export function ShopMenuSection({ shopId, currentUser, isMultiUser }: ShopMenuSectionProps) {
  const headingId = useId();
  const catSelectId = useId();
  const availSelectId = useId();
  const beanSelectId = useId();

  const menuQuery = useShopMenuItemsQuery(shopId);
  const [showAddForm, setShowAddForm] = useState(false);
  const [expandedItemId, setExpandedItemId] = useState<string | null>(null);
  const [activeCategory, setActiveCategory] = useState<string>("all");

  const beansQuery = useBeansInfiniteQuery({}, 100, showAddForm);
  const createItemMutation = useCreateMenuItemMutation(shopId);

  const [name, setName] = useState("");
  const [category, setCategory] = useState<string>("espresso");
  const [availability, setAvailability] = useState<MenuAvailability>("permanent");
  const [price, setPrice] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [description, setDescription] = useState("");
  const [beanId, setBeanId] = useState("");
  const [formError, setFormError] = useState<string | null>(null);
  const [notice, setNotice] = useState<{ tone: "success" | "info" | "error"; text: string } | null>(
    null,
  );

  const items = useMemo(() => menuQuery.data?.items ?? [], [menuQuery.data]);
  const myReviews = useMemo(() => menuQuery.data?.my_reviews ?? {}, [menuQuery.data]);
  const reviewSummaries = useMemo(() => menuQuery.data?.review_summaries ?? {}, [menuQuery.data]);

  const categories = useMemo(() => {
    const seen = new Set<string>();
    for (const item of items) {
      seen.add(item.category);
    }
    return Array.from(seen);
  }, [items]);

  const filteredItems = useMemo(() => {
    if (activeCategory === "all") {
      return items;
    }
    return items.filter((item) => item.category === activeCategory);
  }, [items, activeCategory]);

  function resetAddForm() {
    setName("");
    setCategory("espresso");
    setAvailability("permanent");
    setPrice("");
    setCurrency("USD");
    setDescription("");
    setBeanId("");
    setFormError(null);
  }

  function handleAddSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    setNotice(null);
    if (!name.trim()) {
      setFormError("Menu item name is required.");
      return;
    }
    const priceCents = parseOptionalPriceCents(price);
    if (Number.isNaN(priceCents)) {
      setFormError("Price must be a non-negative number.");
      return;
    }

    createItemMutation.mutate(
      {
        name: name.trim(),
        category,
        availability,
        price_cents: priceCents,
        currency: priceCents !== null ? currency.trim().toUpperCase() || "USD" : null,
        description: description.trim() || null,
        bean_id: beanId || null,
      },
      {
        onSuccess: () => {
          resetAddForm();
          setShowAddForm(false);
          setNotice({ tone: "success", text: "Menu item added." });
        },
        onError: (err) => setFormError(err.message),
      },
    );
  }

  const availableBeans = beansQuery.data?.pages.flatMap((p) => p.items) ?? [];

  return (
    <section className="detail-section detail-section--catalog" aria-labelledby={headingId}>
      <header className="detail-section__header">
        <div>
          <p className="detail-eyebrow">Canonical facts · Specific offerings</p>
          <h2 id={headingId} className="detail-section__title">
            Menu offerings
            {items.length > 0 ? <span className="detail-count-badge">{items.length}</span> : null}
          </h2>
        </div>
        <Button
          type="button"
          variant={showAddForm ? "ghost" : "secondary"}
          onClick={() => {
            setNotice(null);
            setShowAddForm((open) => {
              if (open) {
                resetAddForm();
              }
              return !open;
            });
          }}
        >
          {showAddForm ? "Cancel" : "Add item"}
        </Button>
      </header>

      {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}

      {showAddForm ? (
        <form className="inline-catalog-form" onSubmit={handleAddSubmit}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}

          <div className="inline-catalog-grid">
            <TextField
              label="Item name"
              required
              placeholder="e.g. Cardamom Cortado"
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={catSelectId}>
                Category
              </label>
              <select
                id={catSelectId}
                className="ui-field__input"
                value={category}
                onChange={(e) => setCategory(e.target.value)}
              >
                {MENU_CATEGORY_OPTIONS.map((cat) => (
                  <option key={cat} value={cat}>
                    {formatMenuCategory(cat)}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="inline-catalog-grid inline-catalog-grid--triple">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={availSelectId}>
                Availability
              </label>
              <select
                id={availSelectId}
                className="ui-field__input"
                value={availability}
                onChange={(e) => setAvailability(e.target.value as MenuAvailability)}
              >
                {MENU_AVAILABILITY_OPTIONS.map((opt) => (
                  <option key={opt} value={opt}>
                    {MENU_AVAILABILITY_LABELS[opt]}
                  </option>
                ))}
              </select>
            </div>
            <TextField
              label="Price (optional)"
              type="number"
              min="0"
              step="0.01"
              placeholder="5.50"
              value={price}
              onChange={(e) => setPrice(e.target.value)}
            />
            <TextField
              label="Currency"
              maxLength={3}
              value={currency}
              onChange={(e) => setCurrency(e.target.value.toUpperCase())}
            />
          </div>

          <div className="inline-catalog-grid">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={beanSelectId}>
                Linked bean (optional)
              </label>
              <select
                id={beanSelectId}
                className="ui-field__input"
                value={beanId}
                onChange={(e) => setBeanId(e.target.value)}
              >
                <option value="">None</option>
                {availableBeans.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.roaster_name ? `${b.name} — ${b.roaster_name}` : b.name}
                  </option>
                ))}
              </select>
            </div>
            <TextField
              label="Description (optional)"
              placeholder="Short factual description"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>

          <div>
            <Button type="submit" loading={createItemMutation.isPending}>
              Save menu item
            </Button>
          </div>
        </form>
      ) : null}

      {menuQuery.isLoading ? (
        <p className="detail-muted">Loading menu offerings…</p>
      ) : menuQuery.isError ? (
        <Notice tone="error">Unable to load menu offerings: {menuQuery.error.message}</Notice>
      ) : items.length === 0 ? (
        <p className="detail-muted">
          No specific menu items yet. Add drinks, seasonal offerings, or pastries to rate them individually.
        </p>
      ) : (
        <>
          {categories.length > 1 ? (
            <div className="photo-filter-bar" role="group" aria-label="Filter menu by category">
              <button
                type="button"
                className={`explore-chip${activeCategory === "all" ? " explore-chip--active" : ""}`}
                aria-pressed={activeCategory === "all"}
                onClick={() => setActiveCategory("all")}
              >
                All ({items.length})
              </button>
              {categories.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  className={`explore-chip${activeCategory === cat ? " explore-chip--active" : ""}`}
                  aria-pressed={activeCategory === cat}
                  onClick={() => setActiveCategory(cat)}
                >
                  {formatMenuCategory(cat)}
                </button>
              ))}
            </div>
          ) : null}

          <div className="catalog-item-list">
            {filteredItems.map((item) => {
              const priceLabel = formatPriceCents(item.price_cents, item.currency);
              const myReview = myReviews[item.id];
              const myRating = formatCoarseValue(
                myReview?.rating,
                MENU_ITEM_COARSE_SCALES.rating.labels,
              );
              const myAgain = formatBinaryValue(myReview?.would_order_again);
              const isExpanded = expandedItemId === item.id;
              const membersLabel = isMultiUser
                ? formatMembersVerdict(reviewSummaries[item.id], myReview)
                : null;

              return (
                <article key={item.id} className="catalog-item-row">
                  <div className="catalog-item-row__top">
                    <div className="catalog-item-row__main">
                      <div className="catalog-item-row__heading">
                        <span className="catalog-item-row__title">{item.name}</span>
                        {priceLabel ? <span className="detail-muted">{priceLabel}</span> : null}
                      </div>
                      <div className="detail-chip-list">
                        <span className="shop-fact-chip">{formatMenuCategory(item.category)}</span>
                        {item.availability !== "permanent" ? (
                          <span className="shop-pill shop-pill--neutral">
                            {MENU_AVAILABILITY_LABELS[item.availability]}
                          </span>
                        ) : null}
                        {item.bean_id && item.bean_name ? (
                          <Link to={`/beans/${item.bean_id}`} className="shop-fact-chip">
                            Bean: {item.bean_name}
                          </Link>
                        ) : null}
                        {membersLabel ? (
                          <span className="shop-pill shop-pill--neutral">{membersLabel}</span>
                        ) : null}
                        {myRating ? (
                          <span className="shop-pill shop-pill--positive">You: {myRating}</span>
                        ) : null}
                        {myAgain ? (
                          <span className="detail-muted">Order again: {myAgain}</span>
                        ) : null}
                      </div>
                    </div>
                    <Button
                      type="button"
                      variant="ghost"
                      aria-expanded={isExpanded}
                      onClick={() => setExpandedItemId(isExpanded ? null : item.id)}
                    >
                      {isExpanded ? "Hide" : "Rate & note"}
                    </Button>
                  </div>

                  {isExpanded ? (
                    <MenuItemDrawer
                      shopId={shopId}
                      item={item}
                      summary={reviewSummaries[item.id]}
                      initialReview={myReview}
                      currentUser={currentUser}
                      isMultiUser={isMultiUser}
                      onItemDeleted={() => {
                        setExpandedItemId(null);
                        setNotice({ tone: "info", text: "Menu item deleted." });
                      }}
                    />
                  ) : null}
                </article>
              );
            })}
          </div>
        </>
      )}
    </section>
  );
}
