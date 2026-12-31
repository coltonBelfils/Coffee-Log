import { useEffect, useState } from "react";
import { BrowserRouter, Navigate, Route, Routes } from "react-router-dom";
import { isWebAuthnSupported } from "./api/webauthn";
import { AppShell } from "./components/AppShell";
import { PasskeyEnrollmentPrompt } from "./components/PasskeyManager";
import { Notice } from "./components/ui/Notice";
import { AccountPage } from "./pages/AccountPage";
import { BeansLibraryPage } from "./pages/BeansLibraryPage";
import { BootstrapPage } from "./pages/BootstrapPage";
import { ExplorePage } from "./pages/ExplorePage";
import { LoginPage } from "./pages/LoginPage";
import { PlaceholderPage } from "./pages/PlaceholderPage";
import { RegisterPage } from "./pages/RegisterPage";
import { RoasterDetailPage } from "./pages/RoasterDetailPage";
import { RoasterFormPage } from "./pages/RoasterFormPage";
import { RoastersPage } from "./pages/RoastersPage";
import { ShopDetailPage } from "./pages/ShopDetailPage";
import { ShopFormPage } from "./pages/ShopFormPage";
import { useAppName, useAuthStatus, useCurrentUser } from "./state/auth";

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
      <div className="auth-layout">
        <div className="auth-panel">
          <Notice tone="error">
            Unable to connect to the server: {statusQuery.error.message}
          </Notice>
        </div>
      </div>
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
      <div className="auth-layout">
        <div className="auth-panel">
          <Notice tone="error">
            Unable to verify your session: {userQuery.error.message}
          </Notice>
        </div>
      </div>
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
        <Route
          path="/beans/new"
          element={
            <PlaceholderPage
              title="Add bean"
              subtitle="Bean creation form arrives in the next step."
              cardTitle="Bean form"
              description="Create and edit specific roasts with origins and tasting notes."
            />
          }
        />
        <Route
          path="/beans/:beanId"
          element={
            <PlaceholderPage
              title="Bean detail"
              subtitle="Bean details, reviews, and brew logs arrive in the next step."
              cardTitle="Bean detail"
              description="Origins, bag tasting notes, reviews, brew recipes, and private notes."
            />
          }
        />
        <Route
          path="/beans/:beanId/edit"
          element={
            <PlaceholderPage
              title="Edit bean"
              subtitle="Bean editing arrives in the next step."
              cardTitle="Edit bean"
              description="Update canonical bean specs and origins."
            />
          }
        />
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
        <Route
          path="/lists"
          element={
            <PlaceholderPage
              title="Lists"
              subtitle="Personal collections and saved shops."
              cardTitle="Phase 4 coming up"
              description="Custom lists, offline PWA caching, and multi-user observation summaries arrive in Phase 4."
            />
          }
        />
        <Route
          path="/account"
          element={<AccountPage user={user} passkeysEnabled={passkeysEnabled} />}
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
