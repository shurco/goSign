interface DefInterface {
  [key: string]: string;
}

export const fieldNames: DefInterface = {
  text: "Text",
  number: "Number",
  signature: "Signature",
  initials: "Initials",
  date: "Date",
  image: "Image",
  file: "File",
  select: "Select",
  checkbox: "Checkbox",
  multiple: "Multiple",
  radio: "Radio",
  cells: "Cells",
  stamp: "Stamp",
  payment: "Payment",
  phone: "Phone"
};

export const fieldIcons: DefInterface = {
  text: "text-size",
  number: "number",
  signature: "writing-sign",
  initials: "letter-case-upper",
  date: "calendar-event",
  image: "photo",
  file: "paperclip",
  checkbox: "checkbox",
  radio: "circle-dot",
  select: "select",
  multiple: "checks",
  cells: "columns-3",
  stamp: "rubber-stamp",
  payment: "credit-card",
  phone: "phone-check"
};

// Types offered for new fields. Payment does not work yet; old templates keep its name and icon above.
export const paletteTypes: string[] = Object.keys(fieldIcons).filter((type) => type !== "payment");

export const subColors: string[] = [
  "bg-red-500",
  "bg-sky-500",
  "bg-emerald-500",
  "bg-yellow-300",
  "bg-purple-600",
  "bg-pink-500",
  "bg-cyan-500",
  "bg-orange-500",
  "bg-lime-500",
  "bg-indigo-500"
];

export const subNames: string[] = [
  "First Party",
  "Second Party",
  "Third Party",
  "Fourth Party",
  "Fifth Party",
  "Sixth Party",
  "Seventh Party",
  "Eighth Party",
  "Ninth Party",
  "Tenth Party"
];

export const borderColors: string[] = [
  "border-red-500/80",
  "border-sky-500/80",
  "border-emerald-500/80",
  "border-yellow-300/80",
  "border-purple-600/80",
  "border-pink-500/80",
  "border-cyan-500/80",
  "border-orange-500/80",
  "border-lime-500/80",
  "border-indigo-500/80"
];

export const bgColors: string[] = [
  "bg-red-100/80",
  "bg-sky-100/80",
  "bg-emerald-100/80",
  "bg-yellow-100/80",
  "bg-purple-100/80",
  "bg-pink-100/80",
  "bg-cyan-100/80",
  "bg-orange-100/80",
  "bg-lime-100/80",
  "bg-indigo-100/80"
];
