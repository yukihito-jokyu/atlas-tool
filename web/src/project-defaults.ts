import { createContext, useContext } from "react";

// SET-03。URL に値がないときの、たどる深さと注意するファイルの期間。値は、API の depth と period と同じ
export type ProjectDefaults = { depth: string; period: string };

export const defaultProjectSettings: ProjectDefaults = { depth: "3", period: "90d" };

export const ProjectDefaultsContext = createContext(defaultProjectSettings);

export function useProjectDefaults() {
  return useContext(ProjectDefaultsContext);
}

// FUN-03。hint は、メニューに出す説明
export const depths = [
  { value: "1", label: "1 段だけ", hint: "直接呼んでいる関数だけ" },
  { value: "3", label: "3 段まで", hint: "3 段先までたどります" },
  { value: "all", label: "すべて", hint: "入口までたどります" },
];

// HOT-03。text は「変更は、この 90 日の…」に入れる
export const periods = [
  { value: "30d", label: "30日", text: "30 日" },
  { value: "90d", label: "90日", text: "90 日" },
  { value: "1y", label: "1年", text: "1 年" },
] as const;
