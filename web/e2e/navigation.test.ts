// NAV-02、NFR-04（#116）。4.2 と 4.3 の移り先を、最初に開いた後は押すことだけで通しでたどる
import { expect, test } from "@playwright/test";
import type { Page } from "@playwright/test";

import { journeys } from "./navigation-journeys";
import type { Step } from "./navigation-journeys";
import { arrivals, expectGraphLink, gaps, isFramed, routes, screens } from "./navigation-routes";
import type { RouteId, Screen } from "./navigation-routes";
import { answerWorld } from "./navigation-world";
import type { World } from "./navigation-world";
import { recordAnswers } from "./screen-texts";

test.use({ timezoneId: "Asia/Tokyo" });

function fromOf(step: Step) {
  return "route" in step ? routes[step.route].from : undefined;
}

function toOf(step: Step): Screen {
  return "route" in step ? routes[step.route].to : step.to;
}

// 道筋の前の画面が、表の移り元と合っているか
function isFrom(step: Step, at: Screen) {
  const from = fromOf(step);
  return from === undefined || from === at || (from === "framed" && isFramed(at));
}

type Walker = { page: Page; world: World; unexplained: () => Promise<string[]> };

function labelOf(step: Step, at: Screen) {
  return "route" in step
    ? `${screens[at]} で ${routes[step.route].press}`
    : `${screens[at]} から ${screens[step.to]} へ`;
}

// 1 つずつ押して、着いた画面と、そこに出ている語を確かめる
async function walk(walker: Walker, steps: Step[], at: Screen): Promise<void> {
  const [step, ...rest] = steps;
  if (step === undefined) {
    return;
  }
  const to = toOf(step);
  await test.step(labelOf(step, at), async () => {
    expect(isFrom(step, at), `${screens[at]} からは移れない移り先`).toBe(true);
    await step.act(walker.page, walker.world);
    if (to !== "launch") {
      await arrivals[to](walker.page);
      await expectGraphLink(walker.page, to);
    }
    expect(await walker.unexplained(), "応答にも画面のコードにもない語").toStrictEqual([]);
  });
  await walk(walker, rest, to);
}

for (const { name, projects, steps } of journeys) {
  test(name, async ({ page }) => {
    const world = await answerWorld(page, projects);
    await walk({ page, world, unexplained: await recordAnswers(page) }, steps, "launch");
    expect(world.missed, "答えていない API").toStrictEqual([]);
  });
}

test("4.2 と 4.3 のすべての移り先を、どれかの道筋でたどる", () => {
  const taken = new Set(
    journeys.flatMap(({ steps }) => steps.flatMap((step) => ("route" in step ? [step.route] : []))),
  );
  const left = (Object.keys(routes) as RouteId[]).filter((id) => !taken.has(id));

  expect(left).toStrictEqual(Object.keys(gaps));
});

test("行き止まりの画面がない。どの画面も道筋で開き、開いた画面からは、どこかの道筋で表の移り先を押して移る", () => {
  const visited = new Set<Screen>();
  const left = new Set<Screen>();
  for (const { steps } of journeys) {
    let at: Screen = "launch";
    for (const step of steps) {
      if ("route" in step) {
        left.add(at);
      }
      at = toOf(step);
      visited.add(at);
    }
  }

  expect(
    (Object.keys(screens) as Screen[]).filter((screen) => screen !== "launch" && !visited.has(screen)),
  ).toStrictEqual([]);
  // メニューと確かめの窓は、閉じて元の画面に戻る
  expect([...visited].filter((screen) => !left.has(screen))).toStrictEqual(["remove-dialog", "project-menu"]);
});
