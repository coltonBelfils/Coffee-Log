import { Link } from "react-router-dom";
import type { Roaster, Shop } from "../api/client";
import {
  formatHoursInterval,
  formatOpenStatus,
  getCurrentDayInTimezone,
  groupWeeklyHours,
  STAY_FORMAT_DESCRIPTIONS,
  STAY_FORMAT_LABELS,
} from "../state/shops";
import { RevisionHistoryPanel } from "./RevisionHistoryPanel";

export interface ShopFactsSectionProps {
  shop: Shop;
  roaster?: Roaster | null;
  isMultiUser?: boolean;
}

const OUTLET_LABELS: Record<string, string> = {
  none: "None",
  limited: "Limited",
  plentiful: "Plentiful",
  unknown: "Unknown",
};

const LAPTOP_LABELS: Record<string, string> = {
  welcomed: "Welcomed",
  zones_only: "Designated zones only",
  weekdays_only: "Weekdays only",
  discouraged: "Discouraged",
  unknown: "Unknown",
};

function safeHttpUrl(raw: string | null | undefined): string | null {
  if (!raw) {
    return null;
  }
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  try {
    const parsed = new URL(trimmed);
    if (parsed.protocol === "http:" || parsed.protocol === "https:") {
      return parsed.toString();
    }
    return null;
  } catch {
    return null;
  }
}

function displayUrlHost(url: string): string {
  try {
    const parsed = new URL(url);
    return parsed.host.replace(/^www\./, "") + (parsed.pathname !== "/" ? parsed.pathname : "");
  } catch {
    return url;
  }
}

function normalizeInstagramHandle(raw: string | null | undefined): string | null {
  if (!raw) {
    return null;
  }
  const cleaned = raw.trim().replace(/^@+/, "");
  return cleaned.length > 0 ? cleaned : null;
}

function humanizeKey(key: string): string {
  const spaced = key.replace(/[_-]+/g, " ").trim();
  if (!spaced) {
    return key;
  }
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

function formatAddressLines(shop: Shop): string[] {
  const lines: string[] = [];
  if (shop.address_line1?.trim()) {
    lines.push(shop.address_line1.trim());
  }
  if (shop.address_line2?.trim()) {
    lines.push(shop.address_line2.trim());
  }
  const cityRegion = [shop.city?.trim(), shop.region?.trim()].filter(Boolean).join(", ");
  const postal = shop.postal_code?.trim() ?? "";
  const localityParts = [cityRegion, postal].filter(Boolean).join(" ");
  const country = shop.country_code?.trim() ?? "";
  const finalLine = [localityParts, country].filter(Boolean).join(", ");
  if (finalLine) {
    lines.push(finalLine);
  }
  if (shop.neighborhood?.trim()) {
    lines.push(`Neighborhood: ${shop.neighborhood.trim()}`);
  }
  return lines;
}

interface FactRow {
  label: string;
  value: string;
}

function collectAmenityRows(shop: Shop): FactRow[] {
  const facts = shop.facts;
  if (!facts) {
    return [];
  }
  const rows: FactRow[] = [];

  if (typeof facts.has_indoor_seating === "boolean") {
    rows.push({ label: "Indoor seating", value: facts.has_indoor_seating ? "Yes" : "No" });
  }
  if (typeof facts.has_outdoor_seating === "boolean") {
    rows.push({ label: "Outdoor seating", value: facts.has_outdoor_seating ? "Yes" : "No" });
  }
  if (facts.seating_types && facts.seating_types.length > 0) {
    rows.push({
      label: "Seating types",
      value: facts.seating_types.map(humanizeKey).join(", "),
    });
  }
  if (typeof facts.has_wifi === "boolean") {
    rows.push({ label: "Wi-Fi", value: facts.has_wifi ? "Available" : "No Wi-Fi" });
  }
  if (facts.outlet_access && OUTLET_LABELS[facts.outlet_access]) {
    rows.push({ label: "Power outlets", value: OUTLET_LABELS[facts.outlet_access]! });
  }
  if (facts.laptop_policy && LAPTOP_LABELS[facts.laptop_policy]) {
    rows.push({ label: "Laptop policy", value: LAPTOP_LABELS[facts.laptop_policy]! });
  }
  if (typeof facts.has_restroom === "boolean") {
    rows.push({ label: "Restroom", value: facts.has_restroom ? "Yes" : "No" });
  }
  if (typeof facts.wheelchair_accessible === "boolean") {
    rows.push({
      label: "Wheelchair accessible",
      value: facts.wheelchair_accessible ? "Yes" : "No",
    });
  }
  if (typeof facts.dog_friendly === "boolean") {
    rows.push({ label: "Dog friendly", value: facts.dog_friendly ? "Yes" : "No" });
  }
  if (typeof facts.drive_thru === "boolean") {
    rows.push({ label: "Drive-thru", value: facts.drive_thru ? "Yes" : "No" });
  }
  if (typeof facts.walk_up_window === "boolean") {
    rows.push({ label: "Walk-up window", value: facts.walk_up_window ? "Yes" : "No" });
  }
  if (typeof facts.price_tier === "number" && facts.price_tier >= 1 && facts.price_tier <= 4) {
    rows.push({ label: "Price tier", value: "$".repeat(facts.price_tier) });
  }
  if (facts.payment_methods && facts.payment_methods.length > 0) {
    rows.push({
      label: "Payment methods",
      value: facts.payment_methods.map(humanizeKey).join(", "),
    });
  }
  if (facts.parking_info?.trim()) {
    rows.push({ label: "Parking", value: facts.parking_info.trim() });
  }
  if (facts.transit_info?.trim()) {
    rows.push({ label: "Transit", value: facts.transit_info.trim() });
  }

  return rows;
}

interface FormattedMapData {
  chips: string[];
  rows: FactRow[];
}

function formatRecordEntries(record: Record<string, unknown> | undefined): FormattedMapData {
  const chips: string[] = [];
  const rows: FactRow[] = [];
  if (!record) {
    return { chips, rows };
  }
  for (const [key, value] of Object.entries(record)) {
    if (value === null || value === undefined) {
      continue;
    }
    const label = humanizeKey(key);
    if (typeof value === "boolean") {
      if (value) {
        chips.push(label);
      } else {
        rows.push({ label, value: "No" });
      }
      continue;
    }
    if (typeof value === "string") {
      const trimmed = value.trim();
      if (trimmed) {
        rows.push({ label, value: trimmed });
      }
      continue;
    }
    if (typeof value === "number") {
      if (Number.isFinite(value)) {
        rows.push({ label, value: String(value) });
      }
      continue;
    }
    if (Array.isArray(value)) {
      const items = value
        .map((item) => {
          if (typeof item === "string") {
            return item.trim();
          }
          if (typeof item === "number" || typeof item === "boolean") {
            return String(item);
          }
          return "";
        })
        .filter(Boolean);
      if (items.length > 0) {
        rows.push({ label, value: items.join(", ") });
      }
    }
  }
  return { chips, rows };
}

export function ShopFactsSection({ shop, roaster, isMultiUser = false }: ShopFactsSectionProps) {
  const openStatus = formatOpenStatus(shop);
  const weeklyHours = groupWeeklyHours(shop.hours);
  const hasAnyHours = (shop.hours?.length ?? 0) > 0;
  const todayDay = getCurrentDayInTimezone(shop.timezone);
  const addressLines = formatAddressLines(shop);
  const websiteUrl = safeHttpUrl(shop.website_url);
  const mapsUrl = safeHttpUrl(shop.maps_url);
  const instagramHandle = normalizeInstagramHandle(shop.instagram_handle);
  const amenityRows = collectAmenityRows(shop);
  const offerings = formatRecordEntries(shop.offerings);
  const equipment = formatRecordEntries(shop.equipment);
  const hasOfferings = offerings.chips.length > 0 || offerings.rows.length > 0;
  const hasEquipment = equipment.chips.length > 0 || equipment.rows.length > 0;
  const hasPracticalDetails = amenityRows.length > 0 || hasOfferings || hasEquipment;

  return (
    <section
      className="detail-section detail-section--facts"
      aria-labelledby="shop-facts-heading"
    >
      <header className="detail-section__header">
        <div>
          <p className="detail-eyebrow">Canonical facts · Shared catalog</p>
          <h2 id="shop-facts-heading" className="detail-section__title">
            Facts
          </h2>
        </div>
        <Link to={`/shops/${shop.id}/edit`} className="ui-button ui-button--ghost">
          Edit facts
        </Link>
      </header>

      <div className="detail-facts-grid">
        <div className="detail-subsection">
          <div className="detail-subsection__header">
            <h3 className="detail-subsection__title">Hours</h3>
            <div className="detail-hours-meta">
              <span className={`shop-pill shop-pill--${openStatus.tone}`}>{openStatus.label}</span>
              {shop.timezone ? (
                <span className="detail-muted mono">{shop.timezone}</span>
              ) : null}
            </div>
          </div>

          {hasAnyHours ? (
            <dl className="detail-hours-list">
              {weeklyHours.map(({ day, label, intervals }) => {
                const isToday = todayDay === day;
                return (
                  <div
                    key={day}
                    className={`detail-hours-row${isToday ? " detail-hours-row--today" : ""}`}
                  >
                    <dt className="detail-hours-day">
                      {label}
                      {isToday ? <span className="detail-today-tag">Today</span> : null}
                    </dt>
                    <dd className="detail-hours-value">
                      {intervals.length > 0
                        ? intervals.map(formatHoursInterval).join(", ")
                        : "Closed"}
                    </dd>
                  </div>
                );
              })}
            </dl>
          ) : (
            <p className="detail-muted">No operating hours recorded yet.</p>
          )}

          {shop.special_hours_note?.trim() ? (
            <p className="detail-special-note">{shop.special_hours_note.trim()}</p>
          ) : null}
        </div>

        <div className="detail-subsection">
          <h3 className="detail-subsection__title">Format &amp; Location</h3>
          <div className="key-value-list">
            {shop.stay_format ? (
              <div className="key-value-row">
                <span className="key-label">Stay format</span>
                <span className="detail-kv-value">
                  <strong>{STAY_FORMAT_LABELS[shop.stay_format]}</strong>
                  <span className="detail-muted">
                    {" · "}
                    {STAY_FORMAT_DESCRIPTIONS[shop.stay_format]}
                  </span>
                </span>
              </div>
            ) : null}
            {shop.brand_group?.trim() ? (
              <div className="key-value-row">
                <span className="key-label">Brand / Group</span>
                <span>{shop.brand_group.trim()}</span>
              </div>
            ) : null}
            {roaster ? (
              <div className="key-value-row">
                <span className="key-label">Roaster</span>
                <Link to={`/roasters/${roaster.id}`} className="detail-external-link">
                  {roaster.name}
                </Link>
              </div>
            ) : null}
            {addressLines.length > 0 ? (
              <div className="key-value-row detail-kv-row--top">
                <span className="key-label">Address</span>
                <address className="detail-address">
                  {addressLines.map((line) => (
                    <span key={line}>{line}</span>
                  ))}
                </address>
              </div>
            ) : null}
            {websiteUrl ? (
              <div className="key-value-row">
                <span className="key-label">Website</span>
                <a
                  href={websiteUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="detail-external-link"
                >
                  {displayUrlHost(websiteUrl)}
                </a>
              </div>
            ) : null}
            {instagramHandle ? (
              <div className="key-value-row">
                <span className="key-label">Instagram</span>
                <a
                  href={`https://instagram.com/${encodeURIComponent(instagramHandle)}`}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="detail-external-link"
                >
                  @{instagramHandle}
                </a>
              </div>
            ) : null}
            {mapsUrl ? (
              <div className="key-value-row">
                <span className="key-label">Map link</span>
                <a
                  href={mapsUrl}
                  target="_blank"
                  rel="noopener noreferrer"
                  className="detail-external-link"
                >
                  Open in maps
                </a>
              </div>
            ) : null}
            {!shop.stay_format &&
            !shop.brand_group?.trim() &&
            !roaster &&
            addressLines.length === 0 &&
            !websiteUrl &&
            !instagramHandle &&
            !mapsUrl ? (
              <p className="detail-muted">No address or links recorded yet.</p>
            ) : null}
          </div>
        </div>
      </div>

      {hasPracticalDetails ? (
        <div className="detail-facts-stack">
          {amenityRows.length > 0 ? (
            <div className="detail-subsection">
              <h3 className="detail-subsection__title">Amenities &amp; Practical Details</h3>
              <div className="key-value-list">
                {amenityRows.map((row) => (
                  <div key={row.label} className="key-value-row">
                    <span className="key-label">{row.label}</span>
                    <span className="detail-kv-value">{row.value}</span>
                  </div>
                ))}
              </div>
            </div>
          ) : null}

          {hasOfferings ? (
            <div className="detail-subsection">
              <h3 className="detail-subsection__title">Offerings</h3>
              {offerings.chips.length > 0 ? (
                <div className="detail-chip-list">
                  {offerings.chips.map((chip) => (
                    <span key={chip} className="shop-fact-chip">
                      {chip}
                    </span>
                  ))}
                </div>
              ) : null}
              {offerings.rows.length > 0 ? (
                <div className="key-value-list">
                  {offerings.rows.map((row) => (
                    <div key={row.label} className="key-value-row">
                      <span className="key-label">{row.label}</span>
                      <span className="detail-kv-value">{row.value}</span>
                    </div>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}

          {hasEquipment ? (
            <div className="detail-subsection">
              <h3 className="detail-subsection__title">Equipment</h3>
              {equipment.chips.length > 0 ? (
                <div className="detail-chip-list">
                  {equipment.chips.map((chip) => (
                    <span key={chip} className="shop-fact-chip">
                      {chip}
                    </span>
                  ))}
                </div>
              ) : null}
              {equipment.rows.length > 0 ? (
                <div className="key-value-list">
                  {equipment.rows.map((row) => (
                    <div key={row.label} className="key-value-row">
                      <span className="key-label">{row.label}</span>
                      <span className="detail-kv-value">{row.value}</span>
                    </div>
                  ))}
                </div>
              ) : null}
            </div>
          ) : null}
        </div>
      ) : (
        <p className="detail-muted detail-empty-hint">
          No amenities or offerings recorded yet.
        </p>
      )}

      <RevisionHistoryPanel
        entityType="shop"
        entityId={shop.id}
        currentVersion={shop.version}
        isMultiUser={isMultiUser}
      />
    </section>
  );
}
