import type { BeanOrigin, ShopExternalRef, ShopHoursInterval } from "../api/client";
import {
  BEAN_STATUS_LABELS,
  PROCESSING_METHOD_LABELS,
  ROAST_LEVEL_LABELS,
  ROAST_STYLE_LABELS,
} from "./catalog";
import { formatMenuCategory, formatPriceCents, MENU_AVAILABILITY_LABELS } from "./menu";
import {
  formatHoursInterval,
  groupWeeklyHours,
  LAPTOP_POLICY_LABELS,
  OFFERING_TOGGLE_OPTIONS,
  OUTLET_ACCESS_LABELS,
  PLACE_PROVIDER_LABELS,
  SHOP_STATUS_LABELS,
  STAY_FORMAT_LABELS,
} from "./shops";

export type Snapshot = Record<string, unknown>;

export interface FieldChange {
  key: string;
  label: string;
  /** Null when the field was empty. */
  from: string | null;
  to: string | null;
}

interface FieldValue {
  label: string;
  value: string | null;
  /** Set for links stored only as an id, which would mean nothing to a reader. */
  linkedNoun?: string;
}

/** Bookkeeping and derived values, plus parts of fields that are described as a whole below. */
const SKIPPED = new Set([
  "id",
  "shop_id",
  "version",
  "created_at",
  "updated_at",
  "open_now",
  "currency",
  "lat",
  "lng",
]);

const LABELS: Record<string, string> = {
  address_line1: "Address",
  address_line2: "Address line 2",
  bean_name: "Bean",
  brand_group: "Brand / Group",
  country_code: "Country",
  drive_thru: "Drive-thru",
  has_indoor_seating: "Indoor seating",
  has_outdoor_seating: "Outdoor seating",
  has_restroom: "Restroom",
  has_wifi: "Wi-Fi",
  instagram_handle: "Instagram",
  is_blend: "Blend",
  is_decaf: "Decaf",
  maps_url: "Map link",
  outlet_access: "Power outlets",
  parking_info: "Parking",
  roaster_name: "Roaster",
  transit_info: "Transit",
  walk_up_window: "Walk-up window",
  website_url: "Website",
  ...Object.fromEntries(OFFERING_TOGGLE_OPTIONS.map(({ key, label }) => [key, label])),
};

const VALUE_LABELS: Record<string, Record<string, string>> = {
  availability: MENU_AVAILABILITY_LABELS,
  laptop_policy: LAPTOP_POLICY_LABELS,
  outlet_access: OUTLET_ACCESS_LABELS,
  processing_method: PROCESSING_METHOD_LABELS,
  roast_level: ROAST_LEVEL_LABELS,
  roast_style: ROAST_STYLE_LABELS,
  // Shops and beans both have a status, with no values in common.
  status: { ...SHOP_STATUS_LABELS, ...BEAN_STATUS_LABELS },
  stay_format: STAY_FORMAT_LABELS,
};

function humanize(key: string): string {
  const spaced = key.replace(/[_-]+/g, " ").trim();
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

function isRecord(value: unknown): value is Snapshot {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function joinOrNull(parts: string[], separator: string): string | null {
  return parts.length > 0 ? parts.join(separator) : null;
}

function describeOrigin(origin: BeanOrigin): string {
  const place = [origin.country, origin.region, origin.farm_or_producer].filter(Boolean).join(", ");
  const { elevation_meters_min: min, elevation_meters_max: max } = origin;
  const elevation = min && max && min !== max ? `${min}–${max}m` : min || max ? `${min || max}m` : "";
  const details = [
    typeof origin.percentage === "number" ? `${origin.percentage}%` : "",
    elevation,
  ].filter(Boolean);
  return details.length > 0 ? `${place} (${details.join(", ")})` : place;
}

function describeValue(key: string, value: unknown): string | null {
  if (value === null || value === undefined || value === "") {
    return null;
  }
  if (typeof value === "boolean") {
    return value ? "Yes" : "No";
  }
  if (key === "price_tier" && typeof value === "number") {
    return "$".repeat(value);
  }
  if (key === "category" && typeof value === "string") {
    return formatMenuCategory(value);
  }
  if (typeof value === "string") {
    return VALUE_LABELS[key]?.[value] ?? value;
  }
  if (typeof value === "number") {
    return String(value);
  }
  if (key === "origins") {
    return joinOrNull((value as BeanOrigin[]).map(describeOrigin), "; ");
  }
  if (key === "external_refs") {
    return joinOrNull(
      (value as ShopExternalRef[]).map(
        (ref) => `${PLACE_PROVIDER_LABELS[ref.provider]} ${ref.external_id}`,
      ),
      "; ",
    );
  }
  if (Array.isArray(value)) {
    const isCodeList = key === "seating_types" || key === "payment_methods";
    return joinOrNull(
      value.map((item) =>
        typeof item === "string" ? (isCodeList ? humanize(item) : item) : JSON.stringify(item),
      ),
      ", ",
    );
  }
  return JSON.stringify(value);
}

/** Flattens a snapshot into labelled, printable values. */
function describeSnapshot(snapshot: Snapshot): Map<string, FieldValue> {
  const fields = new Map<string, FieldValue>();

  function add(record: Snapshot, prefix: string) {
    for (const [key, value] of Object.entries(record)) {
      if (SKIPPED.has(key)) {
        continue;
      }
      if (isRecord(value)) {
        add(value, `${prefix}${key}.`);
        continue;
      }
      if (key === "hours") {
        for (const { day, label, intervals } of groupWeeklyHours(value as ShopHoursInterval[])) {
          fields.set(`hours.${day}`, {
            label: `${label} hours`,
            value: joinOrNull(intervals.map(formatHoursInterval), ", "),
          });
        }
        continue;
      }
      if (key === "price_cents") {
        fields.set(key, {
          label: "Price",
          value: formatPriceCents(value as number | null, record.currency as string | null),
        });
        continue;
      }
      if (key.endsWith("_id")) {
        const noun = key.slice(0, -"_id".length).replace(/_/g, " ");
        if (!(`${key.slice(0, -"_id".length)}_name` in record)) {
          fields.set(prefix + key, {
            label: humanize(noun),
            value: typeof value === "string" ? value : null,
            linkedNoun: noun,
          });
        }
        continue;
      }
      fields.set(prefix + key, {
        label: LABELS[key] ?? humanize(key),
        value: describeValue(key, value),
      });
    }
    if (typeof record.lat === "number" && typeof record.lng === "number") {
      fields.set("position", { label: "Map position", value: `${record.lat}, ${record.lng}` });
    }
  }

  add(snapshot, "");
  return fields;
}

/** Lists what a person would notice changed between two snapshots of the same catalog entry. */
export function diffSnapshots(before: Snapshot, after: Snapshot): FieldChange[] {
  const old = describeSnapshot(before);
  const next = describeSnapshot(after);
  const changes: FieldChange[] = [];
  for (const key of new Set([...next.keys(), ...old.keys()])) {
    const from = old.get(key)?.value ?? null;
    const to = next.get(key)?.value ?? null;
    if (from === to) {
      continue;
    }
    const { label, linkedNoun } = (next.get(key) ?? old.get(key))!;
    if (linkedNoun) {
      const replaced = from !== null && to !== null;
      changes.push({
        key,
        label,
        from: from && (replaced ? `Previous ${linkedNoun}` : "Linked"),
        to: to && (replaced ? `Different ${linkedNoun}` : "Linked"),
      });
    } else {
      changes.push({ key, label, from, to });
    }
  }
  return changes;
}
