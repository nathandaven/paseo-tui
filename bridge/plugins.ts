// Plugin composer pills, without the app: the daemon hands every client the same
// compiled plugin bundle the Paseo app evaluates, so the bridge can evaluate it too,
// with stubs where a React Native view would have been, and keep whatever the plugin
// registers as a composer pill. The pill is a label and a tooltip, which is all a
// terminal can show of it; the popover behind it stays in the app.
//
// Everything here fails soft. A plugin that expects a surface the terminal has no
// version of throws inside its own entry, and the rest of the pills keep working.

import * as pluginSdk from "@getpaseo/plugin";
import * as reactModule from "react";
import * as jsxRuntime from "react/jsx-runtime";
import * as zodModule from "zod";

type Json = Record<string, unknown>;

/** One pill, as the TUI draws it: the label it shows and the text behind it. */
export interface PillView {
  agentId: string;
  id: string;
  label: string;
  title: string;
}

/** What the bridge does with what it finds. */
export interface PillSink {
  onPills(pills: PillView[]): void;
  onWarn(message: string): void;
}

/** The client calls the host needs. */
interface HostClient {
  getPluginCatalog(): Promise<{ id: string; clientBundle?: string }[]>;
  invokePluginRpc(pluginId: string, method: string, input: unknown): Promise<unknown>;
  fetchAgent(agentId: string): Promise<unknown>;
  subscribeAgentTimeline(agentId: string, handler: (message: Json) => void): {
    ready: Promise<unknown>;
    release(): Promise<void>;
  };
}

/** One plugin's view of the agent list, or of one agent: a snapshot, then every change. */
interface Observer {
  snapshot?(entries: Json[]): void;
  update?(message: Json): void;
}

interface AttachedPill {
  agentId: string;
  id: string;
  pluginId: string; // the pill's owner, so a plugin's pills leave with it
  label: string;
  title: string;
  visible: boolean;
}

const text = (value: unknown): string => (typeof value === "string" ? value.trim() : "");

/** A timeline follower's view of one message: what happened, and when. */
function timelineEvent(message: Json): Json {
  const type = text(message.type);
  const payload = (message.payload as Json) ?? {};
  switch (type) {
    case "agent.timeline.replacement":
      return { event: { type: "replacement" } };
    case "agent.timeline.subscription_restored":
      return { event: { type: "subscription_restored" } };
    case "agent.timeline.error":
      return { event: { type: "error", error: payload.error } };
    default:
      return { event: payload.event, timestamp: payload.timestamp };
  }
}

/**
 * Evaluates plugin client bundles in this process and collects their composer pills.
 * @param sink where pills and failures go
 */
export function createPillHost(sink: PillSink) {
  const pills = new Map<string, Map<string, AttachedPill>>(); // agentId -> key -> pill
  const cleanups: (() => void)[] = [];
  const entries = new Map<string, Json>(); // agentId -> the daemon's agent snapshot
  const observers = new Set<Observer>(); // plugins following the agent directory
  const timelines = new Map<
    string,
    { observers: Set<(message: Json) => void>; release: () => void }
  >();
  let flushTimer: NodeJS.Timeout | null = null;

  const flush = (): void => {
    if (flushTimer) return;
    flushTimer = setTimeout(() => {
      flushTimer = null;
      const out: PillView[] = [];
      for (const [agentId, byKey] of pills) {
        for (const pill of byKey.values()) {
          if (!pill.visible || !pill.label || !entries.has(agentId)) continue;
          out.push({ agentId, id: pill.id, label: pill.label, title: pill.title });
        }
      }
      sink.onPills(out);
    }, 80);
  };

  const detach = (agentId: string): void => {
    if (pills.delete(agentId)) flush();
  };

  // the agent directory, reshaped the way a plugin's own list call answers it
  const entriesNow = (): Json[] =>
    [...entries.values()].map((agent) => ({ agent, project: (agent.project as Json) ?? null }));

  // a plugin that follows the agent directory gets its snapshot at once and every
  // update after it, and can leave by releasing the subscription or by aborting the
  // signal it passed in
  const agentsList = async (args: Json | undefined): Promise<Json> => {
    const watchers = new Set<Observer>();
    const release = (): void => {
      for (const watcher of watchers) observers.delete(watcher);
      watchers.clear();
    };
    const subscription = {
      subscribe(observer: Observer) {
        watchers.add(observer);
        observers.add(observer);
        return (): void => {
          watchers.delete(observer);
          observers.delete(observer);
        };
      },
      release: async () => release(),
      ready: Promise.resolve(),
    };
    const signal = args?.signal as
      | { aborted?: boolean; addEventListener?: (name: string, fn: () => void) => void }
      | undefined;
    if (signal?.aborted) release();
    else signal?.addEventListener?.("abort", release);
    queueMicrotask(() => {
      for (const watcher of watchers) watcher.snapshot?.(entriesNow());
    });
    return { entries: entriesNow(), subscription } as unknown as Json;
  };

  // one timeline stream per agent, shared by every plugin following it: the bridge
  // already holds the connection, and two plugins asking about one agent must not
  // double the traffic
  const followTimeline = (
    client: HostClient,
    agentId: string,
    observer: (message: Json) => void,
  ): (() => void) => {
    let stream = timelines.get(agentId);
    if (stream) {
      stream.observers.add(observer);
    } else {
      const watching = new Set([observer]);
      const subscription = client.subscribeAgentTimeline(agentId, (message) => {
        const event = timelineEvent(message);
        for (const one of watching) one(event);
      });
      void subscription.ready.catch(() => undefined);
      stream = {
        observers: watching,
        release: () => {
          void subscription.release().catch(() => undefined);
        },
      };
      timelines.set(agentId, stream);
    }
    const watched = stream;
    return () => {
      watched.observers.delete(observer);
      if (watched.observers.size > 0 || timelines.get(agentId) !== watched) return;
      timelines.delete(agentId);
      watched.release();
    };
  };

  // an agent handle, as much of it as a pill reads: the last usage it saw, a refresh,
  // its own updates, and its timeline. Everything else a handle offers is not
  // reachable from a terminal.
  const agentHandle = (client: HostClient, agentId: string): unknown => {
    const handle: Record<string, unknown> = {
      id: agentId,
      get lastUsage() {
        return (entries.get(agentId)?.lastUsage as Json | undefined) ?? null;
      },
      get workspaceId() {
        return (entries.get(agentId)?.workspaceId as string | undefined) ?? null;
      },
      get status() {
        return (entries.get(agentId)?.status as string | undefined) ?? null;
      },
      current: () => entries.get(agentId) ?? null,
      refresh: async () => {
        const fresh = await client.fetchAgent(agentId).catch(() => null);
        return (fresh as Json | null) ?? { agent: entries.get(agentId) ?? null, project: null };
      },
      subscribe: (observer: (update: Json) => void) => {
        const watcher: Observer = {
          update(message) {
            const payload = (message.payload as Json) ?? {};
            if (payload.kind === "remove") {
              if (payload.agentId === agentId) observer({ kind: "remove", agentId });
              return;
            }
            const agent = (payload.agent as Json) ?? {};
            if (agent.id === agentId) {
              observer({ kind: "upsert", agent, project: payload.project ?? null });
            }
          },
        };
        observers.add(watcher);
        return (): void => {
          observers.delete(watcher);
        };
      },
      timeline: {
        subscribe: (observer: (message: Json) => void) => {
          const release = followTimeline(client, agentId, observer);
          return Object.assign(release, { release, ready: Promise.resolve() });
        },
      },
    };
    return new Proxy(handle, {
      get: (target, key) => {
        if (key === "then" || key === "toJSON") return undefined; // never taken for a promise
        if (key in target) return target[key as string];
        return loose();
      },
    });
  };

  // loose stands in for a module or a surface the terminal has no version of. Reading
  // a property gives itself back, so an import that is only used at render time costs
  // nothing and a call that would have drawn something is inert.
  function loose(): unknown {
    const fn = (): unknown => proxy;
    const proxy: unknown = new Proxy(fn, {
      get: (_target, key) => {
        // a namespace, so esbuild's interop hands the stand-in over whole rather than
        // copying the properties it can see
        if (key === "__esModule") return true;
        if (key === "then" || key === "toJSON") return undefined;
        return proxy;
      },
      apply: () => proxy,
    });
    return proxy;
  }

  // the modules that are pure, so a plugin gets the real thing: its settings schemas
  // parse for real, its defaults are its defaults, and its element factory builds
  // elements nobody ever mounts. Only what would draw needs a stand-in.
  const modules: Record<string, unknown> = {
    "@getpaseo/plugin": { __esModule: true, ...pluginSdk },
    react: { __esModule: true, ...reactModule },
    "react/jsx-runtime": { __esModule: true, ...jsxRuntime },
    zod: { __esModule: true, ...zodModule },
  };
  const runtimeRequire = (name: string): unknown => modules[name] ?? loose();

  // a plugin's context: the calls a pill needs, and a stand-in for everything the app
  // would have supplied around them
  const makeContext = (pluginId: string, client: HostClient, lifetime: AbortController): unknown => {
    const register = (contribution: Json): Json => {
      const agentId = text(contribution.agentId);
      const id = text(contribution.id);
      if (!agentId || !id) throw new Error("a composer pill needs an agent and an id");
      const button = (contribution.button as Json) ?? {};
      const key = `${pluginId}/${id}`;
      const byKey = pills.get(agentId) ?? new Map<string, AttachedPill>();
      pills.set(agentId, byKey);
      const pill: AttachedPill = {
        agentId,
        id: key,
        pluginId,
        label: text(button.label) || text(button.title),
        title: text(button.title) || text(button.label),
        visible: button.visible !== false,
      };
      byKey.set(key, pill);
      flush();
      const update = (patch: Json): void => {
        if (!byKey.has(key) || lifetime.signal.aborted) return; // removed, or its plugin is gone
        if (patch.label !== undefined) pill.label = text(patch.label) || text(patch.title);
        if (patch.title !== undefined) pill.title = text(patch.title) || pill.label;
        if (patch.visible !== undefined) pill.visible = patch.visible !== false;
        flush();
      };
      return {
        update,
        remove: () => {
          if (byKey.delete(key)) flush();
        },
      };
    };

    const paseo = new Proxy(
      { agents: { list: agentsList, ref: (agentId: string) => agentHandle(client, agentId) } },
      {
        get: (target, key) => {
          if (key === "then" || key === "toJSON") return undefined;
          if (key in target) return target[key as string];
          return loose();
        },
      },
    );

    const base: Json = {
      addComposerPill: register,
      addHeaderButton: () => ({ update: () => undefined, remove: () => undefined }),
      rpc: async (contract: Json, input: unknown): Promise<unknown> => {
        const method = text(contract?.name);
        if (!method) throw new Error("a plugin called rpc without a method");
        const output = await client.invokePluginRpc(pluginId, method, input ?? null);
        const parse = (contract?.output as Json | undefined)?.parseAsync;
        return typeof parse === "function" ? await parse.call(contract.output, output) : output;
      },
      paseo,
    };
    return new Proxy(base, {
      get: (target, key) => {
        if (key === "then" || key === "toJSON") return undefined; // never mistaken for a promise
        if (key in target) return target[key as string];
        return loose();
      },
    });
  };

  const start = (pluginId: string, bundle: string, client: HostClient): void => {
    const lifetime = new AbortController();
    const context = makeContext(pluginId, client, lifetime);
    const factory = new Function(
      `return (\n${bundle}\n);\n//# sourceURL=paseo-tui-plugin://${pluginId}/index.client.js`,
    )();
    if (typeof factory !== "function") throw new Error("its client bundle is not executable");
    const exports = factory(runtimeRequire);
    const setup =
      exports !== null && typeof exports === "object" ? Reflect.get(exports, "default") : undefined;
    if (typeof setup !== "function") throw new Error("its client bundle has no default export");
    const cleanup = setup(context);
    cleanups.push(() => {
      lifetime.abort();
      if (typeof cleanup !== "function") return;
      try {
        const done = cleanup();
        if (done && typeof done.catch === "function") void done.catch(() => undefined);
      } catch {
        // a failing teardown must not take the rest of the pills with it
      }
    });
    // whatever this plugin registered belongs to it alone
    cleanups.push(() => {
      let dropped = false;
      for (const byKey of pills.values()) {
        for (const [key, pill] of byKey) {
          if (pill.pluginId === pluginId) dropped = byKey.delete(key) || dropped;
        }
      }
      if (dropped) flush();
    });
  };

  // every plugin goes, and its pills with it: a reconnect runs them again against the
  // client that replaced the dead one
  const stopAll = (): void => {
    for (const cleanup of cleanups.splice(0)) cleanup();
    for (const stream of timelines.values()) stream.release();
    timelines.clear();
    pills.clear();
    observers.clear();
    flush();
  };

  return {
    /** loads and starts every plugin the daemon offers a client bundle for */
    async load(client: HostClient): Promise<void> {
      stopAll();
      let catalog: { id: string; clientBundle?: string }[] = [];
      try {
        catalog = await client.getPluginCatalog();
      } catch (err) {
        sink.onWarn("plugins: " + errorText(err));
        return;
      }
      for (const entry of catalog) {
        if (!entry.clientBundle) continue;
        try {
          start(entry.id, entry.clientBundle, client);
        } catch (err) {
          // one plugin's code is not the others': a bundle written for the app's
          // surfaces may throw here, and that is only this plugin's problem
          sink.onWarn(`plugin ${entry.id}: ${errorText(err)}`);
        }
      }
    },

    /** the daemon's agent list, as a plugin's own list call would answer it */
    agents(entriesNow: Json[]): void {
      entries.clear();
      for (const entry of entriesNow) {
        const agent = (entry.agent as Json) ?? entry;
        if (typeof agent.id === "string") entries.set(agent.id, agent);
      }
      for (const agentId of [...pills.keys()]) {
        if (!entries.has(agentId)) detach(agentId);
      }
      for (const observer of observers) observer.snapshot?.(entriesNow);
      flush();
    },

    /** one agent update, forwarded to a plugin that follows the directory */
    agentUpdate(message: Json): void {
      const payload = (message.payload as Json) ?? {};
      const agent = (payload.agent as Json) ?? {};
      if (payload.kind === "remove") {
        const id = text(payload.agentId);
        entries.delete(id);
        detach(id);
      } else if (payload.kind === "upsert" && typeof agent.id === "string") {
        entries.set(agent.id, { ...agent, project: payload.project ?? null });
        if (agent.archivedAt || agent.status === "closed") detach(agent.id);
      }
      for (const observer of observers) observer.update?.(message);
      flush();
    },

    /** drops every plugin, and its pills with it */
    stop: stopAll,
  };
}

function errorText(err: unknown): string {
  if (err && typeof err === "object" && "message" in err) return String((err as Json).message);
  return String(err);
}
