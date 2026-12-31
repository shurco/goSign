import { OrganizationRoleViewer, type Profile } from "@/models";
import { apiGet } from "@/services/api";

// Shared by the layouts, so that nothing flickers when they change. It lives only in memory:
// the server alone knows the organization and the rights of the user.
let profile = $state<Profile | null>(null);
let loadFailed = $state(false);

if (typeof window !== "undefined") {
  window.addEventListener("gosign:clear-admin-cache", () => {
    profile = null;
  });
}

/** The user, the organization they work in and their rights, from /users/me. */
export function useCurrentUser() {
  async function loadUserData(): Promise<void> {
    loadFailed = false;
    try {
      const response = await apiGet<Profile>("/users/me");
      profile = response.data;
    } catch (error) {
      loadFailed = true;
      console.error("Failed to load user data:", error);
    }
  }

  return {
    /** Null until the server has answered */
    get profile() {
      return profile;
    },
    /** The last request for the profile has failed */
    get loadFailed() {
      return loadFailed;
    },
    get userData() {
      return profile?.user ?? null;
    },
    get organization() {
      return profile?.organization ?? null;
    },
    get isAdmin() {
      return profile?.server_admin ?? false;
    },
    /** A viewer creates nothing. False until the profile is here. The server checks the right. */
    get canCreate() {
      return profile !== null && profile.organization.role !== OrganizationRoleViewer;
    },
    loadUserData,
    /** Takes the profile that the server has returned with a change */
    keep(changed: Profile): void {
      profile = changed;
    }
  };
}
