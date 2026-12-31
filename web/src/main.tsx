import { QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { PwaProvider } from "./state/pwa";
import { createAppQueryClient } from "./state/queryClient";
import { ThemeProvider } from "./state/theme";
import "./styles/tokens.css";
import "./styles/base.css";

const queryClient = createAppQueryClient();

const rootEl = document.getElementById("root");
if (!rootEl) {
  throw new Error("Root element #root not found");
}

createRoot(rootEl).render(
  <StrictMode>
    <QueryClientProvider client={queryClient}>
      <ThemeProvider>
        <PwaProvider>
          <App />
        </PwaProvider>
      </ThemeProvider>
    </QueryClientProvider>
  </StrictMode>,
);
