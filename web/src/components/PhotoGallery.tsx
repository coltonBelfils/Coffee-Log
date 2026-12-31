import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from "react";
import type { Photo, PhotoCategory, PhotoTargetType, User, Visibility } from "../api/client";
import {
  MAX_PHOTO_BYTES,
  PHOTO_CATEGORY_LABELS,
  SHOP_PHOTO_CATEGORIES,
  shopKeys,
  useDeleteTargetPhotoMutation,
  useUploadTargetPhotoMutation,
} from "../state/shops";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";
import { TextField } from "./ui/TextField";

export interface PhotoGalleryProps {
  /** Backwards-compatible Shop shorthand props */
  shopId?: string;
  shopName?: string;
  /** Generalized target props for roaster/bean/menu_item reuse */
  targetType?: PhotoTargetType;
  targetId?: string;
  targetName?: string;
  categories?: readonly PhotoCategory[];
  defaultCategory?: PhotoCategory;
  invalidateKeys?: readonly (readonly unknown[])[];
  photos: Photo[];
  currentUser: User | null | undefined;
  isMultiUser: boolean;
}

export function PhotoGallery({
  shopId,
  shopName,
  targetType = "shop",
  targetId,
  targetName,
  categories = SHOP_PHOTO_CATEGORIES,
  defaultCategory,
  invalidateKeys,
  photos,
  currentUser,
  isMultiUser,
}: PhotoGalleryProps) {
  const effectiveTargetId = targetId ?? shopId ?? "";
  const effectiveTargetName = targetName ?? shopName ?? "Item";
  const effectiveInvalidateKeys = useMemo<readonly (readonly unknown[])[]>(() => {
    if (invalidateKeys && invalidateKeys.length > 0) {
      return invalidateKeys;
    }
    return targetType === "shop" && effectiveTargetId ? [shopKeys.detail(effectiveTargetId)] : [];
  }, [invalidateKeys, targetType, effectiveTargetId]);

  const fileInputId = useId();
  const categorySelectId = useId();
  const headingId = useId();
  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const closeButtonRef = useRef<HTMLButtonElement | null>(null);
  const lastTriggerRef = useRef<HTMLButtonElement | null>(null);

  const uploadMutation = useUploadTargetPhotoMutation(
    targetType,
    effectiveTargetId,
    effectiveInvalidateKeys,
  );
  const deleteMutation = useDeleteTargetPhotoMutation(effectiveInvalidateKeys);

  const initialCategory = defaultCategory ?? categories[0] ?? "exterior";
  const [showUploadForm, setShowUploadForm] = useState(false);
  const [selectedFile, setSelectedFile] = useState<File | null>(null);
  const [category, setCategory] = useState<PhotoCategory>(initialCategory);
  const [caption, setCaption] = useState("");
  const [visibility, setVisibility] = useState<Visibility>("public");
  const [uploadError, setUploadError] = useState<string | null>(null);
  const [galleryNotice, setGalleryNotice] = useState<{
    tone: "success" | "info" | "error";
    text: string;
  } | null>(null);

  const [activeCategory, setActiveCategory] = useState<"all" | PhotoCategory>("all");
  const [lightboxPhoto, setLightboxPhoto] = useState<Photo | null>(null);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);

  const categoryCounts = useMemo(() => {
    const counts = new Map<PhotoCategory, number>();
    for (const photo of photos) {
      counts.set(photo.category, (counts.get(photo.category) ?? 0) + 1);
    }
    return categories
      .filter((cat) => (counts.get(cat) ?? 0) > 0)
      .map((cat) => ({
        category: cat,
        label: PHOTO_CATEGORY_LABELS[cat],
        count: counts.get(cat) ?? 0,
      }));
  }, [photos, categories]);

  useEffect(() => {
    if (
      activeCategory !== "all" &&
      !categoryCounts.some((entry) => entry.category === activeCategory)
    ) {
      setActiveCategory("all");
    }
  }, [activeCategory, categoryCounts]);

  const filteredPhotos = useMemo(() => {
    if (activeCategory === "all") {
      return photos;
    }
    return photos.filter((photo) => photo.category === activeCategory);
  }, [photos, activeCategory]);

  const lightboxIndex = useMemo(() => {
    if (!lightboxPhoto) {
      return -1;
    }
    return filteredPhotos.findIndex((p) => p.id === lightboxPhoto.id);
  }, [filteredPhotos, lightboxPhoto]);

  function openLightbox(photo: Photo, trigger: HTMLButtonElement) {
    lastTriggerRef.current = trigger;
    setLightboxPhoto(photo);
  }

  function closeLightbox() {
    setLightboxPhoto(null);
    const trigger = lastTriggerRef.current;
    lastTriggerRef.current = null;
    if (trigger) {
      window.setTimeout(() => trigger.focus(), 0);
    }
  }

  function stepLightbox(delta: -1 | 1) {
    if (filteredPhotos.length < 2 || lightboxIndex < 0) {
      return;
    }
    const nextIndex = (lightboxIndex + delta + filteredPhotos.length) % filteredPhotos.length;
    setLightboxPhoto(filteredPhotos[nextIndex] ?? null);
  }

  useEffect(() => {
    if (!lightboxPhoto) {
      return;
    }
    closeButtonRef.current?.focus();
    function handleKeyDown(e: KeyboardEvent) {
      if (e.key === "Escape") {
        closeLightbox();
      } else if (e.key === "ArrowLeft") {
        stepLightbox(-1);
      } else if (e.key === "ArrowRight") {
        stepLightbox(1);
      }
    }
    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [lightboxPhoto, lightboxIndex, filteredPhotos]);

  function canDeletePhoto(photo: Photo): boolean {
    if (!currentUser) {
      return false;
    }
    return currentUser.id === photo.uploaded_by || currentUser.role === "admin";
  }

  function resetUploadForm() {
    setSelectedFile(null);
    setCaption("");
    setVisibility("public");
    setUploadError(null);
    if (fileInputRef.current) {
      fileInputRef.current.value = "";
    }
  }

  function handleToggleUpload() {
    setGalleryNotice(null);
    setUploadError(null);
    setShowUploadForm((prev) => {
      if (prev) {
        resetUploadForm();
      }
      return !prev;
    });
  }

  function handleUploadSubmit(e: FormEvent) {
    e.preventDefault();
    setUploadError(null);
    setGalleryNotice(null);

    if (!selectedFile) {
      setUploadError("Please select a photo file to upload.");
      return;
    }
    if (selectedFile.size > MAX_PHOTO_BYTES) {
      setUploadError("Photo file must be 15 MB or smaller.");
      return;
    }

    const uploadedCategory = category;
    uploadMutation.mutate(
      {
        file: selectedFile,
        category: uploadedCategory,
        caption,
        visibility: isMultiUser ? visibility : "public",
      },
      {
        onSuccess: () => {
          resetUploadForm();
          setShowUploadForm(false);
          if (activeCategory !== "all" && activeCategory !== uploadedCategory) {
            setActiveCategory("all");
          }
          setGalleryNotice({ tone: "success", text: "Photo uploaded." });
        },
        onError: (err) => {
          setUploadError(err.message);
        },
      },
    );
  }

  function handleDeleteConfirm(photoId: string) {
    setGalleryNotice(null);
    deleteMutation.mutate(
      { photoId },
      {
        onSuccess: () => {
          setConfirmDeleteId(null);
          if (lightboxPhoto?.id === photoId) {
            setLightboxPhoto(null);
          }
          setGalleryNotice({ tone: "info", text: "Photo deleted." });
        },
        onError: (err) => {
          setGalleryNotice({ tone: "error", text: err.message });
        },
      },
    );
  }

  return (
    <section className="detail-section detail-section--photos" aria-labelledby={headingId}>
      <header className="detail-section__header">
        <div>
          <p className="detail-eyebrow">Visual catalog</p>
          <h2 id={headingId} className="detail-section__title">
            Photos
            {photos.length > 0 ? <span className="detail-count-badge">{photos.length}</span> : null}
          </h2>
        </div>
        <Button variant={showUploadForm ? "ghost" : "secondary"} onClick={handleToggleUpload}>
          {showUploadForm ? "Cancel upload" : "Add photo"}
        </Button>
      </header>

      {galleryNotice ? <Notice tone={galleryNotice.tone}>{galleryNotice.text}</Notice> : null}

      {showUploadForm ? (
        <form className="photo-upload-form" onSubmit={handleUploadSubmit}>
          {uploadError ? <Notice tone="error">{uploadError}</Notice> : null}

          <div className="ui-field">
            <label className="ui-field__label" htmlFor={fileInputId}>
              Photo file
            </label>
            <input
              ref={fileInputRef}
              id={fileInputId}
              className="ui-field__input photo-upload-file"
              type="file"
              accept="image/jpeg,image/png,image/gif"
              onChange={(e) => {
                setSelectedFile(e.target.files?.[0] ?? null);
                setUploadError(null);
              }}
            />
            <span className="ui-field__hint">JPEG, PNG, or GIF up to 15 MB.</span>
          </div>

          <div className="photo-upload-row">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={categorySelectId}>
                Category
              </label>
              <select
                id={categorySelectId}
                className="ui-field__input"
                value={category}
                onChange={(e) => setCategory(e.target.value as PhotoCategory)}
              >
                {categories.map((cat) => (
                  <option key={cat} value={cat}>
                    {PHOTO_CATEGORY_LABELS[cat]}
                  </option>
                ))}
              </select>
            </div>

            <TextField
              label="Caption (optional)"
              placeholder="e.g. Pour-over bar at morning light"
              value={caption}
              onChange={(e) => setCaption(e.target.value)}
            />
          </div>

          {isMultiUser ? (
            <div className="ui-rating" role="group" aria-label="Photo visibility">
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
            <Button type="submit" loading={uploadMutation.isPending}>
              Upload photo
            </Button>
          </div>
        </form>
      ) : null}

      {photos.length > 0 ? (
        <>
          <div className="photo-filter-bar" role="group" aria-label="Filter photos by category">
            <button
              type="button"
              className={`explore-chip${activeCategory === "all" ? " explore-chip--active" : ""}`}
              aria-pressed={activeCategory === "all"}
              onClick={() => setActiveCategory("all")}
            >
              All ({photos.length})
            </button>
            {categoryCounts.map((entry) => (
              <button
                key={entry.category}
                type="button"
                className={`explore-chip${
                  activeCategory === entry.category ? " explore-chip--active" : ""
                }`}
                aria-pressed={activeCategory === entry.category}
                onClick={() => setActiveCategory(entry.category)}
              >
                {entry.label} ({entry.count})
              </button>
            ))}
          </div>

          <div className="photo-grid">
            {filteredPhotos.map((photo) => {
              const catLabel = PHOTO_CATEGORY_LABELS[photo.category];
              const altText = photo.caption?.trim() || `${effectiveTargetName} — ${catLabel}`;
              const deletable = canDeletePhoto(photo);
              const confirming = confirmDeleteId === photo.id;

              return (
                <article key={photo.id} className="photo-card">
                  <button
                    type="button"
                    className="photo-card__thumb-button"
                    aria-label={`View ${altText}`}
                    onClick={(e) => openLightbox(photo, e.currentTarget)}
                  >
                    <img
                      src={photo.thumb_url}
                      alt={altText}
                      className="photo-card__thumb"
                      loading="lazy"
                    />
                  </button>
                  <div className="photo-card__meta">
                    <div className="photo-card__chips">
                      <span className="shop-fact-chip">{catLabel}</span>
                      {photo.visibility === "private" ? (
                        <span className="shop-pill shop-pill--neutral">Private</span>
                      ) : null}
                    </div>
                    {photo.caption?.trim() ? (
                      <p className="photo-card__caption">{photo.caption.trim()}</p>
                    ) : null}
                    {deletable ? (
                      <div className="photo-card__actions">
                        {confirming ? (
                          <div className="detail-inline-confirm">
                            <Button
                              variant="destructive"
                              loading={deleteMutation.isPending}
                              onClick={() => handleDeleteConfirm(photo.id)}
                            >
                              Confirm delete
                            </Button>
                            <Button
                              variant="ghost"
                              disabled={deleteMutation.isPending}
                              onClick={() => setConfirmDeleteId(null)}
                            >
                              Cancel
                            </Button>
                          </div>
                        ) : (
                          <Button
                            variant="ghost"
                            onClick={() => setConfirmDeleteId(photo.id)}
                          >
                            Delete
                          </Button>
                        )}
                      </div>
                    ) : null}
                  </div>
                </article>
              );
            })}
          </div>
        </>
      ) : (
        <p className="detail-muted">
          No photos yet. Upload exterior, interior, seating, menu, or drink shots.
        </p>
      )}

      {lightboxPhoto ? (
        <div
          className="photo-lightbox"
          role="dialog"
          aria-modal="true"
          aria-label="Photo preview"
          onClick={closeLightbox}
        >
          <div className="photo-lightbox__dialog" onClick={(e) => e.stopPropagation()}>
            <div className="photo-lightbox__header">
              <div className="photo-card__chips">
                <span className="shop-fact-chip">
                  {PHOTO_CATEGORY_LABELS[lightboxPhoto.category]}
                </span>
                {lightboxPhoto.visibility === "private" ? (
                  <span className="shop-pill shop-pill--neutral">Private</span>
                ) : null}
                {filteredPhotos.length > 1 && lightboxIndex >= 0 ? (
                  <span className="photo-lightbox__counter">
                    {lightboxIndex + 1} / {filteredPhotos.length}
                  </span>
                ) : null}
              </div>
              <div className="photo-lightbox__nav">
                {filteredPhotos.length > 1 ? (
                  <>
                    <Button variant="ghost" onClick={() => stepLightbox(-1)}>
                      Previous
                    </Button>
                    <Button variant="ghost" onClick={() => stepLightbox(1)}>
                      Next
                    </Button>
                  </>
                ) : null}
                <Button
                  ref={closeButtonRef}
                  variant="secondary"
                  onClick={closeLightbox}
                >
                  Close
                </Button>
              </div>
            </div>
            <img
              src={lightboxPhoto.url}
              alt={
                lightboxPhoto.caption?.trim() ||
                `${effectiveTargetName} — ${PHOTO_CATEGORY_LABELS[lightboxPhoto.category]}`
              }
              className="photo-lightbox__image"
            />
            <div className="photo-lightbox__footer">
              {lightboxPhoto.caption?.trim() ? (
                <p className="photo-lightbox__caption">{lightboxPhoto.caption.trim()}</p>
              ) : null}
              <p className="detail-muted">
                {[
                  lightboxPhoto.width && lightboxPhoto.height
                    ? `${lightboxPhoto.width} × ${lightboxPhoto.height}`
                    : null,
                  new Date(lightboxPhoto.created_at).toLocaleDateString(),
                ]
                  .filter(Boolean)
                  .join(" · ")}
              </p>
            </div>
          </div>
        </div>
      ) : null}
    </section>
  );
}
