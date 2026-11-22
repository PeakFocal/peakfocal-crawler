// SPDX-License-Identifier: Apache-2.0
import "@fontsource-variable/inter";
import "@fontsource-variable/space-grotesk";
import "@fontsource-variable/jetbrains-mono";
import "./styles.css";

import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { App } from "./App";
import { wailsApi } from "./api/wails";
import { brand } from "./generated/brand";
import { createAppStore } from "./store/app";
import { StoresProvider } from "./store/context";
import { createGridStore } from "./store/grid";

document.title = brand.name;

const stores = { api: wailsApi, app: createAppStore(wailsApi), grid: createGridStore(wailsApi) };
void stores.app.getState().init();

const root = document.getElementById("root");
if (root) {
  createRoot(root).render(
    <StrictMode>
      <StoresProvider stores={stores}>
        <App />
      </StoresProvider>
    </StrictMode>,
  );
}
