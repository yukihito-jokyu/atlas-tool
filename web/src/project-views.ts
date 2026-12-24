// git を使わず、プロジェクトの解析の結果だけで出す画面
import { Entry } from "./entry";
import { Rules } from "./rules";
import type { ScreenId } from "./screens";
import type { ReloadableView } from "./state-view";
import { Tour } from "./tour";

export const needsProject: Partial<Record<ScreenId, ReloadableView>> = { entry: Entry, tour: Tour, rules: Rules };
