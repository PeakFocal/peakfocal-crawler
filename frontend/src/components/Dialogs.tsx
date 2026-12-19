// SPDX-License-Identifier: Apache-2.0
// The app's dialogs: about (with the licence), profiles, preferences
// (the update check) and keyboard shortcuts.

import { Pencil, Star, Trash2, X } from "lucide-react";
import { Dialog } from "radix-ui";
import { type ReactNode, useEffect, useState } from "react";
import type { UpdateSettings } from "../api/types";
import { brand } from "../generated/brand";
import { licenceText } from "../generated/licence";
import { errorText } from "../store/app";
import { useApi, useApp } from "../store/context";
import { Button, Checkbox, Code, cx, TextInput } from "./ui";

function Shell({
  title,
  description,
  open,
  onOpenChange,
  wide,
  children,
}: {
  title: string;
  description?: ReactNode;
  open: boolean;
  onOpenChange: (v: boolean) => void;
  wide?: boolean;
  children: ReactNode;
}) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal>
        <Dialog.Overlay className="fixed inset-0 z-40 bg-black/50" />
        <Dialog.Content
          className={cx(
            "fixed top-1/2 left-1/2 z-50 max-h-[85vh] -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-lg border border-border bg-surface p-6",
            wide ? "w-[720px]" : "w-[480px]",
          )}
        >
          <div className="flex items-start justify-between">
            <Dialog.Title className="font-heading text-lg font-semibold">{title}</Dialog.Title>
            <Dialog.Close className="text-muted hover:text-text" aria-label="Close">
              <X className="size-4" aria-hidden />
            </Dialog.Close>
          </div>
          {description ? (
            <Dialog.Description className="mt-1 text-sm text-muted">{description}</Dialog.Description>
          ) : (
            <Dialog.Description className="sr-only">{title}</Dialog.Description>
          )}
          <div className="mt-4">{children}</div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

export function Dialogs() {
  const dialog = useApp((s) => s.dialog);
  const setDialog = useApp((s) => s.setDialog);
  const close = (open: boolean) => {
    if (!open) setDialog(null);
  };
  return (
    <>
      <AboutDialog open={dialog === "about"} onOpenChange={close} />
      <ProfilesDialog open={dialog === "profiles"} onOpenChange={close} />
      <PreferencesDialog open={dialog === "preferences"} onOpenChange={close} />
      <ShortcutsDialog open={dialog === "shortcuts"} onOpenChange={close} />
      <CredentialsDialog open={dialog === "credentials"} onOpenChange={close} />
    </>
  );
}

export function AboutDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const info = useApp((s) => s.info);
  const [licence, setLicence] = useState(false);
  return (
    <Shell title={`About ${brand.name}`} open={open} onOpenChange={onOpenChange} wide={licence}>
      <p className="text-sm">{brand.productName}: an open-source SEO and AI-readiness crawler.</p>
      <dl className="mt-4 grid grid-cols-[120px_minmax(0,1fr)] gap-y-1.5 text-sm">
        <dt className="text-muted">Version</dt>
        <dd data-selectable className="font-mono text-xs">
          {info?.version ?? ""}
          {info?.commit ? ` (${info.commit})` : ""}
        </dd>
        {info?.date ? (
          <>
            <dt className="text-muted">Built</dt>
            <dd className="font-mono text-xs">{info.date}</dd>
          </>
        ) : null}
        <dt className="text-muted">Platform</dt>
        <dd className="font-mono text-xs">
          {info?.platform ?? ""} · {info?.go ?? ""}
        </dd>
        <dt className="text-muted">Licence</dt>
        <dd className="text-xs">{info?.licence ?? brand.licence}</dd>
        <dt className="text-muted">Crawl files</dt>
        <dd data-selectable className="font-mono text-xs break-all">
          {info?.data_dir ?? ""}
        </dd>
      </dl>
      <p className="mt-4 text-xs text-muted">
        No telemetry and no calls home: everything stays on this computer. The fonts Inter, Space Grotesk and JetBrains
        Mono are bundled under the SIL Open Font License 1.1.
      </p>
      <Button className="mt-4" onClick={() => setLicence(!licence)}>
        {licence ? "Hide the licence" : "Show the licence"}
      </Button>
      {licence ? (
        <Code className="mt-3 max-h-[50vh] overflow-y-auto rounded-md border border-border bg-bg p-3">
          {licenceText}
        </Code>
      ) : null}
    </Shell>
  );
}

function ProfilesDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const api = useApi();
  const active = useApp((s) => s.active);
  const [names, setNames] = useState<string[]>([]);
  const [renaming, setRenaming] = useState<string | null>(null);
  const [newName, setNewName] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [activeName, setActiveName] = useState(active?.name ?? "");
  const reload = async () => {
    try {
      const [list, act] = await Promise.all([api.profiles(), api.activeProfile()]);
      setNames(list);
      setActiveName(act.name);
    } catch (e) {
      setError(errorText(e));
    }
  };
  // biome-ignore lint/correctness/useExhaustiveDependencies: reload when the dialog opens
  useEffect(() => {
    if (open) {
      setError(null);
      void reload();
    }
  }, [open]);
  const run = async (f: () => Promise<void>) => {
    setError(null);
    try {
      await f();
      await reload();
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <Shell
      title="Profiles"
      description="Saved crawl settings. A profile never holds the site to crawl or any password."
      open={open}
      onOpenChange={onOpenChange}
    >
      <ul className="divide-y divide-raised rounded-lg border border-border">
        {["", ...names].map((n) => (
          <li key={n || "defaults"} className="flex items-center gap-2 px-3 py-2">
            {renaming === n && n !== "" ? (
              <form
                className="flex flex-1 gap-2"
                onSubmit={(e) => {
                  e.preventDefault();
                  void run(async () => {
                    await api.renameProfile(n, newName);
                    setRenaming(null);
                  });
                }}
              >
                <TextInput
                  aria-label="New name"
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  autoFocus
                />
                <Button type="submit">Rename</Button>
              </form>
            ) : (
              <>
                <span className="min-w-0 flex-1 truncate text-sm">{n || "Defaults"}</span>
                {activeName === n ? (
                  <span className="text-xs text-accent">Active</span>
                ) : (
                  <Button className="h-7 px-2 text-xs" onClick={() => void run(() => api.setActiveProfile(n))}>
                    <Star className="size-3.5" aria-hidden /> Use
                  </Button>
                )}
                {n ? (
                  <>
                    <Button
                      className="h-7 px-2"
                      aria-label={`Rename ${n}`}
                      onClick={() => {
                        setRenaming(n);
                        setNewName(n);
                      }}
                    >
                      <Pencil className="size-3.5" aria-hidden />
                    </Button>
                    <Button
                      className="h-7 px-2"
                      aria-label={`Delete ${n}`}
                      onClick={() => void run(() => api.deleteProfile(n))}
                    >
                      <Trash2 className="size-3.5" aria-hidden />
                    </Button>
                  </>
                ) : null}
              </>
            )}
          </li>
        ))}
      </ul>
      <p className="mt-3 text-xs text-muted">Save a new profile from the New crawl screen.</p>
      {error ? (
        <p role="alert" className="mt-2 text-sm text-error">
          {error}
        </p>
      ) : null}
    </Shell>
  );
}

/** The host an update endpoint names, for the settings text. */
export function updateHost(endpoint: string): string {
  try {
    return new URL(endpoint).host;
  } catch {
    return "the release server";
  }
}

function PreferencesDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const api = useApi();
  const update = useApp((s) => s.update);
  const checkForUpdate = useApp((s) => s.checkForUpdate);
  const [u, setU] = useState<UpdateSettings | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    if (open) api.updateSettings().then(setU, (e: unknown) => setError(errorText(e)));
  }, [open, api]);
  const toggle = async (v: boolean) => {
    try {
      await api.setUpdateCheck(v);
      setU(await api.updateSettings());
      await checkForUpdate();
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <Shell title="Settings" open={open} onOpenChange={onOpenChange}>
      <Checkbox id="update-check" checked={u?.enabled ?? false} onChange={(v) => void toggle(v)}>
        Check for a newer version when the app starts
      </Checkbox>
      <p className="mt-2 text-xs text-muted">
        The only call the app makes besides your crawls and an optional browser download. It sends nothing about you or
        your crawls.{" "}
        {u && !u.configured
          ? "This build has no update address set, so even when the switch is on nothing is contacted."
          : ""}
        {u?.configured
          ? `When on, it asks ${updateHost(u.endpoint)} once at start for the latest release; that server sees your IP address and this app's version.`
          : ""}
      </p>
      {update?.newer ? (
        <p className="mt-2 text-sm text-accent">
          Version {update.latest} is available{update.url ? ` at ${update.url}` : ""}.
        </p>
      ) : null}
      <h3 className="mt-6 text-xs font-semibold text-muted">Credentials</h3>
      <p className="mt-1 text-xs text-muted">
        Passwords, proxy credentials and secret-looking headers entered on the New crawl screen are held in memory for
        this session only. They are never written to a crawl file, a profile or this app's settings; a reopened crawl
        asks for them again.
      </p>
      {error ? (
        <p role="alert" className="mt-2 text-sm text-error">
          {error}
        </p>
      ) : null}
    </Shell>
  );
}

/** Credentials for resuming a reopened crawl: never stored, so asked again. */
function CredentialsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  const secrets = useApp((s) => s.secrets);
  const setSecrets = useApp((s) => s.setSecrets);
  const [headers, setHeaders] = useState("");
  // The text is filled when the dialog opens; while it is open, typing
  // owns it (re-serialising the parsed map would eat partial lines).
  // biome-ignore lint/correctness/useExhaustiveDependencies: only opening the dialog resets the text
  useEffect(() => {
    if (open)
      setHeaders(
        Object.entries(secrets.headers ?? {})
          .map(([k, v]) => `${k}: ${v ?? ""}`)
          .join("\n"),
      );
  }, [open]);
  const saveHeaders = (text: string) => {
    setHeaders(text);
    const h: Record<string, string> = {};
    for (const line of text.split("\n")) {
      const at = line.indexOf(":");
      if (at > 0) h[line.slice(0, at).trim()] = line.slice(at + 1).trim();
    }
    setSecrets({ ...secrets, headers: h });
  };
  return (
    <Shell
      title="Credentials for this crawl"
      description="Passwords and secret headers were not saved with the crawl. Enter them again to resume it; they stay in memory only."
      open={open}
      onOpenChange={onOpenChange}
    >
      <div className="space-y-3">
        <label className="block text-xs text-muted" htmlFor="cred-auth">
          Basic-auth password
          <TextInput
            id="cred-auth"
            type="password"
            className="mt-1"
            value={secrets.basic_auth_password ?? ""}
            onChange={(e) => setSecrets({ ...secrets, basic_auth_password: e.target.value })}
          />
        </label>
        <label className="block text-xs text-muted" htmlFor="cred-proxy-user">
          Proxy user
          <TextInput
            id="cred-proxy-user"
            className="mt-1"
            value={secrets.proxy_username ?? ""}
            onChange={(e) => setSecrets({ ...secrets, proxy_username: e.target.value })}
          />
        </label>
        <label className="block text-xs text-muted" htmlFor="cred-proxy-pass">
          Proxy password
          <TextInput
            id="cred-proxy-pass"
            type="password"
            className="mt-1"
            value={secrets.proxy_password ?? ""}
            onChange={(e) => setSecrets({ ...secrets, proxy_password: e.target.value })}
          />
        </label>
        <label className="block text-xs text-muted" htmlFor="cred-headers">
          Secret headers ("Name: value" per line)
          <textarea
            id="cred-headers"
            rows={3}
            className="mt-1 w-full rounded-md border border-border bg-bg px-3 py-2 font-mono text-xs text-text focus:border-accent focus:outline-none"
            spellCheck={false}
            value={headers}
            onChange={(e) => saveHeaders(e.target.value)}
          />
        </label>
      </div>
    </Shell>
  );
}

/** The keyboard shortcuts of the application menu. */
export const shortcuts: [string, string][] = [
  ["Ctrl+N", "New crawl"],
  ["Ctrl+O", "Open a crawl file"],
  ["Ctrl+E", "Export"],
  ["Ctrl+W", "Close the crawl"],
  ["Ctrl+,", "Settings"],
  ["Ctrl+0", "Overview"],
  ["Ctrl+1", "All URLs"],
  ["Ctrl+2", "Issues"],
  ["Ctrl+3", "Raw vs rendered"],
  ["Ctrl+4", "Agent view"],
  ["Ctrl+5", "AI access audit"],
  ["Ctrl+6", "Report"],
  ["Ctrl+7", "Site structure"],
  ["Ctrl+8", "Duplicates"],
  ["Ctrl+B", "Show or hide the second column"],
  ["Ctrl+Shift+B", "Show or hide the rail and the column"],
  ["Esc", "Close the second column shown over the page"],
  ["Alt+Left", "Back to the view you came from"],
  ["Ctrl+Q", "Quit"],
  ["↑ ↓ Page Up Page Down Home End", "Move in the grid"],
];

function ShortcutsDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (v: boolean) => void }) {
  return (
    <Shell
      title="Keyboard shortcuts"
      description="On macOS, Command takes the place of Ctrl."
      open={open}
      onOpenChange={onOpenChange}
    >
      <dl className="grid grid-cols-[minmax(0,1fr)_minmax(0,1.2fr)] gap-y-1.5 text-sm">
        {shortcuts.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="font-mono text-xs">{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
    </Shell>
  );
}
