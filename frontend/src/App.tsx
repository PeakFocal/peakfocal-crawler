// SPDX-License-Identifier: Apache-2.0
import { Jobs } from "./components/Jobs";
import { SettingsScreen } from "./screens/SettingsScreen";
import { StartScreen } from "./screens/StartScreen";
import { useApp } from "./store/context";
import { Workspace } from "./workspace/Workspace";

export function App() {
  const ready = useApp((s) => s.ready);
  const screen = useApp((s) => s.screen);
  if (!ready) return null;
  return (
    <>
      {screen === "start" ? <StartScreen /> : screen === "settings" ? <SettingsScreen /> : <Workspace />}
      <Jobs />
    </>
  );
}
