// Numbers and dates of a field as pkg/pdf/overlay/format.go prints them into the PDF.
import { numberFrom } from "./answers";

interface NumberFormat {
  thousands: string;
  point: string;
  before?: string;
  after?: string;
  money?: boolean;
}

const NUMBER_FORMATS: Record<string, NumberFormat> = {
  comma: { thousands: ",", point: "." },
  dot: { thousands: ".", point: "," },
  space: { thousands: " ", point: "," },
  usd: { thousands: ",", point: ".", before: "$", money: true },
  eur: { thousands: ".", point: ",", before: "€", money: true },
  gbp: { thousands: ",", point: ".", before: "£", money: true },
  percent: { thousands: "", point: ".", after: "%" }
};

const shortest = new Intl.NumberFormat("en-US", { useGrouping: false, maximumFractionDigits: 20 });

/** Two decimals. A tie goes to the even cent, as in Go, where toFixed goes up. */
function cents(size: number): string {
  const tie = (size * 8) % 2 === 1; // .125, .375, .625 and .875 are the exact ties
  const down = Math.floor(size * 100);
  return tie && down % 2 === 0 ? (down / 100).toFixed(2) : size.toFixed(2);
}

/** A text that is no number stays as it is. */
export function formatNumber(value: string, format: string): string {
  const number = numberFrom(value);
  if (!Number.isFinite(number)) {
    return value;
  }
  const look = NUMBER_FORMATS[format];
  if (!look) {
    return value.trim().replace(",", "."); // as it is sent, see sendValues
  }
  const size = Math.abs(number);
  const [whole, fraction] = (look.money ? cents(size) : shortest.format(size)).split(".");
  const grouped = whole.replace(/\B(?=(\d{3})+$)/g, look.thousands);
  const digits = fraction ? grouped + look.point + fraction : grouped;
  return `${look.before ?? ""}${number < 0 ? "-" : ""}${digits}${look.after ?? ""}`;
}

/** English, as in the PDF, whatever the language of the page is. */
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

const DATE_PARTS: Record<string, (year: string, month: string, day: string) => string> = {
  YYYY: (year) => year,
  YY: (year) => year.slice(2),
  MMMM: (_, month) => MONTHS[Number(month) - 1],
  MMM: (_, month) => MONTHS[Number(month) - 1].slice(0, 3),
  MM: (_, month) => month,
  M: (_, month) => String(Number(month)),
  DD: (_, __, day) => day,
  D: (_, __, day) => String(Number(day))
};

/** Year, month and day of a text that starts with a real date of the calendar. */
function dayOf(value: string): string[] | null {
  const text = value.slice(0, 10);
  const date = new Date(`${text}T00:00:00Z`);
  const real = /^\d{4}-\d{2}-\d{2}$/.test(text) && !Number.isNaN(date.getTime());
  return real && date.toISOString().startsWith(text) ? text.split("-") : null;
}

/** A value that is no date, or a pattern with other letters than the parts, stays as it is. */
export function formatDate(value: string, pattern: string): string {
  const day = dayOf(value.trim());
  const shape = pattern || "DD/MM/YYYY";
  const part = /Y+|M+|D+|[A-Za-z]/g;
  const parts = shape.match(part);
  if (!day || !parts?.every((found) => found in DATE_PARTS)) {
    return value;
  }
  const [year, month, date] = day;
  return shape.replace(part, (found) => DATE_PARTS[found](year, month, date));
}
