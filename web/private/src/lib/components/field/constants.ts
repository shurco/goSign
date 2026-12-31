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
