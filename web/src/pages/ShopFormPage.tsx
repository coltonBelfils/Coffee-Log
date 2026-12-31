import { useEffect, useId, useMemo, useRef, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import {
  ApiProblemError,
  type CreateShopRequest,
  type PlaceDetail,
  type Shop,
  type ShopFacts,
  type ShopHoursInterval,
  type ShopStatus,
  type StayFormat,
  type UpdateShopRequest,
} from "../api/client";
import {
  draftToIntervals,
  HoursEditor,
  hoursIntervalsEqual,
  intervalsToDraft,
  type HoursDraftInterval,
} from "../components/HoursEditor";
import { PlaceSearchInput } from "../components/PlaceSearchInput";
import { Button } from "../components/ui/Button";
import { Card } from "../components/ui/Card";
import { Notice } from "../components/ui/Notice";
import { TextField } from "../components/ui/TextField";
import { useRoastersQuery } from "../state/catalog";
import {
  LAPTOP_POLICY_LABELS,
  LAPTOP_POLICY_OPTIONS,
  OFFERING_TOGGLE_OPTIONS,
  OUTLET_ACCESS_LABELS,
  OUTLET_ACCESS_OPTIONS,
  PAYMENT_METHOD_OPTIONS,
  PLACE_PROVIDER_LABELS,
  PRICE_TIER_OPTIONS,
  SEATING_TYPE_OPTIONS,
  SHOP_STATUS_LABELS,
  SHOP_STATUS_OPTIONS,
  STAY_FORMAT_DESCRIPTIONS,
  STAY_FORMAT_LABELS,
  STAY_FORMAT_OPTIONS,
  useCreateShopMutation,
  useReplaceShopHoursMutation,
  useShopDetailQuery,
  useUpdateShopMutation,
  type LaptopPolicy,
  type OutletAccess,
} from "../state/shops";
import "./ShopFormPage.css";

export interface ShopFormPageProps {
  mode: "create" | "edit";
}

type PriceTier = (typeof PRICE_TIER_OPTIONS)[number];

interface ShopFormState {
  name: string;
  brand_group: string;
  roaster_id: string;
  status: ShopStatus;
  stay_format: StayFormat | null;
  address_line1: string;
  address_line2: string;
  neighborhood: string;
  city: string;
  region: string;
  postal_code: string;
  country_code: string;
  timezone: string;
  lat: string;
  lng: string;
  website_url: string;
  instagram_handle: string;
  maps_url: string;
  has_indoor_seating: boolean | null;
  has_outdoor_seating: boolean | null;
  has_wifi: boolean | null;
  has_restroom: boolean | null;
  wheelchair_accessible: boolean | null;
  dog_friendly: boolean | null;
  drive_thru: boolean | null;
  walk_up_window: boolean | null;
  seating_types: string[];
  outlet_access: OutletAccess | "";
  laptop_policy: LaptopPolicy | "";
  price_tier: PriceTier | null;
  payment_methods: string[];
  parking_info: string;
  transit_info: string;
  offering_values: Record<string, boolean | undefined>;
  milk_upcharge: string;
  espresso_machine: string;
  grinders: string;
  on_site_roaster: boolean | null;
  change_summary: string;
}

interface ExtraPreservedData {
  seatingTypes: string[];
  paymentMethods: string[];
  offerings: Record<string, unknown>;
  equipment: Record<string, unknown>;
}

interface ConflictState {
  latestShop: Shop | null;
  fetchingLatest: boolean;
  partialSavedVersion: number | null;
  message: string;
}

const COMMON_TIMEZONES = [
  "UTC",
  "America/New_York",
  "America/Chicago",
  "America/Denver",
  "America/Los_Angeles",
  "America/Phoenix",
  "America/Anchorage",
  "Pacific/Honolulu",
  "America/Toronto",
  "America/Vancouver",
  "Europe/London",
  "Europe/Dublin",
  "Europe/Paris",
  "Europe/Berlin",
  "Europe/Amsterdam",
  "Europe/Madrid",
  "Europe/Rome",
  "Europe/Zurich",
  "Europe/Stockholm",
  "Europe/Copenhagen",
  "Asia/Tokyo",
  "Asia/Seoul",
  "Asia/Singapore",
  "Asia/Hong_Kong",
  "Australia/Sydney",
  "Australia/Melbourne",
  "Pacific/Auckland",
] as const;

const MANAGED_OFFERING_KEYS = new Set<string>([
  ...OFFERING_TOGGLE_OPTIONS.map((item) => item.key),
  "milk_upcharge",
]);

const SEATING_TYPE_SET = new Set<string>(SEATING_TYPE_OPTIONS);
const PAYMENT_METHOD_SET = new Set<string>(PAYMENT_METHOD_OPTIONS);

function humanizeOption(value: string): string {
  const spaced = value.replace(/[_-]+/g, " ").trim();
  if (!spaced) {
    return value;
  }
  return spaced.charAt(0).toUpperCase() + spaced.slice(1);
}

function isValidTimezone(tz: string): boolean {
  try {
    new Intl.DateTimeFormat(undefined, { timeZone: tz });
    return true;
  } catch {
    return false;
  }
}

function detectBrowserTimezone(): string {
  try {
    const resolved = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (resolved && isValidTimezone(resolved)) {
      return resolved;
    }
  } catch {
    // Fallback below.
  }
  return "UTC";
}

function isValidHttpUrl(raw: string): boolean {
  try {
    const parsed = new URL(raw);
    return parsed.protocol === "http:" || parsed.protocol === "https:";
  } catch {
    return false;
  }
}

function trimOrNull(value: string): string | null {
  const trimmed = value.trim();
  return trimmed.length > 0 ? trimmed : null;
}

function parseFiniteCoord(raw: string): number | null {
  const trimmed = raw.trim();
  if (!trimmed) {
    return null;
  }
  const num = Number(trimmed);
  return Number.isFinite(num) ? num : null;
}

function toBoolOrNull(value: boolean | null | undefined): boolean | null {
  return typeof value === "boolean" ? value : null;
}

function dedupeStrings(items: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const item of items) {
    const trimmed = item.trim();
    if (trimmed && !seen.has(trimmed)) {
      seen.add(trimmed);
      out.push(trimmed);
    }
  }
  return out;
}

function createEmptyForm(): ShopFormState {
  return {
    name: "",
    brand_group: "",
    roaster_id: "",
    status: "open",
    stay_format: null,
    address_line1: "",
    address_line2: "",
    neighborhood: "",
    city: "",
    region: "",
    postal_code: "",
    country_code: "",
    timezone: detectBrowserTimezone(),
    lat: "",
    lng: "",
    website_url: "",
    instagram_handle: "",
    maps_url: "",
    has_indoor_seating: null,
    has_outdoor_seating: null,
    has_wifi: null,
    has_restroom: null,
    wheelchair_accessible: null,
    dog_friendly: null,
    drive_thru: null,
    walk_up_window: null,
    seating_types: [],
    outlet_access: "",
    laptop_policy: "",
    price_tier: null,
    payment_methods: [],
    parking_info: "",
    transit_info: "",
    offering_values: {},
    milk_upcharge: "",
    espresso_machine: "",
    grinders: "",
    on_site_roaster: null,
    change_summary: "",
  };
}

function emptyExtraData(): ExtraPreservedData {
  return {
    seatingTypes: [],
    paymentMethods: [],
    offerings: {},
    equipment: {},
  };
}

function extractShopState(shop: Shop): {
  form: ShopFormState;
  hours: HoursDraftInterval[];
  hoursSnapshot: ShopHoursInterval[];
  specialHoursNote: string;
  extra: ExtraPreservedData;
  hasOfferingsOrEquipment: boolean;
} {
  const facts = shop.facts ?? {};
  const managedSeating: string[] = [];
  const extraSeating: string[] = [];
  for (const item of facts.seating_types ?? []) {
    if (SEATING_TYPE_SET.has(item)) {
      managedSeating.push(item);
    } else {
      extraSeating.push(item);
    }
  }

  const managedPayments: string[] = [];
  const extraPayments: string[] = [];
  for (const item of facts.payment_methods ?? []) {
    if (PAYMENT_METHOD_SET.has(item)) {
      managedPayments.push(item);
    } else {
      extraPayments.push(item);
    }
  }

  const offeringValues: Record<string, boolean | undefined> = {};
  const extraOfferings: Record<string, unknown> = {};
  let milkUpcharge = "";
  for (const [key, value] of Object.entries(shop.offerings ?? {})) {
    if (key === "milk_upcharge" && typeof value === "string") {
      milkUpcharge = value;
    } else if (MANAGED_OFFERING_KEYS.has(key) && typeof value === "boolean") {
      offeringValues[key] = value;
    } else {
      extraOfferings[key] = value;
    }
  }

  let espressoMachine = "";
  let grinders = "";
  let onSiteRoaster: boolean | null = null;
  const extraEquipment: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(shop.equipment ?? {})) {
    if (key === "espresso_machine" && typeof value === "string") {
      espressoMachine = value;
    } else if (key === "grinders" && typeof value === "string") {
      grinders = value;
    } else if (key === "on_site_roaster" && typeof value === "boolean") {
      onSiteRoaster = value;
    } else {
      extraEquipment[key] = value;
    }
  }

  const rawHours = shop.hours ?? [];
  const hasOfferingsOrEquipment =
    Object.keys(shop.offerings ?? {}).length > 0 || Object.keys(shop.equipment ?? {}).length > 0;

  return {
    form: {
      name: shop.name ?? "",
      brand_group: shop.brand_group ?? "",
      roaster_id: shop.roaster_id ?? "",
      status: shop.status ?? "open",
      stay_format: shop.stay_format ?? null,
      address_line1: shop.address_line1 ?? "",
      address_line2: shop.address_line2 ?? "",
      neighborhood: shop.neighborhood ?? "",
      city: shop.city ?? "",
      region: shop.region ?? "",
      postal_code: shop.postal_code ?? "",
      country_code: shop.country_code ?? "",
      timezone: shop.timezone ?? "UTC",
      lat: typeof shop.lat === "number" ? String(shop.lat) : "",
      lng: typeof shop.lng === "number" ? String(shop.lng) : "",
      website_url: shop.website_url ?? "",
      instagram_handle: shop.instagram_handle ?? "",
      maps_url: shop.maps_url ?? "",
      has_indoor_seating: toBoolOrNull(facts.has_indoor_seating),
      has_outdoor_seating: toBoolOrNull(facts.has_outdoor_seating),
      has_wifi: toBoolOrNull(facts.has_wifi),
      has_restroom: toBoolOrNull(facts.has_restroom),
      wheelchair_accessible: toBoolOrNull(facts.wheelchair_accessible),
      dog_friendly: toBoolOrNull(facts.dog_friendly),
      drive_thru: toBoolOrNull(facts.drive_thru),
      walk_up_window: toBoolOrNull(facts.walk_up_window),
      seating_types: dedupeStrings(managedSeating),
      outlet_access: facts.outlet_access ?? "",
      laptop_policy: facts.laptop_policy ?? "",
      price_tier: facts.price_tier ?? null,
      payment_methods: dedupeStrings(managedPayments),
      parking_info: facts.parking_info ?? "",
      transit_info: facts.transit_info ?? "",
      offering_values: offeringValues,
      milk_upcharge: milkUpcharge,
      espresso_machine: espressoMachine,
      grinders,
      on_site_roaster: onSiteRoaster,
      change_summary: "",
    },
    hours: intervalsToDraft(rawHours),
    hoursSnapshot: rawHours.slice(),
    specialHoursNote: shop.special_hours_note ?? "",
    extra: {
      seatingTypes: dedupeStrings(extraSeating),
      paymentMethods: dedupeStrings(extraPayments),
      offerings: extraOfferings,
      equipment: extraEquipment,
    },
    hasOfferingsOrEquipment,
  };
}

function buildShopPayloadFields(form: ShopFormState, extra: ExtraPreservedData) {
  const facts: ShopFacts = {
    has_indoor_seating: form.has_indoor_seating,
    has_outdoor_seating: form.has_outdoor_seating,
    seating_types: dedupeStrings([...form.seating_types, ...extra.seatingTypes]),
    outlet_access: form.outlet_access || null,
    has_wifi: form.has_wifi,
    laptop_policy: form.laptop_policy || null,
    has_restroom: form.has_restroom,
    wheelchair_accessible: form.wheelchair_accessible,
    dog_friendly: form.dog_friendly,
    drive_thru: form.drive_thru,
    walk_up_window: form.walk_up_window,
    parking_info: trimOrNull(form.parking_info),
    transit_info: trimOrNull(form.transit_info),
    payment_methods: dedupeStrings([...form.payment_methods, ...extra.paymentMethods]),
    price_tier: form.price_tier,
  };

  const offerings: Record<string, unknown> = { ...extra.offerings };
  for (const option of OFFERING_TOGGLE_OPTIONS) {
    const val = form.offering_values[option.key];
    if (typeof val === "boolean") {
      offerings[option.key] = val;
    }
  }
  const milkUpcharge = trimOrNull(form.milk_upcharge);
  if (milkUpcharge !== null) {
    offerings.milk_upcharge = milkUpcharge;
  }

  const equipment: Record<string, unknown> = { ...extra.equipment };
  const espressoMachine = trimOrNull(form.espresso_machine);
  if (espressoMachine !== null) {
    equipment.espresso_machine = espressoMachine;
  }
  const grinders = trimOrNull(form.grinders);
  if (grinders !== null) {
    equipment.grinders = grinders;
  }
  if (typeof form.on_site_roaster === "boolean") {
    equipment.on_site_roaster = form.on_site_roaster;
  }

  return {
    name: form.name.trim(),
    brand_group: trimOrNull(form.brand_group),
    roaster_id: trimOrNull(form.roaster_id),
    status: form.status,
    stay_format: form.stay_format,
    address_line1: trimOrNull(form.address_line1),
    address_line2: trimOrNull(form.address_line2),
    neighborhood: trimOrNull(form.neighborhood),
    city: trimOrNull(form.city),
    region: trimOrNull(form.region),
    postal_code: trimOrNull(form.postal_code),
    country_code: trimOrNull(form.country_code),
    lat: parseFiniteCoord(form.lat),
    lng: parseFiniteCoord(form.lng),
    timezone: trimOrNull(form.timezone) ?? "UTC",
    website_url: trimOrNull(form.website_url),
    instagram_handle: trimOrNull(form.instagram_handle),
    maps_url: trimOrNull(form.maps_url),
    facts,
    offerings,
    equipment,
  };
}

function stableStringify(value: unknown): string {
  if (Array.isArray(value)) {
    return `[${value.map(stableStringify).join(",")}]`;
  }
  if (value && typeof value === "object") {
    const entries = Object.entries(value as Record<string, unknown>)
      .filter(([, v]) => v !== undefined)
      .sort(([a], [b]) => a.localeCompare(b));
    return `{${entries.map(([k, v]) => `${JSON.stringify(k)}:${stableStringify(v)}`).join(",")}}`;
  }
  return JSON.stringify(value);
}

interface FactBooleanControlProps {
  label: string;
  value: boolean | null;
  onChange: (next: boolean | null) => void;
}

/**
 * Neutral three-state selector for observable Layer 1 boolean facts (Unknown / No / Yes).
 * Intentionally avoids semantic rating colors so facts read neutrally, distinct from reviews.
 */
function FactBooleanControl({ label, value, onChange }: FactBooleanControlProps) {
  const labelId = useId();
  const stateText = value === null ? "Unknown" : value ? "Yes" : "No";

  return (
    <div className="ui-rating" role="group" aria-labelledby={labelId}>
      <div className="ui-rating__header">
        <span id={labelId} className="ui-rating__label">
          {label}
        </span>
        <span className="ui-rating__state">{stateText}</span>
      </div>
      <div className="ui-segmented">
        <button
          type="button"
          className="ui-segmented__option"
          aria-pressed={value === null}
          onClick={() => onChange(null)}
        >
          Unknown
        </button>
        <button
          type="button"
          className="ui-segmented__option"
          aria-pressed={value === false}
          onClick={() => onChange(value === false ? null : false)}
        >
          No
        </button>
        <button
          type="button"
          className="ui-segmented__option"
          aria-pressed={value === true}
          onClick={() => onChange(value === true ? null : true)}
        >
          Yes
        </button>
      </div>
    </div>
  );
}

export function ShopFormPage({ mode }: ShopFormPageProps) {
  const navigate = useNavigate();
  const { shopId } = useParams<{ shopId: string }>();
  const tzListId = useId();
  const statusId = useId();
  const roasterId = useId();
  const outletId = useId();
  const laptopId = useId();
  const offeringsPanelId = useId();

  const detailQuery = useShopDetailQuery(mode === "edit" ? shopId : undefined);
  const roastersQuery = useRoastersQuery({ limit: 100, retry: false });
  const createMutation = useCreateShopMutation();
  const updateMutation = useUpdateShopMutation(shopId ?? "");
  const replaceHoursMutation = useReplaceShopHoursMutation();

  const [form, setForm] = useState<ShopFormState>(() => createEmptyForm());
  const [hoursDraft, setHoursDraft] = useState<HoursDraftInterval[]>([]);
  const [specialHoursNote, setSpecialHoursNote] = useState("");
  const [extra, setExtra] = useState<ExtraPreservedData>(() => emptyExtraData());
  const [baseVersion, setBaseVersion] = useState<number>(1);
  const [initialHoursSnapshot, setInitialHoursSnapshot] = useState<ShopHoursInterval[]>([]);
  const [initialSpecialNote, setInitialSpecialNote] = useState<string>("");
  const [initialComparableKey, setInitialComparableKey] = useState<string>("");

  const [lookupOpen, setLookupOpen] = useState(mode === "create");
  const [offeringsOpen, setOfferingsOpen] = useState(false);
  const [importNotice, setImportNotice] = useState<string | null>(null);
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [serverHoursError, setServerHoursError] = useState<string | undefined>(undefined);
  const [formError, setFormError] = useState<string | null>(null);
  const [createdShop, setCreatedShop] = useState<{ id: string; version: number } | null>(null);
  const [conflictState, setConflictState] = useState<ConflictState | null>(null);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const initializedShopIdRef = useRef<string | null>(null);

  function applyLoadedShop(shop: Shop) {
    const loaded = extractShopState(shop);
    setForm(loaded.form);
    setHoursDraft(loaded.hours);
    setInitialHoursSnapshot(loaded.hoursSnapshot);
    setSpecialHoursNote(loaded.specialHoursNote);
    setInitialSpecialNote(loaded.specialHoursNote.trim());
    setExtra(loaded.extra);
    setBaseVersion(shop.version);
    setInitialComparableKey(stableStringify(buildShopPayloadFields(loaded.form, loaded.extra)));
    setOfferingsOpen(loaded.hasOfferingsOrEquipment);
    setFieldErrors({});
    setServerHoursError(undefined);
    setFormError(null);
    setConflictState(null);
  }

  useEffect(() => {
    if (mode !== "edit" || !shopId || !detailQuery.data?.shop) {
      return;
    }
    if (initializedShopIdRef.current === shopId) {
      return;
    }
    initializedShopIdRef.current = shopId;
    applyLoadedShop(detailQuery.data.shop);
  }, [mode, shopId, detailQuery.data]);

  const timezoneOptions = useMemo(() => {
    const detected = detectBrowserTimezone();
    return dedupeStrings([detected, ...COMMON_TIMEZONES]);
  }, []);

  const biasLat = useMemo(() => {
    const parsed = parseFiniteCoord(form.lat);
    return parsed !== null && parsed >= -90 && parsed <= 90 ? parsed : null;
  }, [form.lat]);

  const biasLng = useMemo(() => {
    const parsed = parseFiniteCoord(form.lng);
    return parsed !== null && parsed >= -180 && parsed <= 180 ? parsed : null;
  }, [form.lng]);

  function updateField<K extends keyof ShopFormState>(key: K, value: ShopFormState[K]) {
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

  function toggleStringOption(key: "seating_types" | "payment_methods", option: string) {
    setForm((prev) => {
      const current = prev[key];
      const next = current.includes(option)
        ? current.filter((item) => item !== option)
        : [...current, option];
      return { ...prev, [key]: next };
    });
  }

  function toggleOffering(offeringKey: string) {
    setForm((prev) => {
      const nextValues = { ...prev.offering_values };
      if (nextValues[offeringKey] === true) {
        delete nextValues[offeringKey];
      } else {
        nextValues[offeringKey] = true;
      }
      return { ...prev, offering_values: nextValues };
    });
  }

  function handlePlaceSelect(detail: PlaceDetail) {
    const importedHours = detail.hours ?? [];
    const hasHours = importedHours.length > 0;

    setForm((prev) => {
      if (mode === "create") {
        return {
          ...prev,
          name: detail.name ?? "",
          address_line1: detail.address_line1 ?? "",
          city: detail.city ?? "",
          region: detail.region ?? "",
          postal_code: detail.postal_code ?? "",
          country_code: detail.country_code ?? "",
          lat: typeof detail.lat === "number" ? String(detail.lat) : "",
          lng: typeof detail.lng === "number" ? String(detail.lng) : "",
          timezone: detail.timezone?.trim() ? detail.timezone.trim() : prev.timezone,
          website_url: detail.website_url ?? "",
          maps_url: detail.maps_url ?? "",
        };
      }
      return {
        ...prev,
        name: detail.name?.trim() ? detail.name : prev.name,
        address_line1: detail.address_line1?.trim() ? detail.address_line1 : prev.address_line1,
        city: detail.city?.trim() ? detail.city : prev.city,
        region: detail.region?.trim() ? detail.region : prev.region,
        postal_code: detail.postal_code?.trim() ? detail.postal_code : prev.postal_code,
        country_code: detail.country_code?.trim() ? detail.country_code : prev.country_code,
        lat: typeof detail.lat === "number" ? String(detail.lat) : prev.lat,
        lng: typeof detail.lng === "number" ? String(detail.lng) : prev.lng,
        timezone: detail.timezone?.trim() ? detail.timezone.trim() : prev.timezone,
        website_url: detail.website_url?.trim() ? detail.website_url : prev.website_url,
        maps_url: detail.maps_url?.trim() ? detail.maps_url : prev.maps_url,
      };
    });

    if (hasHours) {
      setHoursDraft(intervalsToDraft(importedHours));
      setServerHoursError(undefined);
    }

    setFieldErrors({});
    setFormError(null);
    const providerLabel = PLACE_PROVIDER_LABELS[detail.provider];
    setImportNotice(
      hasHours
        ? `Imported ${detail.name} from ${providerLabel}, including weekly operating hours. Review and save below.`
        : `Imported ${detail.name} from ${providerLabel}. Operating hours were not provided — enter them manually below if known.`,
    );
  }

  function validateForm(): {
    valid: boolean;
    intervals: ShopHoursInterval[];
  } {
    const errs: Record<string, string> = {};
    const trimmedName = form.name.trim();
    if (trimmedName.length === 0 || trimmedName.length > 200) {
      errs.name = "Shop name is required (1–200 characters).";
    }

    const latRaw = form.lat.trim();
    if (latRaw) {
      const latNum = Number(latRaw);
      if (!Number.isFinite(latNum) || latNum < -90 || latNum > 90) {
        errs.lat = "Latitude must be a number between -90 and 90.";
      }
    }

    const lngRaw = form.lng.trim();
    if (lngRaw) {
      const lngNum = Number(lngRaw);
      if (!Number.isFinite(lngNum) || lngNum < -180 || lngNum > 180) {
        errs.lng = "Longitude must be a number between -180 and 180.";
      }
    }

    const tzRaw = form.timezone.trim();
    if (tzRaw && !isValidTimezone(tzRaw)) {
      errs.timezone = "Enter a valid IANA timezone (e.g. America/Los_Angeles or UTC).";
    }

    const websiteRaw = form.website_url.trim();
    if (websiteRaw && !isValidHttpUrl(websiteRaw)) {
      errs.website_url = "Website URL must start with http:// or https://.";
    }

    const mapsRaw = form.maps_url.trim();
    if (mapsRaw && !isValidHttpUrl(mapsRaw)) {
      errs.maps_url = "Maps URL must start with http:// or https://.";
    }

    const hoursResult = draftToIntervals(hoursDraft);

    setFieldErrors(errs);
    setServerHoursError(undefined);

    const hasFieldErrors = Object.keys(errs).length > 0;
    if (hasFieldErrors || hoursResult.hasErrors) {
      setFormError(
        hoursResult.hasErrors && !hasFieldErrors
          ? "Fix the highlighted operating hours errors before saving."
          : "Fix the highlighted fields before saving.",
      );
      return { valid: false, intervals: hoursResult.intervals };
    }

    setFormError(null);
    return { valid: true, intervals: hoursResult.intervals };
  }

  async function submitEdit(expectedVersion: number) {
    if (!shopId) {
      return;
    }
    const validation = validateForm();
    if (!validation.valid) {
      return;
    }

    const payloadFields = buildShopPayloadFields(form, extra);
    const trimmedSpecialNote = trimOrNull(specialHoursNote);
    const trimmedChangeSummary = trimOrNull(form.change_summary);
    const hoursChanged =
      !hoursIntervalsEqual(validation.intervals, initialHoursSnapshot) ||
      (trimmedSpecialNote ?? "") !== initialSpecialNote;
    const currentComparableKey = stableStringify(payloadFields);
    const shopFieldsChanged =
      currentComparableKey !== initialComparableKey || trimmedChangeSummary !== null;

    setIsSubmitting(true);
    let nextVersion = expectedVersion;
    let patchedVersion: number | null = null;

    try {
      if (shopFieldsChanged || !hoursChanged) {
        const patchBody: UpdateShopRequest = {
          version: nextVersion,
          ...payloadFields,
          change_summary: trimmedChangeSummary,
        };
        const updated = await updateMutation.mutateAsync(patchBody);
        nextVersion = updated.version;
        patchedVersion = updated.version;
        setBaseVersion(updated.version);
        setInitialComparableKey(currentComparableKey);
      }

      if (hoursChanged) {
        await replaceHoursMutation.mutateAsync({
          shopId,
          body: {
            intervals: validation.intervals,
            special_hours_note: trimmedSpecialNote,
            version: nextVersion,
          },
        });
      }

      navigate(`/shops/${shopId}`);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 409) {
        setConflictState({
          latestShop: null,
          fetchingLatest: true,
          partialSavedVersion: patchedVersion,
          message: err.message,
        });
        const refetched = await detailQuery.refetch();
        const latest = refetched.data?.shop ?? null;
        setConflictState({
          latestShop: latest,
          fetchingLatest: false,
          partialSavedVersion: patchedVersion,
          message: err.message,
        });
        return;
      }

      if (err instanceof ApiProblemError && err.status === 422) {
        const errs = err.fieldErrors();
        setFieldErrors(errs);
        setServerHoursError(errs.intervals);
        setFormError(err.message);
        return;
      }

      setFormError(err instanceof Error ? err.message : "Failed to save shop.");
    } finally {
      setIsSubmitting(false);
    }
  }

  async function handleSubmit(e: FormEvent) {
    e.preventDefault();
    if (isSubmitting) {
      return;
    }

    if (mode === "edit") {
      await submitEdit(baseVersion);
      return;
    }

    const validation = validateForm();
    if (!validation.valid) {
      return;
    }

    const trimmedSpecialNote = trimOrNull(specialHoursNote);
    setIsSubmitting(true);

    try {
      if (createdShop !== null) {
        await replaceHoursMutation.mutateAsync({
          shopId: createdShop.id,
          body: {
            intervals: validation.intervals,
            special_hours_note: trimmedSpecialNote,
            version: createdShop.version,
          },
        });
        navigate(`/shops/${createdShop.id}`);
        return;
      }

      const payloadFields = buildShopPayloadFields(form, extra);
      const createPayload: CreateShopRequest = {
        ...payloadFields,
        change_summary: trimOrNull(form.change_summary),
      };

      const created = await createMutation.mutateAsync(createPayload);

      if (validation.intervals.length > 0 || trimmedSpecialNote !== null) {
        try {
          await replaceHoursMutation.mutateAsync({
            shopId: created.id,
            body: {
              intervals: validation.intervals,
              special_hours_note: trimmedSpecialNote,
              version: created.version,
            },
          });
        } catch (hoursErr) {
          setCreatedShop({ id: created.id, version: created.version });
          const message =
            hoursErr instanceof Error ? hoursErr.message : "Failed to save operating hours.";
          setFormError(
            `${created.name} was created, but saving operating hours failed: ${message} Save again to retry only the hours (no duplicate shop will be created).`,
          );
          if (hoursErr instanceof ApiProblemError && hoursErr.status === 422) {
            setServerHoursError(hoursErr.fieldErrors().intervals ?? hoursErr.message);
          }
          return;
        }
      }

      navigate(`/shops/${created.id}`);
    } catch (err) {
      if (err instanceof ApiProblemError && err.status === 422) {
        const errs = err.fieldErrors();
        setFieldErrors(errs);
        setServerHoursError(errs.intervals);
        setFormError(err.message);
        return;
      }
      setFormError(err instanceof Error ? err.message : "Failed to create shop.");
    } finally {
      setIsSubmitting(false);
    }
  }

  async function handleReloadLatest() {
    let latest = conflictState?.latestShop ?? null;
    if (!latest) {
      const refetched = await detailQuery.refetch();
      latest = refetched.data?.shop ?? null;
    }
    if (latest) {
      applyLoadedShop(latest);
    }
  }

  async function handleRetryConflict() {
    let latestVersion = conflictState?.latestShop?.version ?? null;
    if (latestVersion === null) {
      const refetched = await detailQuery.refetch();
      latestVersion = refetched.data?.shop?.version ?? null;
    }
    if (latestVersion === null) {
      return;
    }
    setBaseVersion(latestVersion);
    setConflictState(null);
    await submitEdit(latestVersion);
  }

  if (mode === "edit") {
    if (detailQuery.isLoading) {
      return <div className="shop-form-loading">Loading shop…</div>;
    }
    if (detailQuery.isError || !detailQuery.data?.shop) {
      return (
        <div className="shop-form-page">
          <Link to="/" className="shop-form-back">
            ← Explore
          </Link>
          <Notice tone="error">
            {detailQuery.error?.message ?? "Shop not found."}
          </Notice>
        </div>
      );
    }
  }

  const backTo = mode === "edit" && shopId ? `/shops/${shopId}` : "/";
  const backLabel = mode === "edit" ? "← Back to shop" : "← Explore";
  const isBusy =
    isSubmitting ||
    createMutation.isPending ||
    updateMutation.isPending ||
    replaceHoursMutation.isPending;

  return (
    <div className="shop-form-page">
      <header className="shop-form-header">
        <Link to={backTo} className="shop-form-back">
          {backLabel}
        </Link>
        <p className="shop-form-eyebrow">Canonical facts · Shared catalog</p>
        <h1 className="page-title">
          {mode === "create" ? "Add coffee shop" : "Edit shop facts"}
        </h1>
        <p className="page-subtitle">
          Observable venue details and weekly hours only. Personal opinions and time-of-day
          observations live in reviews, never here.
        </p>
      </header>

      <Card
        title="Look up a place"
        description={
          mode === "create"
            ? "Search OpenStreetMap or Google Places to pre-fill address, coordinates, links, and hours — or enter everything manually below."
            : "Optionally fetch fresh address, coordinates, links, or hours from an external provider."
        }
      >
        {mode === "edit" ? (
          <div className="shop-form-lookup-toggle">
            <Button
              type="button"
              variant="secondary"
              aria-expanded={lookupOpen}
              onClick={() => setLookupOpen((open) => !open)}
            >
              {lookupOpen ? "Hide place lookup" : "Look up place to refresh address or hours"}
            </Button>
          </div>
        ) : null}

        {lookupOpen ? (
          <PlaceSearchInput
            onSelect={handlePlaceSelect}
            biasLat={biasLat}
            biasLng={biasLng}
          />
        ) : null}

        {importNotice ? <Notice tone="success">{importNotice}</Notice> : null}
      </Card>

      <form className="shop-form" noValidate onSubmit={(e) => void handleSubmit(e)}>
        <Card title="Identity & stay format">
          <div className="shop-form-grid">
            <TextField
              label="Shop name"
              required
              maxLength={200}
              value={form.name}
              error={fieldErrors.name}
              onChange={(e) => updateField("name", e.target.value)}
            />
            <TextField
              label="Brand or group (optional)"
              placeholder="e.g. Heart Coffee Roasters"
              value={form.brand_group}
              error={fieldErrors.brand_group}
              onChange={(e) => updateField("brand_group", e.target.value)}
            />
          </div>

          <div className="shop-form-grid">
            <div className="ui-field">
              <label className="ui-field__label" htmlFor={statusId}>
                Status
              </label>
              <select
                id={statusId}
                className="ui-field__input shop-form-select"
                value={form.status}
                onChange={(e) => updateField("status", e.target.value as ShopStatus)}
              >
                {SHOP_STATUS_OPTIONS.map((option) => (
                  <option key={option} value={option}>
                    {SHOP_STATUS_LABELS[option]}
                  </option>
                ))}
              </select>
            </div>
            {(roastersQuery.data?.items?.length ?? 0) > 0 || form.roaster_id ? (
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={roasterId}>
                  On-site / House roaster (optional)
                </label>
                <select
                  id={roasterId}
                  className="ui-field__input shop-form-select"
                  value={form.roaster_id}
                  onChange={(e) => updateField("roaster_id", e.target.value)}
                >
                  <option value="">None</option>
                  {(roastersQuery.data?.items ?? []).map((roaster) => (
                    <option key={roaster.id} value={roaster.id}>
                      {roaster.name}
                    </option>
                  ))}
                  {form.roaster_id &&
                  !(roastersQuery.data?.items ?? []).some((r) => r.id === form.roaster_id) ? (
                    <option value={form.roaster_id}>Current roaster ({form.roaster_id})</option>
                  ) : null}
                </select>
              </div>
            ) : null}
          </div>

          <div className="ui-rating" role="group" aria-label="Stay format">
            <div className="ui-rating__header">
              <span className="ui-rating__label">Stay format</span>
              <span className="ui-rating__state">
                {form.stay_format ? STAY_FORMAT_LABELS[form.stay_format] : "Unspecified"}
              </span>
            </div>
            <div className="stay-format-grid">
              {STAY_FORMAT_OPTIONS.map((option) => {
                const selected = form.stay_format === option;
                return (
                  <button
                    key={option}
                    type="button"
                    className="stay-format-card"
                    aria-pressed={selected}
                    onClick={() => updateField("stay_format", selected ? null : option)}
                  >
                    <span className="stay-format-card__title">{STAY_FORMAT_LABELS[option]}</span>
                    <span className="stay-format-card__desc">
                      {STAY_FORMAT_DESCRIPTIONS[option]}
                    </span>
                  </button>
                );
              })}
            </div>
            <span className="ui-field__hint">
              Structural design of the shop — no subjective vibe tags.
            </span>
          </div>
        </Card>

        <Card title="Location & links">
          <div className="shop-form-grid">
            <TextField
              label="Address line 1"
              value={form.address_line1}
              error={fieldErrors.address_line1}
              onChange={(e) => updateField("address_line1", e.target.value)}
            />
            <TextField
              label="Address line 2 (optional)"
              value={form.address_line2}
              error={fieldErrors.address_line2}
              onChange={(e) => updateField("address_line2", e.target.value)}
            />
          </div>

          <div className="shop-form-grid">
            <TextField
              label="Neighborhood"
              value={form.neighborhood}
              error={fieldErrors.neighborhood}
              onChange={(e) => updateField("neighborhood", e.target.value)}
            />
            <TextField
              label="City"
              value={form.city}
              error={fieldErrors.city}
              onChange={(e) => updateField("city", e.target.value)}
            />
          </div>

          <div className="shop-form-grid--3">
            <TextField
              label="Region / State"
              value={form.region}
              error={fieldErrors.region}
              onChange={(e) => updateField("region", e.target.value)}
            />
            <TextField
              label="Postal code"
              value={form.postal_code}
              error={fieldErrors.postal_code}
              onChange={(e) => updateField("postal_code", e.target.value)}
            />
            <TextField
              label="Country code"
              placeholder="e.g. US"
              value={form.country_code}
              error={fieldErrors.country_code}
              onChange={(e) => updateField("country_code", e.target.value)}
            />
          </div>

          <div className="shop-form-grid--3">
            <TextField
              label="Timezone"
              list={tzListId}
              hint="IANA timezone used to compute Open now (e.g. America/Los_Angeles)."
              value={form.timezone}
              error={fieldErrors.timezone}
              onChange={(e) => updateField("timezone", e.target.value)}
            />
            <TextField
              label="Latitude"
              inputMode="decimal"
              placeholder="e.g. 45.522"
              value={form.lat}
              error={fieldErrors.lat}
              onChange={(e) => updateField("lat", e.target.value)}
            />
            <TextField
              label="Longitude"
              inputMode="decimal"
              placeholder="e.g. -122.658"
              value={form.lng}
              error={fieldErrors.lng}
              onChange={(e) => updateField("lng", e.target.value)}
            />
          </div>
          <datalist id={tzListId}>
            {timezoneOptions.map((tz) => (
              <option key={tz} value={tz} />
            ))}
          </datalist>

          <div className="shop-form-grid--3">
            <TextField
              label="Website URL"
              type="url"
              placeholder="https://example.com"
              value={form.website_url}
              error={fieldErrors.website_url}
              onChange={(e) => updateField("website_url", e.target.value)}
            />
            <TextField
              label="Instagram handle"
              placeholder="@coffeeshop"
              value={form.instagram_handle}
              error={fieldErrors.instagram_handle}
              onChange={(e) => updateField("instagram_handle", e.target.value)}
            />
            <TextField
              label="Maps URL"
              type="url"
              placeholder="https://maps.google.com/..."
              value={form.maps_url}
              error={fieldErrors.maps_url}
              onChange={(e) => updateField("maps_url", e.target.value)}
            />
          </div>
        </Card>

        <Card
          title="Operating hours"
          description="Weekly intervals evaluated in the shop's timezone. Split shifts and overnight closing are supported."
        >
          <HoursEditor
            value={hoursDraft}
            onChange={(next) => {
              setHoursDraft(next);
              setServerHoursError(undefined);
            }}
            specialHoursNote={specialHoursNote}
            onSpecialHoursNoteChange={setSpecialHoursNote}
            serverError={serverHoursError}
          />
        </Card>

        <Card
          title="Seating, connectivity & access"
          description="Strictly objective facts (Wi-Fi existence, not speed or reliability)."
        >
          <div className="fact-bool-grid">
            <FactBooleanControl
              label="Indoor seating"
              value={form.has_indoor_seating}
              onChange={(v) => updateField("has_indoor_seating", v)}
            />
            <FactBooleanControl
              label="Outdoor seating"
              value={form.has_outdoor_seating}
              onChange={(v) => updateField("has_outdoor_seating", v)}
            />
            <FactBooleanControl
              label="Wi-Fi available"
              value={form.has_wifi}
              onChange={(v) => updateField("has_wifi", v)}
            />
            <FactBooleanControl
              label="Restroom"
              value={form.has_restroom}
              onChange={(v) => updateField("has_restroom", v)}
            />
            <FactBooleanControl
              label="Wheelchair accessible"
              value={form.wheelchair_accessible}
              onChange={(v) => updateField("wheelchair_accessible", v)}
            />
            <FactBooleanControl
              label="Dog friendly"
              value={form.dog_friendly}
              onChange={(v) => updateField("dog_friendly", v)}
            />
            <FactBooleanControl
              label="Drive-thru"
              value={form.drive_thru}
              onChange={(v) => updateField("drive_thru", v)}
            />
            <FactBooleanControl
              label="Walk-up window"
              value={form.walk_up_window}
              onChange={(v) => updateField("walk_up_window", v)}
            />
          </div>

          <div className="shop-form-subsection">
            <div className="ui-rating" role="group" aria-label="Seating types">
              <div className="ui-rating__header">
                <span className="ui-rating__label">Seating types</span>
              </div>
              <div className="form-chip-group">
                {SEATING_TYPE_OPTIONS.map((option) => {
                  const active = form.seating_types.includes(option);
                  return (
                    <button
                      key={option}
                      type="button"
                      className={`form-chip${active ? " form-chip--active" : ""}`}
                      aria-pressed={active}
                      onClick={() => toggleStringOption("seating_types", option)}
                    >
                      {humanizeOption(option)}
                    </button>
                  );
                })}
              </div>
              {extra.seatingTypes.length > 0 ? (
                <span className="ui-field__hint">
                  Additional preserved types: {extra.seatingTypes.map(humanizeOption).join(", ")}
                </span>
              ) : null}
            </div>

            <div className="shop-form-grid">
              <div className="ui-field">
                <label className="ui-field__label" htmlFor={outletId}>
                  Power outlets
                </label>
                <select
                  id={outletId}
                  className="ui-field__input shop-form-select"
                  value={form.outlet_access}
                  onChange={(e) =>
                    updateField("outlet_access", e.target.value as OutletAccess | "")
                  }
                >
                  <option value="">Not specified</option>
                  {OUTLET_ACCESS_OPTIONS.map((option) => (
                    <option key={option} value={option}>
                      {OUTLET_ACCESS_LABELS[option]}
                    </option>
                  ))}
                </select>
              </div>

              <div className="ui-field">
                <label className="ui-field__label" htmlFor={laptopId}>
                  Laptop policy
                </label>
                <select
                  id={laptopId}
                  className="ui-field__input shop-form-select"
                  value={form.laptop_policy}
                  onChange={(e) =>
                    updateField("laptop_policy", e.target.value as LaptopPolicy | "")
                  }
                >
                  <option value="">Not specified</option>
                  {LAPTOP_POLICY_OPTIONS.map((option) => (
                    <option key={option} value={option}>
                      {LAPTOP_POLICY_LABELS[option]}
                    </option>
                  ))}
                </select>
              </div>
            </div>

            <div className="ui-rating" role="group" aria-label="Price tier">
              <div className="ui-rating__header">
                <span className="ui-rating__label">Price tier</span>
                <span className="ui-rating__state">
                  {form.price_tier ? "$".repeat(form.price_tier) : "Not specified"}
                </span>
              </div>
              <div className="ui-segmented">
                {PRICE_TIER_OPTIONS.map((tier) => (
                  <button
                    key={tier}
                    type="button"
                    className="ui-segmented__option"
                    aria-pressed={form.price_tier === tier}
                    onClick={() => updateField("price_tier", form.price_tier === tier ? null : tier)}
                  >
                    {"$".repeat(tier)}
                  </button>
                ))}
              </div>
            </div>

            <div className="ui-rating" role="group" aria-label="Payment methods">
              <div className="ui-rating__header">
                <span className="ui-rating__label">Payment methods</span>
              </div>
              <div className="form-chip-group">
                {PAYMENT_METHOD_OPTIONS.map((option) => {
                  const active = form.payment_methods.includes(option);
                  return (
                    <button
                      key={option}
                      type="button"
                      className={`form-chip${active ? " form-chip--active" : ""}`}
                      aria-pressed={active}
                      onClick={() => toggleStringOption("payment_methods", option)}
                    >
                      {humanizeOption(option)}
                    </button>
                  );
                })}
              </div>
              {extra.paymentMethods.length > 0 ? (
                <span className="ui-field__hint">
                  Additional preserved methods:{" "}
                  {extra.paymentMethods.map(humanizeOption).join(", ")}
                </span>
              ) : null}
            </div>

            <div className="shop-form-grid">
              <TextField
                label="Parking info (optional)"
                value={form.parking_info}
                onChange={(e) => updateField("parking_info", e.target.value)}
              />
              <TextField
                label="Transit info (optional)"
                value={form.transit_info}
                onChange={(e) => updateField("transit_info", e.target.value)}
              />
            </div>
          </div>
        </Card>

        <Card title="Offerings & equipment">
          <div className="shop-form-disclosure">
            <span className="shop-form-muted">
              Optional catalog details for brew methods, food/drink options, and bar gear.
            </span>
            <Button
              type="button"
              variant="secondary"
              aria-expanded={offeringsOpen}
              aria-controls={offeringsPanelId}
              onClick={() => setOfferingsOpen((open) => !open)}
            >
              {offeringsOpen ? "Hide offerings & equipment" : "Edit offerings & equipment"}
            </Button>
          </div>

          {offeringsOpen ? (
            <div id={offeringsPanelId} className="shop-form-subsection">
              <div className="ui-rating" role="group" aria-label="Offerings">
                <div className="ui-rating__header">
                  <span className="ui-rating__label">Offerings</span>
                </div>
                <div className="form-chip-group">
                  {OFFERING_TOGGLE_OPTIONS.map((option) => {
                    const active = form.offering_values[option.key] === true;
                    return (
                      <button
                        key={option.key}
                        type="button"
                        className={`form-chip${active ? " form-chip--active" : ""}`}
                        aria-pressed={active}
                        onClick={() => toggleOffering(option.key)}
                      >
                        {option.label}
                      </button>
                    );
                  })}
                </div>
              </div>

              <div className="shop-form-grid">
                <TextField
                  label="Alternative milk upcharge (optional)"
                  placeholder="e.g. $0.75"
                  value={form.milk_upcharge}
                  onChange={(e) => updateField("milk_upcharge", e.target.value)}
                />
                <FactBooleanControl
                  label="On-site roaster"
                  value={form.on_site_roaster}
                  onChange={(v) => updateField("on_site_roaster", v)}
                />
              </div>

              <div className="shop-form-grid">
                <TextField
                  label="Espresso machine (optional)"
                  placeholder="e.g. La Marzocco Linea PB"
                  value={form.espresso_machine}
                  onChange={(e) => updateField("espresso_machine", e.target.value)}
                />
                <TextField
                  label="Grinders (optional)"
                  placeholder="e.g. Mahlkönig EK43, Mythos One"
                  value={form.grinders}
                  onChange={(e) => updateField("grinders", e.target.value)}
                />
              </div>
            </div>
          ) : null}
        </Card>

        <Card title="Save">
          <TextField
            label="Change summary (optional)"
            placeholder="e.g. Updated summer hours and verified Wi-Fi"
            value={form.change_summary}
            onChange={(e) => updateField("change_summary", e.target.value)}
          />

          {conflictState ? (
            <div className="conflict-panel" role="alert">
              <h3 className="conflict-panel__title">Version conflict detected</h3>
              <p className="conflict-panel__body">
                {conflictState.partialSavedVersion !== null
                  ? `Shop facts were saved as v${conflictState.partialSavedVersion}, but saving operating hours conflicted with a newer change (`
                  : `This shop was updated elsewhere while you were editing (your draft is based on v${baseVersion}, `}
                {conflictState.latestShop
                  ? `latest saved version is v${conflictState.latestShop.version}).`
                  : conflictState.fetchingLatest
                    ? "checking latest version…)."
                    : "latest version could not be loaded)."}
              </p>
              <div className="conflict-panel__actions">
                <Button
                  type="button"
                  variant="secondary"
                  disabled={conflictState.fetchingLatest || isBusy}
                  onClick={() => void handleReloadLatest()}
                >
                  Reload latest version
                </Button>
                <Button
                  type="button"
                  variant="primary"
                  disabled={conflictState.fetchingLatest || isBusy}
                  onClick={() => void handleRetryConflict()}
                >
                  {conflictState.latestShop
                    ? `Retry saving my edits (v${conflictState.latestShop.version})`
                    : "Retry saving my edits"}
                </Button>
              </div>
            </div>
          ) : null}

          {formError ? (
            <Notice tone="error">
              <div className="shop-form-notice-row">
                <span>{formError}</span>
                {createdShop ? (
                  <Link
                    to={`/shops/${createdShop.id}`}
                    className="ui-button ui-button--secondary"
                  >
                    View created shop
                  </Link>
                ) : null}
              </div>
            </Notice>
          ) : null}

          <div className="shop-form-actions">
            <Button type="submit" loading={isBusy}>
              {mode === "create"
                ? createdShop
                  ? "Retry saving hours"
                  : "Create shop"
                : "Save changes"}
            </Button>
            <Link to={backTo} className="ui-button ui-button--ghost">
              Cancel
            </Link>
          </div>
        </Card>
      </form>
    </div>
  );
}
