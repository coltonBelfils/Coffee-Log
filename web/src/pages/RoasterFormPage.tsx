import { useEffect, useId, useRef, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { ApiProblemError, type Roaster } from "../api/client";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";
import {
  useCreateRoasterMutation,
  useRoasterDetailQuery,
  useUpdateRoasterMutation,
} from "../state/catalog";
import "./BeansLibraryPage.css";
import "./ShopDetailPage.css";

export interface RoasterFormPageProps {
  mode: "create" | "edit";
}

interface RoasterFormState {
  name: string;
  city: string;
  region: string;
  country_code: string;
  website_url: string;
  description: string;
  change_summary: string;
}

function emptyState(): RoasterFormState {
  return {
    name: "",
    city: "",
    region: "",
    country_code: "",
    website_url: "",
    description: "",
    change_summary: "",
  };
}

function fromRoaster(r: Roaster): RoasterFormState {
  return {
    name: r.name,
    city: r.city ?? "",
    region: r.region ?? "",
    country_code: r.country_code ?? "",
    website_url: r.website_url ?? "",
    description: r.description ?? "",
    change_summary: "",
  };
}

function trimOrNull(s: string): string | null {
  const t = s.trim();
  return t.length > 0 ? t : null;
}

export function RoasterFormPage({ mode }: RoasterFormPageProps) {
  const navigate = useNavigate();
  const { roasterId } = useParams<{ roasterId: string }>();
  const descId = useId();

  const detailQuery = useRoasterDetailQuery(mode === "edit" ? roasterId : undefined);
  const createMutation = useCreateRoasterMutation();
  const updateMutation = useUpdateRoasterMutation(roasterId ?? "");

  const [form, setForm] = useState<RoasterFormState>(emptyState);
  const [baseVersion, setBaseVersion] = useState(1);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [formError, setFormError] = useState<string | null>(null);
  const [conflictLatest, setConflictLatest] = useState<Roaster | null | undefined>(undefined);
  const initializedRef = useRef<string | null>(null);

  useEffect(() => {
    if (mode !== "edit" || !roasterId || !detailQuery.data?.roaster) {
      return;
    }
    if (initializedRef.current === roasterId) {
      return;
    }
    initializedRef.current = roasterId;
    setForm(fromRoaster(detailQuery.data.roaster));
    setBaseVersion(detailQuery.data.roaster.version);
  }, [mode, roasterId, detailQuery.data]);

  function updateField<K extends keyof RoasterFormState>(key: K, value: RoasterFormState[K]) {
    setForm((prev) => ({ ...prev, [key]: value }));
    setFieldErrors((prev) => {
      if (!(key in prev)) {
        return prev;
      }
      const next = { ...prev };
      delete next[key];
      return next;
    });
  }

  async function submitEdit(versionToUse: number) {
    setFormError(null);
    setFieldErrors({});
    if (!form.name.trim()) {
      setFieldErrors({ name: "Roaster name is required." });
      return;
    }
    try {
      const updated = await updateMutation.mutateAsync({
        version: versionToUse,
        name: form.name.trim(),
        city: trimOrNull(form.city),
        region: trimOrNull(form.region),
        country_code: trimOrNull(form.country_code)?.toUpperCase() ?? null,
        website_url: trimOrNull(form.website_url),
        description: trimOrNull(form.description),
        change_summary: trimOrNull(form.change_summary),
      });
      navigate(`/roasters/${updated.id}`);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 409) {
        const refetched = await detailQuery.refetch();
        setConflictLatest(refetched.data?.roaster ?? null);
        setFormError("This roaster was updated elsewhere. Your draft is preserved.");
        return;
      }
      if (err instanceof ApiProblemError && err.status === 422) {
        setFieldErrors(err.fieldErrors());
        setFormError(err.message);
        return;
      }
      setFormError(err instanceof Error ? err.message : "Failed to save roaster.");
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
    if (!form.name.trim()) {
      setFieldErrors({ name: "Roaster name is required." });
      return;
    }
    try {
      const created = await createMutation.mutateAsync({
        name: form.name.trim(),
        city: trimOrNull(form.city),
        region: trimOrNull(form.region),
        country_code: trimOrNull(form.country_code)?.toUpperCase() ?? null,
        website_url: trimOrNull(form.website_url),
        description: trimOrNull(form.description),
        change_summary: trimOrNull(form.change_summary),
      });
      navigate(`/roasters/${created.id}`);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 422) {
        setFieldErrors(err.fieldErrors());
        setFormError(err.message);
        return;
      }
      setFormError(err instanceof Error ? err.message : "Failed to create roaster.");
    }
  }

  if (mode === "edit" && detailQuery.isLoading) {
    return <div className="detail-loading">Loading roaster…</div>;
  }
  if (mode === "edit" && (detailQuery.isError || !detailQuery.data?.roaster)) {
    return (
      <div className="catalog-page">
        <Link to="/roasters" className="detail-back-link">
          ← Roasters
        </Link>
        <Notice tone="error">{detailQuery.error?.message ?? "Roaster not found."}</Notice>
      </div>
    );
  }

  const backTo = mode === "edit" && roasterId ? `/roasters/${roasterId}` : "/roasters";
  const isBusy = createMutation.isPending || updateMutation.isPending;

  return (
    <div className="catalog-page">
      <header className="page-header">
        <Link to={backTo} className="detail-back-link">
          {mode === "edit" ? "← Back to roaster" : "← Roasters"}
        </Link>
        <p className="detail-eyebrow">Canonical facts · Shared catalog</p>
        <h1 className="page-title">{mode === "create" ? "Add roaster" : "Edit roaster"}</h1>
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
                      setForm(fromRoaster(conflictLatest));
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
                  loading={updateMutation.isPending}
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

        <Card title="Roaster details">
          <div className="catalog-form-grid">
            <TextField
              label="Roaster name"
              required
              maxLength={200}
              value={form.name}
              error={fieldErrors.name}
              onChange={(e) => updateField("name", e.target.value)}
            />
            <TextField
              label="Website (optional)"
              type="url"
              placeholder="https://example.com"
              value={form.website_url}
              error={fieldErrors.website_url}
              onChange={(e) => updateField("website_url", e.target.value)}
            />
            <TextField
              label="City (optional)"
              value={form.city}
              onChange={(e) => updateField("city", e.target.value)}
            />
            <TextField
              label="Region / State (optional)"
              value={form.region}
              onChange={(e) => updateField("region", e.target.value)}
            />
            <TextField
              label="Country code (optional)"
              maxLength={3}
              placeholder="US"
              value={form.country_code}
              onChange={(e) => updateField("country_code", e.target.value.toUpperCase())}
            />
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

          {mode === "edit" ? (
            <TextField
              label="Change summary (optional)"
              placeholder="What changed?"
              value={form.change_summary}
              onChange={(e) => updateField("change_summary", e.target.value)}
            />
          ) : null}
        </Card>

        <div className="review-form__actions">
          <Button type="submit" loading={isBusy}>
            {mode === "create" ? "Create roaster" : "Save changes"}
          </Button>
          <Link to={backTo} className="ui-button ui-button--ghost">
            Cancel
          </Link>
        </div>
      </form>
    </div>
  );
}
