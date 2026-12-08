// Application entry point: loads backend info, wires the shared context and
// mounts the shell.

import "./styles/tokens.css";
import "./styles/layout.css";
import "./styles/components.css";
import { api, enableNativeDrop, errorText, on, type Snapshot } from "./api";
import { mountFeedback, toast } from "./components";
import type { Ctx, ViewId } from "./context";
import { h } from "./dom";
import { JobTracker } from "./jobs";
import { SettingsStore } from "./settings";
import { Shell } from "./shell";
import { avalancheView } from "./views/avalanche";
import { benchmarkView } from "./views/benchmark";
import { filesView } from "./views/files";
import { folderView } from "./views/folder";
import { historyView } from "./views/history";
import { settingsView } from "./views/settings";
import { textView } from "./views/text";
import { verifyView } from "./views/verify";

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
    history: historyView,
    settings: settingsView,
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
