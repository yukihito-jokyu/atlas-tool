// ENT-05。入口を通しで確かめるテストの有無
import type { EntryFunction, EntryItem, EntryResponse } from "./api-types";
import { WarningIcon } from "./icons";

function names(functions: EntryFunction[]) {
  return functions.map(({ name }) => name).join("、");
}

// ENT-05。テストが 1 つの入口に決まらないときは、「ある」と言わずに「わからない」とする（3 章）
export function EntryTests({ entry, data }: { entry: EntryItem; data: EntryResponse }) {
  const tests = data.tests ?? [];
  const unsure = data.unsure ?? [];
  const middleware = entry.middleware === 0 ? "Middleware は通りません。" : "";
  if (tests.length > 0) {
    return (
      <p className="entry-tests" data-kind="tested">
        この入口を通しで確かめるテストがあります。{names(tests)}
        {middleware && ` ${middleware}`}
      </p>
    );
  }
  return (
    <p className="entry-tests">
      <WarningIcon />
      <span>
        {unsure.length > 0
          ? `この入口を通しで確かめるテストがあるかは、わかりません。${names(unsure)} は、この入口かほかの入口を確かめています。`
          : "この入口を通しで確かめるテストはありません。"}
        {middleware}
      </span>
    </p>
  );
}
