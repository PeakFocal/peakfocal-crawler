// SPDX-License-Identifier: Apache-2.0
import { createContext, type ReactNode, useContext, useMemo, useState } from "react";
import { useStore } from "zustand";
import type { Api } from "../api/api";
import type { AppState, AppStore } from "./app";
import type { GridState, GridStore } from "./grid";
import { createShellStore, type ShellState, type ShellStore } from "./shell";

interface Stores {
  api: Api;
  app: AppStore;
  grid: GridStore;
  shell: ShellStore;
}

const Ctx = createContext<Stores | null>(null);

/** The shell store is optional: a provider without one gets its own, so a test needs no change. */
export function StoresProvider({
  stores,
  children,
}: {
  stores: Omit<Stores, "shell"> & { shell?: ShellStore };
  children: ReactNode;
}) {
  const [own] = useState(() => createShellStore());
  const { api, app, grid } = stores;
  const shell = stores.shell ?? own;
  const value = useMemo<Stores>(() => ({ api, app, grid, shell }), [api, app, grid, shell]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}

function useStores(): Stores {
  const s = useContext(Ctx);
  if (!s) throw new Error("StoresProvider missing");
  return s;
}

export function useApi(): Api {
  return useStores().api;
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

export function useShell<T>(select: (s: ShellState) => T): T {
  return useStore(useStores().shell, select);
}

export function useShellStore(): ShellStore {
  return useStores().shell;
}
