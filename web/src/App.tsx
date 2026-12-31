import { useEffect, useState } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { UnreachableError } from "./api/client";
import { isWebAuthnSupported } from "./api/webauthn";
import { AppShell } from "./components/AppShell";
import { PasskeyEnrollmentPrompt } from "./components/PasskeyManager";
import { Button } from "./components/ui/Button";
import { Notice } from "./components/ui/Notice";
import { AccountPage } from "./pages/AccountPage";
import { BeanDetailPage } from "./pages/BeanDetailPage";
import { BeanFormPage } from "./pages/BeanFormPage";
import { BeansLibraryPage } from "./pages/BeansLibraryPage";
import { BootstrapPage } from "./pages/BootstrapPage";
import { ExplorePage } from "./pages/ExplorePage";
import { ListDetailPage } from "./pages/ListDetailPage";
import { ListsPage } from "./pages/ListsPage";
import { LoginPage } from "./pages/LoginPage";
import { RegisterPage } from "./pages/RegisterPage";
import { RoasterDetailPage } from "./pages/RoasterDetailPage";
import { RoasterFormPage } from "./pages/RoasterFormPage";
import { RoastersPage } from "./pages/RoastersPage";
import { ShopDetailPage } from "./pages/ShopDetailPage";
import { ShopFormPage } from "./pages/ShopFormPage";
import { VisitsDiaryPage } from "./pages/VisitsDiaryPage";
import { useAppName, useAuthStatus, useCurrentUser } from "./state/auth";

function StartupError({
  error,
  whatFailed,
  onRetry,
}: {
  error: Error;
  whatFailed: string;
  onRetry: () => void;
}) {
  return (
    <div className="auth-layout">
      <div className="auth-panel">
        <Notice tone="error">
          {error instanceof UnreachableError
            ? "Can't reach the server. Check your connection, then try again."
            : `${whatFailed}: ${error.message}`}
        </Notice>
        <Button onClick={onRetry}>Try again</Button>
      </div>
    </div>
  );
}

export function AppRoutes() {
  const appName = useAppName();
  const statusQuery = useAuthStatus();
  const needsBootstrap = statusQuery.data?.needs_bootstrap ?? false;
  const passkeysEnabled = statusQuery.data?.passkeys_enabled ?? false;
  const userQuery = useCurrentUser(statusQuery.isSuccess && !needsBootstrap);
  const [showPasskeyPrompt, setShowPasskeyPrompt] = useState(false);

  function handleAccountCreated() {
    if (passkeysEnabled && isWebAuthnSupported()) {
      setShowPasskeyPrompt(true);
    }
  }

  useEffect(() => {
    document.title = appName;
  }, [appName]);

  if (statusQuery.isLoading) {
    return <div className="loading-screen">Loading…</div>;
  }

  if (statusQuery.isError) {
    return (
      <StartupError
        error={statusQuery.error}
        whatFailed="Unable to connect to the server"
        onRetry={() => void statusQuery.refetch()}
      />
    );
  }

  if (needsBootstrap) {
    return (
      <Routes>
        <Route
          path="*"
          element={<BootstrapPage appName={appName} onAccountCreated={handleAccountCreated} />}
        />
      </Routes>
    );
  }

  if (userQuery.isLoading) {
    return <div className="loading-screen">Loading…</div>;
  }

  if (userQuery.isError) {
    return (
      <StartupError
        error={userQuery.error}
        whatFailed="Unable to verify your session"
        onRetry={() => void userQuery.refetch()}
      />
    );
  }

  const user = userQuery.data;
  if (!user) {
    return (
      <Routes>
        <Route
          path="/login"
          element={<LoginPage appName={appName} passkeysEnabled={passkeysEnabled} />}
        />
        <Route
          path="/register"
          element={<RegisterPage appName={appName} onAccountCreated={handleAccountCreated} />}
        />
        <Route path="*" element={<Navigate to="/login" replace />} />
      </Routes>
    );
  }

  if (showPasskeyPrompt && passkeysEnabled && isWebAuthnSupported()) {
    return (
      <PasskeyEnrollmentPrompt
        appName={appName}
        onDone={() => setShowPasskeyPrompt(false)}
      />
    );
  }

  return (
    <Routes>
      <Route element={<AppShell appName={appName} />}>
        <Route path="/" element={<ExplorePage />} />
        <Route path="/shops/new" element={<ShopFormPage mode="create" />} />
        <Route
          path="/shops/:shopId"
          element={
            <ShopDetailPage
              currentUser={user}
              userCount={statusQuery.data?.user_count ?? 1}
            />
          }
        />
        <Route path="/shops/:shopId/edit" element={<ShopFormPage mode="edit" />} />
        <Route path="/beans" element={<BeansLibraryPage />} />
        <Route path="/beans/new" element={<BeanFormPage mode="create" />} />
        <Route
          path="/beans/:beanId"
          element={
            <BeanDetailPage
              currentUser={user}
              userCount={statusQuery.data?.user_count ?? 1}
            />
          }
        />
        <Route path="/beans/:beanId/edit" element={<BeanFormPage mode="edit" />} />
        <Route path="/roasters" element={<RoastersPage />} />
        <Route path="/roasters/new" element={<RoasterFormPage mode="create" />} />
        <Route
          path="/roasters/:roasterId"
          element={
            <RoasterDetailPage
              currentUser={user}
              userCount={statusQuery.data?.user_count ?? 1}
            />
          }
        />
        <Route path="/roasters/:roasterId/edit" element={<RoasterFormPage mode="edit" />} />
        <Route path="/visits" element={<VisitsDiaryPage />} />
        <Route
          path="/lists"
          element={
            <ListsPage currentUser={user} userCount={statusQuery.data?.user_count ?? 1} />
          }
        />
        <Route
          path="/lists/:listId"
          element={
            <ListDetailPage currentUser={user} userCount={statusQuery.data?.user_count ?? 1} />
          }
        />
        <Route
          path="/account"
          element={
            <AccountPage user={user} appName={appName} passkeysEnabled={passkeysEnabled} />
          }
        />
        <Route path="/login" element={<Navigate to="/" replace />} />
        <Route path="/register" element={<Navigate to="/" replace />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Route>
    </Routes>
  );
}

export function App() {
  return (
    <BrowserRouter>
      <AppRoutes />
    </BrowserRouter>
  );
}
