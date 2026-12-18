import { useEffect, useState } from "react";

import { fetchVersion } from "./api";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { screenTitles, useScreen, useScreenParam } from "./screens";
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

const depths = [
  { value: "1", label: "1 段だけ" },
  { value: "3", label: "3 段まで" },
  { value: "all", label: "すべて" },
];

// FUN-03 の深さのメニューができるまで、NAV-03 の条件を URL に入れる動きを確かめるための仮の切り替え
function DepthPlaceholder() {
  const [param, setParam] = useScreenParam("depth");
  const current = depths.some(({ value }) => value === param) ? param : "1";

  return (
    <fieldset>
      <legend>たどる深さ</legend>
      {depths.map(({ value, label }) => (
        <button
          key={value}
          type="button"
          aria-pressed={value === current}
          onClick={() => value !== current && setParam(value)}
        >
          {label}
        </button>
      ))}
    </fieldset>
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
    <ProjectFrame current={screen}>
      {screen === "graph" ? (
        <>
          <NameAndVersion />
          <DepthPlaceholder />
        </>
      ) : (
        <NotYet id={screen} />
      )}
    </ProjectFrame>
  );
}
