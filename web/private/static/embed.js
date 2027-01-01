/*
 * Firmisto embed: shows the signing page of one signer inside your page.
 * Your Firmisto server serves this file at /embed.js. Usage: docs/EMBEDDED_SIGNING.md.
 */
(function () {
  "use strict";

  const EVENTS = ["ready", "resize", "signed", "completed", "declined", "expired", "error"];
  // A browser blocks the frame of a site that is not on the list, and says nothing to anyone
  const SILENCE_MS = 20000;

  function open({ url, container, onEvent = () => {} }) {
    const address = new URL(url, location.href);
    if (address.protocol !== "https:" && address.protocol !== "http:") {
      throw new Error("Firmisto.open: url must be an http or https address");
    }
    // The page inside sends its events to this origin only. A fragment never reaches the server.
    address.hash = new URLSearchParams({ origin: location.origin }).toString();

    const frame = document.createElement("iframe");
    frame.title = "Firmisto";
    frame.src = address.href;
    frame.style.cssText = "display:block;width:100%;height:600px;border:0";
    container.appendChild(frame);

    const silence = setTimeout(() => onEvent({ type: "error", code: "no_answer" }), SILENCE_MS);

    function listen(event) {
      // Any page may post a message: only the frame itself, still on the address of Firmisto, counts
      if (event.origin !== address.origin || event.source !== frame.contentWindow) {
        return;
      }
      const { source, ...message } = event.data || {};
      if (source !== "firmisto" || !EVENTS.includes(message.type)) {
        return;
      }
      clearTimeout(silence);
      if (message.type === "resize") {
        frame.style.height = `${message.height}px`;
      }
      onEvent(message);
    }
    window.addEventListener("message", listen);

    return {
      close() {
        clearTimeout(silence);
        window.removeEventListener("message", listen);
        frame.remove();
      }
    };
  }

  window.Firmisto = { open };
})();
