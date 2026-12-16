import { useEffect, useState } from "react";

import { fetchVersion } from "./api";

export function App() {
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
