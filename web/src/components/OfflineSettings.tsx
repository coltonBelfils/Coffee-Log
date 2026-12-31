import { useState } from "react";
import { purgeOfflineCaches } from "../state/offlineData";
import { usePwa, type OfflineSupport } from "../state/pwa";
import { Button } from "./ui/Button";
import { Notice } from "./ui/Notice";

const OFFLINE_LABEL: Record<OfflineSupport, string> = {
  ready: "Ready",
  preparing: "Setting up…",
  failed: "Couldn't be set up",
  unsupported: "Not available",
};

/** Contents of the "App & offline" card on the Account page. */
export function OfflineSettings({ appName }: { appName: string }) {
  const { installed, canInstall, install, offlineSupport } = usePwa();
  const [removing, setRemoving] = useState(false);
  const [result, setResult] = useState<{ tone: "success" | "error"; text: string } | null>(null);
  const worksOffline = offlineSupport === "ready" || offlineSupport === "preparing";

  async function handleRemove() {
    setRemoving(true);
    setResult(null);
    try {
      await purgeOfflineCaches();
      setResult({ tone: "success", text: "Saved copies removed from this device." });
    } catch {
      setResult({ tone: "error", text: "Couldn't remove the saved copies. Try again." });
    } finally {
      setRemoving(false);
    }
  }

  return (
    <div className="stack-md">
      <div className="key-value-list">
        <div className="key-value-row">
          <span className="key-label">App</span>
          <span>{installed ? "Installed" : "Open in browser"}</span>
        </div>
        <div className="key-value-row">
          <span className="key-label">Offline reading</span>
          <span>{OFFLINE_LABEL[offlineSupport]}</span>
        </div>
      </div>

      {installed ? null : canInstall ? (
        <div>
          <Button variant="secondary" onClick={() => void install()}>
            Install {appName}
          </Button>
        </div>
      ) : (
        <p className="detail-muted">
          To install on iPhone or iPad, tap Share, then Add to Home Screen. In other browsers, look for
          Install in the menu.
        </p>
      )}

      {worksOffline ? (
        <>
          <p className="detail-muted">
            Pages and photos you open are saved on this device so you can read them offline. Your
            private notes are never kept. Signing out removes everything that was saved.
          </p>
          {result ? <Notice tone={result.tone}>{result.text}</Notice> : null}
          <div>
            <Button variant="secondary" loading={removing} onClick={() => void handleRemove()}>
              Remove saved copies
            </Button>
          </div>
        </>
      ) : (
        <p className="detail-muted">
          {offlineSupport === "failed"
            ? "Reload the page to try again."
            : "Offline reading needs HTTPS and a current browser."}
        </p>
      )}
    </div>
  );
}
