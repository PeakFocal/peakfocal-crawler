// SPDX-License-Identifier: Apache-2.0
// New crawl: what was deferred from the first part of the desktop app.
// Include patterns, the network policy, and credentials: the basic-auth
// user, the proxy address and plain headers are crawl settings; the
// passwords, the proxy user and headers that look secret are held in
// memory for this session only (app store secrets) and never saved.

import { KeyRound } from "lucide-react";
import { useState } from "react";
import { isSensitiveHeader } from "../analysis/common";
import type { config, Secrets } from "../api/types";
import { Hint, Label, SectionTitle, Select, TextInput } from "../components/ui";
import { useApp } from "../store/context";

type Cfg = config.CrawlConfig;
type Headers = Record<string, string>;

/** Parses "Name: value" lines into plain and secret-looking headers. */
export function parseHeaders(text: string): { plain: Headers; secret: Headers; bad: string[] } {
  const plain: Headers = {};
  const secret: Headers = {};
  const bad: string[] = [];
  for (const raw of text.split("\n")) {
    const line = raw.trim();
    if (line === "") continue;
    const at = line.indexOf(":");
    const name = at > 0 ? line.slice(0, at).trim() : "";
    if (!/^[A-Za-z0-9!#$%&'*+.^_`|~-]+$/.test(name)) {
      bad.push(line);
      continue;
    }
    const value = line.slice(at + 1).trim();
    if (isSensitiveHeader(name)) secret[name] = value;
    else plain[name] = value;
  }
  return { plain, secret, bad };
}

function headerText(...maps: (Headers | null | undefined)[]): string {
  const out: string[] = [];
  for (const m of maps) for (const [k, v] of Object.entries(m ?? {})) out.push(`${k}: ${v ?? ""}`);
  return out.join("\n");
}

const textarea =
  "w-full rounded-md border border-border bg-bg px-3 py-2 font-mono text-xs focus:border-accent focus:outline-none";

export function AccessSection({ draft, set }: { draft: Cfg; set: (f: (c: Cfg) => Cfg) => void }) {
  const secrets = useApp((s) => s.secrets);
  const setSecrets = useApp((s) => s.setSecrets);
  const [headers, setHeaders] = useState(() =>
    headerText(draft.request.headers as Headers | null, secrets.headers as Headers | null),
  );
  const parsed = parseHeaders(headers);
  const setSecret = (patch: Partial<Secrets>) => setSecrets({ ...secrets, ...patch });
  const onHeaders = (text: string) => {
    setHeaders(text);
    const p = parseHeaders(text);
    set((c) => ({ ...c, request: { ...c.request, headers: p.plain } }));
    setSecrets({ ...secrets, headers: p.secret });
  };
  return (
    <>
      <SectionTitle>Access and network</SectionTitle>
      <div className="grid grid-cols-3 gap-4">
        <div>
          <Label htmlFor="include">Include patterns</Label>
          <textarea
            id="include"
            rows={2}
            className={textarea}
            spellCheck={false}
            placeholder="/blog/"
            value={(draft.filters.include ?? []).join("\n")}
            onChange={(e) =>
              set((c) => ({
                ...c,
                filters: {
                  ...c.filters,
                  include: e.target.value
                    .split("\n")
                    .map((l) => l.trim())
                    .filter((l) => l !== ""),
                },
              }))
            }
          />
          <Hint>Crawl only internal URLs matching one of these regular expressions</Hint>
        </div>
        <div>
          <Label htmlFor="network">Network policy</Label>
          <Select
            id="network"
            value={draft.network_policy}
            onChange={(e) => set((c) => ({ ...c, network_policy: e.target.value as Cfg["network_policy"] }))}
          >
            <option value="local">Local: private addresses allowed</option>
            <option value="strict">Strict: public addresses only</option>
          </Select>
          <Hint>Local lets you crawl staging and localhost; strict refuses private and internal addresses</Hint>
        </div>
        <div />
        <div>
          <Label htmlFor="auth-user">Basic-auth user</Label>
          <TextInput
            id="auth-user"
            value={draft.request.basic_auth.username ?? ""}
            onChange={(e) =>
              set((c) => ({ ...c, request: { ...c.request, basic_auth: { username: e.target.value } } }))
            }
          />
        </div>
        <div>
          <Label htmlFor="auth-pass">Basic-auth password</Label>
          <TextInput
            id="auth-pass"
            type="password"
            value={secrets.basic_auth_password ?? ""}
            onChange={(e) => setSecret({ basic_auth_password: e.target.value })}
          />
        </div>
        <div />
        <div>
          <Label htmlFor="proxy">Proxy</Label>
          <TextInput
            id="proxy"
            mono
            placeholder="http://proxy.local:3128"
            value={draft.request.proxy ?? ""}
            onChange={(e) => set((c) => ({ ...c, request: { ...c.request, proxy: e.target.value } }))}
          />
          <Hint>http, https or socks5, without credentials</Hint>
        </div>
        <div>
          <Label htmlFor="proxy-user">Proxy user</Label>
          <TextInput
            id="proxy-user"
            value={secrets.proxy_username ?? ""}
            onChange={(e) => setSecret({ proxy_username: e.target.value })}
          />
        </div>
        <div>
          <Label htmlFor="proxy-pass">Proxy password</Label>
          <TextInput
            id="proxy-pass"
            type="password"
            value={secrets.proxy_password ?? ""}
            onChange={(e) => setSecret({ proxy_password: e.target.value })}
          />
        </div>
      </div>
      <div className="mt-4">
        <Label htmlFor="headers">Custom request headers</Label>
        <textarea
          id="headers"
          rows={3}
          className={textarea}
          spellCheck={false}
          placeholder={"Accept-Language: en-GB\nAuthorization: Bearer …"}
          value={headers}
          onChange={(e) => onHeaders(e.target.value)}
        />
        <Hint>
          One "Name: value" per line, sent to internal URLs only.
          {Object.keys(parsed.secret).length > 0
            ? ` Held in memory only: ${Object.keys(parsed.secret).join(", ")}.`
            : ""}
          {parsed.bad.length > 0 ? ` Not a header line: ${parsed.bad.join("; ")}.` : ""}
        </Hint>
      </div>
      <p className="mt-3 flex items-start gap-2 rounded-md border border-border bg-bg px-3 py-2 text-xs text-muted">
        <KeyRound className="mt-0.5 size-4 shrink-0 text-accent" aria-hidden />
        Passwords, the proxy user and headers whose names look secret (auth, token, key, cookie, session…) stay in
        memory for this session only. They are never saved in the crawl file or a profile; to resume a reopened crawl,
        enter them again with the key button in the top bar before resuming.
      </p>
    </>
  );
}
