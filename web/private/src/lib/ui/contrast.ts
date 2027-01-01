/** WCAG relative luminance of `#rgb` or `#rrggbb`. */
function luminance(color: string): number {
  const hex = color.replace("#", "").replace(/^(.)(.)(.)$/, "$1$1$2$2$3$3");
  const [r, g, b] = [0, 2, 4].map((at) => {
    const channel = parseInt(hex.slice(at, at + 2), 16) / 255;
    return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

/** WCAG contrast of two hex colours, from 1 to 21. */
export function contrast(a: string, b: string): number {
  const [dark, light] = [luminance(a), luminance(b)].sort((x, y) => x - y);
  return (light + 0.05) / (dark + 0.05);
}

/** White or black, whichever reads better on `color`. internal/brand has the same rule. */
export function inkOn(color: string): "#fff" | "#000" {
  return contrast("#fff", color) > contrast("#000", color) ? "#fff" : "#000";
}
