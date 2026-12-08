// Application entry point: loads backend info, wires the shared context and
// mounts the shell.

import { api, enableNativeDrop, errorText, on, type Snapshot } from "./api";
import { mountFeedback, toast } from "./components";
import type { Ctx, View, ViewId } from "./context";
import { h } from "./dom";
import { JobTracker } from "./jobs";
import { SettingsStore } from "./settings";
import { Shell } from "./shell";
import { avalancheView } from "./views/avalanche";
import { benchmarkView } from "./views/benchmark";
import { filesView } from "./views/files";
import { folderView } from "./views/folder";
import { textView } from "./views/text";
import { verifyView } from "./views/verify";

// Temporary, clearly-labelled stub for workspaces that are not implemented
// yet. It shows no data and stores nothing; it is replaced by real views.
function pendingView(id: "history" | "settings", title: string): (ctx: Ctx) => View {
  return () => ({
    id,
    title,
    purpose: "Not available in this build yet.",
    el: h(
      "div",
      { class: "empty" },
      h("div", { class: "empty-title" }, `${title} workspace is not implemented yet`),
      h("p", null, "This workspace will be added in a later task. No data is shown or stored here."),
    ),
  });
}

async function boot(): Promise<void> {
  const root = document.getElementById("app");
  if (!root) throw new Error("Missing #app element");

  const [info, algorithms, settingsInfo] = await Promise.all([api.appInfo(), api.listAlgorithms(), api.getSettings()]);

  const settings = new SettingsStore(settingsInfo, (s) => api.saveSettings(s));
  settings.apply();

  const jobs = new JobTracker({
    subscribe: (cb) => on<Snapshot>("job", cb),
    snapshot: (id) => api.snapshot(id),
  });
  jobs.start();

  const pins = new Map<string, string>();
  let shell: Shell | null = null;

  const ctx: Ctx = {
    algorithms,
    info,
    jobs,
    settings,
    navigate: (id: ViewId) => shell?.go(id),
    alg: (id) => algorithms.find((a) => a.id === id),
    pin: (slot, jobId) => {
      pins.set(slot, jobId);
    },
    prune: async () => {
      await api.clearFinished([...pins.values()]);
    },
  };

  const s = new Shell(ctx, {
    text: textView,
    files: filesView,
    folder: folderView,
    verify: verifyView,
    avalanche: avalancheView,
    benchmark: benchmarkView,
    history: pendingView("history", "History"),
    settings: pendingView("settings", "Settings"),
  });
  shell = s;

  root.replaceChildren(s.el);
  mountFeedback(document.body);
  enableNativeDrop();
  s.go("text");
  for (const w of info.warnings ?? []) toast(w, "error");

  window.addEventListener("beforeunload", () => {
    void settings.flush();
    s.dispose();
    jobs.dispose();
  });
}

boot().catch((e) => {
  document
    .getElementById("app")
    ?.replaceChildren(
      h("div", { class: "fatal", role: "alert" }, h("h1", null, "HashLab failed to start"), h("p", null, errorText(e))),
    );
});
