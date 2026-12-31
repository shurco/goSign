// The value of the author as the server prints it into a place, see pkg/pdf/overlay/format.go.
import { DEFAULT_DATE_FORMAT, hasOptions, SIGNING_DATE, type Field, type Place } from "./form";

const NUMBER = /^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$/;

/** thousands, point, currency before, sign after, always two decimals */
const NUMBER_STYLES: Record<string, [string, string, string, string, boolean?]> = {
  comma: [",", ".", "", ""],
  dot: [".", ",", "", ""],
  space: [" ", ",", "", ""],
  usd: [",", ".", "$", "", true],
  eur: [".", ",", "€", "", true],
  gbp: [",", ".", "£", "", true],
  percent: ["", ".", "", "%"]
};

/** All digits of a number, without the exponent that String() writes for the very small ones. */
const digitsOf = (number: number) => number.toLocaleString("en-US", { useGrouping: false, maximumFractionDigits: 20 });

/** toFixed rounds an exact half up, the server rounds it to the even digit. */
function twoDecimals(size: number): string {
  // Only an odd number of eighths lies exactly between two hundredths
  const down = Math.floor(size * 100);
  return ((size * 8) % 2 === 1 && down % 2 === 0 ? down / 100 : size).toFixed(2);
}

export function formatNumber(value: string, format: string): string {
  const text = value.trim();
  const number = Number(text);
  const style = NUMBER_STYLES[format];
  if (!style || !NUMBER.test(text) || !Number.isFinite(number)) {
    return text;
  }
  const [thousands, point, before, after, money] = style;
  const size = Math.abs(number);
  const plain = String(size).includes("e") ? digitsOf(size) : String(size);
  const [whole, fraction] = (money ? twoDecimals(size) : plain).split(".");
  const grouped = whole.replace(/\B(?=(\d{3})+$)/g, thousands);
  return before + (number < 0 ? "-" : "") + grouped + (fraction ? point + fraction : "") + after;
}

const MONTHS = [
  "January",
  "February",
  "March",
  "April",
  "May",
  "June",
  "July",
  "August",
  "September",
  "October",
  "November",
  "December"
];

type DateParts = [year: string, month: number, day: number];

const DATE_PARTS: Record<string, (date: DateParts) => string> = {
  YYYY: ([year]) => year,
  YY: ([year]) => year.slice(2),
  MMMM: ([, month]) => MONTHS[month - 1],
  MMM: ([, month]) => MONTHS[month - 1].slice(0, 3),
  MM: ([, month]) => String(month).padStart(2, "0"),
  M: ([, month]) => String(month),
  DD: ([, , day]) => String(day).padStart(2, "0"),
  D: ([, , day]) => String(day)
};

function datePartsOf(text: string): DateParts | null {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(text);
  if (!match) {
    return null;
  }
  const [year, month, day] = [match[1], Number(match[2]), Number(match[3])];
  // Day 0 of the next month is the last day of this one
  const days = new Date(Date.UTC(2000 + (Number(year) % 400), month, 0)).getUTCDate();
  return month >= 1 && month <= 12 && day >= 1 && day <= days ? [year, month, day] : null;
}

/** An ISO date by the pattern of the editor, the value as it is if either is not understood. */
export function formatDate(value: string, pattern: string): string {
  const text = value.trim();
  const format = pattern || DEFAULT_DATE_FORMAT;
  const date = datePartsOf(text);
  const parts = format.match(/Y+|M+|D+|[A-Za-z]/g);
  if (!date || !parts || parts.some((part) => !(part in DATE_PARTS))) {
    return text;
  }
  return format.replace(/Y+|M+|D+/g, (part) => DATE_PARTS[part](date));
}

/** What a place shows of the value. Null: the name of the field. */
export type Shown = { kind: "mark" } | { kind: "text"; text: string } | { kind: "cells"; text: string } | null;

const asText = (text: string): Shown => (text ? { kind: "text", text } : null);

function chosenIn(field: Field, place: Place): Shown {
  const labels = field.options.map((option) => option.label);
  const value = Array.isArray(field.default) ? field.default : [field.default];
  const chosen = value.filter((label): label is string => !!label && labels.includes(label as string));
  if (!place.option_id) {
    return asText(chosen.join(", "));
  }
  const own = field.options.find((option) => option.id === place.option_id)?.label;
  return own && chosen.includes(own) ? { kind: "mark" } : null;
}

/** `signing` is what stands for the date of signing, in the language of the screen. */
export function shownIn(field: Field, place: Place, signing: string): Shown {
  if (field.type === "checkbox") {
    return field.default === true ? { kind: "mark" } : null;
  }
  if (hasOptions(field.type)) {
    return chosenIn(field, place);
  }
  if (!["text", "number", "date", "cells", "phone"].includes(field.type)) {
    return null;
  }
  const value = String(field.default ?? "");
  switch (field.type) {
    case "cells":
      return value ? { kind: "cells", text: value } : null; // each space has its cell
    case "date":
      return asText(value === SIGNING_DATE ? signing : formatDate(value, field.look.format));
    case "number":
      // A number that is stored as one, not as a text, is printed without an exponent
      return asText(
        formatNumber(typeof field.default === "number" ? digitsOf(field.default) : value, field.look.format)
      );
    default:
      return asText(value.trim());
  }
}
