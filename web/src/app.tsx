import { useEffect, useState } from "react";

import { fetchVersion } from "./api";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { screenTitles, useScreen } from "./screens";
import type { ScreenId } from "./screens";

// つながりの中身ができるまでは、ここに名前と版を出す
function NameAndVersion() {
  const [versionText, setVersionText] = useState("");

  useEffect(() => {
    async function showVersion() {
      try {
        const { version } = await fetchVersion();
        setVersionText(version);
      } catch {
        setVersionText("版を取得できませんでした");
      }
    }
    void showVersion();
  }, []);

  return (
    <>
      <h1>atlas</h1>
      <p>{versionText}</p>
    </>
  );
}

function NotYet({ id }: { id: ScreenId }) {
  return (
    <>
      <h1>{screenTitles[id]}</h1>
      <p>まだない</p>
    </>
  );
}

export function App() {
  const screen = useScreen();

  if (screen === "projects" || screen === "settings") {
    return (
      <NoProjectFrame>
        <NotYet id={screen} />
      </NoProjectFrame>
    );
  }

  return (
    <ProjectFrame current={screen}>{screen === "graph" ? <NameAndVersion /> : <NotYet id={screen} />}</ProjectFrame>
  );
}
