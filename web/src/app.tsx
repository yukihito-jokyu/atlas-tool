import { AnalyzeError } from "./analyze-error";
import { Analyzing } from "./analyzing";
import { NoProjectFrame, ProjectFrame } from "./frame";
import { ProjectAdd } from "./project-add";
import { ProjectScreen } from "./project-screen";
import { Projects } from "./projects";
import { ScreenContent } from "./screen-content";
import { useScreen } from "./screens";

export function App() {
  const screen = useScreen();

  if (screen === "projects") {
    return <Projects />;
  }

  if (screen === "project-add") {
    return <ProjectAdd />;
  }

  if (screen === "settings") {
    return (
      <NoProjectFrame>
        <ScreenContent id={screen} project="" />
      </NoProjectFrame>
    );
  }

  if (screen === "analyze-error") {
    return (
      <ProjectFrame current={screen}>
        <AnalyzeError />
      </ProjectFrame>
    );
  }

  if (screen === "analyzing") {
    return (
      <ProjectFrame current={screen}>
        <Analyzing />
      </ProjectFrame>
    );
  }

  // PRに貼る報告は、変更の確認から開くので、メニューでは変更の確認にいると示す
  return (
    <ProjectFrame current={screen === "report" ? "diff" : screen}>
      <ProjectScreen id={screen} />
    </ProjectFrame>
  );
}
