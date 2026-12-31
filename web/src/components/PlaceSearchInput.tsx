import { useEffect, useId, useRef, useState, type KeyboardEvent } from "react";
import {
  ApiProblemError,
  type PlaceCandidate,
  type PlaceDetail,
  type PlaceProvider,
} from "../api/client";
import {
  getExternalPlaceDetail,
  PLACE_PROVIDER_LABELS,
  searchExternalPlaces,
} from "../state/shops";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";

export interface PlaceSearchInputProps {
  onSelect: (detail: PlaceDetail) => void;
  biasLat?: number | null;
  biasLng?: number | null;
  defaultProvider?: PlaceProvider;
}

const SHORT_PROVIDER_LABELS: Record<PlaceProvider, string> = {
  nominatim: "OpenStreetMap",
  google_places: "Google Places",
};

function formatCandidateSubtitle(candidate: PlaceCandidate): string | null {
  if (candidate.formatted_address?.trim()) {
    return candidate.formatted_address.trim();
  }
  if (typeof candidate.lat === "number" && typeof candidate.lng === "number") {
    return `${candidate.lat.toFixed(5)}, ${candidate.lng.toFixed(5)}`;
  }
  return null;
}

export function PlaceSearchInput({
  onSelect,
  biasLat,
  biasLng,
  defaultProvider = "nominatim",
}: PlaceSearchInputProps) {
  const inputId = useId();
  const statusId = useId();

  const [provider, setProvider] = useState<PlaceProvider>(defaultProvider);
  const [query, setQuery] = useState("");
  const [candidates, setCandidates] = useState<PlaceCandidate[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [hasSearched, setHasSearched] = useState(false);
  const [searchError, setSearchError] = useState<Error | null>(null);
  const [hintError, setHintError] = useState<string | null>(null);
  const [loadingCandidateId, setLoadingCandidateId] = useState<string | null>(null);
  const [detailError, setDetailError] = useState<Error | null>(null);
  const [importedMessage, setImportedMessage] = useState<string | null>(null);

  const searchReqRef = useRef(0);
  const detailReqRef = useRef(0);
  const suppressNextDebounceRef = useRef(false);
  const biasRef = useRef<{ lat?: number | null; lng?: number | null }>({
    lat: biasLat,
    lng: biasLng,
  });
  biasRef.current = { lat: biasLat, lng: biasLng };

  async function executeSearch(rawQuery: string, targetProvider: PlaceProvider) {
    const trimmed = rawQuery.trim();
    if (trimmed.length < 2) {
      return;
    }

    const reqId = ++searchReqRef.current;
    setIsSearching(true);
    setSearchError(null);
    setHintError(null);
    setDetailError(null);

    try {
      const bias = biasRef.current;
      const items = await searchExternalPlaces({
        q: trimmed,
        provider: targetProvider,
        lat: typeof bias.lat === "number" ? bias.lat : undefined,
        lng: typeof bias.lng === "number" ? bias.lng : undefined,
      });
      if (reqId !== searchReqRef.current) {
        return;
      }
      setCandidates(items);
      setHasSearched(true);
    } catch (err) {
      if (reqId !== searchReqRef.current) {
        return;
      }
      setCandidates([]);
      setHasSearched(true);
      setSearchError(err instanceof Error ? err : new Error("Place search failed."));
    } finally {
      if (reqId === searchReqRef.current) {
        setIsSearching(false);
      }
    }
  }

  useEffect(() => {
    const trimmed = query.trim();
    if (suppressNextDebounceRef.current) {
      suppressNextDebounceRef.current = false;
      return;
    }
    if (trimmed.length < 2) {
      searchReqRef.current += 1;
      setCandidates([]);
      setHasSearched(false);
      setSearchError(null);
      setIsSearching(false);
      return;
    }

    const timer = window.setTimeout(() => {
      void executeSearch(trimmed, provider);
    }, 300);

    return () => window.clearTimeout(timer);
  }, [query, provider]);

  function handleProviderChange(nextProvider: PlaceProvider) {
    if (nextProvider === provider) {
      return;
    }
    setProvider(nextProvider);
    setCandidates([]);
    setHasSearched(false);
    setSearchError(null);
    setDetailError(null);
    setHintError(null);
    setImportedMessage(null);
    if (query.trim().length >= 2) {
      suppressNextDebounceRef.current = true;
      void executeSearch(query, nextProvider);
    } else {
      searchReqRef.current += 1;
      setIsSearching(false);
    }
  }

  function handleExplicitSearch() {
    const trimmed = query.trim();
    if (trimmed.length < 2) {
      searchReqRef.current += 1;
      setCandidates([]);
      setHasSearched(false);
      setSearchError(null);
      setHintError("Enter at least 2 characters to search.");
      return;
    }
    suppressNextDebounceRef.current = true;
    void executeSearch(trimmed, provider);
  }

  function handleKeyDown(e: KeyboardEvent<HTMLInputElement>) {
    if (e.key === "Enter") {
      e.preventDefault();
      handleExplicitSearch();
    }
  }

  function handleClear() {
    searchReqRef.current += 1;
    detailReqRef.current += 1;
    suppressNextDebounceRef.current = false;
    setQuery("");
    setCandidates([]);
    setHasSearched(false);
    setSearchError(null);
    setHintError(null);
    setDetailError(null);
    setLoadingCandidateId(null);
    setIsSearching(false);
  }

  async function handleSelectCandidate(candidate: PlaceCandidate) {
    const reqId = ++detailReqRef.current;
    setLoadingCandidateId(candidate.external_id);
    setDetailError(null);
    setImportedMessage(null);

    try {
      const detail = await getExternalPlaceDetail(candidate.provider, candidate.external_id);
      if (reqId !== detailReqRef.current) {
        return;
      }
      onSelect(detail);
      setCandidates([]);
      setHasSearched(false);
      setImportedMessage(`Imported ${detail.name} from ${PLACE_PROVIDER_LABELS[detail.provider]}`);
    } catch (err) {
      if (reqId !== detailReqRef.current) {
        return;
      }
      setDetailError(err instanceof Error ? err : new Error("Failed to load place details."));
    } finally {
      if (reqId === detailReqRef.current) {
        setLoadingCandidateId(null);
      }
    }
  }

  const isGoogleUnconfigured =
    searchError instanceof ApiProblemError &&
    searchError.status === 503 &&
    provider === "google_places";

  return (
    <div className="place-search">
      <div className="place-search__top">
        <div className="ui-rating" role="group" aria-label="Place lookup provider">
          <div className="ui-segmented">
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={provider === "nominatim"}
              onClick={() => handleProviderChange("nominatim")}
            >
              {SHORT_PROVIDER_LABELS.nominatim}
            </button>
            <button
              type="button"
              className="ui-segmented__option"
              aria-pressed={provider === "google_places"}
              onClick={() => handleProviderChange("google_places")}
            >
              {SHORT_PROVIDER_LABELS.google_places}
            </button>
          </div>
        </div>
      </div>

      <div className="place-search__row">
        <div className="ui-field place-search__input-field">
          <label className="ui-field__label" htmlFor={inputId}>
            Search for a place
          </label>
          <input
            id={inputId}
            type="search"
            className="ui-field__input"
            placeholder="Search by coffee shop name and city"
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              setHintError(null);
              setImportedMessage(null);
            }}
            onKeyDown={handleKeyDown}
            aria-describedby={hintError ? statusId : undefined}
            autoComplete="off"
          />
        </div>
        <div className="place-search__actions">
          <Button
            type="button"
            variant="secondary"
            loading={isSearching}
            onClick={handleExplicitSearch}
          >
            Search
          </Button>
          {query.length > 0 ? (
            <Button type="button" variant="ghost" onClick={handleClear}>
              Clear
            </Button>
          ) : null}
        </div>
      </div>

      {hintError ? (
        <p id={statusId} className="ui-field__error" role="alert">
          {hintError}
        </p>
      ) : null}

      {isGoogleUnconfigured ? (
        <Notice tone="info">
          <div className="place-search__fallback">
            <span>
              Google Places is not configured on this server (missing API key). You can switch to
              OpenStreetMap or enter shop details manually.
            </span>
            <Button
              type="button"
              variant="secondary"
              onClick={() => handleProviderChange("nominatim")}
            >
              Switch to OpenStreetMap
            </Button>
          </div>
        </Notice>
      ) : searchError ? (
        <Notice tone="error">{searchError.message}</Notice>
      ) : null}

      {detailError ? <Notice tone="error">{detailError.message}</Notice> : null}

      {importedMessage ? (
        <p className="place-search__status" role="status">
          {importedMessage}
        </p>
      ) : null}

      {candidates.length > 0 ? (
        <div className="place-search__results" role="listbox" aria-label="Place search results">
          {candidates.map((candidate) => {
            const subtitle = formatCandidateSubtitle(candidate);
            const isLoadingItem = loadingCandidateId === candidate.external_id;
            return (
              <button
                key={`${candidate.provider}:${candidate.external_id}`}
                type="button"
                role="option"
                aria-selected={false}
                className="place-search__option"
                disabled={loadingCandidateId !== null}
                onClick={() => void handleSelectCandidate(candidate)}
              >
                <div className="place-search__option-main">
                  <span className="place-search__option-name">{candidate.name}</span>
                  {subtitle ? (
                    <span className="place-search__option-address">{subtitle}</span>
                  ) : null}
                </div>
                <span className="place-search__option-meta">
                  {isLoadingItem
                    ? "Importing…"
                    : SHORT_PROVIDER_LABELS[candidate.provider]}
                </span>
              </button>
            );
          })}
        </div>
      ) : hasSearched && !isSearching && !searchError ? (
        <p className="shop-form-muted">
          No matching places found in {PLACE_PROVIDER_LABELS[provider]}. Try adding a city name,
          switching providers, or entering details manually.
        </p>
      ) : null}
    </div>
  );
}
