import { useEffect, useId, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  ApiProblemError,
  type Bean,
  type BeanOrigin,
  type BeanStatus,
  type ProcessingMethod,
  type RoastLevel,
  type RoastStyle,
} from "../api/client";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";
import {
  BEAN_STATUS_LABELS,
  BEAN_STATUS_OPTIONS,
  PROCESSING_METHOD_LABELS,
  PROCESSING_METHOD_OPTIONS,
  ROAST_LEVEL_LABELS,
  ROAST_LEVEL_OPTIONS,
  ROAST_STYLE_LABELS,
  ROAST_STYLE_OPTIONS,
  useBeanDetailQuery,
  useCreateBeanMutation,
  useCreateRoasterMutation,
  useRoastersQuery,
  useUpdateBeanMutation,
} from "../state/catalog";
import "./BeansLibraryPage.css";
import "./ExplorePage.css";
import "./ShopDetailPage.css";

export interface BeanFormPageProps {
  mode: "create" | "edit";
}

interface OriginDraft {
  country: string;
  region: string;
  farm_or_producer: string;
  elevation_meters_min: string;
  elevation_meters_max: string;
  percentage: string;
}

interface BeanFormState {
  roaster_id: string;
  name: string;
  status: BeanStatus;
  roast_level: RoastLevel | "";
  roast_style: RoastStyle | "";
  processing_method: ProcessingMethod | "";
  varietal: string;
  is_blend: boolean;
  is_decaf: boolean;
  decaf_method: string;
  roaster_tasting_notes: string[];
  origins: OriginDraft[];
  description: string;
  change_summary: string;
}

function emptyOrigin(): OriginDraft {
  return {
    country: "",
    region: "",
    farm_or_producer: "",
    elevation_meters_min: "",
    elevation_meters_max: "",
    percentage: "",
  };
}

function createEmptyState(initialRoasterId = ""): BeanFormState {
  return {
    roaster_id: initialRoasterId,
    name: "",
    status: "in_stock",
    roast_level: "",
    roast_style: "",
    processing_method: "",
    varietal: "",
    is_blend: false,
    is_decaf: false,
    decaf_method: "",
    roaster_tasting_notes: [],
    origins: [],
    description: "",
    change_summary: "",
  };
}

function fromBean(bean: Bean): BeanFormState {
  return {
    roaster_id: bean.roaster_id,
    name: bean.name,
    status: bean.status,
    roast_level: bean.roast_level ?? "",
    roast_style: bean.roast_style ?? "",
    processing_method: bean.processing_method ?? "",
    varietal: bean.varietal ?? "",
    is_blend: bean.is_blend,
    is_decaf: bean.is_decaf,
    decaf_method: bean.decaf_method ?? "",
    roaster_tasting_notes: bean.roaster_tasting_notes ?? [],
    origins: (bean.origins ?? []).map((o) => ({
      country: o.country,
      region: o.region ?? "",
      farm_or_producer: o.farm_or_producer ?? "",
      elevation_meters_min: typeof o.elevation_meters_min === "number" ? String(o.elevation_meters_min) : "",
      elevation_meters_max: typeof o.elevation_meters_max === "number" ? String(o.elevation_meters_max) : "",
      percentage: typeof o.percentage === "number" ? String(o.percentage) : "",
    })),
    description: bean.description ?? "",
    change_summary: "",
  };
}

function trimOrNull(s: string): string | null {
  const t = s.trim();
  return t.length > 0 ? t : null;
}

function parseOptionalInt(raw: string): number | null {
  const t = raw.trim();
  if (!t) return null;
  const n = Number(t);
  if (!Number.isInteger(n)) return NaN;
  return n;
}

export function BeanFormPage({ mode }: BeanFormPageProps) {
  const navigate = useNavigate();
  const { beanId } = useParams<{ beanId: string }>();
  const [searchParams] = useSearchParams();
  const roasterParam = searchParams.get("roaster_id") ?? "";

  const roasterSelectId = useId();
  const statusId = useId();
  const levelId = useId();
  const styleId = useId();
  const processId = useId();
  const noteInputId = useId();
  const descId = useId();

  const detailQuery = useBeanDetailQuery(mode === "edit" ? beanId : undefined);
  const roastersQuery = useRoastersQuery({ limit: 100, retry: false });
  const createBeanMutation = useCreateBeanMutation();
  const updateBeanMutation = useUpdateBeanMutation(beanId ?? "");
  const createRoasterMutation = useCreateRoasterMutation();

  const [form, setForm] = useState<BeanFormState>(() => createEmptyState(roasterParam));
  const [noteDraft, setNoteDraft] = useState("");
  const [baseVersion, setBaseVersion] = useState(1);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [conflictLatest, setConflictLatest] = useState<Bean | null | undefined>(undefined);
  const initializedRef = useRef<string | null>(null);

  // Inline quick-create roaster drawer state.
  const [showNewRoaster, setShowNewRoaster] = useState(false);
  const [newRoasterName, setNewRoasterName] = useState("");
  const [newRoasterCity, setNewRoasterCity] = useState("");
  const [newRoasterError, setNewRoasterError] = useState<string | null>(null);

  useEffect(() => {
    if (mode !== "edit" || !beanId || !detailQuery.data?.bean) {
      return;
    }
    if (initializedRef.current === beanId) {
      return;
    }
    initializedRef.current = beanId;
    setForm(fromBean(detailQuery.data.bean));
    setBaseVersion(detailQuery.data.bean.version);
  }, [mode, beanId, detailQuery.data]);

  function updateField<K extends keyof BeanFormState>(key: K, value: BeanFormState[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
    setFieldErrors((prev) => {
      if (!(key in prev)) return prev;
      const next = { ...prev };
      delete next[key];
      return next;
    });
  }

  function addTastingNote() {
    const t = noteDraft.trim();
    if (!t) return;
    if (!form.roaster_tasting_notes.some((n) => n.toLowerCase() === t.toLowerCase())) {
      updateField("roaster_tasting_notes", [...form.roaster_tasting_notes, t]);
    }
    setNoteDraft("");
  }

  function handleNoteKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Enter" || e.key === ",") {
      e.preventDefault();
      addTastingNote();
    }
  }

  function updateOrigin(idx: number, patch: Partial<OriginDraft>) {
    setForm((prev) => ({
      ...prev,
      origins: prev.origins.map((o, i) => (i === idx ? { ...o, ...patch } : o)),
    }));
  }

  function validateAndBuildOrigins(): { ok: true; origins: BeanOrigin[] } | { ok: false; error: string } {
    const origins: BeanOrigin[] = [];
    let pctSum = 0;
    for (let i = 0; i < form.origins.length; i += 1) {
      const draft = form.origins[i]!;
      const country = draft.country.trim();
      if (!country) {
        return { ok: false, error: `Origin #${i + 1} requires a country.` };
      }
      const elevMin = parseOptionalInt(draft.elevation_meters_min);
      const elevMax = parseOptionalInt(draft.elevation_meters_max);
      const pct = parseOptionalInt(draft.percentage);
      if (Number.isNaN(elevMin) || (elevMin !== null && elevMin < 0)) {
        return { ok: false, error: `Origin #${i + 1} min elevation must be a non-negative integer.` };
      }
      if (Number.isNaN(elevMax) || (elevMax !== null && elevMax < 0)) {
        return { ok: false, error: `Origin #${i + 1} max elevation must be a non-negative integer.` };
      }
      if (elevMin !== null && elevMax !== null && elevMax < elevMin) {
        return { ok: false, error: `Origin #${i + 1} max elevation must be >= min elevation.` };
      }
      if (Number.isNaN(pct) || (pct !== null && (pct < 1 || pct > 100))) {
        return { ok: false, error: `Origin #${i + 1} percentage must be between 1 and 100.` };
      }
      if (pct !== null) {
        pctSum += pct;
      }
      origins.push({
        country,
        region: trimOrNull(draft.region),
        farm_or_producer: trimOrNull(draft.farm_or_producer),
        elevation_meters_min: elevMin,
        elevation_meters_max: elevMax,
        percentage: pct,
      });
    }
    if (pctSum > 100) {
      return { ok: false, error: "Origin percentages cannot sum to more than 100%." };
    }
    return { ok: true, origins };
  }

  async function handleQuickCreateRoaster() {
    setNewRoasterError(null);
    if (!newRoasterName.trim()) {
      setNewRoasterError("Enter a roaster name.");
      return;
    }
    try {
      const created = await createRoasterMutation.mutateAsync({
        name: newRoasterName.trim(),
        city: trimOrNull(newRoasterCity),
      });
      updateField("roaster_id", created.id);
      setNewRoasterName("");
      setNewRoasterCity("");
      setShowNewRoaster(false);
    } catch (err) {
      setNewRoasterError(err instanceof Error ? err.message : "Failed to create roaster.");
    }
  }

  async function submitEdit(versionToUse: number) {
    setFormError(null);
    setFieldErrors({});
    if (!form.roaster_id.trim()) {
      setFieldErrors({ roaster_id: "Select a roaster." });
      return;
    }
    if (!form.name.trim()) {
      setFieldErrors({ name: "Bean name is required." });
      return;
    }
    const built = validateAndBuildOrigins();
    if (!built.ok) {
      setFormError(built.error);
      return;
    }
    const pending = noteDraft.trim();
    const tastingNotes =
      pending && !form.roaster_tasting_notes.some((n) => n.toLowerCase() === pending.toLowerCase())
        ? [...form.roaster_tasting_notes, pending]
        : form.roaster_tasting_notes;

    try {
      const updated = await updateBeanMutation.mutateAsync({
        version: versionToUse,
        roaster_id: form.roaster_id,
        name: form.name.trim(),
        status: form.status,
        roast_level: form.roast_level || null,
        roast_style: form.roast_style || null,
        processing_method: form.processing_method || null,
        varietal: trimOrNull(form.varietal),
        is_blend: form.is_blend,
        is_decaf: form.is_decaf,
        decaf_method: form.is_decaf ? trimOrNull(form.decaf_method) : null,
        roaster_tasting_notes: tastingNotes,
        origins: built.origins,
        description: trimOrNull(form.description),
        change_summary: trimOrNull(form.change_summary),
      });
      navigate(`/beans/${updated.id}`);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 409) {
        const refetched = await detailQuery.refetch();
        setConflictLatest(refetched.data?.bean ?? null);
        setFormError("This bean was updated elsewhere. Your draft is preserved.");
        return;
      }
      if (err instanceof ApiProblemError && err.status === 422) {
        setFieldErrors(err.fieldErrors());
        setFormError(err.message);
        return;
      }
      setFormError(err instanceof Error ? err.message : "Failed to save bean.");
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (mode === "edit") {
      await submitEdit(baseVersion);
      return;
    }
    setFormError(null);
    setFieldErrors({});
    if (!form.roaster_id.trim()) {
      setFieldErrors({ roaster_id: "Select or create a roaster." });
      return;
    }
    if (!form.name.trim()) {
      setFieldErrors({ name: "Bean name is required." });
      return;
    }
    const built = validateAndBuildOrigins();
    if (!built.ok) {
      setFormError(built.error);
      return;
    }
    const pending = noteDraft.trim();
    const tastingNotes =
      pending && !form.roaster_tasting_notes.some((n) => n.toLowerCase() === pending.toLowerCase())
        ? [...form.roaster_tasting_notes, pending]
        : form.roaster_tasting_notes;

    try {
      const created = await createBeanMutation.mutateAsync({
        roaster_id: form.roaster_id,
        name: form.name.trim(),
        status: form.status,
        roast_level: form.roast_level || null,
        roast_style: form.roast_style || null,
        processing_method: form.processing_method || null,
        varietal: trimOrNull(form.varietal),
        is_blend: form.is_blend,
        is_decaf: form.is_decaf,
        decaf_method: form.is_decaf ? trimOrNull(form.decaf_method) : null,
        roaster_tasting_notes: tastingNotes,
        origins: built.origins,
        description: trimOrNull(form.description),
        change_summary: trimOrNull(form.change_summary),
      });
      navigate(`/beans/${created.id}`);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 422) {
        setFieldErrors(err.fieldErrors());
        setFormError(err.message);
        return;
      }
      setFormError(err instanceof Error ? err.message : "Failed to create bean.");
    }
  }

  if (mode === "edit" && detailQuery.isLoading) {
    return <div className="detail-loading">Loading bean…</div>;
  }
  if (mode === "edit" && (detailQuery.isError || !detailQuery.data?.bean)) {
    return (
      <div className="catalog-page">
        <Link to="/beans" className="detail-back-link">
          ← Beans Library
        </Link>
        <Notice tone="error">{detailQuery.error?.message ?? "Bean not found."}</Notice>
      </div>
    );
  }

  const roasters = roastersQuery.data?.items ?? [];
  const backTo = mode === "edit" && beanId ? `/beans/${beanId}` : "/beans";
  const isBusy = createBeanMutation.isPending || updateBeanMutation.isPending;

  return (
    <div className="catalog-page">
      <header className="page-header">
        <Link to={backTo} className="detail-back-link">
          {mode === "edit" ? "← Back to bean" : "← Beans Library"}
        </Link>
        <p className="detail-eyebrow">Canonical facts · Specific roast</p>
        <h1 className="page-title">{mode === "create" ? "Add bean" : "Edit bean"}</h1>
      </header>

      <form className="catalog-form" noValidate onSubmit={(e) => void handleSubmit(e)}>
        {conflictLatest !== undefined ? (
          <Notice tone="error">
            <div className="private-note-conflict">
              <p>{formError}</p>
              <div className="detail-inline-confirm">
                <Button
                  type="button"
                  variant="secondary"
                  onClick={() => {
                    if (conflictLatest) {
                      setForm(fromBean(conflictLatest));
                      setBaseVersion(conflictLatest.version);
                    }
                    setConflictLatest(undefined);
                    setFormError(null);
                  }}
                >
                  Reload latest version
                </Button>
                <Button
                  type="button"
                  variant="primary"
                  loading={updateBeanMutation.isPending}
                  onClick={() => {
                    if (conflictLatest) {
                      setBaseVersion(conflictLatest.version);
                      setConflictLatest(undefined);
                      void submitEdit(conflictLatest.version);
                    }
                  }}
                >
                  Retry saving my edits
                </Button>
              </div>
            </div>
          </Notice>
        ) : formError ? (
          <Notice tone="error">{formError}</Notice>
        ) : null}

        <Card title="Identity & roaster">
          <div className="catalog-form-grid">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={roasterSelectId}>
                Roaster
              </label>
              <select
                id={roasterSelectId}
                className="ui-field__input"
                value={form.roaster_id}
                onChange={(e) => updateField("roaster_id", e.target.value)}
              >
                <option value="">Select a roaster…</option>
                {roasters.map((r) => (
                  <option key={r.id} value={r.id}>
                    {r.name}
                  </option>
                ))}
                {form.roaster_id && !roasters.some((r) => r.id === form.roaster_id) ? (
                  <option value={form.roaster_id}>Selected roaster ({form.roaster_id})</option>
                ) : null}
              </select>
              {fieldErrors.roaster_id ? (
                <span className="ui-field__error">{fieldErrors.roaster_id}</span>
              ) : null}
            </div>

            <TextField
              label="Bean / roast name"
              required
              maxLength={200}
              value={form.name}
              error={fieldErrors.name}
              onChange={(e) => updateField("name", e.target.value)}
            />
          </div>

          <div>
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setNewRoasterError(null);
                setShowNewRoaster((open) => !open);
              }}
            >
              {showNewRoaster ? "Cancel new roaster" : "+ New roaster"}
            </Button>
          </div>

          {showNewRoaster ? (
            <div className="inline-catalog-form">
              {newRoasterError ? <Notice tone="error">{newRoasterError}</Notice> : null}
              <div className="catalog-form-grid">
                <TextField
                  label="New roaster name"
                  value={newRoasterName}
                  onChange={(e) => setNewRoasterName(e.target.value)}
                />
                <TextField
                  label="City (optional)"
                  value={newRoasterCity}
                  onChange={(e) => setNewRoasterCity(e.target.value)}
                />
              </div>
              <div>
                <Button
                  type="button"
                  variant="secondary"
                  loading={createRoasterMutation.isPending}
                  onClick={() => void handleQuickCreateRoaster()}
                >
                  Create &amp; select roaster
                </Button>
              </div>
            </div>
          ) : null}
        </Card>

        <Card title="Roast specs & bag notes">
          <div className="catalog-form-grid">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={statusId}>
                Status
              </label>
              <select
                id={statusId}
                className="ui-field__input"
                value={form.status}
                onChange={(e) => updateField("status", e.target.value as BeanStatus)}
              >
                {BEAN_STATUS_OPTIONS.map((opt) => (
                  <option key={opt} value={opt}>
                    {BEAN_STATUS_LABELS[opt]}
                  </option>
                ))}
              </select>
            </div>
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={levelId}>
                Roast level
              </label>
              <select
                id={levelId}
                className="ui-field__input"
                value={form.roast_level}
                onChange={(e) => updateField("roast_level", e.target.value as RoastLevel | "")}
              >
                <option value="">Unspecified</option>
                {ROAST_LEVEL_OPTIONS.map((opt) => (
                  <option key={opt} value={opt}>
                    {ROAST_LEVEL_LABELS[opt]}
                  </option>
                ))}
              </select>
            </div>
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={styleId}>
                Roast style
              </label>
              <select
                id={styleId}
                className="ui-field__input"
                value={form.roast_style}
                onChange={(e) => updateField("roast_style", e.target.value as RoastStyle | "")}
              >
                <option value="">Unspecified</option>
                {ROAST_STYLE_OPTIONS.map((opt) => (
                  <option key={opt} value={opt}>
                    {ROAST_STYLE_LABELS[opt]}
                  </option>
                ))}
              </select>
            </div>
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={processId}>
                Processing method
              </label>
              <select
                id={processId}
                className="ui-field__input"
                value={form.processing_method}
                onChange={(e) =>
                  updateField("processing_method", e.target.value as ProcessingMethod | "")
                }
              >
                <option value="">Unspecified</option>
                {PROCESSING_METHOD_OPTIONS.map((opt) => (
                  <option key={opt} value={opt}>
                    {PROCESSING_METHOD_LABELS[opt]}
                  </option>
                ))}
              </select>
            </div>
            <TextField
              label="Varietal (optional)"
              placeholder="e.g. SL28, Pink Bourbon"
              value={form.varietal}
              onChange={(e) => updateField("varietal", e.target.value)}
            />
          </div>

          <div className="catalog-filter-row">
            <button
              type="button"
              className={`explore-chip${form.is_blend ? " explore-chip--active" : ""}`}
              aria-pressed={form.is_blend}
              onClick={() => updateField("is_blend", !form.is_blend)}
            >
              Blend
            </button>
            <button
              type="button"
              className={`explore-chip${form.is_decaf ? " explore-chip--active" : ""}`}
              aria-pressed={form.is_decaf}
              onClick={() => updateField("is_decaf", !form.is_decaf)}
            >
              Decaf
            </button>
          </div>

          {form.is_decaf ? (
            <TextField
              label="Decaf method (optional)"
              placeholder="e.g. EA Sugarcane, Swiss Water"
              value={form.decaf_method}
              onChange={(e) => updateField("decaf_method", e.target.value)}
            />
          ) : null}

          <div className="ui-field">
            <label className="ui-field__label" htmlFor={noteInputId}>
              Roaster tasting notes (printed on bag)
            </label>
            <div className="explore-search-row">
              <input
                id={noteInputId}
                type="text"
                className="ui-field__input explore-search-input"
                placeholder="e.g. Bergamot, Peach (Enter to add)"
                value={noteDraft}
                onChange={(e) => setNoteDraft(e.target.value)}
                onKeyDown={handleNoteKeyDown}
              />
              <Button type="button" variant="secondary" onClick={addTastingNote}>
                Add note
              </Button>
            </div>
            {form.roaster_tasting_notes.length > 0 ? (
              <div className="detail-chip-list">
                {form.roaster_tasting_notes.map((tag) => (
                  <button
                    key={tag}
                    type="button"
                    className="explore-chip explore-chip--active"
                    aria-label={`Remove ${tag}`}
                    onClick={() =>
                      updateField(
                        "roaster_tasting_notes",
                        form.roaster_tasting_notes.filter((t) => t !== tag),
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
            <label className="ui-field__label" htmlFor={descId}>
              Description (optional)
            </label>
            <textarea
              id={descId}
              className="ui-field__input detail-textarea"
              rows={3}
              value={form.description}
              onChange={(e) => updateField("description", e.target.value)}
            />
          </div>
        </Card>

        <Card
          title="Origins"
          description="Add one origin for single-origin lots or multiple rows with percentages for blends."
        >
          {form.origins.map((origin, idx) => (
            <div key={idx} className="inline-catalog-form">
              <div className="row-between">
                <span className="detail-eyebrow">Origin #{idx + 1}</span>
                <Button
                  type="button"
                  variant="ghost"
                  onClick={() =>
                    updateField(
                      "origins",
                      form.origins.filter((_, i) => i !== idx),
                    )
                  }
                >
                  Remove origin
                </Button>
              </div>
              <div className="catalog-form-grid">
                <TextField
                  label="Country"
                  required
                  placeholder="Ethiopia"
                  value={origin.country}
                  onChange={(e) => updateOrigin(idx, { country: e.target.value })}
                />
                <TextField
                  label="Region (optional)"
                  placeholder="Gedeb"
                  value={origin.region}
                  onChange={(e) => updateOrigin(idx, { region: e.target.value })}
                />
                <TextField
                  label="Farm / Producer (optional)"
                  value={origin.farm_or_producer}
                  onChange={(e) => updateOrigin(idx, { farm_or_producer: e.target.value })}
                />
                <TextField
                  label="Blend percentage (1–100)"
                  type="number"
                  min="1"
                  max="100"
                  value={origin.percentage}
                  onChange={(e) => updateOrigin(idx, { percentage: e.target.value })}
                />
                <TextField
                  label="Min elevation (m)"
                  type="number"
                  min="0"
                  value={origin.elevation_meters_min}
                  onChange={(e) => updateOrigin(idx, { elevation_meters_min: e.target.value })}
                />
                <TextField
                  label="Max elevation (m)"
                  type="number"
                  min="0"
                  value={origin.elevation_meters_max}
                  onChange={(e) => updateOrigin(idx, { elevation_meters_max: e.target.value })}
                />
              </div>
            </div>
          ))}
          <div>
            <Button
              type="button"
              variant="secondary"
              onClick={() => updateField("origins", [...form.origins, emptyOrigin()])}
            >
              Add origin
            </Button>
          </div>
        </Card>

        {mode === "edit" ? (
          <TextField
            label="Change summary (optional)"
            placeholder="What changed?"
            value={form.change_summary}
            onChange={(e) => updateField("change_summary", e.target.value)}
          />
        ) : null}

        <div className="review-form__actions">
          <Button type="submit" loading={isBusy}>
            {mode === "create" ? "Create bean" : "Save changes"}
          </Button>
          <Link to={backTo} className="ui-button ui-button--ghost">
            Cancel
          </Link>
        </div>
      </form>
    </div>
  );
}
