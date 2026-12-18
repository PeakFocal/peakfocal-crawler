// SPDX-License-Identifier: Apache-2.0
import { createContext, type ReactNode, useContext } from "react";
import { useStore } from "zustand";
import type { Api } from "../api/api";
import { type Extensions, noExtensions } from "../extensions/registry";
import type { AppState, AppStore } from "./app";
import type { GridState, GridStore } from "./grid";

interface Stores {
  api: Api;
  app: AppStore;
  grid: GridStore;
  /** Screens, navigation entries and finding actions another app registers; none when absent. */
  extensions?: Extensions;
}

const Ctx = createContext<Stores | null>(null);

export function StoresProvider({ stores, children }: { stores: Stores; children: ReactNode }) {
  return <Ctx.Provider value={stores}>{children}</Ctx.Provider>;
}

function useStores(): Stores {
  const s = useContext(Ctx);
  if (!s) throw new Error("StoresProvider missing");
  return s;
}

export function useApi(): Api {
  return useStores().api;
}

export function useExtensions(): Extensions {
  return useStores().extensions ?? noExtensions;
}

export function useApp<T>(select: (s: AppState) => T): T {
  return useStore(useStores().app, select);
}

export function useGrid<T>(select: (s: GridState) => T): T {
  return useStore(useStores().grid, select);
}

export function useGridStore(): GridStore {
  return useStores().grid;
}

export function useAppStore(): AppStore {
  return useStores().app;
}
