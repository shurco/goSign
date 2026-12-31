// The words of an ending.
import { getLocale, t } from "@/i18n/index.svelte";
import type { Ending } from "./endings";
import type { PortalState } from "./state.svelte";

/** A day and a time with the name of the time zone. */
export function momentText(at: string | undefined, timezone: string | undefined): string {
  if (!at) {
    return "";
  }
  const format: Intl.DateTimeFormatOptions = {
    day: "numeric",
    month: "long",
    hour: "2-digit",
    minute: "2-digit",
    timeZone: timezone || undefined,
    timeZoneName: "short"
  };
  return new Intl.DateTimeFormat(getLocale(), format).format(new Date(at));
}

function justSigned(portal: PortalState): string {
  const { receipt } = portal.submission;
  const { me, timezone } = portal.data!;
  return [
    t("portal.end.signedAt", { time: momentText(receipt!.signed_at, timezone) }),
    receipt!.next_signer ? t("portal.end.next", { name: receipt!.next_signer }) : "",
    receipt!.mailed ? t("portal.end.mail", { email: me.email! }) : t("portal.end.keepLink")
  ]
    .filter(Boolean)
    .join(" ");
}

function signedText(portal: PortalState): { title: string; body: string } {
  const { receipt } = portal.submission;
  if (receipt) {
    const title = receipt.completed ? t("portal.end.allTitle") : t("portal.end.doneTitle");
    return { title, body: justSigned(portal) };
  }
  const done = portal.data?.state === "completed";
  return { title: t("portal.end.alreadyTitle"), body: done ? t("portal.end.allSigned") : t("portal.end.waitOthers") };
}

function declinedMine(portal: PortalState): string {
  const reason = portal.submission.declineReason;
  const time = momentText(portal.data?.me.declined_at, portal.data?.timezone);
  // Not "the sender has been told": only an email tells, and a server may have none
  const why = reason === null ? "" : t("portal.end.reasonSent", { reason: reason || t("portal.end.noReason") });
  return [time && `${time}.`, why].filter(Boolean).join(" ");
}

export function endingText(portal: PortalState, ending: Ending): { title: string; body: string } {
  const texts: Record<Ending, () => { title: string; body: string }> = {
    signed: () => signedText(portal),
    completed: () => ({ title: t("portal.end.allTitle"), body: t("portal.end.allSigned") }),
    declined_mine: () => ({ title: t("portal.end.declinedMineTitle"), body: declinedMine(portal) }),
    declined: () => ({ title: t("portal.end.declinedTitle"), body: t("portal.end.declinedBody") }),
    not_your_turn: () => ({ title: t("portal.end.turnTitle"), body: t("portal.end.turnBody") }),
    expired: () => ({ title: t("portal.end.expiredTitle"), body: t("portal.end.expiredBody") }),
    voided: () => ({ title: t("portal.end.voidedTitle"), body: t("portal.end.voidedBody") }),
    not_found: () => ({ title: t("portal.end.notFoundTitle"), body: t("portal.end.notFoundBody") })
  };
  return texts[ending]();
}
