// DIF-07。4 つの数
import type { ChangesResponse } from "./api-types";
import { WarningIcon } from "./icons";
import { cutOf } from "./map-views";
import { EntryNames } from "./reached-entries";

export function ChangeCounts({ data }: { data: ChangesResponse }) {
  const { changed, impacts, untested, entries } = data.counts;
  // 届く入口は、深さに関わらず最後までたどる
  const cut = data.deeper > 0 ? cutOf(data.depth) : undefined;
  const items = [
    { label: "変更した関数", value: changed },
    { label: "影響する関数", value: impacts, note: cut },
    { label: "テストがない", value: untested, note: cut, warns: untested > 0 },
  ];
  return (
    <ul className="overview-totals changes-counts" aria-label="変更の数">
      {items.map(({ label, value, note, warns }) => (
        <li key={label}>
          <span className="overview-label">{label}</span>
          <span className="overview-value">
            {value.toLocaleString()}
            {warns && <WarningIcon />}
          </span>
          {note && <span className="overview-label">{note}</span>}
        </li>
      ))}
      <li>
        <span className="overview-label">届く入口</span>
        <span className="overview-value">{entries.toLocaleString()}</span>
        {entries > 0 && (
          <div className="changes-entries">
            <EntryNames entries={data.entries ?? []} />
          </div>
        )}
      </li>
    </ul>
  );
}
