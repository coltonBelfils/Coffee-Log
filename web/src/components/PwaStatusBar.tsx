import { useState } from "react";
import { usePwa } from "../state/pwa";
import { Button } from "./ui/Button";

/** Connection and update messages under the top bar. The live region stays mounted so changes are announced. */
export function PwaStatusBar({ appName }: { appName: string }) {
  const { connection, retryConnection, updateReady, applyUpdate, dismissUpdate } = usePwa();
  const [checking, setChecking] = useState(false);

  async function handleRetry() {
    setChecking(true);
    await retryConnection();
    setChecking(false);
  }

  let content = null;
  if (connection === "offline") {
    content = (
      <div className="status-bar status-bar--offline">
        <p className="status-bar__text">
          <strong>You're offline.</strong> Showing saved copies. You can't save changes.
        </p>
      </div>
    );
  } else if (connection === "unreachable") {
    content = (
      <div className="status-bar status-bar--offline">
        <p className="status-bar__text">
          <strong>Can't reach the server.</strong> Showing saved copies. You can't save changes.
        </p>
        <Button variant="secondary" loading={checking} onClick={() => void handleRetry()}>
          Try again
        </Button>
      </div>
    );
  } else if (updateReady) {
    content = (
      <div className="status-bar">
        <p className="status-bar__text">A new version of {appName} is ready.</p>
        <div className="status-bar__actions">
          <Button variant="ghost" onClick={dismissUpdate}>
            Later
          </Button>
          <Button onClick={applyUpdate}>Reload</Button>
        </div>
      </div>
    );
  }

  return <div role="status">{content}</div>;
}
