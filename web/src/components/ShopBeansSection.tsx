import { useId, useMemo, useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import type { ShopBean } from "../api/client";
import {
  SHOP_BEAN_AVAILABILITY_LABELS,
  SHOP_BEAN_AVAILABILITY_OPTIONS,
  useBeansInfiniteQuery,
  useLinkShopBeanMutation,
  useRemoveShopBeanMutation,
  useShopBeansQuery,
  useUpdateShopBeanMutation,
  type ShopBeanAvailability,
} from "../state/catalog";
import { formatPriceCents } from "../state/menu";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

export interface ShopBeansSectionProps {
  shopId: string;
}

function parsePriceToCents(raw: string): number | null {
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

function parsePositiveInt(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  const num = Number(trimmed);
  if (!Number.isInteger(num) || num <= 0) {
    return NaN;
  }
  return num;
}

export function ShopBeansSection({ shopId }: ShopBeansSectionProps) {
  const headingId = useId();
  const beanSelectId = useId();
  const availSelectId = useId();
  const editAvailSelectId = useId();

  const shopBeansQuery = useShopBeansQuery(shopId);
  const [showAddForm, setShowAddForm] = useState(false);
  const [editingBeanId, setEditingBeanId] = useState<string | null>(null);
  const [confirmRemoveId, setConfirmRemoveId] = useState<string | null>(null);

  const catalogBeansQuery = useBeansInfiniteQuery({}, 100, showAddForm);
  const linkMutation = useLinkShopBeanMutation(shopId);
  const updateMutation = useUpdateShopBeanMutation(shopId);
  const removeMutation = useRemoveShopBeanMutation(shopId);

  const [beanId, setBeanId] = useState("");
  const [availability, setAvailability] = useState<ShopBeanAvailability>("retail_bag");
  const [bagSize, setBagSize] = useState("");
  const [bagPrice, setBagPrice] = useState("");
  const [currency, setCurrency] = useState("USD");
  const [formError, setFormError] = useState<string | null>(null);

  const [editAvail, setEditAvail] = useState<ShopBeanAvailability>("both");
  const [editBagSize, setEditBagSize] = useState("");
  const [editBagPrice, setEditBagPrice] = useState("");
  const [editCurrency, setEditCurrency] = useState("USD");
  const [editError, setEditError] = useState<string | null>(null);

  const [notice, setNotice] = useState<{ tone: "success" | "info" | "error"; text: string } | null>(
    null,
  );

  const links = useMemo(() => shopBeansQuery.data?.items ?? [], [shopBeansQuery.data]);
  const linkedBeanIds = useMemo(() => new Set(links.map((item) => item.bean_id)), [links]);
  const availableBeans = useMemo(
    () =>
      (catalogBeansQuery.data?.pages.flatMap((p) => p.items) ?? []).filter(
        (b) => !linkedBeanIds.has(b.id),
      ),
    [catalogBeansQuery.data, linkedBeanIds],
  );

  function resetAddForm() {
    setBeanId("");
    setAvailability("retail_bag");
    setBagSize("");
    setBagPrice("");
    setCurrency("USD");
    setFormError(null);
  }

  function handleAddSubmit(e: FormEvent) {
    e.preventDefault();
    setFormError(null);
    setNotice(null);
    if (!beanId) {
      setFormError("Select a bean to link to this shop.");
      return;
    }
    const grams = parsePositiveInt(bagSize);
    if (Number.isNaN(grams)) {
      setFormError("Bag size must be a whole number greater than 0.");
      return;
    }
    const priceCents = parsePriceToCents(bagPrice);
    if (Number.isNaN(priceCents)) {
      setFormError("Bag price must be a non-negative number.");
      return;
    }

    linkMutation.mutate(
      {
        bean_id: beanId,
        availability,
        bag_size_grams: grams,
        bag_price_cents: priceCents,
        currency: priceCents !== null ? currency.trim().toUpperCase() || "USD" : null,
      },
      {
        onSuccess: () => {
          resetAddForm();
          setShowAddForm(false);
          setNotice({ tone: "success", text: "Bean linked to shop." });
        },
        onError: (err) => setFormError(err.message),
      },
    );
  }

  function beginEdit(link: ShopBean) {
    setEditingBeanId(link.bean_id);
    setConfirmRemoveId(null);
    setEditAvail(link.availability);
    setEditBagSize(link.bag_size_grams ? String(link.bag_size_grams) : "");
    setEditBagPrice(
      typeof link.bag_price_cents === "number" ? (link.bag_price_cents / 100).toFixed(2) : "",
    );
    setEditCurrency(link.currency ?? "USD");
    setEditError(null);
  }

  function handleEditSubmit(e: FormEvent, targetBeanId: string) {
    e.preventDefault();
    setEditError(null);
    const grams = parsePositiveInt(editBagSize);
    if (Number.isNaN(grams)) {
      setEditError("Bag size must be a whole number greater than 0.");
      return;
    }
    const priceCents = parsePriceToCents(editBagPrice);
    if (Number.isNaN(priceCents)) {
      setEditError("Bag price must be a non-negative number.");
      return;
    }
    updateMutation.mutate(
      {
        beanId: targetBeanId,
        body: {
          availability: editAvail,
          bag_size_grams: grams,
          bag_price_cents: priceCents,
          currency: priceCents !== null ? editCurrency.trim().toUpperCase() || "USD" : null,
        },
      },
      {
        onSuccess: () => {
          setEditingBeanId(null);
          setNotice({ tone: "success", text: "Shop bean updated." });
        },
        onError: (err) => setEditError(err.message),
      },
    );
  }

  function handleRemoveConfirm(targetBeanId: string) {
    removeMutation.mutate(
      { beanId: targetBeanId },
      {
        onSuccess: () => {
          setConfirmRemoveId(null);
          setNotice({ tone: "info", text: "Bean removed from shop." });
        },
        onError: (err) => setNotice({ tone: "error", text: err.message }),
      },
    );
  }

  return (
    <section className="detail-section detail-section--catalog" aria-labelledby={headingId}>
      <header className="detail-section__header">
        <div>
          <p className="detail-eyebrow">Canonical facts · Shared catalog</p>
          <h2 id={headingId} className="detail-section__title">
            Beans carried
            {links.length > 0 ? <span className="detail-count-badge">{links.length}</span> : null}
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
          {showAddForm ? "Cancel" : "Link a bean"}
        </Button>
      </header>

      {notice ? <Notice tone={notice.tone}>{notice.text}</Notice> : null}

      {showAddForm ? (
        <form className="inline-catalog-form" onSubmit={handleAddSubmit}>
          {formError ? <Notice tone="error">{formError}</Notice> : null}

          <div className="inline-catalog-grid">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={beanSelectId}>
                Bean
              </label>
              <select
                id={beanSelectId}
                className="ui-field__input"
                value={beanId}
                onChange={(e) => setBeanId(e.target.value)}
              >
                <option value="">Select a bean…</option>
                {availableBeans.map((b) => (
                  <option key={b.id} value={b.id}>
                    {b.roaster_name ? `${b.name} — ${b.roaster_name}` : b.name}
                  </option>
                ))}
              </select>
              {catalogBeansQuery.isSuccess && availableBeans.length === 0 ? (
                <span className="ui-field__hint">
                  No unlinked beans available yet. <Link to="/beans/new">Add a bean</Link>.
                </span>
              ) : null}
            </div>

            <div className="ui-field">
              <label className="ui-field__label" htmlFor={availSelectId}>
                Availability
              </label>
              <select
                id={availSelectId}
                className="ui-field__input"
                value={availability}
                onChange={(e) => setAvailability(e.target.value as ShopBeanAvailability)}
              >
                {SHOP_BEAN_AVAILABILITY_OPTIONS.map((opt) => (
                  <option key={opt} value={opt}>
                    {SHOP_BEAN_AVAILABILITY_LABELS[opt]}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="inline-catalog-grid inline-catalog-grid--triple">
            <TextField
              label="Bag size (grams, optional)"
              type="number"
              min="1"
              placeholder="250"
              value={bagSize}
              onChange={(e) => setBagSize(e.target.value)}
            />
            <TextField
              label="Bag price (optional)"
              type="number"
              min="0"
              step="0.01"
              placeholder="22.00"
              value={bagPrice}
              onChange={(e) => setBagPrice(e.target.value)}
            />
            <TextField
              label="Currency"
              maxLength={3}
              placeholder="USD"
              value={currency}
              onChange={(e) => setCurrency(e.target.value.toUpperCase())}
            />
          </div>

          <div>
            <Button type="submit" loading={linkMutation.isPending}>
              Save bean link
            </Button>
          </div>
        </form>
      ) : null}

      {shopBeansQuery.isLoading ? (
        <p className="detail-muted">Loading beans…</p>
      ) : shopBeansQuery.isError ? (
        <Notice tone="error">Unable to load beans carried: {shopBeansQuery.error.message}</Notice>
      ) : links.length === 0 ? (
        <p className="detail-muted">
          No beans linked yet. Track what&apos;s on bar or sold as retail bags here.
        </p>
      ) : (
        <div className="catalog-item-list">
          {links.map((link) => {
            const bean = link.bean;
            const formattedPrice = formatPriceCents(link.bag_price_cents, link.currency);
            const isEditing = editingBeanId === link.bean_id;
            const isRemoving = confirmRemoveId === link.bean_id;

            return (
              <article key={link.bean_id} className="catalog-item-row">
                <div className="catalog-item-row__top">
                  <div className="catalog-item-row__main">
                    <Link to={`/beans/${link.bean_id}`} className="catalog-item-row__title">
                      {bean?.name ?? link.bean_id}
                    </Link>
                    {bean?.roaster_name ? (
                      <span className="detail-muted">
                        {" "}
                        by{" "}
                        <Link to={`/roasters/${bean.roaster_id}`} className="detail-inline-link">
                          {bean.roaster_name}
                        </Link>
                      </span>
                    ) : null}
                    <div className="detail-chip-list">
                      <span className="shop-fact-chip">
                        {SHOP_BEAN_AVAILABILITY_LABELS[link.availability]}
                      </span>
                      {link.bag_size_grams ? (
                        <span className="shop-fact-chip">{link.bag_size_grams}g</span>
                      ) : null}
                      {formattedPrice ? (
                        <span className="shop-fact-chip">{formattedPrice}</span>
                      ) : null}
                      {bean?.roaster_tasting_notes?.slice(0, 3).map((note) => (
                        <span key={note} className="detail-muted">
                          {note}
                        </span>
                      ))}
                    </div>
                  </div>
                  <div className="catalog-item-row__actions">
                    <Button
                      type="button"
                      variant="ghost"
                      onClick={() => (isEditing ? setEditingBeanId(null) : beginEdit(link))}
                    >
                      {isEditing ? "Cancel" : "Edit"}
                    </Button>
                    {!isRemoving ? (
                      <Button
                        type="button"
                        variant="ghost"
                        onClick={() => {
                          setConfirmRemoveId(link.bean_id);
                          setEditingBeanId(null);
                        }}
                      >
                        Remove
                      </Button>
                    ) : (
                      <div className="detail-inline-confirm">
                        <Button
                          type="button"
                          variant="destructive"
                          loading={removeMutation.isPending}
                          onClick={() => handleRemoveConfirm(link.bean_id)}
                        >
                          Confirm
                        </Button>
                        <Button
                          type="button"
                          variant="ghost"
                          onClick={() => setConfirmRemoveId(null)}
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
                    onSubmit={(e) => handleEditSubmit(e, link.bean_id)}
                  >
                    {editError ? <Notice tone="error">{editError}</Notice> : null}
                    <div className="inline-catalog-grid inline-catalog-grid--triple">
                      <div className="ui-field">
                        <label className="ui-field__label" htmlFor={editAvailSelectId}>
                          Availability
                        </label>
                        <select
                          id={editAvailSelectId}
                          className="ui-field__input"
                          value={editAvail}
                          onChange={(e) => setEditAvail(e.target.value as ShopBeanAvailability)}
                        >
                          {SHOP_BEAN_AVAILABILITY_OPTIONS.map((opt) => (
                            <option key={opt} value={opt}>
                              {SHOP_BEAN_AVAILABILITY_LABELS[opt]}
                            </option>
                          ))}
                        </select>
                      </div>
                      <TextField
                        label="Bag size (g)"
                        type="number"
                        min="1"
                        value={editBagSize}
                        onChange={(e) => setEditBagSize(e.target.value)}
                      />
                      <TextField
                        label="Price"
                        type="number"
                        min="0"
                        step="0.01"
                        value={editBagPrice}
                        onChange={(e) => setEditBagPrice(e.target.value)}
                      />
                    </div>
                    <div className="inline-catalog-grid">
                      <TextField
                        label="Currency"
                        maxLength={3}
                        value={editCurrency}
                        onChange={(e) => setEditCurrency(e.target.value.toUpperCase())}
                      />
                    </div>
                    <div className="review-form__actions">
                      <Button type="submit" loading={updateMutation.isPending}>
                        Update link
                      </Button>
                    </div>
                  </form>
                ) : null}
              </article>
            );
          })}
        </div>
      )}
    </section>
  );
}
