import type { LayoutLoad } from "./$types";
import { requireAuth } from "@/utils/guards";

export const load: LayoutLoad = ({ url }) => {
  // Anybody may check a file. A signed-in person does it inside the cabinet.
  if (url.pathname !== "/verify") {
    requireAuth(url.pathname + url.search);
  }
};
