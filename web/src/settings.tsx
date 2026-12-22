import { NoProjectFrame } from "./frame";
import { screenHref, screenTitles } from "./screens";
import { chooseTheme, useTheme } from "./theme";
import type { Theme } from "./theme";

const themes: Array<{ theme: Theme; name: string; note: string }> = [
  { theme: "system", name: "端末に合わせる", note: "端末の設定で明と暗が切り替わります" },
  { theme: "light", name: "明", note: "晴天" },
  { theme: "dark", name: "暗", note: "空" },
];

export function Settings() {
  const current = useTheme();
  return (
    // 画面案の全体の設定には、ヘッダーの「全体の設定」がない
    <NoProjectFrame settings={false}>
      <div className="settings">
        <div className="settings-head">
          <h1>{screenTitles.settings}</h1>
          <a className="settings-back" href={screenHref("projects")}>
            プロジェクトの一覧へ
          </a>
        </div>
        <section className="settings-card" aria-labelledby="settings-look">
          <h2 id="settings-look">表示</h2>
          <div role="radiogroup" aria-label="明るさ">
            {themes.map(({ theme, name, note }) => (
              <label key={theme} className="settings-choice">
                <input
                  type="radio"
                  name="theme"
                  value={theme}
                  checked={current === theme}
                  onChange={() => chooseTheme(theme)}
                />
                <span className="settings-name">
                  {name}
                  <br />
                  <span className="settings-note">{note}</span>
                </span>
              </label>
            ))}
          </div>
        </section>
        <p className="settings-note">すべてのプロジェクトに効きます。解析の条件は、プロジェクトの設定で変えます。</p>
      </div>
    </NoProjectFrame>
  );
}
